package flow_test

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"heimdall/internal/api"
	"heimdall/internal/flow"
	"heimdall/internal/gitlab"
)

// SPEC Amendment G.1, G.2 and G.4: classification, weeks, windows and the teams' shares.

func at(s string) *time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return &t
}

func strp(s string) *string { return &s }

// G.2: the Monday 16 weeks before the current week's, whatever the day and the time zone.
func TestSince(t *testing.T) {
	paris := time.FixedZone("CET", 3600)
	for in, want := range map[time.Time]string{
		time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC):   "2026-06-08", // a Thursday: week of 2026-09-28
		time.Date(2026, 9, 28, 0, 0, 0, 0, time.UTC):   "2026-06-08", // its Monday
		time.Date(2026, 10, 4, 23, 59, 0, 0, time.UTC): "2026-06-08", // its Sunday
		time.Date(2026, 10, 5, 0, 30, 0, 0, paris):     "2026-06-08", // still Sunday in UTC
	} {
		if got := flow.Since(in).Format(time.DateOnly); got != want {
			t.Errorf("Since(%v) = %s, want %s", in, got, want)
		}
	}
	if flow.Weeks != 16 {
		t.Errorf("Weeks = %d, want 4 + 12", flow.Weeks)
	}
}

// G.1: each issue once; a defect read wins over a feature read; the project is the reference
// before "#"; an unreadable time is no time.
func TestClassify(t *testing.T) {
	features := []gitlab.FlowIssue{
		{ID: "1", Reference: "org/a/web#1", CreatedAt: "2026-09-01T10:00:00Z"},
		{ID: "2", Reference: "org/a/web#2", CreatedAt: "2026-09-02T10:00:00Z", ClosedAt: strp("2026-09-03T10:00:00Z")},
		{ID: "1", Reference: "org/a/web#1", CreatedAt: "2026-09-01T10:00:00Z"}, // a second feature label
	}
	defects := []gitlab.FlowIssue{
		{ID: "2", Reference: "org/a/web#2", CreatedAt: "2026-09-02T10:00:00Z", ClosedAt: strp("2026-09-03T10:00:00Z")}, // both kinds
		{ID: "3", Reference: "org/b/api#7", CreatedAt: "yesterday"},
	}
	got := flow.Classify(features, defects)
	want := []flow.Item{
		{Project: "org/a/web", Created: at("2026-09-01T10:00:00Z")},
		{Project: "org/a/web", Defect: true, Created: at("2026-09-02T10:00:00Z"), Closed: at("2026-09-03T10:00:00Z")},
		{Project: "org/b/api", Defect: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Classify = %+v, want %+v", got, want)
	}
	if got := flow.Classify(nil, nil); got == nil || len(got) != 0 {
		t.Errorf("nothing read = %#v, want []", got)
	}
}

var since = time.Date(2026, 6, 8, 0, 0, 0, 0, time.UTC) // a Monday; the weeks end 2026-09-27

// item is an issue of project created (and closed, when not "") at RFC 3339 times.
func item(project string, defect bool, created, closed string) flow.Item {
	it := flow.Item{Project: project, Defect: defect, Created: at(created)}
	if closed != "" {
		it.Closed = at(closed)
	}
	return it
}

// G.2: 16 weeks Monday → Sunday from since; an issue counts in the week it was opened and in the
// week it was closed; before since or from the current week, it is not counted.
func TestBuild_Weeks(t *testing.T) {
	items := []flow.Item{
		item("org/a/web", false, "2026-06-08T00:00:00Z", "2026-06-14T23:59:59Z"), // week 0, both
		item("org/a/web", false, "2026-06-07T23:59:59Z", "2026-06-15T00:00:00Z"), // opened before; closed week 1
		item("org/a/web", true, "2026-09-27T23:59:59Z", "2026-09-28T00:00:00Z"),  // opened week 15; closed in the current week
		item("org/a/web", true, "2026-09-21T10:00:00+02:00", ""),                 // week 15 in UTC too
		{Project: "org/a/web", Closed: at("2026-07-01T10:00:00Z")},               // no creation time: its closing still counts (week 3)
	}
	got := flow.Build(items, nil, since)
	if len(got.Weeks) != 16 || got.Weeks[0].Start != "2026-06-08" || got.Weeks[0].End != "2026-06-14" || got.Weeks[15].Start != "2026-09-21" || got.Weeks[15].End != "2026-09-27" {
		t.Fatalf("weeks = %+v", got.Weeks)
	}
	if got.Range != (api.DoraRange{Start: "2026-06-08", End: "2026-09-27"}) {
		t.Errorf("range = %+v", got.Range)
	}
	want := map[int]api.FlowWeek{
		0:  {Features: api.FlowCount{Opened: 1, Closed: 1}},
		1:  {Features: api.FlowCount{Closed: 1}},
		3:  {Features: api.FlowCount{Closed: 1}},
		15: {Defects: api.FlowCount{Opened: 2}},
	}
	for i, w := range got.Weeks {
		if w.Features != want[i].Features || w.Defects != want[i].Defects {
			t.Errorf("week %d (%s) = %+v %+v, want %+v %+v", i, w.Start, w.Features, w.Defects, want[i].Features, want[i].Defects)
		}
	}
	if got.Current != (api.FlowWindow{Start: "2026-08-31", End: "2026-09-27", Weeks: 4}) || got.Baseline != (api.FlowWindow{Start: "2026-06-08", End: "2026-08-30", Weeks: 12}) {
		t.Errorf("windows = %+v %+v", got.Current, got.Baseline)
	}
	if got.Teams == nil {
		t.Errorf("teams = nil, want []")
	}
}

// weeksOf builds items of one kind opened (or closed, opened before since) per week.
func weeksOf(defect, closed bool, counts ...int) []flow.Item {
	var out []flow.Item
	for w, n := range counts {
		for i := 0; i < n; i++ {
			ts := since.AddDate(0, 0, 7*w+i%5).Add(10 * time.Hour).Format(time.RFC3339)
			if closed {
				out = append(out, item("org/a/web", defect, "2026-01-05T10:00:00Z", ts))
			} else {
				out = append(out, item("org/a/web", defect, ts, ""))
			}
		}
	}
	return out
}

// G.2 / F.3: current = mean of the last 4 weeks, baseline = median of the 12 before; change in
// percent, stable within ±2 % (both ends included), 0 % stable without history.
func TestBuild_Windows(t *testing.T) {
	baseline := []int{4, 5, 3, 4, 6, 4, 2, 4, 5, 4, 3, 4} // median 4 (a 2 and a 6 do not move it)
	var items []flow.Item
	items = append(items, weeksOf(false, false, append(append([]int{}, baseline...), 6, 7, 5, 6)...)...) // features opened 4 → 6
	items = append(items, weeksOf(false, true, append(make([]int, 12), 1, 0, 0, 0)...)...)               // features closed 0 → 0.25
	items = append(items, weeksOf(true, false, append(append([]int{}, baseline...), 2, 3, 4, 3)...)...)  // defects opened 4 → 3
	items = append(items, weeksOf(true, true, append(repeat(50, 12), 51, 50, 51, 51)...)...)             // defects closed 50 → 50.75
	got := flow.Build(items, nil, since)
	for name, c := range map[string]struct {
		got  api.FlowMetric
		want api.FlowMetric
	}{
		"features opened": {got.Features.Opened, api.FlowMetric{Current: 6, Baseline: 4, Change: 50, Trend: "up"}},
		"features closed": {got.Features.Closed, api.FlowMetric{Current: 0.25, Baseline: 0, Change: 0, Trend: "stable"}},
		"defects opened":  {got.Defects.Opened, api.FlowMetric{Current: 3, Baseline: 4, Change: -25, Trend: "down"}},
		"defects closed":  {got.Defects.Closed, api.FlowMetric{Current: 50.75, Baseline: 50, Change: 1.5, Trend: "stable"}},
	} {
		if c.got != c.want {
			t.Errorf("%s = %+v, want %+v", name, c.got, c.want)
		}
	}
	empty := flow.Build(nil, nil, since)
	if empty.Features.Opened != (api.FlowMetric{Trend: "stable"}) || len(empty.Weeks) != 16 {
		t.Errorf("nothing = %+v, want 16 weeks at 0, stable", empty)
	}
}

func repeat(n, times int) []int {
	out := make([]int, times)
	for i := range out {
		out[i] = n
	}
	return out
}

// G.4: each team gets the issues of the projects under it and under no deeper team (paths
// compared ignoring case); an issue under no team counts in the totals only.
func TestBuild_Teams(t *testing.T) {
	teams := []api.GroupTile{
		{FullPath: "org/alpha", Name: "Alpha"},
		{FullPath: "org/alpha/team-1", Name: "Team One"},
		{FullPath: "org/beta", Name: "Beta"},
	}
	week := func(project string, defect bool) flow.Item { // opened in the last complete week
		return item(project, defect, "2026-09-22T10:00:00Z", "")
	}
	items := []flow.Item{
		week("org/alpha/web", false),
		week("org/Alpha/Team-1/api", false),
		week("org/alpha/team-1/sub/ledger", true),
		week("org/alpha-two/web", false), // not under org/alpha
		week("org/root-project", true),
	}
	got := flow.Build(items, teams, since)
	if len(got.Teams) != 3 {
		t.Fatalf("teams = %+v", got.Teams)
	}
	for i, want := range []struct {
		path              string
		features, defects float64
	}{{"org/alpha", 0.25, 0}, {"org/alpha/team-1", 0.25, 0.25}, {"org/beta", 0, 0}} {
		team := got.Teams[i]
		if team.FullPath != want.path || team.Features.Opened.Current != want.features || team.Defects.Opened.Current != want.defects {
			t.Errorf("team %d = %s %v %v, want %s %v %v", i, team.FullPath, team.Features.Opened.Current, team.Defects.Opened.Current, want.path, want.features, want.defects)
		}
	}
	if got.Teams[1].Name != "Team One" {
		t.Errorf("name = %q", got.Teams[1].Name)
	}
	if got.Features.Opened.Current != 0.75 || got.Defects.Opened.Current != 0.5 {
		t.Errorf("totals = %v %v, want every issue: 0.75 0.5", got.Features.Opened.Current, got.Defects.Opened.Current)
	}
	if fmt.Sprint(got.Weeks[15].Features.Opened, got.Weeks[15].Defects.Opened) != "3 2" {
		t.Errorf("last week = %+v", got.Weeks[15])
	}
}
