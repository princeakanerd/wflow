package soak

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// worker is one recording device driving scripted flows.
type worker struct {
	id     int
	base   string
	token  string
	rep    *Report
	ledger *ledger
	cfg    Config
	start  time.Time
	rng    *rand.Rand
	client *http.Client
	seq    int
}

type proposal struct {
	ID        string `json:"id"`
	SessionID string `json:"sessionId"`
	Version   int    `json:"version"`
}

func (w *worker) loop(ctx context.Context) {
	for ctx.Err() == nil {
		w.seq++
		var err error
		// A flow that has started finishes even when the run ends, as a real
		// client retries until it knows the outcome; the run stops between
		// flows. Abandoned requests inside a flow are still simulated.
		flow := context.WithoutCancel(ctx)
		switch p := w.rng.Float64(); {
		case p < 0.35:
			err = w.record(flow, false)
		case p < 0.55:
			err = w.record(flow, true)
		case p < 0.65:
			err = w.cancel(flow)
		case p < 0.70:
			err = w.revise(flow)
		case p < 0.95:
			err = w.query(flow)
		default:
			err = w.stream(flow)
		}
		if err != nil && ctx.Err() == nil {
			w.rep.flow("error: " + err.Error())
		}
		pause := time.Duration(w.rng.ExpFloat64() * float64(w.cfg.Think))
		select {
		case <-ctx.Done():
		case <-time.After(pause):
		}
	}
}

func (w *worker) key(step string) string { return fmt.Sprintf("w%d-%d-%s", w.id, w.seq, step) }

// send makes one request. abandon > 0 makes the client give up after that
// long, as a phone losing signal mid-request would.
func (w *worker) send(ctx context.Context, class, method, path string, body []byte, kind, key string,
	abandon time.Duration) (int, []byte, error) {
	if abandon > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, abandon)
		defer cancel()
	}
	req, err := http.NewRequestWithContext(ctx, method, w.base+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+w.token)
	req.Header.Set("X-Device-ID", fmt.Sprintf("soak-device-%02d", w.id))
	if kind != "" {
		req.Header.Set("Content-Type", kind)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	started := time.Now()
	res, err := w.client.Do(req)
	if err != nil {
		if abandon > 0 && errors.Is(err, context.DeadlineExceeded) {
			w.rep.flow("abandoned request")
			return 0, nil, errAbandoned
		}
		return 0, nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	w.rep.observe(class, res.StatusCode, time.Since(started))
	return res.StatusCode, data, err
}

// write sends a keyed write and, if the client abandoned it, retries with
// the same key until the server's answer is known.
func (w *worker) write(ctx context.Context, class, path string, body any, key string, abandonable bool) (int, []byte, error) {
	raw, _ := json.Marshal(body)
	abandon := time.Duration(0)
	if abandonable && w.rng.Float64() < 0.1 {
		abandon = time.Duration(w.rng.IntN(3000)+1) * time.Microsecond
	}
	for attempt := 0; ; attempt++ {
		status, data, err := w.send(ctx, class, "POST", path, raw, "application/json", key, abandon)
		if !errors.Is(err, errAbandoned) || attempt >= 5 {
			return status, data, err
		}
		abandon = 0
	}
}

func (w *worker) transcript() string {
	bed := 1 + w.rng.IntN(4)
	if w.rng.Float64() < 0.7 {
		return fmt.Sprintf("Bed %d FHR %d", bed, 120+w.rng.IntN(30))
	}
	return fmt.Sprintf("Bed %d pulse %d", bed, 75+w.rng.IntN(20))
}

func parseProposal(data []byte) (proposal, bool) {
	var body struct {
		Proposal *proposal `json:"proposal"`
	}
	if json.Unmarshal(data, &body) != nil || body.Proposal == nil || body.Proposal.ID == "" {
		return proposal{}, false
	}
	return *body.Proposal, true
}

func (w *worker) propose(ctx context.Context, voice bool) (proposal, bool, error) {
	session := fmt.Sprintf("w%d-s%d", w.id, w.seq)
	text := w.transcript()
	var status int
	var data []byte
	var err error
	if voice {
		key := w.key("voice")
		w.ledger.voiceKeys.Add(1)
		if w.cfg.OutageEvery > 0 && time.Since(w.start)%w.cfg.OutageEvery < w.cfg.OutageFor {
			w.ledger.outageCommands.Add(1)
		}
		path := "/api/v1/voice/command?language=en-IN&sessionId=" + session
		status, data, err = w.send(ctx, "voice-command", "POST", path, clip(text), "audio/wav", key, 0)
		if err == nil && status == 200 && w.rng.Float64() < 0.3 {
			// A retry of the same command must replay, not re-transcribe.
			s2, d2, err2 := w.send(ctx, "voice-command", "POST", path, clip(text), "audio/wav", key, 0)
			if err2 == nil && (s2 != 200 || !sameProposal(data, d2)) {
				w.rep.flow("error: voice replay differed")
			}
		}
	} else {
		status, data, err = w.write(ctx, "interpret", "/api/v1/voice/interpret",
			map[string]any{"sessionId": session, "transcript": text, "language": "en-IN"}, w.key("interpret"), true)
	}
	if err != nil || status != 200 {
		return proposal{}, false, err
	}
	p, ok := parseProposal(data)
	return p, ok, nil
}

func sameProposal(a, b []byte) bool {
	pa, oka := parseProposal(a)
	pb, okb := parseProposal(b)
	return oka && okb && pa.ID == pb.ID && pa.Version == pb.Version
}

func ref(p proposal) map[string]any {
	return map[string]any{"sessionId": p.SessionID, "version": p.Version}
}

func (w *worker) armAndConfirm(ctx context.Context, p proposal) error {
	status, data, err := w.write(ctx, "arm", "/api/v1/proposals/"+p.ID+"/arm", ref(p), w.key("arm"), true)
	if err != nil || status != 200 {
		w.rep.flow(fmt.Sprintf("arm refused %d %s", status, errorCode(data)))
		return err
	}
	key := w.key("confirm")
	status, data, err = w.write(ctx, "confirm", "/api/v1/proposals/"+p.ID+"/confirm", ref(p), key, true)
	if err != nil {
		return err
	}
	if status != 200 {
		w.rep.flow(fmt.Sprintf("confirm refused %d %s", status, errorCode(data)))
		return nil
	}
	ids, err := observationIDs(data)
	if err != nil {
		return err
	}
	if err := w.ledger.add(p.ID, ids); err != nil {
		return err
	}
	w.rep.flow("confirmed")
	if w.rng.Float64() < 0.3 {
		// Replaying the confirmation must return the same observations.
		s2, d2, err := w.write(ctx, "confirm", "/api/v1/proposals/"+p.ID+"/confirm", ref(p), key, false)
		if err != nil {
			return err
		}
		again, _ := observationIDs(d2)
		if s2 != 200 || strings.Join(again, ",") != strings.Join(ids, ",") {
			return errors.New("confirm replay differed")
		}
	}
	return nil
}

func errorCode(data []byte) string {
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(data, &body)
	return body.Error.Code
}

func observationIDs(data []byte) ([]string, error) {
	var body struct {
		Observations []struct {
			ID string `json:"id"`
		} `json:"observations"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		return nil, err
	}
	var ids []string
	for _, o := range body.Observations {
		ids = append(ids, o.ID)
	}
	return ids, nil
}

func (w *worker) record(ctx context.Context, voice bool) error {
	name := "record typed"
	if voice {
		name = "record voice"
	}
	w.rep.flow(name)
	p, ok, err := w.propose(ctx, voice)
	if err != nil || !ok {
		return err
	}
	return w.armAndConfirm(ctx, p)
}

func (w *worker) cancel(ctx context.Context) error {
	w.rep.flow("cancel")
	p, ok, err := w.propose(ctx, false)
	if err != nil || !ok {
		return err
	}
	_, _, err = w.write(ctx, "cancel", "/api/v1/proposals/"+p.ID+"/cancel", ref(p), w.key("cancel"), true)
	return err
}

func (w *worker) revise(ctx context.Context) error {
	w.rep.flow("revise")
	p, ok, err := w.propose(ctx, false)
	if err != nil || !ok {
		return err
	}
	body := ref(p)
	body["value"] = float64(125 + w.rng.IntN(20))
	status, data, err := w.write(ctx, "revise", "/api/v1/proposals/"+p.ID+"/revise", body, w.key("revise"), true)
	if err != nil || status != 200 {
		w.rep.flow(fmt.Sprintf("revise refused %d %s", status, errorCode(data)))
		return err
	}
	next, ok := parseProposal(data)
	if !ok {
		return errors.New("revise returned no proposal")
	}
	return w.armAndConfirm(ctx, next)
}

func (w *worker) query(ctx context.Context) error {
	paths := []string{"/api/v1/due", "/api/v1/ward", "/api/v1/handover/speech?language=hi-IN", "/api/v1/audit?limit=20",
		"/api/v1/notifications", "/api/v1/metrics/pilot"}
	path := paths[w.rng.IntN(len(paths))]
	w.rep.flow("query")
	class := "query " + strings.TrimPrefix(strings.SplitN(path, "?", 2)[0], "/api/v1/")
	_, _, err := w.send(ctx, class, "GET", path, nil, "", "", 0)
	return err
}

// stream opens a WebSocket, speaks one tone utterance and stops, so stream
// goroutines are part of the leak check.
func (w *worker) stream(ctx context.Context) error {
	w.rep.flow("stream")
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	started := time.Now()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(w.base, "http")+"/api/v1/voice/stream",
		&websocket.DialOptions{Subprotocols: []string{"pehli-saans.v1", "bearer." + w.token}})
	if err != nil {
		return err
	}
	defer conn.CloseNow()
	if err := wsjson.Write(ctx, conn, map[string]any{"type": "start", "sampleRate": 16000,
		"sessionId": fmt.Sprintf("w%d-ws%d", w.id, w.seq), "partials": false}); err != nil {
		return err
	}
	var pcm []byte
	for i := range 16000 * 2 {
		amp := 10.0
		if i > 4000 && i < 20000 {
			amp = 4000
		}
		pcm = binary.LittleEndian.AppendUint16(pcm, uint16(int16(amp*math.Sin(2*math.Pi*220*float64(i)/16000))))
	}
	for len(pcm) > 0 {
		n := min(6400, len(pcm))
		if err := conn.Write(ctx, websocket.MessageBinary, pcm[:n]); err != nil {
			return err
		}
		pcm = pcm[n:]
	}
	if err := wsjson.Write(ctx, conn, map[string]string{"type": "stop"}); err != nil {
		return err
	}
	for {
		var e map[string]any
		if err := wsjson.Read(ctx, conn, &e); err != nil {
			return err
		}
		if e["type"] == "speech_end" && e["dropped"] == false {
			w.ledger.voiceKeys.Add(1) // each streamed utterance is one recognition
		}
		if e["type"] == "stopped" {
			break
		}
	}
	conn.Close(websocket.StatusNormalClosure, "")
	w.rep.observe("stream", 101, time.Since(started))
	return nil
}
