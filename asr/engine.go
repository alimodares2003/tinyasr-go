// Package asr runs the TinyASR WebAssembly engine locally.
package asr

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

const errorBufferSize = 512

// ErrUnsupportedLanguage means no installed model provides the requested code.
var ErrUnsupportedLanguage = errors.New("unsupported language")

// ErrClosed indicates that the engine or session is no longer usable.
var ErrClosed = errors.New("recognizer closed")

// Config locates the runtime and models. The zero value uses .tinyasr
// in the current directory and chooses English when available.
type Config struct {
	// AssetsDir contains web/tinyasr.wasm and models/silero_vad.onnx.gz.
	AssetsDir string
	// ModelPath restricts recognition to one .tzf.gz file. Relative paths
	// resolve against the working directory, independently of AssetsDir.
	ModelPath string
	// DefaultLanguage is used when NewSession receives an empty language.
	DefaultLanguage string
}

// Engine shares model weights and a scratch buffer across independent sessions.
// An Engine is safe for concurrent use. Inference calls on it run serially.
type Engine struct {
	mu          sync.Mutex
	runtime     wazero.Runtime
	module      api.Module
	scratch     uint64
	defaultLang string
	languages   map[string]string
	models      map[string]*model
	vadPath     string
	closed      bool
}

type model struct {
	handle uint64
	users  int
}

// Open indexes installed languages and starts a local WebAssembly runtime.
// Model weights are loaded on first use. Call Close when done.
func Open(cfg Config) (*Engine, error) {
	if cfg.AssetsDir == "" {
		cfg.AssetsDir = ".tinyasr"
	}
	root, err := filepath.Abs(cfg.AssetsDir)
	if err != nil {
		return nil, err
	}
	languages, err := catalog(filepath.Join(root, "models"), cfg.ModelPath)
	if err != nil {
		return nil, err
	}
	vadPath := filepath.Join(root, "models", "silero_vad.onnx.gz")
	if _, err := os.Stat(vadPath); err != nil {
		return nil, err
	}
	lang := cfg.DefaultLanguage
	if lang == "" {
		lang = "en"
		if languages[lang] == "" {
			lang = slices.Min(slices.Collect(maps.Keys(languages)))
		}
	}
	var selected string
	for code := range languages {
		if strings.EqualFold(code, lang) {
			selected = code
			break
		}
	}
	if selected == "" {
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedLanguage, lang)
	}
	e := &Engine{
		runtime:     wazero.NewRuntime(context.Background()),
		languages:   languages,
		defaultLang: selected,
		models:      make(map[string]*model),
		vadPath:     vadPath,
	}
	if err := e.init(filepath.Join(root, "web", "tinyasr.wasm")); err != nil {
		e.Close()
		return nil, err
	}
	return e, nil
}

// Close releases the runtime and invalidates all its sessions. It is safe to repeat.
func (e *Engine) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return nil
	}
	e.closed = true
	return e.runtime.Close(context.Background())
}

// Languages returns the installed language and script codes in sorted order.
func (e *Engine) Languages() []string { return slices.Sorted(maps.Keys(e.languages)) }

// DefaultLanguage returns the code used when the caller omits a language.
func (e *Engine) DefaultLanguage() string { return e.defaultLang }

func (e *Engine) init(wasm string) error {
	module, err := instantiate(e.runtime, wasm)
	if err != nil {
		return err
	}
	e.module = module
	e.scratch, err = e.call("alloc", MaxFrameBytes)
	if err != nil {
		return err
	}
	if e.scratch == 0 {
		return errors.New("cannot allocate audio buffer")
	}
	return nil
}

// Keep the most recent model warm. A model in use by another socket
// stays loaded until its last session closes.
func (e *Engine) acquire(path string) (*model, error) {
	if cached := e.models[path]; cached != nil {
		cached.users++
		return cached, nil
	}
	for file, m := range e.models {
		if m.users == 0 {
			if _, err := e.call("free", m.handle); err != nil {
				return nil, err
			}
			delete(e.models, file)
		}
	}
	handle, err := e.loadModel(path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	loaded := &model{handle: handle, users: 1}
	e.models[path] = loaded
	return loaded, nil
}

func (e *Engine) release(path string) {
	m := e.models[path]
	m.users--
	if m.users == 0 && len(e.models) > 1 {
		e.call("free", m.handle)
		delete(e.models, path)
	}
}

func (e *Engine) loadModel(path string) (uint64, error) {
	weights, size, err := e.upload(path)
	if err != nil {
		return 0, err
	}
	defer e.call("dealloc", weights, size)
	vad, vadSize, err := e.upload(e.vadPath)
	if err != nil {
		return 0, err
	}
	defer e.call("dealloc", vad, vadSize)
	model, err := e.call("load", weights, size, vad, vadSize, e.scratch, errorBufferSize)
	if err != nil {
		return 0, err
	}
	if model == 0 {
		msg, _ := e.readString(e.scratch)
		return 0, fmt.Errorf("loading model: %s", msg)
	}
	return model, nil
}
