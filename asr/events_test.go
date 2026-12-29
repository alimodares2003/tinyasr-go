package asr_test

import (
	"encoding/json"
	"testing"

	"github.com/alimodares2003/tinyasr-go/asr"
)

func TestTranscript(t *testing.T) {
	var text asr.Transcript
	steps := []struct {
		event       asr.Event
		live, final string
	}{
		{asr.Event{Type: asr.Partial, Open: []asr.Word{{Text: "Hi"}}}, "Hi", ""},
		{asr.Event{Type: asr.Partial, Open: []asr.Word{{Text: "Hello"}}, Tail: []asr.Word{{Text: "there"}}}, "Hello there", ""},
		{asr.Event{Type: asr.Commit, Words: []asr.Word{{Text: "Hello"}}}, "Hello", "Hello"},
		{asr.Event{Type: asr.Partial, Tail: []asr.Word{{Text: "world"}}}, "Hello world", "Hello"},
		{asr.Event{Type: asr.EndOfUtterance}, "Hello world", "Hello"},
		{asr.Event{Type: asr.Commit, Words: []asr.Word{{Text: "world"}, {Text: "!", Join: true}}}, "Hello world!", "Hello world!"},
	}
	for _, step := range steps {
		text.Apply([]asr.Event{step.event})
		if text.Text() != step.live || text.Final() != step.final {
			t.Fatalf("%s produced %q / %q", step.event.Type, text.Text(), text.Final())
		}
	}
}

func TestEventJSON(t *testing.T) {
	for _, input := range []string{
		`{"type":"partial","open":[],"tail":[]}`,
		`{"type":"commit","words":[{"text":"Hello","start":0,"end":0.5}]}`,
		`{"type":"eou","at":1.5,"p":0}`,
	} {
		var event asr.Event
		if err := json.Unmarshal([]byte(input), &event); err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(event)
		if err != nil || string(data) != input {
			t.Fatalf("round trip %s got %s (%v)", input, data, err)
		}
	}
}
