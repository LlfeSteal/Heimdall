package api_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"heimdall/internal/api"
	"heimdall/internal/gitlab"
	"heimdall/internal/mock"
	"heimdall/internal/service"
)

// SPEC Amendment E.8 over HTTP. The service clock is 2026-10-01 09:00 UTC (see the range table in
// service/dora_test.go).

const gitlabURL = "https://gitlab.example.com"

func newDoraHarness(t *testing.T, f *mock.Fake, root string) *harness {
	t.Helper()
	now := func() time.Time { return today.Add(9 * time.Hour) }
	svc := service.New(f, service.Options{RootGroup: root, Now: now})
	r := api.NewRouter(api.AppConfig{GroupTerm: "ART", RootGroup: root, GitLabURL: gitlabURL}, svc)
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return &harness{srv: srv, fake: f}
}

func fptr(v float64) *float64 { return &v }

func metricKeys(t *testing.T, what string, m map[string]any) {
	t.Helper()
	for _, k := range []string{"deploymentFrequency", "leadTimeForChanges", "timeToRestoreService", "changeFailureRate"} {
		v, ok := m[k].(map[string]any)
		if !ok {
			t.Errorf("%s.%s = %v, want { value, level }", what, k, m[k])
			continue
		}
		wantKeys(t, what+"."+k, v, "value", "level")
	}
}

func TestConfig_GitLabURL(t *testing.T) {
	h := newDoraHarness(t, mock.Fixture(today), mock.FixtureRoot)
	m := decode[map[string]any](t, h.getOK(t, "/api/config"))
	wantKeys(t, "config", m, "groupTerm", "rootGroup", "gitlabUrl")
	if m["gitlabUrl"] != gitlabURL {
		t.Errorf("gitlabUrl = %v, want %q", m["gitlabUrl"], gitlabURL)
	}
}

func TestDoraRoute_Contract(t *testing.T) {
	f := mock.Fixture(today)
	f.SetDora(mock.PathAlphaTeam1, []gitlab.DoraDay{
		{Date: "2026-09-01", DoraMetrics: gitlab.DoraMetrics{DeploymentFrequency: fptr(40), LeadTimeForChanges: fptr(3600), ChangeFailureRate: fptr(0.05)}},
	})
	h := newDoraHarness(t, f, mock.FixtureRoot)
	m := decode[map[string]any](t, h.getOK(t, "/api/dora?group="+mock.PathAlphaTeam1))
	wantKeys(t, "dora", m, "available", "tiers", "range", "summary", "change", "monthly", "weekly")
	if m["available"] != true || !reflect.DeepEqual(m["tiers"], []any{"PRODUCTION"}) {
		t.Errorf("available %v tiers %v", m["available"], m["tiers"])
	}
	// months missing → 6.
	if r, _ := m["range"].(map[string]any); r["start"] != "2026-04-01" || r["end"] != "2026-10-01" {
		t.Errorf("range = %v, want 2026-04-01 → 2026-10-01 (6 months)", m["range"])
	}
	summary, _ := m["summary"].(map[string]any)
	wantKeys(t, "summary", summary, "deploymentFrequency", "leadTimeForChanges", "timeToRestoreService", "changeFailureRate", "deployments", "incidents")
	metricKeys(t, "summary", summary)
	if summary["deployments"] != 40.0 || summary["incidents"] != 2.0 {
		t.Errorf("deployments/incidents = %v/%v, want 40/2", summary["deployments"], summary["incidents"])
	}
	lt, _ := summary["leadTimeForChanges"].(map[string]any)
	if lt["value"] != 3600.0 || lt["level"] != "elite" {
		t.Errorf("leadTimeForChanges = %v, want { value: 3600, level: \"elite\" }", lt)
	}
	ttrs, _ := summary["timeToRestoreService"].(map[string]any)
	if ttrs["value"] != nil || ttrs["level"] != nil {
		t.Errorf("timeToRestoreService = %v, want { value: null, level: null }", ttrs)
	}
	change, _ := m["change"].(map[string]any)
	wantKeys(t, "change", change, "deploymentFrequency", "leadTimeForChanges", "timeToRestoreService", "changeFailureRate")

	monthly, _ := m["monthly"].([]any)
	weekly, _ := m["weekly"].([]any)
	if len(monthly) != 7 || len(weekly) == 0 {
		t.Fatalf("monthly %d weekly %d, want 7 months (April → October) and some weeks", len(monthly), len(weekly))
	}
	for i, b := range append(append([]any{}, monthly...), weekly...) {
		bm, _ := b.(map[string]any)
		wantKeys(t, "bucket", bm, "start", "end", "partial", "deployments", "incidents",
			"deploymentFrequency", "leadTimeForChanges", "timeToRestoreService", "changeFailureRate")
		if i == 0 && (bm["start"] != "2026-04-01" || bm["end"] != "2026-04-30" || bm["partial"] != false) {
			t.Errorf("first month = %v", bm)
		}
	}
	if last, _ := monthly[6].(map[string]any); last["start"] != "2026-10-01" || last["partial"] != true {
		t.Errorf("current month = %v, want partial (month to date)", last)
	}
}

func TestDoraRoute_Months(t *testing.T) {
	f := mock.Fixture(today)
	f.SetDora(mock.PathAlpha, nil) // available, no row
	h := newDoraHarness(t, f, mock.FixtureRoot)
	for months, want := range map[string][2]any{"3": {"2026-07-01", 4}, "6": {"2026-04-01", 7}, "12": {"2025-10-01", 13}, "": {"2026-04-01", 7}} {
		m := decode[map[string]any](t, h.getOK(t, "/api/dora?group="+mock.PathAlpha+"&months="+months))
		r, _ := m["range"].(map[string]any)
		monthly, _ := m["monthly"].([]any)
		if r["start"] != want[0] || len(monthly) != want[1] {
			t.Errorf("months=%q: start %v, %d months; want %v, %v", months, r["start"], len(monthly), want[0], want[1])
		}
	}
}

func TestDoraRoutes_BadRequests(t *testing.T) {
	h := newDoraHarness(t, mock.Fixture(today), mock.FixtureRoot)
	check := func(path string) {
		t.Helper()
		code, body, _ := h.get(t, path)
		if code != http.StatusBadRequest {
			t.Errorf("GET %s → %d %s, want 400", path, code, body)
			return
		}
		var e api.ErrorBody
		if json.Unmarshal([]byte(body), &e) != nil || e.Error == "" {
			t.Errorf("GET %s body = %s, want { error }", path, body)
		}
	}
	for _, route := range []string{"/api/dora", "/api/dora/breakdown", "/api/dora/incidents"} {
		check(route)
		check(route + "?months=6")
		check(route + "?group=")
		for _, bad := range []string{"4", "abc", "0", "-6", "24", "6.0"} {
			check(route + "?group=" + mock.PathAlpha + "&months=" + bad)
		}
	}
	for _, bad := range []string{"4", "abc", "0", "-6", "24", "6.0"} {
		check("/api/dora/teams?months=" + bad)
	}
	for _, m := range []string{mock.MethodDoraDaily, mock.MethodDoraProjects, mock.MethodIncidents, mock.MethodDescendantGroups} {
		if n := h.fake.TotalCalls(m); n != 0 {
			t.Errorf("a rejected request read GitLab (%s: %d calls)", m, n)
		}
	}
}

func TestDoraRoutes_ErrorVerbatim(t *testing.T) {
	h := newDoraHarness(t, mock.Fixture(today), mock.FixtureRoot)
	want, _ := json.Marshal(api.ErrorBody{Error: mock.DeltaError})
	for _, p := range []string{"/api/dora", "/api/dora/breakdown", "/api/dora/incidents"} {
		code, body, _ := h.get(t, p+"?group="+mock.PathDelta)
		if code != http.StatusBadGateway || body != string(want) {
			t.Errorf("GET %s (delta) → %d %s, want 502 %s", p, code, body, want)
		}
	}

	f := mock.Fixture(today)
	const msg = "401 Unauthorized"
	f.SetError(mock.MethodDescendantGroups, mock.FixtureRoot, errors.New(msg))
	h = newDoraHarness(t, f, mock.FixtureRoot)
	want, _ = json.Marshal(api.ErrorBody{Error: msg})
	if code, body, _ := h.get(t, "/api/dora/teams"); code != http.StatusBadGateway || body != string(want) {
		t.Errorf("GET /api/dora/teams (group list fails) → %d %s, want 502 %s", code, body, want)
	}
}

func TestDoraRoute_UnavailableListsAreArrays(t *testing.T) {
	f := mock.Fixture(today)
	f.SetDoraUnavailable(mock.PathAlpha)
	h := newDoraHarness(t, f, mock.FixtureRoot)
	body := h.getOK(t, "/api/dora?group="+mock.PathAlpha+"&months=3")
	for _, want := range []string{`"available":false`, `"monthly":[]`, `"weekly":[]`} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %s: %s", want, body)
		}
	}
	m := decode[map[string]any](t, body)
	summary, _ := m["summary"].(map[string]any)
	metricKeys(t, "summary", summary)
	for _, k := range []string{"deploymentFrequency", "leadTimeForChanges", "timeToRestoreService", "changeFailureRate"} {
		if v, _ := summary[k].(map[string]any); v["value"] != nil || v["level"] != nil {
			t.Errorf("summary.%s = %v, want null value and level", k, v)
		}
		if change, _ := m["change"].(map[string]any); change[k] != nil {
			t.Errorf("change.%s = %v, want null", k, change[k])
		}
	}
	if r, _ := m["range"].(map[string]any); r["start"] != "2026-07-01" || r["end"] != "2026-10-01" {
		t.Errorf("range = %v", m["range"])
	}
}

func TestDoraRoute_Refresh(t *testing.T) {
	h := newDoraHarness(t, mock.Fixture(today), mock.FixtureRoot)
	path := "/api/dora?group=" + mock.PathAlpha
	h.getOK(t, path)
	h.getOK(t, path+"&refresh=0")
	if n := h.fake.Calls(mock.MethodDoraDaily, mock.PathAlpha); n != 1 {
		t.Errorf("plain reads: DoraDaily calls = %d, want 1", n)
	}
	h.getOK(t, path+"&refresh=1")
	if n := h.fake.Calls(mock.MethodDoraDaily, mock.PathAlpha); n != 2 {
		t.Errorf("refresh=1: DoraDaily calls = %d, want 2", n)
	}
	if n := h.fake.TotalCalls(mock.MethodDescendantGroups); n != 0 {
		t.Errorf("/api/dora read the group list (%d calls)", n)
	}
}

func TestDoraBreakdownRoute_Contract(t *testing.T) {
	f := mock.Fixture(today)
	f.SetDoraProjects(mock.PathAlpha, []gitlab.DoraProject{
		{FullPath: mock.PathAlpha + "/api", Name: "API", WebURL: gitlabURL + "/" + mock.PathAlpha + "/api",
			Metrics: gitlab.DoraMetrics{DeploymentFrequency: fptr(2)}},
	})
	f.SetDoraProjects(mock.PathAlphaTeam1, nil)
	h := newDoraHarness(t, f, mock.FixtureRoot)

	m := decode[map[string]any](t, h.getOK(t, "/api/dora/breakdown?group="+mock.PathAlpha+"&months=3"))
	wantKeys(t, "breakdown", m, "period", "subteams", "projects")
	if p, _ := m["period"].(map[string]any); p["start"] != "2026-07-01" || p["end"] != "2026-10-01" {
		t.Errorf("period = %v", m["period"])
	}
	subteams, _ := m["subteams"].([]any)
	if len(subteams) != 1 {
		t.Fatalf("subteams = %v, want team-1", m["subteams"])
	}
	st, _ := subteams[0].(map[string]any)
	wantKeys(t, "subteam", st, "fullPath", "name", "metrics", "error")
	if st["fullPath"] != mock.PathAlphaTeam1 || st["name"] != "Team One" || st["error"] != nil {
		t.Errorf("subteam = %v", st)
	}
	if sm, ok := st["metrics"].(map[string]any); ok {
		metricKeys(t, "subteam.metrics", sm)
	} else {
		t.Errorf("subteam metrics = %v, want an object", st["metrics"])
	}
	projects, _ := m["projects"].([]any)
	if len(projects) != 1 {
		t.Fatalf("projects = %v", m["projects"])
	}
	pr, _ := projects[0].(map[string]any)
	wantKeys(t, "project", pr, "fullPath", "name", "webUrl", "metrics")
	pm, _ := pr["metrics"].(map[string]any)
	metricKeys(t, "project.metrics", pm)
	if df, _ := pm["deploymentFrequency"].(map[string]any); df["value"] != 2.0 || df["level"] != "elite" {
		t.Errorf("project deploymentFrequency = %v, want { 2, elite }", df)
	}

	// Last 180 days when the range is longer.
	if p, _ := decode[map[string]any](t, h.getOK(t, "/api/dora/breakdown?group="+mock.PathAlpha))["period"].(map[string]any); p["start"] != "2026-04-05" || p["end"] != "2026-10-01" {
		t.Errorf("6 months: period = %v, want 2026-04-05 → 2026-10-01", p)
	}

	body := h.getOK(t, "/api/dora/breakdown?group="+mock.PathAlphaTeam1+"&months=3")
	if !strings.Contains(body, `"subteams":[]`) || !strings.Contains(body, `"projects":[]`) {
		t.Errorf("tile without projects: %s, want subteams [] and projects []", body)
	}
}

func TestDoraIncidentsRoute_Contract(t *testing.T) {
	f := mock.Fixture(today)
	closed := "2026-09-02T10:00:00Z"
	f.SetIncidents(mock.PathAlpha, []gitlab.Incident{
		{ID: "gid://gitlab/Issue/1", IID: "1", Title: "Outage", WebURL: gitlabURL + "/-/issues/1", Severity: "CRITICAL", CreatedAt: "2026-09-02T09:00:00Z", ClosedAt: &closed},
		{ID: "gid://gitlab/Issue/2", IID: "2", Title: "Slow", WebURL: gitlabURL + "/-/issues/2", Severity: "LOW", CreatedAt: "2026-09-10T09:00:00Z"},
	})
	f.SetIncidents(mock.PathAlphaTeam1, nil)
	h := newDoraHarness(t, f, mock.FixtureRoot)

	m := decode[map[string]any](t, h.getOK(t, "/api/dora/incidents?group="+mock.PathAlpha+"&months=3"))
	wantKeys(t, "incidents", m, "incidents")
	list, _ := m["incidents"].([]any)
	if len(list) != 2 {
		t.Fatalf("incidents = %v", m["incidents"])
	}
	newest, _ := list[0].(map[string]any)
	oldest, _ := list[1].(map[string]any)
	wantKeys(t, "incident", newest, "iid", "title", "webUrl", "severity", "createdAt", "closedAt", "openSeconds")
	if newest["iid"] != "2" || newest["closedAt"] != nil || newest["openSeconds"] != nil || newest["severity"] != "LOW" {
		t.Errorf("newest = %v, want #2 still open", newest)
	}
	if oldest["iid"] != "1" || oldest["closedAt"] != closed || oldest["openSeconds"] != 3600.0 {
		t.Errorf("oldest = %v, want #1 closed after 3600 s", oldest)
	}

	if body := h.getOK(t, "/api/dora/incidents?group="+mock.PathAlphaTeam1); body != `{"incidents":[]}` {
		t.Errorf("no incident: %s, want {\"incidents\":[]}", body)
	}
}

func TestDoraTeamsRoute_Contract(t *testing.T) {
	f := mock.Fixture(today)
	f.SetDora(mock.PathAlpha, nil) // available, no row
	f.SetDoraUnavailable(mock.PathBeta)
	h := newDoraHarness(t, f, mock.FixtureRoot)
	m := decode[map[string]any](t, h.getOK(t, "/api/dora/teams?months=3"))
	wantKeys(t, "teams body", m, "range", "tiers", "teams")
	if r, _ := m["range"].(map[string]any); r["start"] != "2026-07-01" || r["end"] != "2026-10-01" {
		t.Errorf("range = %v", m["range"])
	}
	teams, _ := m["teams"].([]any)
	var order []any
	for _, raw := range teams {
		team, _ := raw.(map[string]any)
		wantKeys(t, "team", team, "fullPath", "name", "available", "summary", "error")
		order = append(order, team["fullPath"])
		switch team["fullPath"] {
		case mock.PathDelta:
			if team["error"] != mock.DeltaError || team["summary"] != nil || team["available"] != false {
				t.Errorf("delta = %v, want its error, null summary", team)
			}
		case mock.PathBeta:
			if team["available"] != false || team["error"] != nil {
				t.Errorf("beta = %v, want unavailable without error", team)
			}
		case mock.PathAlpha:
			s, ok := team["summary"].(map[string]any)
			if !ok || team["available"] != true {
				t.Errorf("alpha = %v, want available with a summary", team)
			} else {
				wantKeys(t, "team summary", s, "deploymentFrequency", "leadTimeForChanges", "timeToRestoreService", "changeFailureRate")
			}
		}
	}
	want := []any{mock.PathAlpha, mock.PathAlphaTeam1, mock.PathBeta, mock.PathBetaX, mock.PathDelta}
	if !reflect.DeepEqual(order, want) {
		t.Errorf("teams = %v, want %v (each card, then its tiles)", order, want)
	}

	// months missing → 6.
	if r, _ := decode[map[string]any](t, h.getOK(t, "/api/dora/teams"))["range"].(map[string]any); r["start"] != "2026-04-01" {
		t.Errorf("default range = %v", r)
	}

	empty := newDoraHarness(t, mock.NewFake(), "org/empty")
	if body := empty.getOK(t, "/api/dora/teams"); !strings.Contains(body, `"teams":[]`) {
		t.Errorf("nothing offered: %s, want teams []", body)
	}
}

func TestDoraPaceRoute_Contract(t *testing.T) {
	h := newDoraHarness(t, mock.Fixture(today), mock.FixtureRoot)
	m := decode[map[string]any](t, h.getOK(t, "/api/dora/pace"))
	wantKeys(t, "pace body", m, "range", "tiers", "weeks", "current", "baseline", "change", "trend",
		"leadTime", "timeToRestore", "changeFailureRate", "teamsCounted", "teamsTotal", "teams")
	for _, k := range []string{"leadTime", "timeToRestore", "changeFailureRate"} {
		metric, _ := m[k].(map[string]any)
		wantKeys(t, k, metric, "current", "baseline", "change", "trend")
	}
	if r, _ := m["range"].(map[string]any); r["start"] != "2026-04-01" || r["end"] != "2026-10-01" {
		t.Errorf("range = %v", m["range"])
	}
	for _, w := range []string{"current", "baseline"} {
		window, _ := m[w].(map[string]any)
		wantKeys(t, w, window, "start", "end", "weeks", "perTeam", "total")
	}
	if weeks, _ := m["weeks"].([]any); len(weeks) != 16 {
		t.Errorf("weeks = %d, want 16", len(weeks))
	} else {
		wantKeys(t, "week", weeks[0].(map[string]any), "start", "end", "deployments", "perTeam")
	}
	teams, _ := m["teams"].([]any)
	if len(teams) != 3 || m["teamsTotal"] != 3.0 || m["teamsCounted"] != 2.0 {
		t.Errorf("teams = %d, %v of %v; want 3 leaves, 2 counted", len(teams), m["teamsCounted"], m["teamsTotal"])
	}
	for _, raw := range teams {
		wantKeys(t, "team", raw.(map[string]any), "fullPath", "name", "available", "current", "baseline", "change", "trend",
			"leadTime", "timeToRestore", "changeFailureRate", "error")
	}

	empty := newDoraHarness(t, mock.NewFake(), "org/empty")
	if body := empty.getOK(t, "/api/dora/pace"); !strings.Contains(body, `"teams":[]`) || !strings.Contains(body, `"weeks":[]`) {
		t.Errorf("nothing offered: %s, want teams [] and weeks []", body)
	}
}

func TestFlowRoute_Contract(t *testing.T) {
	h := newDoraHarness(t, mock.Fixture(today), mock.FixtureRoot)
	m := decode[map[string]any](t, h.getOK(t, "/api/flow"))
	wantKeys(t, "flow body", m, "range", "labels", "weeks", "current", "baseline", "features", "defects", "teams")
	if r, _ := m["range"].(map[string]any); r["start"] != "2026-06-08" || r["end"] != "2026-09-27" {
		t.Errorf("range = %v", m["range"])
	}
	labels, _ := m["labels"].(map[string]any)
	wantKeys(t, "labels", labels, "features", "defects")
	for _, w := range []string{"current", "baseline"} {
		window, _ := m[w].(map[string]any)
		wantKeys(t, w, window, "start", "end", "weeks")
	}
	for _, kind := range []string{"features", "defects"} {
		figures, _ := m[kind].(map[string]any)
		wantKeys(t, kind, figures, "opened", "closed")
		for _, dir := range []string{"opened", "closed"} {
			metric, _ := figures[dir].(map[string]any)
			wantKeys(t, kind+"."+dir, metric, "current", "baseline", "change", "trend")
		}
	}
	if weeks, _ := m["weeks"].([]any); len(weeks) != 16 {
		t.Errorf("weeks = %d, want 16", len(weeks))
	} else {
		week := weeks[0].(map[string]any)
		wantKeys(t, "week", week, "start", "end", "features", "defects")
		wantKeys(t, "week.features", week["features"].(map[string]any), "opened", "closed")
	}
	teams, _ := m["teams"].([]any)
	if len(teams) != 5 {
		t.Errorf("teams = %d, want the 5 offered groups", len(teams))
	}
	for _, raw := range teams {
		wantKeys(t, "team", raw.(map[string]any), "fullPath", "name", "features", "defects")
	}

	empty := newDoraHarness(t, mock.NewFake(), "org/empty")
	if body := empty.getOK(t, "/api/flow"); !strings.Contains(body, `"teams":[]`) {
		t.Errorf("nothing offered: %s, want teams []", body)
	}

	f := mock.Fixture(today)
	f.SetError(mock.MethodFlowIssues, mock.FixtureRoot, errors.New("GitLab is down"))
	failing := newDoraHarness(t, f, mock.FixtureRoot)
	resp, err := http.Get(failing.srv.URL + "/api/flow?refresh=1")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body api.ErrorBody
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || resp.StatusCode != http.StatusBadGateway || body.Error != "GitLab is down" {
		t.Errorf("failed read = %d %+v %v, want 502 with the message verbatim", resp.StatusCode, body, err)
	}
}
