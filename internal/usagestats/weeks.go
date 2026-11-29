package usagestats

import (
	"sort"
	"time"

	"github.com/HaiNNT/c-hottag/internal/usagecost"
	"github.com/HaiNNT/c-hottag/internal/usagelog"
)

// loc is the zone of the ledger's day keys and of the calendar weeks.
// Tests set it to a fixed zone.
var loc = time.Local

const (
	limitedPeak = 99.5 // a window peaking here or above hit the limit
	noiseFloor  = 10.0 // windows peaking below this give no $ per 1%
	weekLen     = 7 * 24 * time.Hour
	mergeGap    = 2 * time.Hour // resets this close are one 7d window
)

// dayStart is local midnight of a ledger day key.
func dayStart(day string) (time.Time, bool) {
	t, err := time.ParseInLocation("2006-01-02", day, loc)
	return t, err == nil
}

// weekKey names the Monday-start calendar week (in loc) containing t.
func weekKey(t time.Time) string {
	t = t.In(loc)
	back := (int(t.Weekday()) + 6) % 7
	return t.AddDate(0, 0, -back).Format("2006-01-02")
}

// accountWeeks is an account's last n complete 7d windows, oldest first.
// Windows are keyed by the snapshots' reset time; one is complete when its
// reset is not after now. A day belongs to a window when its midday falls in
// [reset-7d, reset). Cost is priced per ledger row.
func accountWeeks(name, curTier string, curUnits float64, snaps []usagelog.Snapshot, days []usagelog.Daily, now time.Time, n int) []Week {
	// Snapshots from the headers and from the poll can name the same reset a
	// second or minutes apart: resets within mergeGap are one window.
	var sel []usagelog.Snapshot
	for _, s := range snaps {
		if s.Acct != name || s.R7 == 0 || s.P7 == nil || s.R7 > now.Unix() {
			continue
		}
		sel = append(sel, s)
	}
	sort.SliceStable(sel, func(i, j int) bool { return sel[i].R7 < sel[j].R7 })
	type group struct {
		reset  int64 // the reset of the latest snapshot
		peak   float64
		latest usagelog.Snapshot
		last   int64 // largest R7 seen, to chain the gap
	}
	var groups []*group
	for _, s := range sel {
		var g *group
		if len(groups) > 0 && s.R7-groups[len(groups)-1].last <= int64(mergeGap/time.Second) {
			g = groups[len(groups)-1]
		} else {
			g = &group{latest: s, reset: s.R7}
			groups = append(groups, g)
		}
		g.last = s.R7
		if !s.T.Before(g.latest.T) {
			g.latest, g.reset = s, s.R7
		}
		g.peak = max(g.peak, *s.P7)
	}
	wins := make([]window, 0, len(groups))
	for _, g := range groups {
		wins = append(wins, window{end: time.Unix(g.reset, 0), peak: g.peak, latest: g.latest})
	}
	wins = fillIdle(wins, idleSamples(name, snaps, now), now)
	if n > 0 && len(wins) > n {
		wins = wins[len(wins)-n:]
	}
	out := make([]Week, 0, len(wins))
	for _, g := range wins {
		end := g.end
		begin := end.Add(-weekLen)
		w := Week{Reset: end, PeakPct: g.peak, Limited: g.peak >= limitedPeak, Units: windowUnits(g.latest, curTier, curUnits),
			UnusedPct: max(0, 100-g.peak), Inferred: g.inferred}
		for _, d := range days {
			if d.Acct != name || d.Src == "home" {
				continue
			}
			ds, ok := dayStart(d.Day)
			if !ok {
				continue
			}
			mid := ds.Add(12 * time.Hour)
			if mid.Before(begin) || !mid.Before(end) {
				continue
			}
			w.USD += usagecost.CostSum(d.Model, tokensOf(d)).USD
		}
		if w.PeakPct >= noiseFloor {
			v := w.USD / w.PeakPct
			w.USDPerPct = &v
		}
		out = append(out, w)
	}
	return out
}

// window is one 7d window before it is priced: a reported reset, or an
// inferred idle one.
type window struct {
	end      time.Time
	peak     float64
	latest   usagelog.Snapshot
	inferred bool
}

// idleSamples are the account's complete-period samples with a 7d reading
// but no reset: Anthropic reports no reset for a window nothing was used in.
func idleSamples(name string, snaps []usagelog.Snapshot, now time.Time) []usagelog.Snapshot {
	var out []usagelog.Snapshot
	for _, s := range snaps {
		if s.Acct == name && s.R7 == 0 && s.P7 != nil && s.T.Before(now) {
			out = append(out, s)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].T.Before(out[j].T) })
	return out
}

// fillIdle adds, on the 7-day grid of the reported windows, each complete
// window that has no reported reset but holds an idle sample: chottag was
// watching and the account was not used, so the window counts as 0% used
// (R207). A gap with no sample at all stays out: nothing shows chottag was
// watching. With no reported window there is no grid, so nothing is added.
func fillIdle(wins []window, idle []usagelog.Snapshot, now time.Time) []window {
	if len(wins) == 0 || len(idle) == 0 {
		return wins
	}
	inferred := func(end time.Time) (window, bool) {
		begin := end.Add(-weekLen)
		w := window{end: end, inferred: true}
		found := false
		for _, s := range idle {
			if s.T.Before(begin) || !s.T.Before(end) {
				continue
			}
			if !found || !s.T.Before(w.latest.T) {
				w.latest = s
			}
			w.peak = max(w.peak, *s.P7)
			found = true
		}
		return w, found
	}
	var out []window
	// Before the first reported window, back to the earliest idle sample.
	var before []window
	for end := wins[0].end.Add(-weekLen); end.After(idle[0].T); end = end.Add(-weekLen) {
		if w, ok := inferred(end); ok {
			before = append([]window{w}, before...)
		}
	}
	out = append(out, before...)
	for i, cur := range wins {
		out = append(out, cur)
		// Up to the next reported window's start (with the merge slack), or
		// to now for the last one: only complete windows count.
		limit := now
		if i+1 < len(wins) {
			limit = wins[i+1].end.Add(-weekLen + mergeGap)
		}
		for end := cur.end.Add(weekLen); !end.After(limit); end = end.Add(weekLen) {
			if w, ok := inferred(end); ok {
				out = append(out, w)
			}
		}
	}
	return out
}

func tokensOf(d usagelog.Daily) usagecost.Tokens {
	return usagecost.Tokens{In: d.In, Out: d.Out, CR: d.CR, CW5m: d.CW5m, CW1h: d.CW1h, Web: d.Web, Speed: d.Speed}
}

func mean(vs []float64) *float64 {
	if len(vs) == 0 {
		return nil
	}
	var s float64
	for _, v := range vs {
		s += v
	}
	m := s / float64(len(vs))
	return &m
}

// windowUnits is the capacity a window ran on: its latest snapshot's units,
// else the units of the tier recorded then (the current units when that is
// still the current tier, so an override holds), else the current units.
func windowUnits(s usagelog.Snapshot, curTier string, curUnits float64) float64 {
	if s.Units > 0 {
		return s.Units
	}
	if t, ok := normTier(s.Tier); ok && t != curTier {
		return tierUnits[t]
	}
	return curUnits
}
