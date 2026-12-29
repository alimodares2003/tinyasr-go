package main

import (
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/alimodares2003/tinyasr-go/asr"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{}

func (s server) websocket(w http.ResponseWriter, r *http.Request) {
	c, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer c.Close()
	c.SetReadLimit(asr.MaxFrameBytes)
	send := func(msg string) error {
		c.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return c.WriteMessage(websocket.TextMessage, []byte(msg))
	}
	session, err := s.engine.NewSession(r.URL.Query().Get("lang"))
	if errors.Is(err, asr.ErrUnsupportedLanguage) {
		send(`{"error":"Language unavailable. Refresh the page and choose another language."}`)
		return
	}
	if err != nil {
		log.Print(err)
		send(`{"error":"Cannot start recognition."}`)
		return
	}
	defer session.Close()
	if send(`{"type":"ready"}`) != nil {
		return
	}
	for {
		c.SetReadDeadline(time.Now().Add(30 * time.Second))
		kind, b, err := c.ReadMessage()
		if err != nil {
			return
		}
		stop := kind == websocket.TextMessage && string(b) == "stop"
		var events []asr.Event
		switch {
		case stop:
			events, err = session.Finish()
		case kind == websocket.BinaryMessage:
			events, err = session.PushPCM(b)
		default:
			err = asr.ErrInvalidPCM
		}
		if errors.Is(err, asr.ErrInvalidPCM) {
			send(`{"error":"Expected mono 16 kHz Float32 audio or stop."}`)
			return
		}

		if err != nil {
			log.Print(err)
			send(`{"error":"Recognition failed."}`)
			return
		}
		if len(events) > 0 {
			c.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := c.WriteJSON(events); err != nil {
				return
			}
		}
		if stop {
			send(`{"type":"done"}`)
			c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(1000, ""), time.Now().Add(time.Second))
			return
		}
	}
}
