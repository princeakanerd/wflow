// Command stream-client streams a 16-bit mono WAV file to /api/v1/voice/stream
// at microphone pace and prints every server event. It is a development aid
// and a reference client for the streaming protocol [BFR-STR-02].
package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"pehli-saans/backend/internal/speech"
)

func main() {
	server := flag.String("server", "ws://127.0.0.1:8787", "server base URL (ws:// or wss://)")
	token := flag.String("token", os.Getenv("PEHLI_API_TOKEN"), "bearer token, sent as a subprotocol")
	language := flag.String("language", "hi-IN", "language")
	session := flag.String("session", fmt.Sprintf("cli-%d", time.Now().Unix()), "session ID")
	interpret := flag.Bool("interpret", true, "interpret final utterances")
	speed := flag.Float64("speed", 1, "playback speed; 1 is real time")
	silence := flag.Int("tail", 1500, "milliseconds of silence appended so the last utterance ends")
	flag.Parse()
	if flag.NArg() != 1 {
		log.Fatal("usage: stream-client [flags] file.wav")
	}
	raw, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		log.Fatal(err)
	}
	samples, rate, err := speech.DecodePCM16(raw)
	if err != nil {
		log.Fatal(err)
	}
	samples = append(samples, make([]int16, rate**silence/1000)...)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	protocols := []string{"pehli-saans.v1"}
	if *token != "" {
		protocols = append(protocols, "bearer."+*token)
	}
	conn, _, err := websocket.Dial(ctx, strings.TrimRight(*server, "/")+"/api/v1/voice/stream",
		&websocket.DialOptions{Subprotocols: protocols})
	if err != nil {
		log.Fatal(err)
	}
	defer conn.CloseNow()
	done := make(chan struct{})
	go func() {
		defer close(done)
		start := time.Now()
		for {
			var e map[string]any
			if err := wsjson.Read(ctx, conn, &e); err != nil {
				return
			}
			out, _ := json.Marshal(e)
			fmt.Printf("%6.2fs %s\n", time.Since(start).Seconds(), out)
			if e["type"] == "stopped" {
				return
			}
		}
	}()
	if err := wsjson.Write(ctx, conn, map[string]any{"type": "start", "language": *language, "sampleRate": rate,
		"sessionId": *session, "interpret": *interpret}); err != nil {
		log.Fatal(err)
	}
	chunk := rate / 10 // 100 ms frames
	pause := time.Duration(float64(100*time.Millisecond) / *speed)
	for len(samples) > 0 {
		n := min(chunk, len(samples))
		b := make([]byte, 2*n)
		for i, s := range samples[:n] {
			binary.LittleEndian.PutUint16(b[2*i:], uint16(s))
		}
		if err := conn.Write(ctx, websocket.MessageBinary, b); err != nil {
			log.Fatal(err)
		}
		samples = samples[n:]
		time.Sleep(pause)
	}
	if err := wsjson.Write(ctx, conn, map[string]string{"type": "stop"}); err != nil {
		log.Fatal(err)
	}
	<-done
	conn.Close(websocket.StatusNormalClosure, "")
}
