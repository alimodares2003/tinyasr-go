# TinyASR Go

Local speech recognition for Go applications and browsers. Transcribe a recording with one function call, or stream microphone audio over WebSocket and display words as you speak.

[Quickstart](#quickstart) · [Tuning](#faster-live-transcription) · [Go SDK](#go-sdk) · [Languages](docs/languages.md) · [WebSocket API](docs/websocket.md) · [Examples](examples/stream) · [MIT license](LICENSE)

<p align="center">
  <img src="docs/demo.gif" width="640" alt="The browser streams microphone audio, shows a provisional transcript in blue, then finalizes the text when recording stops.">
</p>

- **Offline inference.** [TinyASR](https://github.com/dkaraush/tinyasr) runs inside your Go process through [wazero](https://github.com/tetratelabs/wazero) or an optional native library. Once the assets are installed, recognition requires no API key or network connection.
- **Streaming results.** Get provisional text, committed words, word timestamps and end-of-utterance events. Use the same engine for multiple recordings.
- **Explicit language selection.** Choose from 94 language, dialect and script codes per session. The engine reads model headers at startup and loads weights on demand.
- **Small deployment surface.** The server embeds the HTML, CSS and JavaScript. The default build needs no Python, Rust, CGO or frontend build step.

## Quickstart

Install Go 1.24 or newer. The setup script needs a POSIX shell, curl, xargs with parallel execution, and either sha256sum or shasum.

```sh
git clone https://github.com/alimodares2003/tinyasr-go.git
cd tinyasr-go
./setup.sh
go run .
```

Open [localhost:8080](http://127.0.0.1:8080/), choose **Spoken language**, then press **Start recording**. Allow microphone access and wait for **Listening…** before speaking. Blue words can change as more audio arrives. Press **Stop recording** to finalize the transcript.

The first setup downloads **about 1.36 GB** into `.tinyasr/`. It verifies [SHA-256 checksums](models.sha256) for the WebAssembly runtime, all 38 speech models, Silero VAD, TinyLID and TinyPar from [one pinned upstream revision](https://github.com/dkaraush/tinyasr/tree/c2e03f26442ab2e4b9e14c3919a85eede2f86d84). Rerun the script after an interruption. Verified files are reused.

The browser sends audio to the Go server. With the default loopback address, audio stays on your computer. The demo keeps audio in memory and does not save recordings.

## Faster live transcription

For live dictation, start with the **native backend and beam 4**. Both builds use the same model weights and WebSocket protocol. The build tag selects the backend. The beam setting controls how the recognizer searches for corrections.

| | Portable | Native |
| --- | --- | --- |
| Start the server | `go run .` | `go run -tags tinyasr_native .` |
| Inference | WebAssembly via wazero | Rust via CGO, up to 4 CPU threads |
| Target draft refresh interval | 320 ms | 160 ms |
| Mid-sentence corrections | Configured beam, default 1 | Greedy, always 1 |
| Sentence-end and Stop corrections | Configured beam, default 1 | Configured beam, default 4 |

### Build the native library

After [setup](#quickstart), install a current stable Rust toolchain with Cargo, Git and a C compiler. Run these commands from the repository root with CGO enabled.

```sh
./native.sh
go run -tags tinyasr_native . -lang en -beam 4
```

[The build script](native.sh) fetches the pinned TinyASR source and builds a static library under `.tinyasr/native/`. It changes the draft refresh interval and draft search strategy in a separate build copy. Rerun it after changing the pinned revision or target architecture. The regular `go run .` command still starts the portable backend.

### What beam width changes

**Beam width** is the number of competing transcriptions the decoder can keep at each search step. With beam 1, it follows the highest-scoring continuation. With beam 4, it can keep up to four possibilities and use later speech to resolve an ambiguity such as “ice cream” versus “I scream.”

- **1** minimizes search work. Try it if final text takes too long after Stop.
- **4** lets the native backend reconsider word choices at sentence boundaries while keeping live drafts fast.
- **5–8** cost more CPU. Compare the same recordings against a known transcript before choosing a larger value. A wider search does not guarantee better accuracy.

Set the width once per engine with `-beam` on the server or `asr.Config{BeamWidth: 4}` in Go. Both accept 1–8, and zero selects the build default. To use the native backend from another Go module, point a local `go.mod` replacement at the checkout containing the built library and compile your application with `-tags tinyasr_native`.

### Where latency comes from

The server loads the default language model before accepting connections. Set `-lang` to your usual language to avoid a cold start on the first recording. The SDK loads models on demand. The browser buffers up to two seconds of audio while waiting for the server to become ready.

The browser sends 40 ms of audio per message. TinyASR needs enough speech to propose a word, adapts the refresh schedule to decoding time and emits a draft only when text changes. A 160 ms target therefore does not guarantee a new word every 160 ms. To compare settings, measure time to the first visible word and time from Stop to the final result separately, using the same recording and a warm model.

## Go SDK

Import the [asr package](asr) directly in a Go application. The SDK runs independently of the HTTP server.

```sh
go get github.com/alimodares2003/tinyasr-go/asr
```

Run `./setup.sh` in a checkout once. Pass the resulting directory as `AssetsDir` when your application runs elsewhere. The default is `.tinyasr` under the working directory. Go module downloads exclude model weights.

### Transcribe a recording

```go
package speech

import (
    "context"

    "github.com/alimodares2003/tinyasr-go/asr"
)

func Transcribe(ctx context.Context, assetsDir string, samples []float32) (string, error) {
    engine, err := asr.Open(asr.Config{AssetsDir: assetsDir})
    if err != nil {
        return "", err
    }
    defer engine.Close()

    return engine.Transcribe(ctx, "en", samples)
}
```

Pass **16 kHz mono** PCM samples normalized to `[-1, 1]`. Decode compressed formats and resample before passing audio to the SDK. For a service, open the engine once at startup and reuse it across requests.

### Stream audio

Create one session per recording. `Push` accepts Go samples and `PushPCM` accepts little-endian Float32 bytes. Each call accepts up to one second of audio. The browser uses 40 ms frames.

```go
func Stream(engine *asr.Engine, frames <-chan []float32, display func(string)) (string, error) {
    session, err := engine.NewSession("fa")
    if err != nil {
        return "", err
    }
    defer session.Close()

    var text asr.Transcript
    for frame := range frames {
        events, err := session.Push(frame)
        if err != nil {
            return "", err
        }
        text.Apply(events)
        if len(events) > 0 {
            display(text.Text())
        }
    }

    events, err := session.Finish()
    if err != nil {
        return "", err
    }
    text.Apply(events)
    return text.Final(), nil
}
```

`Text()` includes the latest draft. `Final()` includes only committed words. Call `Finish()` before `Close()` to collect the last words. For timestamps, inspect `event.Words` on `asr.Commit` events. Each word has `Start` and `End` in seconds.

Try the [runnable streaming example](examples/stream/main.go) with a local audio file and FFmpeg. It prints live updates to stderr and the final transcript to stdout.

```sh
ffmpeg -v error -i speech.wav -ar 16000 -ac 1 -f f32le - | go run ./examples/stream -lang en
```

## Languages and models

Call `engine.Languages()` to discover available codes. Use the exact code for the intended script or dialect, such as `zh-Hant`, `ar-EG` or `ja-Hira`. See the [complete model and language list](docs/languages.md).

Each session uses one language. The browser remembers the last selection. The SDK and server use English by default when available. TinyLID and TinyPar are included in the download for completeness. The current streaming path uses explicit language selection and Silero voice activity detection.

## WebSocket server

| Flag | Default | Purpose |
| --- | --- | --- |
| `-beam` | 1 portable, 4 native | Search width for corrections (1–8) |
| `-addr` | `127.0.0.1:8080` | HTTP and WebSocket listen address |
| `-assets` | `.tinyasr` | Runtime and model directory |
| `-lang` | `en` | Default for clients that omit the language |
| `-model` | All installed models | Restrict recognition to one compressed TZF file |

```sh
go run . -model .tinyasr/models/fa.tzf.gz -lang fa
```

Connect to `ws://127.0.0.1:8080/ws?lang=en`. Wait for `ready`, stream binary PCM frames and read JSON events concurrently. Send the text message `stop` and keep reading until `done`.

See the [WebSocket protocol](docs/websocket.md) for message examples, limits and error handling. The [browser client](web/app.js) and [microphone worklet](web/mic.js) are working references.

**Deployment.** The demo has no authentication. Use HTTPS/WSS, access control and connection limits for remote deployments. Calls into one engine run serially. Concurrent recordings can increase latency, and active sessions using different models require additional memory.

## Development

```sh
go test ./...
go vet ./...

# After ./native.sh
go test -tags tinyasr_native ./...
go vet -tags tinyasr_native ./...
```

Tests that need model files skip when assets are absent. After setup, run the full catalog check and an end-to-end WebSocket test with a few seconds of spoken English.

```sh
TEST_ALL_MODELS=1 go test -count=1 -timeout 10m ./asr
ffmpeg -v error -i speech.wav -ar 16000 -ac 1 -f f32le .tinyasr/speech.f32
TEST_PCM=.tinyasr/speech.f32 go test -count=1 -v .
```

When reporting a recognition problem, include your Go version, operating system, language code and a short description of the expected and actual transcript. Share audio only if you have permission to publish it.

## License and credits

The Go SDK, server and browser client are available under the [MIT license](LICENSE). Downloaded assets and third-party dependencies retain their respective licenses.

This independent Go integration builds on [dkaraush/tinyasr](https://github.com/dkaraush/tinyasr), [wazero](https://github.com/tetratelabs/wazero) and [Gorilla WebSocket](https://github.com/gorilla/websocket). TinyASR and its model files are distributed under [Apache 2.0](https://github.com/dkaraush/tinyasr/blob/c2e03f26442ab2e4b9e14c3919a85eede2f86d84/LICENSE). [Silero VAD](https://github.com/snakers4/silero-vad) uses the MIT license.
