package asr

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLanguageSelection(t *testing.T) {
	t.Chdir("..")
	if _, err := os.Stat(".tinyasr/models/en-ru-uk.tzf.gz"); os.IsNotExist(err) {
		t.Skip("run ./setup.sh first")
	}

	e, err := Open(Config{DefaultLanguage: "ru"})
	if err != nil {
		t.Fatal(err)
	}

	defer e.Close()
	if _, err := e.NewSession("unknown"); err == nil {
		t.Fatal("accepted unsupported language")
	}
	check := func(lang, want string) {
		t.Helper()
		t.Logf("checking language %q (expected %q)", lang, want)
		session, err := e.NewSession(lang)
		if err != nil {
			t.Fatal(err)
		}
		defer session.Close()
		got, err := e.sessionLanguage(session.id)
		if err != nil || got != want {
			t.Fatalf("request %q got %q, want %q (%v)", lang, got, want, err)
		}
	}
	check("", "ru")
	for _, code := range []string{"en", "uk", "ru"} {
		check(code, code)
	}
	if _, err := os.Stat(".tinyasr/models/fa.tzf.gz"); err == nil {
		check("fa", "fa")
	}
}

func TestPCM(t *testing.T) {
	for _, b := range [][]byte{nil, {1}, {0, 0, 192, 127}, {0, 0, 128, 64}} {
		if validPCM(b) {
			t.Errorf("accepted %x", b)
		}
	}
	if !validPCM(make([]byte, 128)) {
		t.Error("rejected silence")
	}
}

func TestSessionLifetime(t *testing.T) {
	cfg := Config{AssetsDir: "../.tinyasr"}
	if _, err := os.Stat("../.tinyasr/models/fa.tzf.gz"); os.IsNotExist(err) {
		t.Skip("run ./setup.sh first")
	}
	e, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if len(e.models) != 0 {
		t.Fatal("weights loaded before first session")
	}
	newSession := func(code string) *Session {
		t.Helper()
		session, err := e.NewSession(code)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(session.Close)
		return session
	}
	en := newSession("en")
	ru := newSession("ru")
	if en.path != ru.path || filepath.Base(en.path) != "en-ru-uk.tzf.gz" {
		t.Fatal("expected shared English and Russian model")
	}
	fa := newSession("fa")
	if filepath.Base(fa.path) != "fa.tzf.gz" || len(e.models) != 2 {
		t.Fatal("expected dedicated Persian model")
	}
	en.Close()
	en.Close()
	if _, err := ru.Push(make([]float32, 640)); err != nil {
		t.Fatal(err)
	}
	ru.Close()
	if len(e.models) != 1 {
		t.Fatal("unused model retained")
	}
	if _, err := fa.Push([]float32{2}); !errors.Is(err, ErrInvalidPCM) {
		t.Fatal(err)
	}
	if _, err := fa.Push(make([]float32, 640)); err != nil {
		t.Fatal(err)
	}
	if _, err := fa.Finish(); err != nil {
		t.Fatal(err)
	}
	if _, err := fa.Finish(); !errors.Is(err, ErrClosed) {
		t.Fatal("finished session accepted more input")
	}
	fa.Close()
	next := newSession("en")
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := next.Push([]float32{0}); !errors.Is(err, ErrClosed) {
		t.Fatal("closed engine accepted audio")
	}
}

func TestTranscribeCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := new(Engine).Transcribe(ctx, "en", []float32{0}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

// Exercise every installed language against the actual TinyASR session API.
func TestAllModels(t *testing.T) {
	if os.Getenv("TEST_ALL_MODELS") == "" {
		t.Skip("set TEST_ALL_MODELS=1 after setup")
	}
	files, err := filepath.Glob("../.tinyasr/models/*.tzf.gz")
	if err != nil || len(files) == 0 {
		t.Fatalf("no models: %v", err)
	}
	for _, path := range files {
		t.Run(filepath.Base(path), func(t *testing.T) {
			e, err := Open(Config{AssetsDir: "../.tinyasr", ModelPath: path})
			if err != nil {
				t.Fatal(err)
			}
			defer e.Close()
			codes := e.Languages()
			for i, code := range codes {
				s, err := e.NewSession(code)
				if err != nil {
					t.Fatalf("%s: %v", code, err)
				}
				if i == 0 {
					count, err := e.modelLanguageCount(e.models[s.path].handle)
					if err != nil || count != uint64(len(codes)) {
						t.Fatalf("catalog contains %d codes, engine reported %d: %v", len(codes), count, err)
					}
				}
				actual, err := e.sessionLanguage(s.id)
				if err != nil || actual != code {
					t.Fatalf("language %q got %q: %v", code, actual, err)
				}
				if _, err := s.Push(make([]float32, 640)); err != nil {
					t.Fatal(err)
				}
				if _, err := s.Finish(); err != nil {
					t.Fatal(err)
				}
				s.Close()
			}
		})
	}
}

func TestInvalidBeamWidth(t *testing.T) {
	for _, width := range []int{-1, 9} {
		if _, err := Open(Config{BeamWidth: width}); err == nil || err.Error() != "beam width must be between 1 and 8" {
			t.Fatalf("unexpected result for beam width %d: %v", width, err)
		}
	}
}
