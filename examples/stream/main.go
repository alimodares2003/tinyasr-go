// Command stream reads mono 16 kHz Float32 little-endian PCM from stdin.
// Pipe an audio file through FFmpeg as shown in the README.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"

	"github.com/alimodares2003/tinyasr-go/asr"
)

func main() {
	assets := flag.String("assets", ".tinyasr", "installed asset directory")
	lang := flag.String("lang", "en", "spoken language")
	flag.Parse()
	if err := run(*assets, *lang, os.Stdin); err != nil {
		log.Fatal(err)
	}
}

func run(assets, lang string, input io.Reader) error {
	engine, err := asr.Open(asr.Config{AssetsDir: assets})
	if err != nil {
		return err
	}
	defer engine.Close()
	session, err := engine.NewSession(lang)
	if err != nil {
		return err
	}
	defer session.Close()

	var transcript asr.Transcript
	frame := make([]byte, asr.SampleRate*4/25) // 40 ms
	for {
		n, readErr := io.ReadFull(input, frame)
		if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
			return readErr
		}
		if n > 0 {
			events, err := session.PushPCM(frame[:n])
			if err != nil {
				return err
			}
			transcript.Apply(events)
			if len(events) > 0 {
				fmt.Fprintln(os.Stderr, transcript.Text())
			}
		}
		if readErr != nil {
			break
		}
	}
	events, err := session.Finish()
	if err != nil {
		return err
	}
	transcript.Apply(events)
	fmt.Println(transcript.Final())
	return nil
}
