package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/futureboard-dev/colony/pkg/control"
)

const (
	// stateInterval is how often the store is checked for changes.
	stateInterval = time.Second
	// logReplayLines is how many recent log lines a new subscriber receives.
	logReplayLines = 500
	// subscriberBuffer is how many undelivered events a subscriber may hold
	// before it is disconnected.
	subscriberBuffer = 1024
)

// Event names sent on /api/events.
const (
	eventState = "state"
	eventLog   = "log"
)

// logJSON is the body of a "log" event.
type logJSON struct {
	Line string `json:"line"`
}

// event is one Server-Sent Event. Only log events carry an ID, which lets a
// reconnecting browser resume the log without repeating lines.
type event struct {
	id   int64
	name string
	data []byte
}

// writeTo writes the event in SSE wire format.
func (e event) writeTo(w io.Writer) error {
	if e.id > 0 {
		if _, err := fmt.Fprintf(w, "id: %d\n", e.id); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.name, e.data)
	return err
}

// hub fans events out to every connected browser. It remembers the latest
// state and the recent log so a new subscriber starts with a full picture.
type hub struct {
	mu     sync.Mutex
	subs   map[chan event]struct{}
	state  *event
	log    []event
	lastID int64
}

func newHub() *hub {
	return &hub{subs: make(map[chan event]struct{})}
}

// publish sends payload, JSON encoded, to all subscribers as a name event.
func (h *hub) publish(name string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode %s event: %w", name, err)
	}
	h.send(event{name: name, data: data})
	return nil
}

// send delivers an encoded event. A subscriber whose buffer is full is
// disconnected instead of silently losing events: the browser reconnects and
// catches up from the replay.
func (h *hub) send(ev event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch ev.name {
	case eventState:
		h.state = &ev
	case eventLog:
		h.lastID++
		ev.id = h.lastID
		h.log = append(h.log, ev)
		if len(h.log) > logReplayLines {
			h.log = h.log[len(h.log)-logReplayLines:]
		}
	}
	for ch := range h.subs {
		select {
		case ch <- ev:
		default:
			delete(h.subs, ch)
			close(ch)
		}
	}
}

// subscribe registers a new subscriber. replay holds the latest state and the
// remembered log lines newer than lastID; events then arrive on ch, which is
// closed if the subscriber falls behind. cancel must be called when done.
func (h *hub) subscribe(lastID int64) (replay []event, ch <-chan event, cancel func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.state != nil {
		replay = append(replay, *h.state)
	}
	for _, ev := range h.log {
		if ev.id > lastID {
			replay = append(replay, ev)
		}
	}
	sub := make(chan event, subscriberBuffer)
	h.subs[sub] = struct{}{}
	return replay, sub, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.subs, sub)
	}
}

// handleEvents streams hub events until the client leaves or the server stops.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	// An absent or malformed ID means a fresh client: replay everything.
	lastID, _ := strconv.ParseInt(r.Header.Get("Last-Event-ID"), 10, 64)
	replay, events, cancel := s.hub.subscribe(lastID)
	defer cancel()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	for _, ev := range replay {
		if err := ev.writeTo(w); err != nil {
			return
		}
	}
	flusher := http.NewResponseController(w)
	for {
		if err := flusher.Flush(); err != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case ev, ok := <-events:
			if !ok {
				return
			}
			if err := ev.writeTo(w); err != nil {
				return
			}
		}
	}
}

// watchState publishes a state event whenever the project changes, including
// changes made by other processes.
func (s *Server) watchState(ctx context.Context) {
	tick := time.NewTicker(stateInterval)
	defer tick.Stop()
	poller := control.NewPoller(nil)
	var last []byte
	var lastErr string
	for {
		data, err := s.pollState(poller, last)
		switch {
		case err == nil:
			last, lastErr = data, ""
		case err.Error() != lastErr:
			// Report a persistent failure once, not on every tick.
			lastErr = err.Error()
			slog.Error("read state failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// pollState reads the current state, publishes it if it changed since last,
// and returns its encoding. The poller only compares timestamps, which have
// one-second resolution and do not move when a session ends, a row is deleted
// or the loop stops, so the encoded state is compared as well.
func (s *Server) pollState(poller *control.Poller, last []byte) ([]byte, error) {
	snap, err := s.readSnapshot()
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(s.stateBody(snap, time.Now()))
	if err != nil {
		return nil, fmt.Errorf("encode state: %w", err)
	}
	moved := poller.ChangedSince(control.TickMarkers(snap.tasks, snap.sessions))
	if moved || !bytes.Equal(data, last) {
		s.hub.send(event{name: eventState, data: data})
	}
	return data, nil
}

// watchLog publishes each line of the loop's log file as a log event.
func (s *Server) watchLog(ctx context.Context) {
	tailer := control.NewLogTailer(filepath.Join(s.opts.ColonyDir, control.LoopLogFile))
	go tailer.Run()
	defer tailer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case line := <-tailer.Lines():
			if err := s.hub.publish(eventLog, logJSON{Line: line}); err != nil {
				slog.Error("publish log line failed", "error", err)
			}
		}
	}
}
