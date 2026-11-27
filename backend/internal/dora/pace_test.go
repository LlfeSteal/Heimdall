package dora_test

import (
	"testing"
	"time"

	"heimdall/internal/api"
	"heimdall/internal/dora"
	"heimdall/internal/gitlab"
)

// SPEC Amendment F: the last 4 complete ISO weeks (mean) against the 12 before them (median),
// stable within ±2 %.

// weeks builds complete weekly buckets from 2026-01-05 (a Monday), one per count, then a partial
// week holding today.
func weeks(counts ...float64) []api.DoraBucket {
	out := []api.DoraBucket{}
	monday := date("2026-01-05")
	for i, c := range counts {
		from := monday.AddDate(0, 0, 7*i)
		out = append(out, api.DoraBucket{Start: from.Format(time.DateOnly), End: from.AddDate(0, 0, 6).Format(time.DateOnly), Deployments: c})
	}
	last := monday.AddDate(0, 0, 7*len(counts))
	return append(out, api.DoraBucket{Start: last.Format(time.DateOnly), End: last.Format(time.DateOnly), Partial: true, Deployments: 99})
}

// repeat is n times v.
func repeat(n int, v float64) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = v
	}
	return out
}

func series(baseline []float64, current ...float64) []api.DoraBucket {
	return weeks(append(append([]float64{}, baseline...), current...)...)
}

func trendOf(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestPace_WindowsAndPartialWeek(t *testing.T) {
	// 2 older weeks dropped, 12 baseline weeks, 4 current weeks, the partial week (99) left out.
	b := append([]float64{50, 50}, 4, 6, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5)
	p := dora.Pace([][]api.DoraBucket{series(b, 6, 7, 8, 7)})
	if len(p.Weeks) != 16 || p.Weeks[0].Start != "2026-01-19" || p.Weeks[15].End != "2026-05-10" {
		t.Fatalf("weeks = %d (%v → %v), want the 16 complete weeks from 2026-01-19", len(p.Weeks), p.Weeks[0].Start, p.Weeks[len(p.Weeks)-1].End)
	}
	if p.Current.Weeks != 4 || *p.Current.Start != "2026-04-13" || *p.Current.End != "2026-05-10" || !nearP(p.Current.PerTeam, f(7)) {
		t.Errorf("current = %+v (perTeam %v), want 4 weeks from 2026-04-13, mean 7", p.Current, show(p.Current.PerTeam))
	}
	if p.Baseline.Weeks != 12 || *p.Baseline.Start != "2026-01-19" || !nearP(p.Baseline.PerTeam, f(5)) {
		t.Errorf("baseline = %+v (perTeam %v), want 12 weeks, median 5", p.Baseline, show(p.Baseline.PerTeam))
	}
	if !nearP(p.Change, f(40)) || trendOf(p.Trend) != "up" {
		t.Errorf("change %v trend %v, want +40 up", show(p.Change), trendOf(p.Trend))
	}
}

func TestPace_MedianIgnoresAnOddWeek(t *testing.T) {
	// A holiday week at 0 and a big-bang week at 40 leave the usual pace at 10.
	b := append([]float64{0, 40}, repeat(10, 10)...)
	p := dora.Pace([][]api.DoraBucket{series(b, 10, 10, 10, 10)})
	if !nearP(p.Baseline.PerTeam, f(10)) || trendOf(p.Trend) != "stable" {
		t.Errorf("baseline %v trend %v, want 10 stable", show(p.Baseline.PerTeam), trendOf(p.Trend))
	}
}

func TestPace_Trends(t *testing.T) {
	cases := []struct {
		current float64
		want    string
	}{
		{10.2, "stable"}, // +2 %: the band's end is stable
		{9.8, "stable"},  // −2 %
		{10.3, "up"},
		{9.7, "down"},
	}
	for _, c := range cases {
		p := dora.Pace([][]api.DoraBucket{series(repeat(12, 10), repeat(4, c.current)...)})
		if trendOf(p.Trend) != c.want {
			t.Errorf("current %v against 10: trend %v (change %v), want %s", c.current, trendOf(p.Trend), show(p.Change), c.want)
		}
	}
}

func TestPace_PerTeamAverage(t *testing.T) {
	// Two teams: 4 and 8 a week usually, 6 and 12 now → 6 then 9 per team, 12 then 18 in all.
	p := dora.Pace([][]api.DoraBucket{series(repeat(12, 4), 6, 6, 6, 6), series(repeat(12, 8), 12, 12, 12, 12)})
	if p.TeamsCounted != 2 || !nearP(p.Baseline.PerTeam, f(6)) || !nearP(p.Current.PerTeam, f(9)) ||
		!nearP(p.Baseline.Total, f(12)) || !nearP(p.Current.Total, f(18)) || !nearP(p.Weeks[0].PerTeam, f(6)) || p.Weeks[0].Deployments != 12 {
		t.Errorf("pace = %+v, want 6 → 9 per team, 12 → 18 in all", p)
	}
	if !nearP(p.Change, f(50)) || trendOf(p.Trend) != "up" {
		t.Errorf("change %v trend %v, want +50 up", show(p.Change), trendOf(p.Trend))
	}
}

func TestPace_ZeroBaselineIsNoChange(t *testing.T) {
	// No history: nothing to compare, 0 % and stable, whatever the current pace.
	for _, last := range []float64{1, 0} {
		p := dora.Pace([][]api.DoraBucket{series(repeat(12, 0), 0, 0, 0, last)})
		if !nearP(p.Change, f(0)) || trendOf(p.Trend) != "stable" {
			t.Errorf("from 0 to %v: change %v trend %v, want 0 stable", last, show(p.Change), trendOf(p.Trend))
		}
	}
}

func TestPace_ShortHistoryHasNoTrend(t *testing.T) {
	p := dora.Pace([][]api.DoraBucket{weeks(3, 3, 3, 3, 3, 3)})
	if p.Current.Weeks != 4 || !nearP(p.Current.PerTeam, f(3)) || p.Baseline.Weeks != 2 || p.Change != nil || p.Trend != nil {
		t.Errorf("6 weeks: %+v, want the current pace, 2 baseline weeks, no change nor trend", p)
	}
	short := dora.Pace([][]api.DoraBucket{weeks(2, 4)})
	if short.Current.Weeks != 2 || !nearP(short.Current.PerTeam, f(3)) || short.Baseline.Weeks != 0 || short.Baseline.PerTeam != nil || short.Trend != nil {
		t.Errorf("2 weeks: %+v, want 2 current weeks, no baseline", short)
	}
}

func TestPace_NoTeam(t *testing.T) {
	p := dora.Pace(nil)
	if p.Weeks == nil || len(p.Weeks) != 0 || p.TeamsCounted != 0 || p.Current.PerTeam != nil || p.Baseline.PerTeam != nil || p.Trend != nil {
		t.Errorf("no team = %+v, want empty weeks and null values", p)
	}
}

func TestTeamPace(t *testing.T) {
	current, baseline, change, trend := dora.TeamPace(series(repeat(12, 10), 5, 5, 5, 5))
	if !nearP(current, f(5)) || !nearP(baseline, f(10)) || !nearP(change, f(-50)) || trendOf(trend) != "down" {
		t.Errorf("team = %v %v %v %v, want 5 against 10, −50 down", show(current), show(baseline), show(change), trendOf(trend))
	}
}

// F.5: the other metrics over the pace's windows. The baseline holds 2026-01-05 → 2026-03-29
// (12 weeks), the current window 2026-03-30 → 2026-04-26 (4 weeks).

func s(v string) *string { return &v }

var (
	baseWindow = api.DoraPaceWindow{Start: s("2026-01-05"), End: s("2026-03-29"), Weeks: 12}
	curWindow  = api.DoraPaceWindow{Start: s("2026-03-30"), End: s("2026-04-26"), Weeks: 4}
)

// dayRow is a day's DORA values: deployments, lead time, time to restore (nil when < 0) and the
// incidents behind its change failure rate.
func dayRow(date string, deployments, lead, restore, incidents float64) gitlab.DoraDay {
	d := gitlab.DoraDay{Date: date, DoraMetrics: gitlab.DoraMetrics{DeploymentFrequency: f(deployments)}}
	if lead >= 0 {
		d.LeadTimeForChanges = f(lead)
	}
	if restore >= 0 {
		d.TimeToRestoreService = f(restore)
	}
	if deployments > 0 {
		d.ChangeFailureRate = f(incidents / deployments)
	}
	return d
}

func TestPaceMetrics_PooledMediansAndTrends(t *testing.T) {
	teamA := []gitlab.DoraDay{dayRow("2026-01-06", 1, 10, 600, 0), dayRow("2026-02-10", 1, 20, -1, 0), dayRow("2026-04-01", 1, 10, 610, 0)}
	teamB := []gitlab.DoraDay{dayRow("2026-03-02", 1, 30, 600, 0), dayRow("2026-04-02", 1, 12, -1, 0), dayRow("2026-04-03", 0, -1, -1, 0)}
	lead, restore, _ := dora.PaceMetrics(append(teamA, teamB...), curWindow, baseWindow)
	// Baseline lead times 10, 20, 30 → 20; current 10, 12 → 11: −45 %, down.
	if !nearP(lead.Baseline, f(20)) || !nearP(lead.Current, f(11)) || !nearP(lead.Change, f(-45)) || trendOf(lead.Trend) != "down" {
		t.Errorf("lead time = %v → %v (%v %v), want 20 → 11, −45 down", show(lead.Baseline), show(lead.Current), show(lead.Change), trendOf(lead.Trend))
	}
	// Days without a duration are left out: 600 → 610 is +10 s (+1.7 %), stable.
	if !nearP(restore.Baseline, f(600)) || !nearP(restore.Current, f(610)) || !nearP(restore.Change, f(10)) || trendOf(restore.Trend) != "stable" {
		t.Errorf("time to restore = %v → %v (%v), want 600 → 610 stable", show(restore.Baseline), show(restore.Current), trendOf(restore.Trend))
	}
}

func TestPaceMetrics_NoRestoreIsZero(t *testing.T) {
	days := []gitlab.DoraDay{dayRow("2026-01-06", 2, 10, 600, 1), dayRow("2026-04-01", 2, 10, -1, 0)}
	_, restore, _ := dora.PaceMetrics(days, curWindow, baseWindow)
	if !nearP(restore.Current, f(0)) || !nearP(restore.Baseline, f(600)) || !nearP(restore.Change, f(-600)) || trendOf(restore.Trend) != "down" {
		t.Errorf("time to restore = %v → %v (%v %v), want 600 → 0, −600 s down", show(restore.Baseline), show(restore.Current), show(restore.Change), trendOf(restore.Trend))
	}
	never := []gitlab.DoraDay{dayRow("2026-01-06", 2, 10, -1, 0), dayRow("2026-04-01", 2, 10, -1, 0)}
	_, restore, _ = dora.PaceMetrics(never, curWindow, baseWindow)
	if !nearP(restore.Current, f(0)) || !nearP(restore.Baseline, f(0)) || !nearP(restore.Change, f(0)) || trendOf(restore.Trend) != "stable" {
		t.Errorf("never restored = %+v, want 0 → 0 stable", restore)
	}
}

func TestPaceMetrics_FailureRateByDifference(t *testing.T) {
	cases := []struct {
		incidents, deployments float64
		percent                float64
		want                   string
	}{
		{120, 1000, 2, "stable"}, // 10 % → 12 %: the difference, +2, is the band's end: stable
		{80, 1000, -2, "stable"},
		{121, 1000, 2.1, "up"},
		{0, 1000, -10, "down"}, // 10 % → 0 %: −10, not −100

	}
	for _, c := range cases {
		days := []gitlab.DoraDay{dayRow("2026-01-06", 10, -1, -1, 1), dayRow("2026-04-01", c.deployments, -1, -1, c.incidents)}
		_, _, cfr := dora.PaceMetrics(days, curWindow, baseWindow)
		if !nearP(cfr.Baseline, f(0.1)) || !nearP(cfr.Change, f(c.percent)) || trendOf(cfr.Trend) != c.want {
			t.Errorf("%v/%v: %v → %v, %v %% %v; want %v %% %s", c.incidents, c.deployments, show(cfr.Baseline), show(cfr.Current), show(cfr.Change), trendOf(cfr.Trend), c.percent, c.want)
		}
	}
}

func TestPaceMetrics_ShortOrEmptyWindows(t *testing.T) {
	days := []gitlab.DoraDay{dayRow("2026-01-06", 1, 10, -1, 0), dayRow("2026-04-01", 1, 20, -1, 0)}
	short := baseWindow
	short.Weeks = 6
	lead, _, _ := dora.PaceMetrics(days, curWindow, short)
	if !nearP(lead.Current, f(20)) || !nearP(lead.Baseline, f(10)) || lead.Change != nil || lead.Trend != nil {
		t.Errorf("short baseline: %+v, want values without change nor trend", lead)
	}
	lead, restore, cfr := dora.PaceMetrics(days, api.DoraPaceWindow{}, api.DoraPaceWindow{}) // no window: no zero either
	if lead != (api.DoraPaceMetric{}) || restore != (api.DoraPaceMetric{}) || cfr != (api.DoraPaceMetric{}) {
		t.Errorf("no window: %+v %+v %+v, want empty metrics", lead, restore, cfr)
	}
}

func TestPaceMetrics_NoHistoryIsNoChange(t *testing.T) {
	// A restore lately but none before, and a lead time without any in the baseline: 0 %, stable.
	days := []gitlab.DoraDay{dayRow("2026-01-06", 0, -1, -1, 0), dayRow("2026-04-01", 1, 50, 600, 1)}
	lead, restore, cfr := dora.PaceMetrics(days, curWindow, baseWindow)
	for name, m := range map[string]api.DoraPaceMetric{"lead time": lead, "time to restore": restore} {
		if !nearP(m.Change, f(0)) || trendOf(m.Trend) != "stable" {
			t.Errorf("%s = %v → %v (%v %v), want 0 %% stable", name, show(m.Baseline), show(m.Current), show(m.Change), trendOf(m.Trend))
		}
	}
	if lead.Baseline != nil || !nearP(restore.Baseline, f(0)) {
		t.Errorf("baselines: lead %v, restore %v; want none and 0", show(lead.Baseline), show(restore.Baseline))
	}
	// No deployment nor incident before: no rate to compare, 0 %, stable.
	if cfr.Baseline != nil || !nearP(cfr.Current, f(1)) || !nearP(cfr.Change, f(0)) || trendOf(cfr.Trend) != "stable" {
		t.Errorf("change failure rate = %+v, want no baseline, 0 %% stable", cfr)
	}
}

func TestPaceMetrics_RestoreChangeIsTheDifference(t *testing.T) {
	// 1 min usually, nothing restored lately: a small fall, −60 s, still down.
	days := []gitlab.DoraDay{dayRow("2026-01-06", 1, -1, 60, 1), dayRow("2026-04-01", 1, -1, -1, 0)}
	_, restore, _ := dora.PaceMetrics(days, curWindow, baseWindow)
	if !nearP(restore.Change, f(-60)) || trendOf(restore.Trend) != "down" {
		t.Errorf("1 min → 0: change %v %v, want −60 s down", show(restore.Change), trendOf(restore.Trend))
	}
	// 1 h → 1 h 1 min: +60 s, +1.7 %, stable.
	days = []gitlab.DoraDay{dayRow("2026-01-06", 1, -1, 3600, 1), dayRow("2026-04-01", 1, -1, 3660, 1)}
	_, restore, _ = dora.PaceMetrics(days, curWindow, baseWindow)
	if !nearP(restore.Change, f(60)) || trendOf(restore.Trend) != "stable" {
		t.Errorf("1 h → 1 h 1 min: change %v %v, want +60 s stable", show(restore.Change), trendOf(restore.Trend))
	}
}
