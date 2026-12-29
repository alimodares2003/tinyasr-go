package asr

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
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
	file, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer file.Close()
	z, err := gzip.NewReader(file)
	if err != nil {
		return 0, 0, err
	}
	defer z.Close()
	b, err := io.ReadAll(z)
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
