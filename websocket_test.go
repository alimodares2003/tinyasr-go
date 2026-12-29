package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/alimodares2003/tinyasr-go/asr"
	"github.com/gorilla/websocket"
)

func TestSpeech(t *testing.T) {
	path := os.Getenv("TEST_PCM")
	if path == "" {
		t.Skip("set TEST_PCM to raw English 16 kHz mono f32le speech")
	}
	audio, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	e, err := asr.Open(asr.Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	testServer := httptest.NewServer(server{engine: e}.routes())
	defer testServer.Close()
	c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(testServer.URL, "http")+"/ws?lang=en", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(20 * time.Second))
	read := func() string {
		_, b, err := c.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if read() != `{"type":"ready"}` {
		t.Fatal("not ready")
	}
	started := time.Now()
	for len(audio) > 0 {
		n := min(len(audio), 2560)
		if err := c.WriteMessage(websocket.BinaryMessage, audio[:n]); err != nil {
			t.Fatal(err)
		}
		audio = audio[n:]
	}
	stopped := false
	var words []string
	for {
		s := read()
		if s == `{"type":"done"}` {
			break
		}
		var events []struct {
			Type              string
			Open, Tail, Words []struct{ Text string }
		}
		if err := json.Unmarshal([]byte(s), &events); err != nil {
			t.Fatal(s, err)
		}
		for _, ev := range events {
			if ev.Type == "partial" && !stopped && len(ev.Open)+len(ev.Tail) > 0 {
				t.Log("live", s)
				if err := c.WriteMessage(websocket.TextMessage, []byte("stop")); err != nil {
					t.Fatal(err)
				}
				stopped = true
			}
			if ev.Type == "commit" {
				for _, w := range ev.Words {
					words = append(words, w.Text)
				}
			}
		}
	}
	if !stopped || len(words) == 0 {
		t.Fatal("missing live or final text")
	}
	t.Log(time.Since(started), strings.Join(words, " "))
}
