package asr

import (
	"bytes"
	"slices"
	"testing"
)

func TestModelHeader(t *testing.T) {
	// One integer field, a language and its auxiliary vocabulary field.
	header := []byte("TZF7\x01\x00\x00\x00\x07\x00n_langs\x01\x00\x00\x00" +
		"\x02\x00\x00\x00\x06\x00lang.0\x02\x00fa\x0a\x00lang.0.own\x02\x00ok")
	got, err := readLanguages(bytes.NewReader(header))
	if err != nil || !slices.Equal(got, []string{"fa"}) {
		t.Fatalf("languages %q: %v", got, err)
	}
	for _, invalid := range [][]byte{nil, []byte("BAD!"), header[:len(header)-1]} {
		if _, err := readLanguages(bytes.NewReader(invalid)); err == nil {
			t.Error("accepted invalid header")
		}
	}
}
