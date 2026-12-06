package service_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"heimdall/internal/api"
	"heimdall/internal/flow"
	"heimdall/internal/gitlab"
	"heimdall/internal/mock"
	"heimdall/internal/service"
)

// SPEC Amendment G over the fixture: the clock is 2026-10-01 09:00 UTC (a Thursday), so the weeks
// read are 2026-06-08 → 2026-09-27.

func TestFlow(t *testing.T) {
	s, f, _ := setup(t)
	got, err := s.Flow(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Range != (api.DoraRange{Start: "2026-06-08", End: "2026-09-27"}) || len(got.Weeks) != flow.Weeks {
		t.Fatalf("range %+v, %d weeks", got.Range, len(got.Weeks))
	}
	if want := (api.FlowLabels{Features: []string{"type::feature"}, Defects: []string{"type::bug", "type::incident"}}); !reflect.DeepEqual(got.Labels, want) {
		t.Errorf("labels = %+v, want the defaults %+v", got.Labels, want)
	}
	// Each complete week holds the fixture's counts (k = 1 is the newest).
	for i, w := range got.Weeks {
		k := flow.Weeks - i
		if w.Features.Opened != mock.FlowFixtureCount("featuresOpened", k) || w.Features.Closed != mock.FlowFixtureCount("featuresClosed", k) ||
			w.Defects.Opened != mock.FlowFixtureCount("defectsOpened", k) || w.Defects.Closed != mock.FlowFixtureCount("defectsClosed", k) {
			t.Errorf("week %s (k=%d) = %+v %+v", w.Start, k, w.Features, w.Defects)
		}
	}
	for name, c := range map[string]struct{ got, want string }{
		"features opened": {got.Features.Opened.Trend, "stable"},
		"features closed": {got.Features.Closed.Trend, "up"},
		"defects opened":  {got.Defects.Opened.Trend, "down"},
		"defects closed":  {got.Defects.Closed.Trend, "stable"},
	} {
		if c.got != c.want {
			t.Errorf("%s trend = %s, want %s", name, c.got, c.want)
		}
	}
	// The offered groups (cards then tiles), each with its share.
	var order []string
	for _, team := range got.Teams {
		order = append(order, team.FullPath)
	}
	if want := []string{mock.PathAlpha, mock.PathAlphaTeam1, mock.PathBeta, mock.PathBetaX, mock.PathDelta}; !reflect.DeepEqual(order, want) {
		t.Errorf("teams = %v, want %v", order, want)
	}
	var sum float64
	for _, team := range got.Teams {
		sum += team.Features.Opened.Current
	}
	if sum != got.Features.Opened.Current {
		t.Errorf("teams' features opened add up to %v, want the total %v (every fixture project is under a team)", sum, got.Features.Opened.Current)
	}

	// One read per label and one for the incidents, of the root only, since the first Monday.
	wantFilters := []gitlab.FlowFilter{{Label: "type::feature"}, {Label: "type::bug"}, {Label: "type::incident"}, {Incidents: true}}
	if filters := f.FlowFilters(mock.FixtureRoot); !sameFilters(filters, wantFilters) {
		t.Errorf("filters = %+v, want %+v", filters, wantFilters)
	}
	if since := f.LastFlowSince(mock.FixtureRoot); !since.Equal(time.Date(2026, 6, 8, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("since = %v", since)
	}

	// Cached; refresh reads the issues again, never the group list.
	groupsBefore := f.Calls(mock.MethodDescendantGroups, mock.FixtureRoot)
	if _, err := s.Flow(ctx, false); err != nil || f.Calls(mock.MethodFlowIssues, mock.FixtureRoot) != 4 {
		t.Errorf("cached: %d reads, %v; want still 4", f.Calls(mock.MethodFlowIssues, mock.FixtureRoot), err)
	}
	if _, err := s.Flow(ctx, true); err != nil || f.Calls(mock.MethodFlowIssues, mock.FixtureRoot) != 8 {
		t.Errorf("refresh: %d reads, %v; want 8", f.Calls(mock.MethodFlowIssues, mock.FixtureRoot), err)
	}
	if n := f.Calls(mock.MethodDescendantGroups, mock.FixtureRoot); n != groupsBefore {
		t.Errorf("refresh re-read the group list: %d → %d", groupsBefore, n)
	}
}

// sameFilters compares filters in any order (the reads run concurrently).
func sameFilters(got, want []gitlab.FlowFilter) bool {
	count := map[gitlab.FlowFilter]int{}
	for _, f := range got {
		count[f]++
	}
	for _, f := range want {
		count[f]--
	}
	for _, n := range count {
		if n != 0 {
			return false
		}
	}
	return len(got) == len(want)
}

// G.1: the configured labels; an issue carrying a feature and a defect label is a defect.
func TestFlow_Labels(t *testing.T) {
	f := mock.Fixture(today)
	s := service.New(f, service.Options{RootGroup: mock.FixtureRoot, Now: func() time.Time { return today.Add(9 * time.Hour) },
		FlowFeatureLabels: []string{"kind::story"}, FlowDefectLabels: []string{"kind::defect"}})
	f.SetFlowIssues(mock.FixtureRoot, []mock.FlowItem{
		{FlowIssue: gitlab.FlowIssue{ID: "1", Reference: mock.PathBetaX + "/web#1", CreatedAt: "2026-09-21T10:00:00Z"}, Labels: []string{"kind::story"}},
		{FlowIssue: gitlab.FlowIssue{ID: "2", Reference: mock.PathBetaX + "/web#2", CreatedAt: "2026-09-22T10:00:00Z"}, Labels: []string{"Kind::Story", "kind::defect"}},
		{FlowIssue: gitlab.FlowIssue{ID: "3", Reference: mock.PathBetaX + "/web#3", CreatedAt: "2026-09-23T10:00:00Z"}, Incident: true},
		{FlowIssue: gitlab.FlowIssue{ID: "4", Reference: mock.PathBetaX + "/web#4", CreatedAt: "2026-09-23T10:00:00Z"}, Labels: []string{"type::feature"}},
	})
	got, err := s.Flow(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	last := got.Weeks[len(got.Weeks)-1]
	if last.Features.Opened != 1 || last.Defects.Opened != 2 {
		t.Errorf("last week = %+v %+v, want 1 feature, 2 defects (both labels, and the incident)", last.Features, last.Defects)
	}
	if !reflect.DeepEqual(got.Labels, api.FlowLabels{Features: []string{"kind::story"}, Defects: []string{"kind::defect"}}) {
		t.Errorf("labels = %+v", got.Labels)
	}
}

func TestFlow_ErrorsAndEmptyEstate(t *testing.T) {
	s, f, _ := setup(t)
	const msg = "403 Forbidden"
	f.SetError(mock.MethodFlowIssues, mock.FixtureRoot, errors.New(msg))
	if _, err := s.Flow(ctx, false); err == nil || err.Error() != msg {
		t.Errorf("err = %v, want verbatim %q", err, msg)
	}
	f.SetError(mock.MethodFlowIssues, mock.FixtureRoot, nil)
	if _, err := s.Flow(ctx, false); err != nil {
		t.Errorf("a failed read is not remembered: %v", err)
	}

	g := mock.NewFake()
	g.SetError(mock.MethodDescendantGroups, "org/delivery", errors.New(msg))
	if _, err := service.New(g, service.Options{RootGroup: "org/delivery"}).Flow(ctx, false); err == nil || err.Error() != msg {
		t.Errorf("groups err = %v, want verbatim %q", err, msg)
	}
	got, err := service.New(mock.NewFake(), service.Options{RootGroup: "org/empty"}).Flow(ctx, false)
	if err != nil || got.Teams == nil || len(got.Teams) != 0 || len(got.Weeks) != flow.Weeks || got.Features.Opened.Trend != "stable" {
		t.Errorf("empty estate = %#v, %v; want teams [], 16 weeks at 0", got, err)
	}
}
