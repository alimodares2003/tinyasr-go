package asr

import "strings"

// Word is a token with start and end times in seconds from the recording start.
// Join suppresses the space before this word.
type Word struct {
	Text  string  `json:"text"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Join  bool    `json:"join,omitempty"`
}

// EventType identifies the fields present in a recognition event.
type EventType string

const (
	Partial        EventType = "partial" // Open and Tail replace the previous draft.
	Commit         EventType = "commit"  // Words append to the final transcript.
	EndOfUtterance EventType = "eou"     // At and Probability describe a pause.
)

// Event represents one TinyASR streaming update. At is in seconds.
// Only EndOfUtterance events provide At and Probability.
type Event struct {
	Type        EventType `json:"type"`
	Words       []Word    `json:"words,omitzero"`
	Open        []Word    `json:"open,omitzero"`
	Tail        []Word    `json:"tail,omitzero"`
	At          *float64  `json:"at,omitempty"`
	Probability *float64  `json:"p,omitempty"`
}

// Transcript combines incremental events for a single recording. Its zero
// value is ready to use. Do not copy a Transcript after its first use.
type Transcript struct {
	final strings.Builder
	draft string
}

// Apply processes events in the order returned by Push or Finish.
func (t *Transcript) Apply(events []Event) {
	for _, event := range events {
		switch event.Type {
		case Commit:
			writeWords(&t.final, event.Words, false)
			t.draft = ""
		case Partial:
			var draft strings.Builder
			hasFinal := t.final.Len() > 0
			writeWords(&draft, event.Open, hasFinal)
			writeWords(&draft, event.Tail, hasFinal)
			t.draft = draft.String()
		}
	}
}

func writeWords(text *strings.Builder, words []Word, hasPrefix bool) {
	for _, word := range words {
		if (hasPrefix || text.Len() > 0) && !word.Join {
			text.WriteByte(' ')
		}
		text.WriteString(word.Text)
	}
}

// Text returns committed words and the latest provisional draft.
func (t *Transcript) Text() string { return t.final.String() + t.draft }

// Final returns only committed words.
func (t *Transcript) Final() string { return t.final.String() }
