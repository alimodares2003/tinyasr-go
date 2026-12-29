# WebSocket protocol

Use one connection per recording. For the embedded browser page, the socket shares the same host and port as the HTTP page.

```text
ws://127.0.0.1:8080/ws?lang=en
```

The optional `lang` query parameter takes a [model language code](languages.md). URL-encode the value, including any non-ASCII characters. Omit it to use the server default. The first request for a model may take longer while the server loads its weights.

## Recording lifecycle

| Direction | Message | Action |
| --- | --- | --- |
| Server → client | `{"type":"ready"}` | Start sending audio. |
| Client → server | Binary PCM | Send consecutive samples, including pauses. |
| Server → client | JSON array | Apply the events in order. A frame can produce zero or more events. |
| Client → server | `stop` | Send a plain text frame after the last audio frame. |
| Server → client | Final event arrays | Keep processing words while the model flushes pending audio. |
| Server → client | `{"type":"done"}` | Display committed text. The server closes the socket normally. |

Read while sending. Waiting until the end of the recording to read responses can block the server.

## Live text and latency

The [backend and beam width](../README.md#faster-live-transcription) are server settings. Clients use the same messages for either build. The server preloads the default model at startup. When another model needs to load, the browser queues up to two seconds of microphone audio locally and sends it in order after `ready`. If that buffer fills, the browser ends the attempt and asks you to retry.

Keep committed text and the current draft separate. Update only the draft when a partial arrives. A commit appends final words and clears that draft. After sending `stop`, keep the connection open until `done` so the final correction reaches the screen.

## Audio format

Use one channel of little-endian IEEE 754 Float32 samples at 16,000 Hz. Every value must be finite and in `[-1, 1]`. A message must contain between 1 and 16,000 complete samples. The browser sends 640 samples (2,560 bytes) every 40 ms and flushes any remainder before `stop`. WAV headers, WebM containers and encoded Opus frames are invalid input.

## Recognition events

A partial event replaces the previous draft. Render `open` followed by `tail` after the committed words.

```json
[{"type":"partial","open":[{"text":"Hello","start":0.1,"end":0.4}],"tail":[]}]
```

A commit appends finalized words and clears the draft. Timestamps are seconds from the beginning of the recording. Insert a space before a word unless it starts the transcript or its optional `join` flag is true.

```json
[{"type":"commit","words":[{"text":"Hello!","start":0.1,"end":0.5}]}]
```

An end-of-utterance event estimates whether the speaker finished a thought. `at` is the pause time in seconds and `p` is the probability. This event leaves the socket open.

```json
[{"type":"eou","at":1.2,"p":0.93}]
```

## Errors and timeouts

Unsupported languages, invalid audio and recognition failures produce a JSON error object followed by disconnection, for example `{"error":"Expected mono 16 kHz Float32 audio or stop."}`. Oversized messages and transport failures may close the socket without a JSON error. A connection times out after 30 seconds without an incoming message. Server writes have a five-second deadline.

If the connection closes before `done`, keep any committed text and treat the recording as incomplete. Open a new connection to start again.
