package dora_test

import (
	"math"
	"reflect"
	"testing"
	"time"

	"heimdall/internal/api"
	"heimdall/internal/dora"
	"heimdall/internal/gitlab"
)

// SPEC Amendment E (E.2 range, E.3 aggregation, E.4 levels). Units are GitLab's: deployments per
// day, seconds, a fraction.

func date(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

func f(v float64) *float64 { return &v }

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// nearP compares two nullable values.
func nearP(got, want *float64) bool {
	if got == nil || want == nil {
		return got == nil && want == nil
	}
	return near(*got, *want)
}

func show(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

func row(d string, df, lt, ttrs, cfr *float64) gitlab.DoraDay {
	return gitlab.DoraDay{Date: d, DoraMetrics: gitlab.DoraMetrics{
		DeploymentFrequency: df, LeadTimeForChanges: lt, TimeToRestoreService: ttrs, ChangeFailureRate: cfr,
	}}
}

// ---------------------------------------------------------------- E.2

func TestValidMonths(t *testing.T) {
	if dora.DefaultMonths != 6 {
		t.Errorf("DefaultMonths = %d, want 6", dora.DefaultMonths)
	}
	for m, want := range map[int]bool{3: true, 6: true, 12: true, 0: false, 1: false, 4: false, 24: false, -6: false} {
		if got := dora.ValidMonths(m); got != want {
			t.Errorf("ValidMonths(%d) = %v, want %v", m, got, want)
		}
	}
}

func TestRange(t *testing.T) {
	paris := time.FixedZone("CEST", 2*3600)
	for _, tc := range []struct {
		name       string
		today      time.Time
		months     int
		start, end string
	}{
		{"spec example", date("2026-10-22"), 6, "2026-04-01", "2026-10-22"},
		{"time of day ignored", date("2026-10-22").Add(15*time.Hour + 30*time.Minute), 3, "2026-07-01", "2026-10-22"},
		{"12 months", date("2026-10-22"), 12, "2025-10-01", "2026-10-22"},
		{"year wrap", date("2026-01-15"), 3, "2025-10-01", "2026-01-15"},
		{"month end", date("2026-03-31"), 6, "2025-09-01", "2026-03-31"},
		{"first of the month", date("2026-10-01"), 3, "2026-07-01", "2026-10-01"},
		// 01:00 on Oct 23 in UTC+2 is still Oct 22 in UTC (ledger #9: today = the UTC day).
		{"UTC calendar day", time.Date(2026, 10, 23, 1, 0, 0, 0, paris), 6, "2026-04-01", "2026-10-22"},
	} {
		start, end := dora.Range(tc.today, tc.months)
		if start.Format(time.DateOnly) != tc.start || end.Format(time.DateOnly) != tc.end {
			t.Errorf("%s: Range = %s → %s, want %s → %s", tc.name, start.Format(time.DateOnly), end.Format(time.DateOnly), tc.start, tc.end)
		}
		if start.Location() != time.UTC || end.Location() != time.UTC || end.Hour() != 0 || end.Minute() != 0 {
			t.Errorf("%s: Range must return UTC midnights, got %v → %v", tc.name, start, end)
		}
	}
}

// ---------------------------------------------------------------- E.4

func TestLevel_Thresholds(t *testing.T) {
	const day, hour = 86400.0, 3600.0
	for _, tc := range []struct {
		metric dora.Metric
		value  float64
		want   string
	}{
		// Deployment frequency (per day): ≥ 1 elite, ≥ 1/7 high, ≥ 1/30 medium, below low.
		{dora.DeploymentFrequency, 5, dora.Elite},
		{dora.DeploymentFrequency, 1, dora.Elite},
		{dora.DeploymentFrequency, 0.9999, dora.High},
		{dora.DeploymentFrequency, 1.0 / 7, dora.High},
		{dora.DeploymentFrequency, 1.0/7 - 1e-9, dora.Medium},
		{dora.DeploymentFrequency, 1.0 / 30, dora.Medium},
		{dora.DeploymentFrequency, 1.0/30 - 1e-9, dora.Low},
		{dora.DeploymentFrequency, 0, dora.Low},
		// Lead time for changes: < 1 day elite, ≤ 7 days high, ≤ 30 days medium, above low.
		{dora.LeadTimeForChanges, 0, dora.Elite},
		{dora.LeadTimeForChanges, day - 1, dora.Elite},
		{dora.LeadTimeForChanges, day, dora.High},
		{dora.LeadTimeForChanges, 7 * day, dora.High},
		{dora.LeadTimeForChanges, 7*day + 1, dora.Medium},
		{dora.LeadTimeForChanges, 30 * day, dora.Medium},
		{dora.LeadTimeForChanges, 30*day + 1, dora.Low},
		// Time to restore service: < 1 hour elite, < 1 day high, ≤ 7 days medium, above low.
		{dora.TimeToRestoreService, 0, dora.Elite},
		{dora.TimeToRestoreService, hour - 1, dora.Elite},
		{dora.TimeToRestoreService, hour, dora.High},
		{dora.TimeToRestoreService, day - 1, dora.High},
		{dora.TimeToRestoreService, day, dora.Medium},
		{dora.TimeToRestoreService, 7 * day, dora.Medium},
		{dora.TimeToRestoreService, 7*day + 1, dora.Low},
		// Change failure rate (fraction): ≤ 5 % elite, ≤ 10 % high, ≤ 15 % medium, above low.
		{dora.ChangeFailureRate, 0, dora.Elite},
		{dora.ChangeFailureRate, 0.05, dora.Elite},
		{dora.ChangeFailureRate, 1.0 / 20, dora.Elite},
		{dora.ChangeFailureRate, 0.0500001, dora.High},
		{dora.ChangeFailureRate, 0.10, dora.High},
		{dora.ChangeFailureRate, 2.0 / 20, dora.High},
		{dora.ChangeFailureRate, 0.1000001, dora.Medium},
		{dora.ChangeFailureRate, 0.15, dora.Medium},
		{dora.ChangeFailureRate, 3.0 / 20, dora.Medium},
		{dora.ChangeFailureRate, 0.1500001, dora.Low},
		{dora.ChangeFailureRate, 1, dora.Low},
	} {
		if got := dora.Level(tc.metric, tc.value); got != tc.want {
			t.Errorf("Level(%s, %v) = %q, want %q", tc.metric, tc.value, got, tc.want)
		}
	}
}

func TestLevelNamesAndMetricNames(t *testing.T) {
	if dora.Elite != "elite" || dora.High != "high" || dora.Medium != "medium" || dora.Low != "low" {
		t.Errorf("level names must be the E.8 JSON values")
	}
	if dora.DeploymentFrequency != "deploymentFrequency" || dora.LeadTimeForChanges != "leadTimeForChanges" ||
		dora.TimeToRestoreService != "timeToRestoreService" || dora.ChangeFailureRate != "changeFailureRate" {
		t.Errorf("metric names must be the E.8 JSON field names")
	}
}

func TestRated(t *testing.T) {
	if got := dora.Rated(dora.LeadTimeForChanges, nil); got.Value != nil || got.Level != nil {
		t.Errorf("null value: got %+v, want value and level null", got)
	}
	got := dora.Rated(dora.LeadTimeForChanges, f(7200))
	if got.Value == nil || *got.Value != 7200 || got.Level == nil || *got.Level != dora.Elite {
		t.Errorf("Rated(lead time, 7200) = {%v %v}, want {7200 elite}", show(got.Value), got.Level)
	}
}

func TestFromGitLab(t *testing.T) {
	got := dora.FromGitLab(gitlab.DoraMetrics{DeploymentFrequency: f(0.5), ChangeFailureRate: f(0.2)})
	checkMetric(t, "deploymentFrequency", got.DeploymentFrequency, f(0.5), dora.High)
	checkMetric(t, "leadTimeForChanges", got.LeadTimeForChanges, nil, "")
	checkMetric(t, "timeToRestoreService", got.TimeToRestoreService, nil, "")
	checkMetric(t, "changeFailureRate", got.ChangeFailureRate, f(0.2), dora.Low)
}

func checkMetric(t *testing.T, name string, got api.DoraMetric, value *float64, level string) {
	t.Helper()
	if !nearP(got.Value, value) {
		t.Errorf("%s value = %v, want %v", name, show(got.Value), show(value))
	}
	switch {
	case level == "" && got.Level != nil:
		t.Errorf("%s level = %q, want null", name, *got.Level)
	case level != "" && (got.Level == nil || *got.Level != level):
		t.Errorf("%s level = %v, want %q", name, got.Level, level)
	}
}

// ---------------------------------------------------------------- E.3 per-day rules

func TestAggregate_OneDay(t *testing.T) {
	const d = "2026-08-03"
	for _, tc := range []struct {
		name               string
		row                gitlab.DoraDay
		deployments, incid float64
		frequency, cfr     *float64
		leadTime, restore  *float64
	}{
		{"half an incident rounds up", row(d, f(2), nil, nil, f(0.25)), 2, 1, f(2), f(0.5), nil, nil},
		{"0.4 incident rounds down", row(d, f(2), nil, nil, f(0.2)), 2, 0, f(2), f(0), nil, nil},
		{"float noise: 1/3 × 3 is one incident", row(d, f(3), nil, nil, f(1.0/3)), 3, 1, f(3), f(1.0 / 3), nil, nil},
		{"incident on a day without deployment", row(d, nil, nil, f(5400), f(1)), 0, 1, f(0), f(1), nil, f(5400)},
		{"nothing at all: CFR null", row(d, f(0), nil, nil, f(0)), 0, 0, f(0), nil, nil, nil},
		{"null CFR: no incident", row(d, f(5), f(3600), nil, nil), 5, 0, f(5), f(0), f(3600), nil},
	} {
		b := dora.Aggregate([]gitlab.DoraDay{tc.row}, date(d), date(d))
		if b.Start != d || b.End != d || b.Partial {
			t.Errorf("%s: bucket %s → %s partial %v", tc.name, b.Start, b.End, b.Partial)
		}
		if b.Deployments != tc.deployments || b.Incidents != tc.incid {
			t.Errorf("%s: deployments/incidents = %v/%v, want %v/%v", tc.name, b.Deployments, b.Incidents, tc.deployments, tc.incid)
		}
		if !nearP(b.DeploymentFrequency, tc.frequency) || !nearP(b.ChangeFailureRate, tc.cfr) ||
			!nearP(b.LeadTimeForChanges, tc.leadTime) || !nearP(b.TimeToRestoreService, tc.restore) {
			t.Errorf("%s: df %v cfr %v lt %v ttrs %v; want %v %v %v %v", tc.name,
				show(b.DeploymentFrequency), show(b.ChangeFailureRate), show(b.LeadTimeForChanges), show(b.TimeToRestoreService),
				show(tc.frequency), show(tc.cfr), show(tc.leadTime), show(tc.restore))
		}
	}
}

// ---------------------------------------------------------------- E.3 scenario

// Range 2026-08-01 (Saturday) → 2026-09-09 (Wednesday, "today"): 40 days.
var (
	scStart = date("2026-08-01")
	scEnd   = date("2026-09-09")
)

func scenario() []gitlab.DoraDay {
	return []gitlab.DoraDay{
		row("2026-07-31", f(100), f(1), f(1), f(1)),      // before the range: ignored
		row("2026-08-03", f(2), f(3600), nil, f(0.5)),    // 2 deployments, 1 incident
		row("2026-08-04", f(1), f(7200), f(1800), f(0)),  // 1 deployment, 0 incident
		row("2026-08-20", f(3), f(10800), nil, f(1.0/3)), // 3 deployments, 1 incident
		row("2026-08-31", nil, nil, f(5400), f(1)),       // 0 deployment, 1 incident
		row("2026-09-02", f(4), f(1800), nil, f(0.25)),   // 4 deployments, 1 incident
		row("2026-09-09", f(0), nil, nil, nil),           // today, nothing
		row("2026-09-10", f(100), f(1), f(1), f(1)),      // after the range: ignored
	}
}

type wantBucket struct {
	start, end         string
	partial            bool
	deployments, incid float64
	df, lt, ttrs, cfr  *float64
}

func checkBuckets(t *testing.T, what string, got []api.DoraBucket, want []wantBucket) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d buckets, want %d: %+v", what, len(got), len(want), got)
	}
	for i, w := range want {
		g := got[i]
		if g.Start != w.start || g.End != w.end || g.Partial != w.partial {
			t.Errorf("%s[%d] = %s → %s partial %v, want %s → %s partial %v", what, i, g.Start, g.End, g.Partial, w.start, w.end, w.partial)
		}
		if g.Deployments != w.deployments || g.Incidents != w.incid {
			t.Errorf("%s[%d] deployments/incidents = %v/%v, want %v/%v", what, i, g.Deployments, g.Incidents, w.deployments, w.incid)
		}
		if !nearP(g.DeploymentFrequency, w.df) || !nearP(g.LeadTimeForChanges, w.lt) ||
			!nearP(g.TimeToRestoreService, w.ttrs) || !nearP(g.ChangeFailureRate, w.cfr) {
			t.Errorf("%s[%d] df %v lt %v ttrs %v cfr %v; want %v %v %v %v", what, i,
				show(g.DeploymentFrequency), show(g.LeadTimeForChanges), show(g.TimeToRestoreService), show(g.ChangeFailureRate),
				show(w.df), show(w.lt), show(w.ttrs), show(w.cfr))
		}
	}
}

func TestAggregate_WholeRange(t *testing.T) {
	b := dora.Aggregate(scenario(), scStart, scEnd)
	checkBuckets(t, "summary", []api.DoraBucket{b}, []wantBucket{{
		"2026-08-01", "2026-09-09", false, 10, 4,
		f(10.0 / 40), // 10 deployments over 40 days (days without a row count)
		f(5400),      // median of 1800, 3600, 7200, 10800: mean of the two middle values
		f(3600),      // median of 1800, 5400
		f(4.0 / 10),  // 4 incidents / 10 deployments
	}})
}

func TestMonthly(t *testing.T) {
	checkBuckets(t, "monthly", dora.Monthly(scenario(), scStart, scEnd), []wantBucket{
		{"2026-08-01", "2026-08-31", false, 6, 3, f(6.0 / 31), f(7200), f(3600), f(0.5)},
		{"2026-09-01", "2026-09-09", true, 4, 1, f(4.0 / 9), f(1800), nil, f(0.25)}, // month to date
	})
}

func TestWeekly_ISOWeeksCutToTheRange(t *testing.T) {
	checkBuckets(t, "weekly", dora.Weekly(scenario(), scStart, scEnd), []wantBucket{
		{"2026-08-01", "2026-08-02", true, 0, 0, f(0), nil, nil, nil}, // Mon Jul 27 week, cut
		{"2026-08-03", "2026-08-09", false, 3, 1, f(3.0 / 7), f(5400), f(1800), f(1.0 / 3)},
		{"2026-08-10", "2026-08-16", false, 0, 0, f(0), nil, nil, nil},
		{"2026-08-17", "2026-08-23", false, 3, 1, f(3.0 / 7), f(10800), nil, f(1.0 / 3)},
		{"2026-08-24", "2026-08-30", false, 0, 0, f(0), nil, nil, nil},
		{"2026-08-31", "2026-09-06", false, 4, 2, f(4.0 / 7), f(1800), f(5400), f(0.5)}, // across two months
		{"2026-09-07", "2026-09-09", true, 0, 0, f(0), nil, nil, nil},                   // cut at today
	})
}

// The bucket holding today (the range end) is month / week to date, even when today is the last day
// of its month or a Sunday (resolution of E.3 "partial" with "the current month is partial").
func TestPartial_TodaysBucketIsAlwaysToDate(t *testing.T) {
	start, end := date("2026-05-01"), date("2026-05-31") // Friday → Sunday, month end
	monthly := dora.Monthly(nil, start, end)
	if len(monthly) != 1 || monthly[0].Start != "2026-05-01" || monthly[0].End != "2026-05-31" || !monthly[0].Partial {
		t.Errorf("monthly = %+v, want one partial May bucket", monthly)
	}
	weekly := dora.Weekly(nil, start, end)
	if len(weekly) != 5 {
		t.Fatalf("weekly = %+v, want 5 weeks", weekly)
	}
	if w := weekly[0]; w.Start != "2026-05-01" || w.End != "2026-05-03" || !w.Partial {
		t.Errorf("first week = %+v, want 2026-05-01 → 2026-05-03 partial", w)
	}
	if w := weekly[1]; w.Start != "2026-05-04" || w.End != "2026-05-10" || w.Partial {
		t.Errorf("second week = %+v, want 2026-05-04 → 2026-05-10 complete", w)
	}
	if w := weekly[4]; w.Start != "2026-05-25" || w.End != "2026-05-31" || !w.Partial {
		t.Errorf("last week = %+v, want 2026-05-25 → 2026-05-31 partial (holds today)", w)
	}
	if b := monthly[0]; b.Deployments != 0 || b.Incidents != 0 || !nearP(b.DeploymentFrequency, f(0)) ||
		b.LeadTimeForChanges != nil || b.TimeToRestoreService != nil || b.ChangeFailureRate != nil {
		t.Errorf("no row: %+v, want 0 deployments, frequency 0, the rest null", b)
	}
}

func TestMonthly_OldestFirstOverTwelveMonths(t *testing.T) {
	start, end := dora.Range(date("2026-10-22"), 12)
	monthly := dora.Monthly(nil, start, end)
	if len(monthly) != 13 || monthly[0].Start != "2025-10-01" || monthly[0].End != "2025-10-31" ||
		monthly[12].Start != "2026-10-01" || monthly[12].End != "2026-10-22" {
		t.Fatalf("monthly = %d buckets %+v", len(monthly), monthly)
	}
	for i, b := range monthly {
		if b.Partial != (i == 12) {
			t.Errorf("monthly[%d] %s partial = %v", i, b.Start, b.Partial)
		}
	}
	if feb := monthly[4]; feb.Start != "2026-02-01" || feb.End != "2026-02-28" {
		t.Errorf("February bucket = %s → %s", feb.Start, feb.End)
	}
}

// ---------------------------------------------------------------- E.3 change

func bucket(partial bool, df, lt, ttrs, cfr *float64) api.DoraBucket {
	return api.DoraBucket{Partial: partial, DeploymentFrequency: df, LeadTimeForChanges: lt, TimeToRestoreService: ttrs, ChangeFailureRate: cfr}
}

func TestChange(t *testing.T) {
	for _, tc := range []struct {
		name              string
		monthly           []api.DoraBucket
		df, lt, ttrs, cfr *float64
	}{
		{"newest complete month vs the one before; partial month ignored", []api.DoraBucket{
			bucket(false, f(9), f(9), f(9), f(9)),
			bucket(false, f(1), f(100), f(50), f(0.1)),
			bucket(false, f(1.5), f(80), nil, f(0)),
			bucket(true, f(99), f(1), f(1), f(1)),
		}, f(50), f(-20), nil, f(-100)},
		{"previous 0 → null", []api.DoraBucket{
			bucket(false, f(0), f(0), f(10), f(0)),
			bucket(false, f(2), f(5), f(12), f(0.2)),
			bucket(true, nil, nil, nil, nil),
		}, nil, nil, f(20), nil},
		{"previous null → null", []api.DoraBucket{
			bucket(false, f(1), nil, nil, nil),
			bucket(false, f(1), f(5), f(5), f(0.1)),
		}, f(0), nil, nil, nil},
		{"one complete month only", []api.DoraBucket{
			bucket(false, f(1), f(1), f(1), f(0.1)),
			bucket(true, f(2), f(2), f(2), f(0.2)),
		}, nil, nil, nil, nil},
		{"no month", nil, nil, nil, nil, nil},
	} {
		got := dora.Change(tc.monthly)
		if !nearP(got.DeploymentFrequency, tc.df) || !nearP(got.LeadTimeForChanges, tc.lt) ||
			!nearP(got.TimeToRestoreService, tc.ttrs) || !nearP(got.ChangeFailureRate, tc.cfr) {
			t.Errorf("%s: change = %v %v %v %v, want %v %v %v %v", tc.name,
				show(got.DeploymentFrequency), show(got.LeadTimeForChanges), show(got.TimeToRestoreService), show(got.ChangeFailureRate),
				show(tc.df), show(tc.lt), show(tc.ttrs), show(tc.cfr))
		}
	}
}

// ---------------------------------------------------------------- whole body

func TestMetrics_ValuesAndLevels(t *testing.T) {
	m := dora.Metrics(dora.Aggregate(scenario(), scStart, scEnd))
	checkMetric(t, "deploymentFrequency", m.DeploymentFrequency, f(0.25), dora.High)
	checkMetric(t, "leadTimeForChanges", m.LeadTimeForChanges, f(5400), dora.Elite)
	checkMetric(t, "timeToRestoreService", m.TimeToRestoreService, f(3600), dora.High) // exactly 1 h is not < 1 h
	checkMetric(t, "changeFailureRate", m.ChangeFailureRate, f(0.4), dora.Low)
}

func TestBuild(t *testing.T) {
	got := dora.Build(scenario(), scStart, scEnd)
	if !got.Available || got.Range != (api.DoraRange{Start: "2026-08-01", End: "2026-09-09"}) {
		t.Errorf("available %v range %+v", got.Available, got.Range)
	}
	if got.Summary.Deployments != 10 || got.Summary.Incidents != 4 {
		t.Errorf("summary deployments/incidents = %v/%v, want 10/4", got.Summary.Deployments, got.Summary.Incidents)
	}
	if !reflect.DeepEqual(got.Summary.DoraMetrics, dora.Metrics(dora.Aggregate(scenario(), scStart, scEnd))) {
		t.Errorf("summary metrics = %+v, want Metrics(Aggregate(range))", got.Summary.DoraMetrics)
	}
	if !reflect.DeepEqual(got.Monthly, dora.Monthly(scenario(), scStart, scEnd)) ||
		!reflect.DeepEqual(got.Weekly, dora.Weekly(scenario(), scStart, scEnd)) {
		t.Errorf("monthly/weekly differ from Monthly/Weekly")
	}
	if !reflect.DeepEqual(got.Change, dora.Change(got.Monthly)) {
		t.Errorf("change = %+v, want Change(monthly)", got.Change)
	}

	// Three months: July and August are complete, so the change is August vs July.
	days := []gitlab.DoraDay{row("2026-07-10", f(31), nil, nil, nil), row("2026-08-10", f(62), nil, nil, nil)}
	b := dora.Build(days, date("2026-07-01"), scEnd)
	if b.Change.DeploymentFrequency == nil || !near(*b.Change.DeploymentFrequency, 100) {
		t.Errorf("change = %v, want +100 %% (2/day vs 1/day)", show(b.Change.DeploymentFrequency))
	}
}

func TestUnavailable(t *testing.T) {
	got := dora.Unavailable(scStart, scEnd)
	if got.Available || got.Range != (api.DoraRange{Start: "2026-08-01", End: "2026-09-09"}) {
		t.Errorf("available %v range %+v", got.Available, got.Range)
	}
	if got.Monthly == nil || got.Weekly == nil || len(got.Monthly)+len(got.Weekly) != 0 {
		t.Errorf("lists must be empty, not null: %v %v", got.Monthly, got.Weekly)
	}
	if got.Summary != (api.DoraSummary{}) || got.Change != (api.DoraChange{}) {
		t.Errorf("summary %+v change %+v, want every value null", got.Summary, got.Change)
	}
}

func TestBuild_ListsNeverNull(t *testing.T) {
	got := dora.Build(nil, scEnd, scEnd)
	if got.Monthly == nil || got.Weekly == nil || len(got.Monthly) != 1 || len(got.Weekly) != 1 {
		t.Errorf("one-day range: monthly %v weekly %v", got.Monthly, got.Weekly)
	}
}
