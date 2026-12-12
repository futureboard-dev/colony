package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/futureboard-dev/colony/pkg/control"
	"github.com/futureboard-dev/colony/pkg/storage"
)

// openEvents connects to the event stream and returns its parsed events. The
// channel closes when the stream ends.
func openEvents(t *testing.T, ts *testServer, client *http.Client, lastEventID string) <-chan event {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.base+"/api/events", nil)
	must(t, err)
	if lastEventID != "" {
		req.Header.Set("Last-Event-ID", lastEventID)
	}
	resp, err := client.Do(req)
	must(t, err)
	if got := resp.Header.Get("Content-Type"); resp.StatusCode != http.StatusOK || got != "text/event-stream" {
		t.Fatalf("status %d, content type %q", resp.StatusCode, got)
	}

	events := make(chan event, subscriberBuffer)
	go func() {
		defer close(events)
		defer resp.Body.Close()
		var ev event
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(nil, 1024*1024)
		for sc.Scan() {
			field, value, _ := strings.Cut(sc.Text(), ": ")
			switch field {
			case "id":
				ev.id, _ = strconv.ParseInt(value, 10, 64)
			case "event":
				ev.name = value
			case "data":
				ev.data = []byte(value)
			case "":
				events <- ev
				ev = event{}
			}
		}
	}()
	return events
}

// waitState reads events until a state event satisfies ok.
func waitState(t *testing.T, events <-chan event, within time.Duration, ok func(stateJSON) bool) {
	t.Helper()
	deadline := time.After(within)
	for {
		select {
		case ev, open := <-events:
			if !open {
				t.Fatal("event stream ended")
			}
			if ev.name != eventState {
				continue
			}
			var st stateJSON
			must(t, json.Unmarshal(ev.data, &st))
			if ok(st) {
				return
			}
		case <-deadline:
			t.Fatalf("no matching state event within %s", within)
		}
	}
}

// waitLog reads events until the given log line arrives and returns its ID.
func waitLog(t *testing.T, events <-chan event, line string) int64 {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case ev, open := <-events:
			if !open {
				t.Fatal("event stream ended")
			}
			var got logJSON
			if ev.name != eventLog {
				continue
			}
			must(t, json.Unmarshal(ev.data, &got))
			if got.Line == line {
				return ev.id
			}
		case <-deadline:
			t.Fatalf("log line %q did not arrive", line)
		}
	}
}

func TestEventsState(t *testing.T) {
	ts := startServer(t, func(s *storage.SQLiteStore) {
		must(t, s.InsertTask(storage.Task{ID: "t1", Description: "d", State: "open"}))
	})
	other := openStore(t, ts.colonyDir)
	events := openEvents(t, ts, ts.login(t), "")
	taskState := func(want string) func(stateJSON) bool {
		return func(st stateJSON) bool { return len(st.Tasks) == 1 && st.Tasks[0].State == want }
	}

	waitState(t, events, 2*time.Second, taskState("open"))
	// Back-to-back changes land in the same stored second, so timestamps alone
	// would miss some of them.
	for _, state := range []string{"running", "blocked", "done"} {
		must(t, other.UpdateTaskState("t1", state, ""))
		waitState(t, events, 2*time.Second, taskState(state))
	}
	must(t, other.DeleteTask("t1"))
	waitState(t, events, 2*time.Second, func(st stateJSON) bool { return len(st.Tasks) == 0 })
}

func TestEventsLog(t *testing.T) {
	ts := startServer(t, nil)
	client := ts.login(t)
	logFile, err := os.OpenFile(filepath.Join(ts.colonyDir, control.LoopLogFile), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	must(t, err)
	defer logFile.Close()
	appendLine := func(line string) {
		t.Helper()
		_, err := fmt.Fprintln(logFile, line)
		must(t, err)
	}

	events := openEvents(t, ts, client, "")
	appendLine("first")
	firstID := waitLog(t, events, "first")
	appendLine("second")
	waitLog(t, events, "second")

	t.Run("new client gets the recent log", func(t *testing.T) {
		waitLog(t, openEvents(t, ts, client, ""), "first")
	})
	t.Run("reconnecting client resumes after its last line", func(t *testing.T) {
		resumed := openEvents(t, ts, client, strconv.FormatInt(firstID, 10))
		for ev := range resumed {
			if ev.name != eventLog {
				continue
			}
			if ev.id != firstID+1 {
				t.Errorf("first replayed line has id %d, want %d", ev.id, firstID+1)
			}
			return
		}
		t.Fatal("event stream ended")
	})
}

func TestPollStatePublishesOnlyChanges(t *testing.T) {
	colonyDir := filepath.Join(t.TempDir(), ".colony")
	store := openStore(t, colonyDir)
	s := &Server{opts: Options{ColonyDir: colonyDir, Store: store}, hub: newHub()}
	_, events, cancel := s.hub.subscribe(0)
	defer cancel()
	poller := control.NewPoller(nil)

	var last []byte
	poll := func(wantEvents int) {
		t.Helper()
		var err error
		last, err = s.pollState(poller, last)
		must(t, err)
		if len(events) != wantEvents {
			t.Fatalf("%d events so far, want %d", len(events), wantEvents)
		}
	}
	poll(1)
	poll(1)
	must(t, store.InsertSession(storage.Session{ID: "loop-1", Status: "running", StartedAt: time.Now()}))
	poll(2)
	poll(2)
	must(t, store.UpdateSession("loop-1", "complete", time.Now()))
	poll(3)

	must(t, store.Close())
	if _, err := s.pollState(poller, last); err == nil {
		t.Error("expected an error from a closed store")
	}
}

func TestHub(t *testing.T) {
	t.Run("publish rejects unencodable payloads", func(t *testing.T) {
		if err := newHub().publish("job", make(chan int)); err == nil {
			t.Error("expected an error")
		}
	})
	t.Run("replay keeps the latest state and a bounded log", func(t *testing.T) {
		h := newHub()
		must(t, h.publish(eventState, 1))
		must(t, h.publish(eventState, 2))
		for i := range logReplayLines + 10 {
			must(t, h.publish(eventLog, i))
		}
		must(t, h.publish("job", "not replayed"))
		replay, _, cancel := h.subscribe(0)
		defer cancel()
		if len(replay) != logReplayLines+1 {
			t.Fatalf("replayed %d events, want %d", len(replay), logReplayLines+1)
		}
		if string(replay[0].data) != "2" || string(replay[1].data) != "10" {
			t.Errorf("replay starts with %s, %s; want 2, 10", replay[0].data, replay[1].data)
		}
	})
	t.Run("a subscriber that falls behind is disconnected", func(t *testing.T) {
		h := newHub()
		_, slow, cancelSlow := h.subscribe(0)
		for range subscriberBuffer + 1 {
			must(t, h.publish("job", 1))
		}
		received := 0
		for range slow {
			received++
		}
		if received != subscriberBuffer {
			t.Errorf("received %d events, want %d", received, subscriberBuffer)
		}
		cancelSlow() // must be safe after the hub already dropped it
	})
	t.Run("cancel stops delivery", func(t *testing.T) {
		h := newHub()
		_, ch, cancel := h.subscribe(0)
		cancel()
		must(t, h.publish("job", 1))
		if len(ch) != 0 {
			t.Error("event delivered after cancel")
		}
	})
}
