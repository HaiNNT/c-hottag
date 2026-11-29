package cli

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HaiNNT/c-hottag/internal/creds"
	"github.com/HaiNNT/c-hottag/internal/proxy/proxytest"
	"github.com/HaiNNT/c-hottag/internal/selector"
	"github.com/HaiNNT/c-hottag/internal/status"
	"github.com/HaiNNT/c-hottag/internal/store"
	"github.com/HaiNNT/c-hottag/internal/tokens"
)

// blockingSlot is a slot whose refresh waits on release, without holding the
// mutex the reader needs.
type blockingSlot struct {
	mu      sync.Mutex
	tok     creds.Token
	started chan struct{}
	release chan struct{}
	renewed creds.Token
}

func (s *blockingSlot) read(string) (creds.Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tok, nil
}

func (s *blockingSlot) Refresh(context.Context, string) error {
	s.started <- struct{}{}
	<-s.release
	s.mu.Lock()
	s.tok = s.renewed
	s.mu.Unlock()
	return nil
}

// F302 end to end: the remote account's token is being refreshed (a wake
// refresh) when a request arrives. It waits for the refresh instead of
// giving up at the short wait, goes out on the renewed token, and a 401 that
// still follows is a late-token refusal, not route drift.
func TestRequestWaitingOnAnInFlightRefreshIsNotDriftWhenRefused(t *testing.T) {
	now := time.Date(2026, 11, 27, 16, 4, 0, 0, time.UTC)
	slot := &blockingSlot{
		tok:     creds.Token{AccessToken: "tok-old", ExpiresAt: now.Add(-time.Minute)},
		renewed: creds.Token{AccessToken: "tok-new", ExpiresAt: now.Add(time.Hour)},
		started: make(chan struct{}, 4), release: make(chan struct{}),
	}
	tm := tokens.New(tokens.Config{
		Read: slot.read, Refresh: slot,
		LockPath: func(dir string) string { return dir + "/.lock" },
		TryLock:  func(string) (func() error, bool, error) { return func() error { return nil }, true, nil },
		Now:      func() time.Time { return now },
	})
	st := staleRemoteState()
	stateFn := func() (store.State, error) { return st, nil }
	// A short AwaitTimeout: only the in-flight ceiling lets the wait outlast it.
	sel := selector.New(selector.Config{State: stateFn, Tokens: tm, Owners: fakeOwners{}, AwaitTimeout: time.Millisecond})

	var mu sync.Mutex
	var seen []string
	h := proxytest.Start(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Header.Get("Authorization"))
		mu.Unlock()
		w.WriteHeader(http.StatusUnauthorized)
	}), proxytest.Options{Choose: &chooser{sel: sel, tm: tm, state: stateFn}})

	joined := make(chan struct{}, 1)
	defer tokens.SetAwaitJoinedForTest(func() { joined <- struct{}{} })()
	go tm.Warm(context.Background(), "/slots/A", time.Minute) // the wake refresh
	<-slot.started

	done := make(chan *http.Response, 1)
	go func() { done <- postRemote(t, h) }()
	// The request is waiting on the refresh; let it finish.
	<-joined
	close(slot.release)
	resp := <-done
	resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d, want the upstream's 401", resp.StatusCode)
	}
	mu.Lock()
	first := seen[0]
	mu.Unlock()
	if first != "Bearer tok-new" {
		t.Fatalf("first upstream request carried %q, want the renewed token", first)
	}
	if d := h.Server.RouteDrift(); d != 0 {
		t.Fatalf("RouteDrift = %d, want 0", d)
	}
	if n := h.Server.LateRefusals(); n != 1 {
		t.Fatalf("LateRefusals = %d, want 1", n)
	}
	if r := h.Records(t, "req", 1)[0]; r.Drift || !r.LateToken {
		t.Fatalf("record drift=%v lateToken=%v", r.Drift, r.LateToken)
	}
}

func TestLateRefusalHookLogsMetadataOnly(t *testing.T) {
	var log strings.Builder
	lateRefusalHook(&log)("alice", 401, "authentication_error", "GET", "/api/frame/{id}")
	got := log.String()
	for _, want := range []string{"GET /api/frame/{id} as alice", "401 authentication_error", "not counted as route drift"} {
		if !strings.Contains(got, want) {
			t.Fatalf("line %q lacks %q", got, want)
		}
	}
}

// F302: the sink stamps the last drift into status.json, metadata only, and
// it survives the daemon's clean shutdown like the counter does.
func TestSinkStampsTheLastDriftAndKeepsItAfterShutdown(t *testing.T) {
	home := t.TempDir()
	sink, err := newStatusSink(home, func(error) {})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 27, 16, 4, 13, 0, time.UTC)
	sink.setDaemon(47850, 1, 0, 0, 0, 0, at)
	sink.setLastDrift("GET", "/api/frame/{id}", "alice", at)
	sink.clearDaemon()
	sink.Close()
	f, err := status.Load(status.Path(home))
	if err != nil {
		t.Fatal(err)
	}
	want := status.DriftNote{Method: "GET", Path: "/api/frame/{id}", Account: "alice", At: at}
	if f.Daemon == nil || f.Daemon.LastDrift == nil || *f.Daemon.LastDrift != want {
		t.Fatalf("Daemon = %+v, want lastDrift %+v", f.Daemon, want)
	}
}
