package asr

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
)

const (
	// SampleRate is the required mono PCM rate in Hz.
	SampleRate = 16000
	// MaxFrameBytes is the largest accepted frame, one second of Float32 audio.
	MaxFrameBytes = SampleRate * 4
)

// ErrInvalidPCM indicates empty, oversized, unaligned or out-of-range audio.
var ErrInvalidPCM = errors.New("expected up to one second of mono 16 kHz Float32 PCM in [-1, 1]")

// Session owns the recognition state for one recording.
type Session struct {
	engine   *Engine
	id       uint64
	path     string
	finished bool
}

// NewSession starts an independent recording. Use an empty code for the default.
func (e *Engine) NewSession(lang string) (*Session, error) {
	if lang == "" {
		lang = e.defaultLang
	}
	path, ok := e.languages[lang]
	if !ok {
		return nil, ErrUnsupportedLanguage
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return nil, ErrClosed
	}
	// Reserve the start of scratch for the error message. TinyASR copies
	// the language during session creation, before PCM reuses this buffer.
	code := e.scratch + errorBufferSize
	if len(lang) >= MaxFrameBytes-errorBufferSize || !e.module.Memory().WriteString(uint32(code), lang+"\x00") {
		return nil, ErrUnsupportedLanguage
	}
	m, err := e.acquire(path)
	if err != nil {
		return nil, err
	}
	id, err := e.call("session_new", m.handle, code, 0, 1, 0, e.scratch, errorBufferSize)
	if err != nil || id == 0 {
		if err == nil {
			msg, _ := e.readString(e.scratch)
			err = fmt.Errorf("creating session: %s", msg)
		}
		e.release(path)
		return nil, err
	}
	return &Session{engine: e, id: id, path: path}, nil
}

// Close releases the session. Call Finish first to receive pending words.
func (s *Session) Close() {
	e := s.engine
	e.mu.Lock()
	defer e.mu.Unlock()
	if s.id != 0 && !e.closed {
		e.call("session_free", s.id)
		e.release(s.path)
		s.id = 0
	}
}

// Push processes 1 to SampleRate normalized mono samples. It returns only
// new events, which may be empty when more audio is needed.
func (s *Session) Push(samples []float32) ([]Event, error) {
	if len(samples) == 0 || len(samples) > SampleRate {
		return nil, ErrInvalidPCM
	}
	data := make([]byte, len(samples)*4)
	for i, sample := range samples {
		binary.LittleEndian.PutUint32(data[i*4:], math.Float32bits(sample))
	}
	return s.PushPCM(data)
}

// PushPCM accepts raw little-endian Float32 bytes without a file header.
// The input can be reused as soon as the call returns.
func (s *Session) PushPCM(data []byte) ([]Event, error) {
	if !validPCM(data) {
		return nil, ErrInvalidPCM
	}
	e := s.engine
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed || s.id == 0 || s.finished {
		return nil, ErrClosed
	}
	if !e.module.Memory().Write(uint32(e.scratch), data) {
		return nil, errors.New("cannot copy audio to TinyASR")
	}
	return e.events("session_push", s.id, e.scratch, uint64(len(data)/4))
}

func validPCM(data []byte) bool {
	if len(data) == 0 || len(data) > MaxFrameBytes || len(data)%4 != 0 {
		return false
	}
	for len(data) > 0 {
		sample := math.Float32frombits(binary.LittleEndian.Uint32(data))
		if !(sample >= -1 && sample <= 1) {
			return false
		}
		data = data[4:]
	}
	return true
}

// Finish flushes pending words and ends the recording. Only Close may follow.
func (s *Session) Finish() ([]Event, error) {
	e := s.engine
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed || s.id == 0 || s.finished {
		return nil, ErrClosed
	}
	s.finished = true
	return e.events("session_finish", s.id)
}

func (e *Engine) events(name string, args ...uint64) ([]Event, error) {
	ptr, err := e.call(name, args...)
	if err != nil {
		return nil, err
	}
	data, err := e.readString(ptr)
	if err != nil {
		return nil, err
	}
	var events []Event
	if err := json.Unmarshal([]byte(data), &events); err != nil {
		return nil, fmt.Errorf("decoding TinyASR events: %w", err)
	}
	return events, nil
}

// Transcribe returns the final text for a complete 16 kHz mono recording.
// Cancellation is checked between frames. Use NewSession for live updates.
func (e *Engine) Transcribe(ctx context.Context, lang string, samples []float32) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if len(samples) == 0 {
		return "", ErrInvalidPCM
	}
	session, err := e.NewSession(lang)
	if err != nil {
		return "", err
	}
	defer session.Close()
	var transcript Transcript
	for len(samples) > 0 {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n := min(len(samples), SampleRate)
		events, err := session.Push(samples[:n])
		if err != nil {
			return "", err
		}
		transcript.Apply(events)
		samples = samples[n:]
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	events, err := session.Finish()
	if err != nil {
		return "", err
	}
	transcript.Apply(events)
	return transcript.Final(), nil
}
