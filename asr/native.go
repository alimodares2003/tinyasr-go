//go:build tinyasr_native && cgo

package asr

/*
#cgo CFLAGS: -I${SRCDIR}/../.tinyasr/native/include
#cgo LDFLAGS: -L${SRCDIR}/../.tinyasr/native/target/release -ltinyasr
#cgo linux LDFLAGS: -ldl -lpthread -lm
#cgo darwin LDFLAGS: -framework CoreFoundation -framework Security
#include <stdlib.h>
#include "tinyasr.h"
*/
import "C"

import (
	"encoding/binary"
	"fmt"
	"math"
	"runtime"
	"unsafe"
)

// DefaultBeamWidth uses TinyASR's full-context search for corrected text.
const DefaultBeamWidth = 4

type modelHandle = *C.tinyasr_models
type sessionHandle = *C.tinyasr_session

type backend struct {
	samples [SampleRate]C.float
}

func (e *Engine) init(string) error   { return nil }
func (e *Engine) closeBackend() error { return nil }

func (e *Engine) loadModel(path string) (modelHandle, error) {
	weights, err := decompress(path)
	if err != nil {
		return nil, err
	}
	vad, err := decompress(e.vadPath)
	if err != nil {
		return nil, err
	}
	if len(weights) == 0 || len(vad) == 0 {
		return nil, fmt.Errorf("empty TinyASR model or VAD")
	}
	var msg [errorBufferSize]C.char
	// TinyASR copies both buffers before returning.
	m := C.tinyasr_load((*C.uint8_t)(unsafe.Pointer(&weights[0])), C.size_t(len(weights)),
		(*C.uint8_t)(unsafe.Pointer(&vad[0])), C.size_t(len(vad)), &msg[0], C.size_t(len(msg)))
	if m == nil {
		return nil, fmt.Errorf("loading model: %s", C.GoString(&msg[0]))
	}
	C.tinyasr_set_threads(m, C.uint32_t(min(4, runtime.GOMAXPROCS(0))))
	return m, nil
}

func (e *Engine) startSession(m modelHandle, lang string) (sessionHandle, error) {
	code := C.CString(lang)
	defer C.free(unsafe.Pointer(code))
	var msg [errorBufferSize]C.char
	id := C.tinyasr_session_new(m, code, nil, C.uint32_t(e.beam), 0, &msg[0], C.size_t(len(msg)))
	if id == nil {
		return nil, fmt.Errorf("creating session: %s", C.GoString(&msg[0]))
	}
	return id, nil
}

func (e *Engine) freeSession(id sessionHandle) { C.tinyasr_session_free(id) }
func (e *Engine) freeModel(id modelHandle)     { C.tinyasr_free(id) }

func (e *Engine) modelLanguageCount(m modelHandle) (uint64, error) {
	return uint64(C.tinyasr_lang_count(m)), nil
}

func (e *Engine) sessionLanguage(id sessionHandle) (string, error) {
	return C.GoString(C.tinyasr_session_lang(id)), nil
}

func (e *Engine) push(id sessionHandle, data []byte) (string, error) {
	// Convert to aligned native floats. A WebSocket payload may start on any byte.
	n := len(data) / 4
	for i := range n {
		e.samples[i] = C.float(math.Float32frombits(binary.LittleEndian.Uint32(data[4*i:])))
	}
	return C.GoString(C.tinyasr_session_push(id, &e.samples[0], C.size_t(n))), nil
}

func (e *Engine) finish(id sessionHandle) (string, error) {
	return C.GoString(C.tinyasr_session_finish(id)), nil
}
