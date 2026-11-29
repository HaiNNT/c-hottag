package proxy_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/HaiNNT/c-hottag/internal/proxy"
	"github.com/HaiNNT/c-hottag/internal/proxy/proxytest"
	"github.com/HaiNNT/c-hottag/internal/router"
)

// lateChooser hands out a token that came late (F302): it marks the request
// the way the daemon's chooser does when a refresh was in flight.
type lateChooser struct{ refusingChooser }

func (c *lateChooser) Choose(ctx context.Context, d router.Decision, id string) (string, string, bool, bool) {
	proxy.MarkLateToken(ctx)
	return c.refusingChooser.Choose(ctx, d, id)
}

type lateRefusal struct {
	account, method, path string
	status                int
}

// F302: a refusal of a request whose token came late (a refresh was in
// flight) is reported as a late refresh, never counted as route drift, and
// the trace record says so.
func TestLateTokenRefusalIsNotRouteDrift(t *testing.T) {
	up := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusUnauthorized) })
	var mu sync.Mutex
	var got []lateRefusal
	h := proxytest.Start(t, up, proxytest.Options{
		Choose: &lateChooser{},
		OnLateRefusal: func(account string, status int, errType string, method, path string) {
			mu.Lock()
			defer mu.Unlock()
			got = append(got, lateRefusal{account, method, path, status})
		},
	})
	req, _ := http.NewRequest("POST", "https://api.anthropic.com/api/frame/deploy/prepare", strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer sk-ant-oat01-home")
	resp, err := h.Client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if d := h.Server.RouteDrift(); d != 0 {
		t.Fatalf("RouteDrift = %d, want 0", d)
	}
	if _, ok := h.Server.LastDrift(); ok {
		t.Fatal("LastDrift set for a late refusal")
	}
	if n := h.Server.LateRefusals(); n != 1 {
		t.Fatalf("LateRefusals = %d, want 1", n)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 || got[0].account != "C" || got[0].status != 401 || got[0].method != "POST" || got[0].path != "/api/frame/deploy/prepare" {
		t.Fatalf("late refusals = %+v", got)
	}
	r := h.Records(t, "req", 1)[0]
	if r.Drift || !r.LateToken || r.Refused != 401 {
		t.Fatalf("record drift=%v lateToken=%v refused=%d, want false true 401", r.Drift, r.LateToken, r.Refused)
	}
}

// A refusal of a request whose token was fresh stays route drift, and is
// remembered as the last drift (F302: doctor names it).
func TestFreshTokenRefusalStaysDriftAndIsRemembered(t *testing.T) {
	up := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusUnauthorized) })
	h := proxytest.Start(t, up, proxytest.Options{Choose: &refusingChooser{}})
	req, _ := http.NewRequest("POST", "https://api.anthropic.com/v1/sessions/9b2f4c1e-7a3d-4e55-8c21-0d6f1a2b3c4d/events", strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer sk-ant-oat01-home")
	resp, err := h.Client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if d := h.Server.RouteDrift(); d != 1 {
		t.Fatalf("RouteDrift = %d, want 1", d)
	}
	ld, ok := h.Server.LastDrift()
	if !ok || ld.Method != "POST" || ld.Account != "C" || ld.At.IsZero() || ld.Path != "/v1/sessions/{id}/events" {
		t.Fatalf("LastDrift = %+v, %v", ld, ok)
	}
	if n := h.Server.LateRefusals(); n != 0 {
		t.Fatalf("LateRefusals = %d, want 0", n)
	}
}
