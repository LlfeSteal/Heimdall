package service_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"heimdall/internal/api"
	"heimdall/internal/dora"
	"heimdall/internal/gitlab"
	"heimdall/internal/mock"
	"heimdall/internal/service"
)

// SPEC Amendment E (E.1 reads and caching, E.6 breakdown and incidents, E.8 teams). The clock of
// setup() is 2026-10-01 09:00 UTC, so:
//
//	months 3  → 2026-07-01 → 2026-10-01 (93 days)
//	months 6  → 2026-04-01 → 2026-10-01 (184 days; projects: last 180 days = 2026-04-05 → 2026-10-01)
//	months 12 → 2025-10-01 → 2026-10-01
var (
	range3Start = time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	range6Start = time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	last180     = time.Date(2026, 4, 5, 0, 0, 0, 0, time.UTC)
	rangeEnd    = time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
)

func pf(v float64) *float64 { return &v }
func ps(s string) *string   { return &s }

func doraDays() []gitlab.DoraDay {
	return []gitlab.DoraDay{
		{Date: "2026-05-04", DoraMetrics: gitlab.DoraMetrics{DeploymentFrequency: pf(1), LeadTimeForChanges: pf(90000)}},
		{Date: "2026-07-15", DoraMetrics: gitlab.DoraMetrics{DeploymentFrequency: pf(2), LeadTimeForChanges: pf(3600), ChangeFailureRate: pf(0.5)}},
		{Date: "2026-08-20", DoraMetrics: gitlab.DoraMetrics{DeploymentFrequency: pf(3), TimeToRestoreService: pf(1800), ChangeFailureRate: pf(0)}},
		{Date: "2026-09-30", DoraMetrics: gitlab.DoraMetrics{DeploymentFrequency: pf(1), LeadTimeForChanges: pf(7200)}},
		{Date: "2026-10-01", DoraMetrics: gitlab.DoraMetrics{TimeToRestoreService: pf(600), ChangeFailureRate: pf(1)}},
	}
}

func checkRange(t *testing.T, f *mock.Fake, method, group string, start, end time.Time, tiers []string) {
	t.Helper()
	gs, ge, gt := f.LastDoraRange(method, group)
	if !gs.Equal(start) || !ge.Equal(end) || !reflect.DeepEqual(gt, tiers) {
		t.Errorf("%s(%s) last called with %s → %s %v, want %s → %s %v", method, group,
			gs.Format(time.DateOnly), ge.Format(time.DateOnly), gt, start.Format(time.DateOnly), end.Format(time.DateOnly), tiers)
	}
}

// E.3 over the cached DAILY read (E.1): one read per (group, range) per freshness window; refresh
// forces it and nothing else; the group list is never read.
func TestDora_ReadAggregateAndCache(t *testing.T) {
	s, f, clk := setup(t)
	f.SetDora(mock.PathAlphaTeam1, doraDays())
	got, err := s.Dora(ctx, mock.PathAlphaTeam1, 3, false)
	if err != nil {
		t.Fatal(err)
	}
	want := dora.Build(doraDays(), range3Start, rangeEnd)
	want.Tiers = []string{"PRODUCTION"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Dora =\n%+v\nwant\n%+v", got, want)
	}
	checkRange(t, f, mock.MethodDoraDaily, mock.PathAlphaTeam1, range3Start, rangeEnd, []string{"PRODUCTION"})

	calls := func() int { return f.Calls(mock.MethodDoraDaily, mock.PathAlphaTeam1) }
	mustDora := func(months int, refresh bool) {
		t.Helper()
		if _, err := s.Dora(ctx, mock.PathAlphaTeam1, months, refresh); err != nil {
			t.Fatal(err)
		}
	}
	mustDora(3, false)
	if calls() != 1 {
		t.Errorf("plain re-read: DoraDaily calls = %d, want 1 (cached)", calls())
	}
	mustDora(6, false)
	if calls() != 2 {
		t.Errorf("another range is another question: calls = %d, want 2", calls())
	}
	checkRange(t, f, mock.MethodDoraDaily, mock.PathAlphaTeam1, range6Start, rangeEnd, []string{"PRODUCTION"})
	mustDora(3, true)
	if calls() != 3 {
		t.Errorf("refresh: calls = %d, want 3", calls())
	}
	clk.Advance(5 * time.Minute)
	mustDora(3, false)
	if calls() != 4 {
		t.Errorf("after 5 minutes: calls = %d, want 4", calls())
	}
	if n := f.TotalCalls(mock.MethodDescendantGroups); n != 0 {
		t.Errorf("Dora read the group list %d times, want 0", n)
	}
}

func TestDora_TiersOption(t *testing.T) {
	f := mock.Fixture(today)
	clk := &fakeClock{now: today.Add(9 * time.Hour)}
	tiers := []string{"PRODUCTION", "STAGING"}
	s := service.New(f, service.Options{RootGroup: mock.FixtureRoot, Now: clk.Now, DoraTiers: tiers})
	f.SetDora(mock.PathAlphaTeam1, doraDays())
	got, err := s.Dora(ctx, mock.PathAlphaTeam1, 3, false)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Tiers, tiers) {
		t.Errorf("tiers = %v, want %v", got.Tiers, tiers)
	}
	checkRange(t, f, mock.MethodDoraDaily, mock.PathAlphaTeam1, range3Start, rangeEnd, tiers)
	if !reflect.DeepEqual(service.DefaultDoraTiers, []string{"PRODUCTION"}) {
		t.Errorf("DefaultDoraTiers = %v", service.DefaultDoraTiers)
	}
}

func TestDora_UnavailableAndErrors(t *testing.T) {
	s, f, _ := setup(t)
	f.SetDoraUnavailable(mock.PathAlphaTeam1)
	got, err := s.Dora(ctx, mock.PathAlphaTeam1, 3, false)
	if err != nil {
		t.Fatal(err)
	}
	want := dora.Unavailable(range3Start, rangeEnd)
	want.Tiers = []string{"PRODUCTION"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("unavailable = %+v, want %+v", got, want)
	}

	for i := 0; i < 2; i++ {
		if _, err := s.Dora(ctx, mock.PathDelta, 3, false); err == nil || err.Error() != mock.DeltaError {
			t.Fatalf("delta err = %v, want verbatim %q", err, mock.DeltaError)
		}
	}
	if n := f.Calls(mock.MethodDoraDaily, mock.PathDelta); n != 2 {
		t.Errorf("failed read remembered: calls = %d, want 2", n)
	}
}

func doraProjects() []gitlab.DoraProject {
	return []gitlab.DoraProject{
		{FullPath: mock.PathAlpha + "/api", Name: "API", WebURL: "https://gitlab.example.com/" + mock.PathAlpha + "/api",
			Metrics: gitlab.DoraMetrics{DeploymentFrequency: pf(1.5), LeadTimeForChanges: pf(7200), ChangeFailureRate: pf(0.1)}},
		{FullPath: mock.PathAlphaTeam1 + "/web", Name: "Web", WebURL: "https://gitlab.example.com/" + mock.PathAlphaTeam1 + "/web"},
	}
}

// E.6: a card with tiles lists its tiles (their own cached DAILY reads, fail open), then the
// projects read; a tile lists no sub-team.
func TestDoraBreakdown_CardSubteamsAndProjects(t *testing.T) {
	s, f, _ := setup(t)
	f.SetDora(mock.PathAlphaTeam1, doraDays())
	f.SetDoraProjects(mock.PathAlpha, doraProjects())

	got, err := s.DoraBreakdown(ctx, mock.PathAlpha, 3, false)
	if err != nil {
		t.Fatal(err)
	}
	team1 := dora.Build(doraDays(), range3Start, rangeEnd).Summary.DoraMetrics
	want := api.DoraBreakdown{
		Period:   api.DoraRange{Start: "2026-07-01", End: "2026-10-01"},
		Subteams: []api.DoraSubteam{{FullPath: mock.PathAlphaTeam1, Name: "Team One", Metrics: &team1}},
	}
	for _, p := range doraProjects() {
		want.Projects = append(want.Projects, api.DoraProject{FullPath: p.FullPath, Name: p.Name, WebURL: p.WebURL, Metrics: dora.FromGitLab(p.Metrics)})
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("breakdown =\n%+v\nwant\n%+v", got, want)
	}
	checkRange(t, f, mock.MethodDoraProjects, mock.PathAlpha, range3Start, rangeEnd, []string{"PRODUCTION"})

	// The sub-team read is the tile's own DORA read: opening the tile's view reads nothing more.
	if _, err := s.Dora(ctx, mock.PathAlphaTeam1, 3, false); err != nil {
		t.Fatal(err)
	}
	if n := f.Calls(mock.MethodDoraDaily, mock.PathAlphaTeam1); n != 1 {
		t.Errorf("DoraDaily(team-1) calls = %d, want 1 (shared cache)", n)
	}

	tile, err := s.DoraBreakdown(ctx, mock.PathAlphaTeam1, 3, false)
	if err != nil {
		t.Fatal(err)
	}
	if tile.Subteams == nil || len(tile.Subteams) != 0 || tile.Projects == nil || len(tile.Projects) != 0 {
		t.Errorf("tile breakdown = %+v, want subteams [] and projects []", tile)
	}
}

func TestDoraBreakdown_FailOpenPerTile(t *testing.T) {
	s, f, _ := setup(t)
	f.SetDoraProjects(mock.PathAlpha, doraProjects())
	f.SetError(mock.MethodDoraDaily, mock.PathAlphaTeam1, errors.New("boom"))
	got, err := s.DoraBreakdown(ctx, mock.PathAlpha, 3, false)
	if err != nil {
		t.Fatalf("a failed tile read must not fail the breakdown: %v", err)
	}
	if len(got.Subteams) != 1 || got.Subteams[0].Metrics != nil || got.Subteams[0].Error == nil || *got.Subteams[0].Error != "boom" {
		t.Errorf("subteams = %+v, want team-1 with error \"boom\" and null metrics", got.Subteams)
	}
	if len(got.Projects) != 2 {
		t.Errorf("projects = %+v, want both", got.Projects)
	}

	f.SetError(mock.MethodDoraDaily, mock.PathAlphaTeam1, nil)
	f.SetDoraUnavailable(mock.PathAlphaTeam1)
	got, _ = s.DoraBreakdown(ctx, mock.PathAlpha, 6, false)
	empty := dora.Unavailable(range6Start, rangeEnd).Summary.DoraMetrics
	if len(got.Subteams) != 1 || got.Subteams[0].Error != nil || !reflect.DeepEqual(got.Subteams[0].Metrics, &empty) {
		t.Errorf("unavailable tile = %+v, want null values, no error", got.Subteams)
	}

	s, f, _ = setup(t)
	f.SetError(mock.MethodDoraProjects, mock.PathAlpha, errors.New("projects failed"))
	for i := 0; i < 2; i++ {
		if _, err := s.DoraBreakdown(ctx, mock.PathAlpha, 3, false); err == nil || err.Error() != "projects failed" {
			t.Errorf("projects read error = %v, want verbatim", err)
		}
	}
	if n := f.Calls(mock.MethodDoraProjects, mock.PathAlpha); n != 2 {
		t.Errorf("failed projects read remembered: calls = %d, want 2", n)
	}
}

// A failed group list only loses the sub-teams (fail open); the projects are still served.
func TestDoraBreakdown_GroupListFailureLosesOnlySubteams(t *testing.T) {
	s, f, _ := setup(t)
	f.SetDoraProjects(mock.PathAlpha, doraProjects())
	f.SetError(mock.MethodDescendantGroups, mock.FixtureRoot, errors.New("401 Unauthorized"))
	got, err := s.DoraBreakdown(ctx, mock.PathAlpha, 3, false)
	if err != nil || got.Subteams == nil || len(got.Subteams) != 0 || len(got.Projects) != 2 {
		t.Errorf("breakdown = %+v, %v; want subteams [], both projects, no error", got, err)
	}
}

// E.6: the projects cover the range, or its last 180 days when it is longer; the sub-teams always
// cover the whole range.
func TestDoraBreakdown_ProjectsPeriod(t *testing.T) {
	s, f, _ := setup(t)
	for _, months := range []int{6, 12} {
		got, err := s.DoraBreakdown(ctx, mock.PathAlpha, months, false)
		if err != nil {
			t.Fatal(err)
		}
		if got.Period != (api.DoraRange{Start: "2026-04-05", End: "2026-10-01"}) {
			t.Errorf("months %d: period = %+v, want the last 180 days 2026-04-05 → 2026-10-01", months, got.Period)
		}
		checkRange(t, f, mock.MethodDoraProjects, mock.PathAlpha, last180, rangeEnd, []string{"PRODUCTION"})
	}
	checkRange(t, f, mock.MethodDoraDaily, mock.PathAlphaTeam1, time.Date(2025, 10, 1, 0, 0, 0, 0, time.UTC), rangeEnd, []string{"PRODUCTION"})
}

// refresh=1 forces the route's DORA reads (projects and the sub-teams' DAILY reads), never the group list.
func TestDoraBreakdown_Refresh(t *testing.T) {
	s, f, _ := setup(t)
	for i := 0; i < 2; i++ {
		if _, err := s.DoraBreakdown(ctx, mock.PathAlpha, 3, false); err != nil {
			t.Fatal(err)
		}
	}
	descendants := f.Calls(mock.MethodDescendantGroups, mock.FixtureRoot)
	if p, d := f.Calls(mock.MethodDoraProjects, mock.PathAlpha), f.Calls(mock.MethodDoraDaily, mock.PathAlphaTeam1); p != 1 || d != 1 {
		t.Errorf("plain reads: DoraProjects %d, DoraDaily(team-1) %d; want 1 and 1", p, d)
	}
	if _, err := s.DoraBreakdown(ctx, mock.PathAlpha, 3, true); err != nil {
		t.Fatal(err)
	}
	if p, d := f.Calls(mock.MethodDoraProjects, mock.PathAlpha), f.Calls(mock.MethodDoraDaily, mock.PathAlphaTeam1); p != 2 || d != 2 {
		t.Errorf("refresh: DoraProjects %d, DoraDaily(team-1) %d; want 2 and 2", p, d)
	}
	if got := f.Calls(mock.MethodDescendantGroups, mock.FixtureRoot); got != descendants {
		t.Errorf("refresh re-read the group list (%d → %d)", descendants, got)
	}
}

// E.6: incidents created or closed since the range start, openSeconds, newest first.
func TestDoraIncidents(t *testing.T) {
	s, f, _ := setup(t)
	incident := func(iid, created, closed string) gitlab.Incident {
		in := gitlab.Incident{ID: "gid://gitlab/Issue/" + iid, IID: iid, Title: "Incident " + iid,
			WebURL: "https://gitlab.example.com/-/issues/" + iid, Severity: "CRITICAL", CreatedAt: created}
		if closed != "" {
			in.ClosedAt = ps(closed)
		}
		return in
	}
	f.SetIncidents(mock.PathAlpha, []gitlab.Incident{
		incident("1", "2026-08-01T12:00:00Z", "2026-08-02T12:00:00Z"), // open 1 day
		incident("2", "2026-09-20T08:00:00Z", "2026-09-20T10:30:00Z"), // open 2.5 h
		incident("3", "2026-06-20T00:00:00Z", "2026-07-02T00:00:00Z"), // created before the range, closed in it
		incident("4", "2026-09-25T00:00:00Z", ""),                     // still open
		incident("5", "2026-05-01T00:00:00Z", "2026-05-03T00:00:00Z"), // before the range: not read
		incident("6", "2026-03-10T00:00:00Z", ""),                     // opened before the range, still open
	})
	got, err := s.DoraIncidents(ctx, mock.PathAlpha, 3, false)
	if err != nil {
		t.Fatal(err)
	}
	if since := f.LastIncidentsSince(mock.PathAlpha); !since.Equal(range3Start) {
		t.Errorf("incidents read since %v, want the range start %v", since, range3Start)
	}
	type row struct {
		iid    string
		closed any
		open   any
	}
	var rows []row
	for _, in := range got.Incidents {
		r := row{iid: in.IID}
		if in.ClosedAt != nil {
			r.closed = *in.ClosedAt
		}
		if in.OpenSeconds != nil {
			r.open = *in.OpenSeconds
		}
		rows = append(rows, r)
	}
	want := []row{
		{"4", nil, nil},
		{"2", "2026-09-20T10:30:00Z", 9000.0},
		{"1", "2026-08-02T12:00:00Z", 86400.0},
		{"3", "2026-07-02T00:00:00Z", 1036800.0},
		{"6", nil, nil},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("incidents = %v, want %v (createdAt newest first)", rows, want)
	}
	if first := got.Incidents[0]; first.Title != "Incident 4" || first.WebURL != "https://gitlab.example.com/-/issues/4" ||
		first.Severity != "CRITICAL" || first.CreatedAt != "2026-09-25T00:00:00Z" {
		t.Errorf("fields = %+v", first)
	}

	// Cached; refresh forces it; never the group list.
	if _, err := s.DoraIncidents(ctx, mock.PathAlpha, 3, false); err != nil {
		t.Fatal(err)
	}
	if n := f.Calls(mock.MethodIncidents, mock.PathAlpha); n != 1 {
		t.Errorf("plain re-read: Incidents calls = %d, want 1", n)
	}
	if _, err := s.DoraIncidents(ctx, mock.PathAlpha, 3, true); err != nil {
		t.Fatal(err)
	}
	if n := f.Calls(mock.MethodIncidents, mock.PathAlpha); n != 2 {
		t.Errorf("refresh: Incidents calls = %d, want 2", n)
	}
	if n := f.TotalCalls(mock.MethodDescendantGroups); n != 0 {
		t.Errorf("incidents read the group list %d times", n)
	}

	f.SetIncidents(mock.PathAlphaTeam1, nil)
	if none, err := s.DoraIncidents(ctx, mock.PathAlphaTeam1, 3, false); err != nil || none.Incidents == nil || len(none.Incidents) != 0 {
		t.Errorf("no incident: %#v, %v; want [] (not null)", none, err)
	}
	if _, err := s.DoraIncidents(ctx, mock.PathDelta, 3, false); err == nil || err.Error() != mock.DeltaError {
		t.Errorf("delta err = %v, want verbatim", err)
	}
}

// E.8 /api/dora/teams: teams as Amendment C (each card then its tiles), each failed read in its error.
func TestDoraTeams(t *testing.T) {
	s, f, _ := setup(t)
	f.SetDora(mock.PathAlpha, doraDays())
	f.SetDoraUnavailable(mock.PathBeta)
	got, err := s.DoraTeams(ctx, 3, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Range != (api.DoraRange{Start: "2026-07-01", End: "2026-10-01"}) || !reflect.DeepEqual(got.Tiers, []string{"PRODUCTION"}) {
		t.Errorf("range %+v tiers %v", got.Range, got.Tiers)
	}
	var order []string
	byPath := map[string]api.DoraTeam{}
	for _, team := range got.Teams {
		order = append(order, team.FullPath)
		byPath[team.FullPath] = team
	}
	wantOrder := []string{mock.PathAlpha, mock.PathAlphaTeam1, mock.PathBeta, mock.PathBetaX, mock.PathDelta}
	if !reflect.DeepEqual(order, wantOrder) {
		t.Fatalf("teams = %v, want %v", order, wantOrder)
	}
	alphaSummary := dora.Build(doraDays(), range3Start, rangeEnd).Summary.DoraMetrics
	if alpha := byPath[mock.PathAlpha]; alpha.Name != "Alpha Release Train" || !alpha.Available || alpha.Error != nil ||
		!reflect.DeepEqual(alpha.Summary, &alphaSummary) {
		t.Errorf("alpha = %+v, want available with its summary", alpha)
	}
	empty := dora.Unavailable(range3Start, rangeEnd).Summary.DoraMetrics
	if beta := byPath[mock.PathBeta]; beta.Available || beta.Error != nil || !reflect.DeepEqual(beta.Summary, &empty) {
		t.Errorf("beta = %+v, want unavailable: null values, no error", beta)
	}
	if delta := byPath[mock.PathDelta]; delta.Available || delta.Summary != nil || delta.Error == nil || *delta.Error != mock.DeltaError {
		t.Errorf("delta = %+v, want its error verbatim and a null summary", delta)
	}

	// Same cache as /api/dora; refresh forces the DORA reads, never the group list.
	if _, err := s.Dora(ctx, mock.PathAlpha, 3, false); err != nil {
		t.Fatal(err)
	}
	descendants := f.Calls(mock.MethodDescendantGroups, mock.FixtureRoot)
	if _, err := s.DoraTeams(ctx, 3, false); err != nil {
		t.Fatal(err)
	}
	if n := f.Calls(mock.MethodDoraDaily, mock.PathAlpha); n != 1 {
		t.Errorf("plain reads: DoraDaily(alpha) = %d, want 1", n)
	}
	if _, err := s.DoraTeams(ctx, 3, true); err != nil {
		t.Fatal(err)
	}
	if n := f.Calls(mock.MethodDoraDaily, mock.PathAlpha); n != 2 {
		t.Errorf("refresh: DoraDaily(alpha) = %d, want 2", n)
	}
	if n := f.Calls(mock.MethodDescendantGroups, mock.FixtureRoot); n != descendants {
		t.Errorf("refresh re-read the group list (%d → %d)", descendants, n)
	}
}

func TestDoraTeams_GroupsErrorAndEmptyEstate(t *testing.T) {
	f := mock.NewFake()
	const msg = "401 Unauthorized"
	f.SetError(mock.MethodDescendantGroups, "org/delivery", errors.New(msg))
	if _, err := service.New(f, service.Options{RootGroup: "org/delivery"}).DoraTeams(ctx, 6, false); err == nil || err.Error() != msg {
		t.Errorf("err = %v, want verbatim %q", err, msg)
	}
	got, err := service.New(mock.NewFake(), service.Options{RootGroup: "org/empty"}).DoraTeams(ctx, 6, false)
	if err != nil || got.Teams == nil || len(got.Teams) != 0 || got.Tiers == nil {
		t.Errorf("empty estate = %#v, %v; want teams [] and tiers set", got, err)
	}
}

// The mock-mode fixture (GITLAB_MOCK=1) carries DORA data: see the builder brief.
func TestDora_FixtureEstate(t *testing.T) {
	s, _, _ := setup(t)
	alpha, err := s.Dora(ctx, mock.PathAlpha, 6, false)
	if err != nil || !alpha.Available || alpha.Summary.Deployments == 0 || alpha.Summary.Incidents == 0 || len(alpha.Monthly) != 7 {
		t.Errorf("alpha = available %v, %v deployments, %v incidents, %d months, err %v",
			alpha.Available, alpha.Summary.Deployments, alpha.Summary.Incidents, len(alpha.Monthly), err)
	}
	if beta, err := s.Dora(ctx, mock.PathBeta, 6, false); err != nil || beta.Available {
		t.Errorf("beta must be unavailable (dora: null), got available %v, err %v", beta.Available, err)
	}
	bd, err := s.DoraBreakdown(ctx, mock.PathAlpha, 6, false)
	if err != nil || len(bd.Projects) == 0 || len(bd.Subteams) != 1 || bd.Subteams[0].Metrics == nil {
		t.Errorf("alpha breakdown = %+v, %v; want projects and team-1 with metrics", bd, err)
	}
	in, err := s.DoraIncidents(ctx, mock.PathAlpha, 6, false)
	var open, closed int
	for _, i := range in.Incidents {
		if i.ClosedAt == nil {
			open++
		} else {
			closed++
		}
	}
	if err != nil || open == 0 || closed == 0 {
		t.Errorf("alpha incidents: %d open, %d closed, err %v; want both kinds", open, closed, err)
	}
	start, _ := dora.Range(today.Add(9*time.Hour), 6)
	var openBefore int
	for _, i := range in.Incidents {
		if c, _ := time.Parse(time.RFC3339, i.CreatedAt); i.ClosedAt == nil && c.Before(start) {
			openBefore++
		}
	}
	if openBefore == 0 {
		t.Errorf("alpha incidents: none opened before the range and still open, want one (E.6 state: opened)")
	}
	if none, err := s.DoraIncidents(ctx, mock.PathAlphaTeam1, 6, false); err != nil || len(none.Incidents) != 0 {
		t.Errorf("team-1 must have no incident, got %d, %v", len(none.Incidents), err)
	}
}

// Amendment F: the leaf teams (tiles, a card without tiles itself) over the 6-month range, the
// cards' reads never counted.
func TestDoraPace(t *testing.T) {
	s, f, _ := setup(t)
	f.SetDora(mock.PathAlphaTeam1, doraDays())
	got, err := s.DoraPace(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Range != (api.DoraRange{Start: "2026-04-01", End: "2026-10-01"}) || !reflect.DeepEqual(got.Tiers, []string{"PRODUCTION"}) {
		t.Errorf("range %+v tiers %v", got.Range, got.Tiers)
	}
	var order []string
	byPath := map[string]api.DoraPaceTeam{}
	for _, team := range got.Teams {
		order = append(order, team.FullPath)
		byPath[team.FullPath] = team
	}
	if want := []string{mock.PathAlphaTeam1, mock.PathBetaX, mock.PathDelta}; !reflect.DeepEqual(order, want) {
		t.Fatalf("teams = %v, want the leaves %v", order, want)
	}
	if got.TeamsTotal != 3 || got.TeamsCounted != 2 {
		t.Errorf("teams %d of %d, want 2 of 3 (delta fails)", got.TeamsCounted, got.TeamsTotal)
	}
	if delta := byPath[mock.PathDelta]; delta.Error == nil || *delta.Error != mock.DeltaError || delta.Available || delta.Current != nil {
		t.Errorf("delta = %+v, want its error verbatim and no pace", delta)
	}

	team1, _ := s.Dora(ctx, mock.PathAlphaTeam1, 6, false)
	betaX, _ := s.Dora(ctx, mock.PathBetaX, 6, false)
	want := dora.Pace([][]api.DoraBucket{team1.Weekly, betaX.Weekly})
	if !reflect.DeepEqual(got.Weeks, want.Weeks) || !reflect.DeepEqual(got.Current, want.Current) ||
		!reflect.DeepEqual(got.Baseline, want.Baseline) || !reflect.DeepEqual(got.Trend, want.Trend) {
		t.Errorf("pace = %+v, want %+v", got, want)
	}
	cur, base, _, trend := dora.TeamPace(team1.Weekly)
	if one := byPath[mock.PathAlphaTeam1]; !one.Available || !reflect.DeepEqual(one.Current, cur) || !reflect.DeepEqual(one.Baseline, base) || !reflect.DeepEqual(one.Trend, trend) {
		t.Errorf("team-1 = %+v, want its own pace", one)
	}
	if n := f.Calls(mock.MethodDoraDaily, mock.PathAlpha); n != 0 {
		t.Errorf("DoraDaily(alpha) = %d, want 0: a card with tiles is not read", n)
	}

	// F.5: the other metrics of both teams' days together, and each team's own.
	betaXDays, _, err := f.DoraDaily(ctx, mock.PathBetaX, range6Start, rangeEnd, []string{"PRODUCTION"})
	if err != nil {
		t.Fatal(err)
	}
	lead, restore, cfr := dora.PaceMetrics(append(doraDays(), betaXDays...), got.Current, got.Baseline)
	if !reflect.DeepEqual(got.LeadTime, lead) || !reflect.DeepEqual(got.TimeToRestore, restore) || !reflect.DeepEqual(got.ChangeFailureRate, cfr) {
		t.Errorf("metrics = %+v %+v %+v, want %+v %+v %+v", got.LeadTime, got.TimeToRestore, got.ChangeFailureRate, lead, restore, cfr)
	}
	teamLead, _, _ := dora.PaceMetrics(doraDays(), got.Current, got.Baseline)
	if one := byPath[mock.PathAlphaTeam1]; !reflect.DeepEqual(one.LeadTime, teamLead) {
		t.Errorf("team-1 lead time = %+v, want %+v", one.LeadTime, teamLead)
	}
	if delta := byPath[mock.PathDelta]; delta.LeadTime != (api.DoraPaceMetric{}) {
		t.Errorf("delta lead time = %+v, want empty", delta.LeadTime)
	}

	// An unavailable leaf is listed, not counted.
	f.SetDoraUnavailable(mock.PathBetaX)
	got, err = s.DoraPace(ctx, true)
	if err != nil || got.TeamsCounted != 1 || byPathOf(got)[mock.PathBetaX].Available || byPathOf(got)[mock.PathBetaX].Error != nil {
		t.Errorf("beta-x unavailable: %+v, %v; want 1 team counted, beta-x listed without error", got, err)
	}
}

func byPathOf(p api.DoraPace) map[string]api.DoraPaceTeam {
	out := map[string]api.DoraPaceTeam{}
	for _, team := range p.Teams {
		out[team.FullPath] = team
	}
	return out
}

func TestDoraPace_GroupsErrorAndEmptyEstate(t *testing.T) {
	f := mock.NewFake()
	const msg = "401 Unauthorized"
	f.SetError(mock.MethodDescendantGroups, "org/delivery", errors.New(msg))
	if _, err := service.New(f, service.Options{RootGroup: "org/delivery"}).DoraPace(ctx, false); err == nil || err.Error() != msg {
		t.Errorf("err = %v, want verbatim %q", err, msg)
	}
	got, err := service.New(mock.NewFake(), service.Options{RootGroup: "org/empty"}).DoraPace(ctx, false)
	if err != nil || got.Teams == nil || len(got.Teams) != 0 || got.Weeks == nil || got.Tiers == nil || got.Trend != nil {
		t.Errorf("empty estate = %#v, %v; want teams [], weeks [] and tiers set", got, err)
	}
}
