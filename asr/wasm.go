//go:build !tinyasr_native

package asr

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

func instantiate(rt wazero.Runtime, path string) (api.Module, error) {
	ctx := context.Background()
	wasm, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	start := time.Now()
	now := func() float64 { return time.Since(start).Seconds() }
	_, err = rt.NewHostModuleBuilder("env").
		NewFunctionBuilder().WithFunc(now).Export("now").
		Instantiate(ctx)
	if err != nil {
		return nil, err
	}
	return rt.Instantiate(ctx, wasm)
}

func (e *Engine) call(name string, args ...uint64) (uint64, error) {
	f := e.module.ExportedFunction("tinyasr_" + name)
	if f == nil {
		return 0, fmt.Errorf("missing TinyASR export %s", name)
	}
	out, err := f.Call(context.Background(), args...)
	if err != nil || len(out) == 0 {
		return 0, err
	}
	return out[0], nil
}

func (e *Engine) readString(ptr uint64) (string, error) {
	mem := e.module.Memory()
	if ptr == 0 || ptr >= uint64(mem.Size()) {
		return "", fmt.Errorf("invalid TinyASR pointer")
	}
	data, _ := mem.Read(uint32(ptr), mem.Size()-uint32(ptr))
	n := bytes.IndexByte(data, 0)
	if n < 0 {
		return "", fmt.Errorf("unterminated TinyASR string")
	}
	return string(data[:n]), nil
}

func (e *Engine) upload(path string) (uint64, uint64, error) {
	b, err := decompress(path)
	if err != nil {
		return 0, 0, err
	}
	n := uint64(len(b))
	p, err := e.call("alloc", n)
	if err != nil {
		return 0, 0, err
	}
	if p == 0 || !e.module.Memory().Write(uint32(p), b) {
		return 0, 0, fmt.Errorf("cannot copy %s", path)
	}
	return p, n, nil
}

// DefaultBeamWidth favors fast live updates on the portable backend.
const DefaultBeamWidth = 1

type modelHandle = uint64
type sessionHandle = uint64

type backend struct {
	runtime wazero.Runtime
	module  api.Module
	scratch uint64
	clock   uint64
}

func (e *Engine) init(wasm string) error {
	e.runtime = wazero.NewRuntime(context.Background())
	module, err := instantiate(e.runtime, wasm)
	if err != nil {
		return err
	}
	e.module = module
	// Measure real decoding time so TinyASR can pace expensive corrections.
	e.clock, err = e.call("clock")
	if err != nil {
		return err
	}
	e.scratch, err = e.call("alloc", MaxFrameBytes)
	if err != nil {
		return err
	}
	if e.scratch == 0 {
		return errors.New("cannot allocate audio buffer")
	}
	return nil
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

func (e *Engine) startSession(handle modelHandle, lang string) (sessionHandle, error) {
	// Reserve the start of scratch for the error message. TinyASR copies
	// the language during session creation, before PCM reuses this buffer.
	code := e.scratch + errorBufferSize
	if len(lang) >= MaxFrameBytes-errorBufferSize || !e.module.Memory().WriteString(uint32(code), lang+"\x00") {
		return 0, ErrUnsupportedLanguage
	}
	id, err := e.call("session_new", handle, code, e.clock, uint64(e.beam), 0, e.scratch, errorBufferSize)
	if err == nil && id == 0 {
		msg, _ := e.readString(e.scratch)
		err = fmt.Errorf("creating session: %s", msg)
	}
	return id, err
}

func (e *Engine) freeSession(id sessionHandle) { e.call("session_free", id) }

func (e *Engine) freeModel(id modelHandle) { e.call("free", id) }

func (e *Engine) closeBackend() error { return e.runtime.Close(context.Background()) }

func (e *Engine) modelLanguageCount(handle modelHandle) (uint64, error) {
	return e.call("lang_count", handle)
}

func (e *Engine) sessionLanguage(id sessionHandle) (string, error) {
	return e.result("session_lang", id)
}

func (e *Engine) push(id sessionHandle, data []byte) (string, error) {
	if !e.module.Memory().Write(uint32(e.scratch), data) {
		return "", errors.New("cannot copy audio to TinyASR")
	}
	return e.result("session_push", id, e.scratch, uint64(len(data)/4))
}

func (e *Engine) finish(id sessionHandle) (string, error) { return e.result("session_finish", id) }

func (e *Engine) result(name string, args ...uint64) (string, error) {
	ptr, err := e.call(name, args...)
	if err != nil {
		return "", err
	}
	return e.readString(ptr)
}
