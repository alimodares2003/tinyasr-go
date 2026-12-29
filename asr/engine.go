// Package asr runs the TinyASR WebAssembly engine locally.
package asr

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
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
	// BeamWidth controls the search for corrections. Zero uses the backend default.
	BeamWidth int
}

// Engine shares model weights and a scratch buffer across independent sessions.
// An Engine is safe for concurrent use. Inference calls on it run serially.
type Engine struct {
	mu sync.Mutex
	backend
	beam        int
	sessions    map[*Session]struct{}
	defaultLang string
	languages   map[string]string
	models      map[string]*model
	vadPath     string
	closed      bool
}

type model struct {
	handle modelHandle
	users  int
}

// Open indexes installed languages and prepares the local recognizer.
// Model weights are loaded on first use. Call Close when done.
func Open(cfg Config) (*Engine, error) {
	if cfg.BeamWidth == 0 {
		cfg.BeamWidth = DefaultBeamWidth
	}
	if cfg.BeamWidth < 1 || cfg.BeamWidth > 8 {
		return nil, errors.New("beam width must be between 1 and 8")
	}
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
		beam:        cfg.BeamWidth,
		sessions:    make(map[*Session]struct{}),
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
	for session := range e.sessions {
		e.freeSession(session.id)
	}
	clear(e.sessions)
	for _, m := range e.models {
		e.freeModel(m.handle)
	}
	clear(e.models)
	return e.closeBackend()
}

// Languages returns the installed language and script codes in sorted order.
func (e *Engine) Languages() []string { return slices.Sorted(maps.Keys(e.languages)) }

// DefaultLanguage returns the code used when the caller omits a language.
func (e *Engine) DefaultLanguage() string { return e.defaultLang }

// Keep the most recent model warm. A model in use by another socket
// stays loaded until its last session closes.
func (e *Engine) acquire(path string) (*model, error) {
	if cached := e.models[path]; cached != nil {
		cached.users++
		return cached, nil
	}
	for file, m := range e.models {
		if m.users == 0 {
			e.freeModel(m.handle)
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
		e.freeModel(m.handle)
		delete(e.models, path)
	}
}

func decompress(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	z, err := gzip.NewReader(file)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	return io.ReadAll(z)
}
