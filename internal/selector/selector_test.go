package selector_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/HaiNNT/c-hottag/internal/creds"
	"github.com/HaiNNT/c-hottag/internal/router"
	"github.com/HaiNNT/c-hottag/internal/selector"
	"github.com/HaiNNT/c-hottag/internal/store"
)

type fakeTokens map[string]string // slot dir -> token; missing = unusable

func (f fakeTokens) Token(_ context.Context, dir string) (string, creds.Status, bool) {
	if tok, ok := f[dir]; ok {
		return tok, creds.Status{State: creds.StateOK}, true
	}
	return "", creds.Status{State: creds.StateNeedsLogin, Reason: "no-login"}, false
}

// awaitCall records one call to fakeAwaiter, and whether its ctx carried a
// deadline (Choose wraps ctx with AwaitTimeout before calling Await).
type awaitCall struct {
	method   string // "Token" | "Await"
	deadline time.Time
	hasDL    bool
}

// fakeAwaiter is fakeTokens plus Awaiter, so a test can tell Choose apart
// calling Token from it calling Await, and inspect the ctx each call got.
type fakeAwaiter struct {
	fakeTokens
	mu    sync.Mutex
	calls []awaitCall
	// awaitOK, when false, makes Await report a stale passthrough — Choose
	// must still emit the same "passthrough" event Token's failure does.
	awaitOK bool
}

func (f *fakeAwaiter) Token(ctx context.Context, dir string) (string, creds.Status, bool) {
	f.record("Token", ctx)
	return f.fakeTokens.Token(ctx, dir)
}

func (f *fakeAwaiter) Await(ctx context.Context, dir string) (string, creds.Status, bool) {
	f.record("Await", ctx)
	if !f.awaitOK {
		return "", creds.Status{State: creds.StateStale}, false
	}
	return f.fakeTokens.Token(ctx, dir)
}

func (f *fakeAwaiter) record(method string, ctx context.Context) {
	f.mu.Lock()
	defer f.mu.Unlock()
	dl, hasDL := ctx.Deadline()
	f.calls = append(f.calls, awaitCall{method: method, deadline: dl, hasDL: hasDL})
}

func (f *fakeAwaiter) callsSnapshot() []awaitCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]awaitCall(nil), f.calls...)
}

type fakeOwners map[string]string // "kind:id" -> account

func (f fakeOwners) Lookup(kind router.Kind, id string) (string, bool) {
	a, ok := f[string(kind)+":"+id]
	return a, ok
}

func testState() store.State {
	st := store.Default()
	st.Add(store.Account{Name: "B", Dir: "/slots/B"})
	st.Add(store.Account{Name: "C", Dir: "/slots/C"})
	st.Serving, st.Remote = "B", "C"
	return st
}

func newSelector(t fakeTokens, o fakeOwners, events *[]selector.Event) *selector.Selector {
	return selector.New(selector.Config{
		State:  func() (store.State, error) { return testState(), nil },
		Tokens: t,
		Owners: o,
		OnEvent: func(e selector.Event) {
			if events != nil {
				*events = append(*events, e)
			}
		},
	})
}

func TestChooseByClass(t *testing.T) {
	s := newSelector(fakeTokens{"/slots/B": "tok-B", "/slots/C": "tok-C"}, fakeOwners{}, nil)
	ctx := context.Background()
	if got := s.Choose(ctx, router.Decision{Class: router.Serving}, ""); got != (selector.Choice{Account: "B", Token: "tok-B", Role: "serving"}) {
		t.Errorf("serving choice = %+v", got)
	}
	if got := s.Choose(ctx, router.Decision{Class: router.Remote}, ""); got != (selector.Choice{Account: "C", Token: "tok-C", Role: "remote"}) {
		t.Errorf("remote choice = %+v", got)
	}
	if got := s.Choose(ctx, router.Decision{Class: router.Untouched}, ""); got != (selector.Choice{}) {
		t.Errorf("untouched choice = %+v, want empty", got)
	}
}

func TestChooseFollowsTheOwner(t *testing.T) {
	own := fakeOwners{"artifact:slug1": "B", "session:s1": "B"}
	s := newSelector(fakeTokens{"/slots/B": "tok-B", "/slots/C": "tok-C"}, own, nil)
	ctx := context.Background()
	// id from the path
	d := router.Decision{Class: router.Remote, Object: router.KindArtifact, ObjectID: "slug1"}
	if got := s.Choose(ctx, d, ""); got != (selector.Choice{Account: "B", Token: "tok-B", Role: "owner"}) {
		t.Errorf("owner-by-path choice = %+v", got)
	}
	// id from the request body
	d = router.Decision{Class: router.Remote, Object: router.KindArtifact, RequestField: "slug"}
	if got := s.Choose(ctx, d, "slug1"); got.Account != "B" || got.Role != "owner" {
		t.Errorf("owner-by-body choice = %+v", got)
	}
	// unknown object falls back to the class default
	d = router.Decision{Class: router.Remote, Object: router.KindArtifact, ObjectID: "unknown"}
	if got := s.Choose(ctx, d, ""); got.Account != "C" || got.Role != "remote" {
		t.Errorf("unknown-owner choice = %+v, want the remote account", got)
	}
	// a serving-class object route with a known owner still follows the owner
	d = router.Decision{Class: router.Serving, Object: router.KindSession, ObjectID: "s1"}
	if got := s.Choose(ctx, d, ""); got.Account != "B" || got.Role != "owner" {
		t.Errorf("owner over serving = %+v", got)
	}
}

func TestOwnerNoLongerRegisteredFallsBack(t *testing.T) {
	var events []selector.Event
	s := newSelector(fakeTokens{"/slots/C": "tok-C"}, fakeOwners{"artifact:old": "GONE"}, &events)
	d := router.Decision{Class: router.Remote, Object: router.KindArtifact, ObjectID: "old"}
	if got := s.Choose(context.Background(), d, ""); got.Account != "C" || got.Role != "remote" {
		t.Fatalf("choice = %+v, want fallback to the remote account", got)
	}
	if len(events) != 1 || events[0].Kind != "owner-unregistered" || events[0].Account != "GONE" {
		t.Fatalf("events = %+v", events)
	}
}

func TestOwnerNoLongerRegisteredDoesNotMatchAPrefixNeighbour(t *testing.T) {
	// F15, second instance: st.Find resolves a unique NAME PREFIX, which is
	// right for a human typing a name and wrong as an identity check. With
	// the owner "work" removed and "work2" still registered, a Find-based
	// check would treat "work2" as proof that "work" is still registered,
	// skip the owner-unregistered event, and route the object to "work2" as
	// if it were the object's owner rather than the remote-account fallback.
	st := store.Default()
	st.Add(store.Account{Name: "work2", Dir: "/slots/work2"})
	st.Serving, st.Remote = "work2", "work2"
	var events []selector.Event
	s := selector.New(selector.Config{
		State:   func() (store.State, error) { return st, nil },
		Tokens:  fakeTokens{"/slots/work2": "tok-work2"},
		Owners:  fakeOwners{"artifact:old": "work"},
		OnEvent: func(e selector.Event) { events = append(events, e) },
	})
	d := router.Decision{Class: router.Remote, Object: router.KindArtifact, ObjectID: "old"}
	got := s.Choose(context.Background(), d, "")
	if got.Account != "work2" || got.Role != "remote" {
		t.Fatalf("choice = %+v, want fallback to the remote account (work2) with role %q, not a prefix match resolving the removed owner", got, "remote")
	}
	if len(events) != 1 || events[0].Kind != "owner-unregistered" || events[0].Account != "work" {
		t.Fatalf("events = %+v, want a single owner-unregistered event naming %q", events, "work")
	}
}

func TestUnusableTokenPassesThrough(t *testing.T) {
	var events []selector.Event
	s := newSelector(fakeTokens{"/slots/C": "tok-C"}, fakeOwners{}, &events) // B has no login
	if got := s.Choose(context.Background(), router.Decision{Class: router.Serving}, ""); got != (selector.Choice{}) {
		t.Fatalf("choice = %+v, want pass-through", got)
	}
	if len(events) != 1 || events[0].Kind != "passthrough" || events[0].Account != "B" || events[0].Status.State != creds.StateNeedsLogin {
		t.Fatalf("events = %+v", events)
	}
}

func TestNoRoleSetPassesThrough(t *testing.T) {
	s := selector.New(selector.Config{
		State:  func() (store.State, error) { return store.Default(), nil },
		Tokens: fakeTokens{},
		Owners: fakeOwners{},
	})
	if got := s.Choose(context.Background(), router.Decision{Class: router.Serving}, ""); got != (selector.Choice{}) {
		t.Fatalf("choice with no accounts = %+v, want pass-through", got)
	}
}

// TestRemoteRoleAwaitsWithADeadlineNearAwaitTimeout pins F166: a remote
// request waits out an in-flight refresh via Awaiter instead of Token's
// usual stale passthrough, bounded by its own AwaitTimeout — not the
// caller's ctx, which here is context.Background() and has no deadline of
// its own to inherit.
func TestRemoteRoleAwaitsWithADeadlineNearAwaitTimeout(t *testing.T) {
	f := &fakeAwaiter{fakeTokens: fakeTokens{"/slots/C": "tok-C"}, awaitOK: true}
	s := selector.New(selector.Config{
		State:        func() (store.State, error) { return testState(), nil },
		Tokens:       f,
		Owners:       fakeOwners{},
		AwaitTimeout: time.Second,
	})
	before := time.Now()
	got := s.Choose(context.Background(), router.Decision{Class: router.Remote}, "")
	if got != (selector.Choice{Account: "C", Token: "tok-C", Role: "remote"}) {
		t.Fatalf("remote choice = %+v", got)
	}
	calls := f.callsSnapshot()
	if len(calls) != 1 || calls[0].method != "Await" {
		t.Fatalf("calls = %+v, want exactly one Await call", calls)
	}
	if !calls[0].hasDL {
		t.Fatal("Await's ctx had no deadline")
	}
	min, max := before.Add(500*time.Millisecond), before.Add(time.Second).Add(500*time.Millisecond)
	if calls[0].deadline.Before(min) || calls[0].deadline.After(max) {
		t.Fatalf("Await's ctx deadline = %v, want between %v and %v (~AwaitTimeout away)", calls[0].deadline, min, max)
	}
}

// TestOwnerRoleAwaits: an owner-routed object waits the same way a remote
// one does — F166's 403-and-dropped-watch failure was specifically an
// owner-routed artifact request.
func TestOwnerRoleAwaits(t *testing.T) {
	f := &fakeAwaiter{fakeTokens: fakeTokens{"/slots/B": "tok-B", "/slots/C": "tok-C"}, awaitOK: true}
	own := fakeOwners{"artifact:slug1": "B"}
	s := selector.New(selector.Config{
		State:  func() (store.State, error) { return testState(), nil },
		Tokens: f,
		Owners: own,
	})
	d := router.Decision{Class: router.Remote, Object: router.KindArtifact, ObjectID: "slug1"}
	got := s.Choose(context.Background(), d, "")
	if got != (selector.Choice{Account: "B", Token: "tok-B", Role: "owner"}) {
		t.Fatalf("owner choice = %+v", got)
	}
	calls := f.callsSnapshot()
	if len(calls) != 1 || calls[0].method != "Await" {
		t.Fatalf("calls = %+v, want exactly one Await call", calls)
	}
}

// TestServingRoleUsesTokenNotAwait: a serving (inference) request keeps
// Token's instant stale passthrough — F37 is exactly why waiting there was
// removed, and F166 only asked for remote/owner to wait, not serving.
func TestServingRoleUsesTokenNotAwait(t *testing.T) {
	f := &fakeAwaiter{fakeTokens: fakeTokens{"/slots/B": "tok-B"}, awaitOK: true}
	s := selector.New(selector.Config{
		State:  func() (store.State, error) { return testState(), nil },
		Tokens: f,
		Owners: fakeOwners{},
	})
	got := s.Choose(context.Background(), router.Decision{Class: router.Serving}, "")
	if got != (selector.Choice{Account: "B", Token: "tok-B", Role: "serving"}) {
		t.Fatalf("serving choice = %+v", got)
	}
	calls := f.callsSnapshot()
	if len(calls) != 1 || calls[0].method != "Token" {
		t.Fatalf("calls = %+v, want exactly one Token call, never Await", calls)
	}
}

// TestRemoteRoleWithoutAnAwaiterStillUsesToken: a Tokens implementation
// that only has Token (most callers, including every other selector test
// in this file) must keep working unchanged for a remote/owner role —
// Awaiter is optional.
func TestRemoteRoleWithoutAnAwaiterStillUsesToken(t *testing.T) {
	s := newSelector(fakeTokens{"/slots/C": "tok-C"}, fakeOwners{}, nil)
	got := s.Choose(context.Background(), router.Decision{Class: router.Remote}, "")
	if got != (selector.Choice{Account: "C", Token: "tok-C", Role: "remote"}) {
		t.Fatalf("remote choice = %+v", got)
	}
}

// TestAwaitFailureEmitsPassthroughLikeTokenDoes: Await giving up (its
// timeout elapsed, or the refresh failed) must be reported the same way a
// Token failure already is — a "passthrough" event; for a remote role the
// Choice is a refusal (R147), never the zero Choice.
func TestAwaitFailureEmitsPassthroughLikeTokenDoes(t *testing.T) {
	var events []selector.Event
	f := &fakeAwaiter{fakeTokens: fakeTokens{"/slots/C": "tok-C"}, awaitOK: false}
	s := selector.New(selector.Config{
		State:   func() (store.State, error) { return testState(), nil },
		Tokens:  f,
		Owners:  fakeOwners{},
		OnEvent: func(e selector.Event) { events = append(events, e) },
	})
	got := s.Choose(context.Background(), router.Decision{Class: router.Remote}, "")
	if got.Account != "" || got.Refused == "" {
		t.Fatalf("choice = %+v, want a refusal", got)
	}
	if len(events) != 1 || events[0].Kind != "passthrough" || events[0].Account != "C" {
		t.Fatalf("events = %+v", events)
	}
}

func TestChooseAsReplacesOnlyTheServingAccount(t *testing.T) {
	own := fakeOwners{"artifact:slug1": "B"}
	s := newSelector(fakeTokens{"/slots/B": "tok-B", "/slots/C": "tok-C"}, own, nil)
	ctx := context.Background()
	// serving class: the given account stands in for state's serving (B).
	if got := s.ChooseAs(ctx, router.Decision{Class: router.Serving}, "", "C"); got != (selector.Choice{Account: "C", Token: "tok-C", Role: "serving"}) {
		t.Errorf("ChooseAs serving = %+v", got)
	}
	// remote class is unchanged.
	if got := s.ChooseAs(ctx, router.Decision{Class: router.Remote}, "", "B"); got.Account != "C" || got.Role != "remote" {
		t.Errorf("ChooseAs remote = %+v, want the remote account", got)
	}
	// the owner still comes first.
	d := router.Decision{Class: router.Serving, Object: router.KindArtifact, ObjectID: "slug1"}
	if got := s.ChooseAs(ctx, d, "", "C"); got.Account != "B" || got.Role != "owner" {
		t.Errorf("ChooseAs owner = %+v, want the owner", got)
	}
	// an unusable token passes through, as Choose does.
	if got := newSelector(fakeTokens{}, fakeOwners{}, nil).ChooseAs(ctx, router.Decision{Class: router.Serving}, "", "C"); got != (selector.Choice{}) {
		t.Errorf("ChooseAs unusable = %+v, want empty", got)
	}
	// an unregistered name passes through.
	if got := s.ChooseAs(ctx, router.Decision{Class: router.Serving}, "", "Z"); got != (selector.Choice{}) {
		t.Errorf("ChooseAs unknown = %+v, want empty", got)
	}
	// Choose is unchanged.
	if got := s.Choose(ctx, router.Decision{Class: router.Serving}, ""); got.Account != "B" {
		t.Errorf("Choose = %+v, want B", got)
	}
}

func TestChooseNamedAnswersAsTheNamedAccountThroughTheBoundedWait(t *testing.T) {
	aw := &fakeAwaiter{fakeTokens: fakeTokens{"/slots/C": "tok-C"}, awaitOK: true}
	var events []selector.Event
	sel := selector.New(selector.Config{State: func() (store.State, error) { return testState(), nil }, Tokens: aw, Owners: fakeOwners{},
		OnEvent: func(e selector.Event) { events = append(events, e) }})
	ch, why := sel.ChooseNamed(context.Background(), store.DefaultPool, "C")
	if why != selector.WhyNone || ch.Account != "C" || ch.Token != "tok-C" {
		t.Fatalf("ChooseNamed = %+v, %v", ch, why)
	}
	calls := aw.callsSnapshot()
	if got := calls[len(calls)-1]; got.method != "Await" || !got.hasDL {
		t.Fatalf("last token call = %+v, want a bounded Await", got)
	}
	if len(events) != 0 {
		t.Fatalf("events %+v, want none", events)
	}
}

func TestChooseNamedGivesTypedReasons(t *testing.T) {
	stateErr := func() (store.State, error) { return store.State{}, context.Canceled }
	for _, tc := range []struct {
		name   string
		tokens *fakeAwaiter
		state  func() (store.State, error)
		acct   string
		want   selector.Why
	}{
		{"not registered", &fakeAwaiter{awaitOK: true}, nil, "Nobody", selector.WhyNotRegistered},
		{"needs login", &fakeAwaiter{awaitOK: true}, nil, "C", selector.WhyNeedsLogin},
		{"refresh fails", &fakeAwaiter{fakeTokens: fakeTokens{}, awaitOK: false}, nil, "C", selector.WhyStaleRefreshFailed},
		{"state error", &fakeAwaiter{awaitOK: true}, stateErr, "C", selector.WhyStateError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := tc.state
			if state == nil {
				state = func() (store.State, error) { return testState(), nil }
			}
			if tc.want == selector.WhyStaleRefreshFailed {
				tc.tokens.fakeTokens = nil // Token reports needs-login; make it stale instead
			}
			tokens := selector.Tokens(tc.tokens)
			if tc.want == selector.WhyStaleRefreshFailed {
				tokens = staleOnly{tc.tokens}
			}
			sel := selector.New(selector.Config{State: state, Tokens: tokens, Owners: fakeOwners{}})
			if ch, why := sel.ChooseNamed(context.Background(), store.DefaultPool, tc.acct); why != tc.want || ch.Account != "" {
				t.Fatalf("ChooseNamed = %+v, %v; want %v", ch, why, tc.want)
			}
		})
	}
}

// staleOnly reports every token as stale and unrefreshable.
type staleOnly struct{ *fakeAwaiter }

func (staleOnly) Token(context.Context, string) (string, creds.Status, bool) {
	return "", creds.Status{State: creds.StateStale}, false
}

func TestChooseNamedRefusesARotationOffAccountOutsideDefaultOnly(t *testing.T) {
	st := testState()
	if err := st.AddPool("work"); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"B", "C"} {
		if err := st.JoinPool(n, "work"); err != nil {
			t.Fatal(err)
		}
	}
	for i := range st.Accounts {
		if st.Accounts[i].Name == "C" {
			st.Accounts[i].NoRotate = true
		}
	}
	sel := selector.New(selector.Config{State: func() (store.State, error) { return st, nil },
		Tokens: fakeTokens{"/slots/C": "tok-C"}, Owners: fakeOwners{}})
	if _, why := sel.ChooseNamed(context.Background(), "work", "C"); why != selector.WhyRotationOff {
		t.Fatalf("in work: %v, want rotation off", why)
	}
	if ch, why := sel.ChooseNamed(context.Background(), store.DefaultPool, "C"); why != selector.WhyNone || ch.Account != "C" {
		t.Fatalf("in default: %+v, %v; want C (tag's override)", ch, why)
	}
	if _, why := sel.ChooseNamed(context.Background(), "work", "Z"); why != selector.WhyNotRegistered {
		t.Fatalf("unknown: %v", why)
	}
}

// fakeInFlight is fakeAwaiter plus the in-flight probe (F302).
type fakeInFlight struct {
	*fakeAwaiter
	inFlight bool
	status   creds.TokenState
}

func (f *fakeInFlight) Refreshing(string) bool { return f.inFlight }

func (f *fakeInFlight) Await(ctx context.Context, dir string) (string, creds.Status, bool) {
	tok, st, ok := f.fakeAwaiter.Await(ctx, dir)
	if ok && f.status != "" {
		st.State = f.status
	}
	return tok, st, ok
}

func awaitDeadlineFor(t *testing.T, f *fakeInFlight, cfg selector.Config) (time.Duration, selector.Choice) {
	t.Helper()
	cfg.State = func() (store.State, error) { return testState(), nil }
	cfg.Tokens = f
	cfg.Owners = fakeOwners{}
	s := selector.New(cfg)
	before := time.Now()
	got := s.Choose(context.Background(), router.Decision{Class: router.Remote}, "")
	calls := f.callsSnapshot()
	if len(calls) != 1 || calls[0].method != "Await" || !calls[0].hasDL {
		t.Fatalf("calls = %+v, want one Await with a deadline", calls)
	}
	return calls[0].deadline.Sub(before), got
}

// F302: a refresh already in flight is waited for up to the longer in-flight
// ceiling, so a slow wake refresh is not cut off at the short wait.
func TestAwaitWaitsLongerWhenARefreshIsInFlight(t *testing.T) {
	f := &fakeInFlight{fakeAwaiter: &fakeAwaiter{fakeTokens: fakeTokens{"/slots/C": "tok-C"}, awaitOK: true}, inFlight: true}
	d, got := awaitDeadlineFor(t, f, selector.Config{AwaitTimeout: time.Second, InFlightAwaitTimeout: time.Minute})
	if d < 50*time.Second || d > time.Minute+time.Second {
		t.Fatalf("deadline in %v, want ~1m (the in-flight ceiling)", d)
	}
	if !got.LateToken {
		t.Fatalf("choice = %+v, want LateToken after waiting on an in-flight refresh", got)
	}
}

func TestAwaitKeepsTheShortWaitWhenNothingIsInFlight(t *testing.T) {
	f := &fakeInFlight{fakeAwaiter: &fakeAwaiter{fakeTokens: fakeTokens{"/slots/C": "tok-C"}, awaitOK: true}}
	d, got := awaitDeadlineFor(t, f, selector.Config{AwaitTimeout: time.Second, InFlightAwaitTimeout: time.Minute})
	if d > 2*time.Second {
		t.Fatalf("deadline in %v, want ~1s (the short wait)", d)
	}
	if got.LateToken {
		t.Fatalf("choice = %+v, a fresh token is not late", got)
	}
}

func TestDefaultInFlightAwaitIs30Seconds(t *testing.T) {
	if selector.DefaultInFlightAwaitTimeout != 30*time.Second {
		t.Fatalf("DefaultInFlightAwaitTimeout = %v, want 30s", selector.DefaultInFlightAwaitTimeout)
	}
}

// A token that is still only expiring when it is handed out is late too.
func TestExpiringTokenIsLate(t *testing.T) {
	f := &fakeInFlight{fakeAwaiter: &fakeAwaiter{fakeTokens: fakeTokens{"/slots/C": "tok-C"}, awaitOK: true}, status: creds.StateExpiring}
	_, got := awaitDeadlineFor(t, f, selector.Config{})
	if !got.LateToken {
		t.Fatalf("choice = %+v, want LateToken for an expiring token", got)
	}
}
