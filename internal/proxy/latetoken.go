package proxy

import (
	"context"
	"sync/atomic"
	"time"
)

// lateKey carries a request's late-token mark (F302).
type lateKey struct{}

// lateMark is set by the chooser when the token a request carries came late:
// a refresh was in flight when it was asked for, or the token was only
// expiring. A refusal of such a request is the token's, not a route change.
type lateMark struct{ set atomic.Bool }

func withLateMark(ctx context.Context) (context.Context, *lateMark) {
	m := &lateMark{}
	return context.WithValue(ctx, lateKey{}, m), m
}

// MarkLateToken marks the request ctx belongs to as carrying a late token
// (F302). It does nothing for a ctx the proxy did not make.
func MarkLateToken(ctx context.Context) {
	if m, ok := ctx.Value(lateKey{}).(*lateMark); ok {
		m.set.Store(true)
	}
}

// LastDrift is the metadata of the most recent request counted as route
// drift: its method, its path template (never a raw path), the account and
// when. Nothing from the request or response body.
type LastDrift struct {
	Method  string
	Path    string
	Account string
	At      time.Time
}

// LastDrift returns the last counted drift; ok is false when none was.
func (s *Server) LastDrift() (LastDrift, bool) {
	s.lastDriftMu.Lock()
	defer s.lastDriftMu.Unlock()
	return s.lastDrift, !s.lastDrift.At.IsZero()
}

func (s *Server) noteDrift(method, path, account string) {
	s.lastDriftMu.Lock()
	s.lastDrift = LastDrift{Method: method, Path: path, Account: account, At: s.now()}
	s.lastDriftMu.Unlock()
}

// LateRefusals counts requests refused after their token came late (F302):
// not route drift.
func (s *Server) LateRefusals() uint64 { return s.lateRefusals.Load() }
