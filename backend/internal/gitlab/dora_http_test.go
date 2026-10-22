package gitlab_test

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"heimdall/internal/gitlab"
)

// SPEC Amendment E.1 / E.6: the DORA reads.

func day(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

func fp(v float64) *float64 { return &v }

func varStrings(r gqlRequest, name string) []string {
	raw, _ := r.Variables[name].([]any)
	out := []string{}
	for _, v := range raw {
		s, _ := v.(string)
		out = append(out, s)
	}
	return out
}

// ---------------------------------------------------------------- E.1 chunks

func TestDoraChunks(t *testing.T) {
	if gitlab.DoraMaxRangeDays != 180 {
		t.Errorf("DoraMaxRangeDays = %d, want 180", gitlab.DoraMaxRangeDays)
	}
	type c = [2]string
	for _, tc := range []struct {
		name       string
		start, end string
		want       []c
	}{
		{"one chunk", "2026-07-01", "2026-10-22", []c{{"2026-07-01", "2026-10-22"}}},
		{"exactly 180 days", "2026-04-26", "2026-10-22", []c{{"2026-04-26", "2026-10-22"}}},
		{"181 days: a single-day chunk", "2026-04-25", "2026-10-22", []c{{"2026-04-26", "2026-10-22"}, {"2026-04-25", "2026-04-25"}}},
		{"12 months, newest first from the range end", "2025-10-01", "2026-10-22", []c{
			{"2026-04-26", "2026-10-22"}, {"2025-10-28", "2026-04-25"}, {"2025-10-01", "2025-10-27"},
		}},
		{"a single day", "2026-10-22", "2026-10-22", []c{{"2026-10-22", "2026-10-22"}}},
		{"start after end", "2026-10-23", "2026-10-22", []c{}},
	} {
		got := []c{}
		for _, ch := range gitlab.DoraChunks(day(tc.start), day(tc.end)) {
			got = append(got, c{ch.Start.Format(time.DateOnly), ch.End.Format(time.DateOnly)})
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: DoraChunks = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// ---------------------------------------------------------------- DoraDaily

// doraRows answers a DAILY request with one row per requested day whose deploymentFrequency is the
// day of the month (so a test can tell the rows apart).
func doraRows(r gqlRequest) string {
	from, to := day(varString(r, "startDate")), day(varString(r, "endDate"))
	var rows []string
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		rows = append(rows, fmt.Sprintf(`{"date":%q,"deploymentFrequency":%d,"leadTimeForChanges":null,"timeToRestoreService":3600,"changeFailureRate":null}`,
			d.Format(time.DateOnly), d.Day()))
	}
	return `{"data":{"group":{"dora":{"metrics":[` + strings.Join(rows, ",") + `]}}}}`
}

func TestHTTPClient_DoraDaily_OneRequest(t *testing.T) {
	f, c := newServer(t, func(r gqlRequest) (int, string) {
		return 200, `{"data":{"group":{"dora":{"metrics":[
 {"date":"2026-10-21","deploymentFrequency":2,"leadTimeForChanges":5400.5,"timeToRestoreService":null,"changeFailureRate":0.5},
 {"date":"2026-10-20","deploymentFrequency":null,"leadTimeForChanges":null,"timeToRestoreService":120,"changeFailureRate":null}]}}}}`
	})
	days, available, err := c.DoraDaily(context.Background(), "org/team", day("2026-07-01"), day("2026-10-22"), []string{"PRODUCTION", "STAGING"})
	if err != nil || !available {
		t.Fatalf("DoraDaily = available %v, err %v", available, err)
	}
	want := []gitlab.DoraDay{ // oldest first
		{Date: "2026-10-20", DoraMetrics: gitlab.DoraMetrics{TimeToRestoreService: fp(120)}},
		{Date: "2026-10-21", DoraMetrics: gitlab.DoraMetrics{DeploymentFrequency: fp(2), LeadTimeForChanges: fp(5400.5), ChangeFailureRate: fp(0.5)}},
	}
	if !reflect.DeepEqual(days, want) {
		t.Errorf("days = %+v, want %+v", days, want)
	}
	rs := f.reqs()
	if len(rs) != 1 {
		t.Fatalf("%d requests, want 1 (114 days fit one chunk)", len(rs))
	}
	r := rs[0]
	if varString(r, "fullPath") != "org/team" || varString(r, "startDate") != "2026-07-01" || varString(r, "endDate") != "2026-10-22" ||
		varString(r, "interval") != "DAILY" || !reflect.DeepEqual(varStrings(r, "environmentTiers"), []string{"PRODUCTION", "STAGING"}) {
		t.Errorf("variables = %v", r.Variables)
	}
	for _, want := range []string{"group(fullPath: $fullPath)", "dora", "metrics(", "deploymentFrequency", "leadTimeForChanges", "timeToRestoreService", "changeFailureRate"} {
		if !strings.Contains(r.Query, want) {
			t.Errorf("query lacks %q:\n%s", want, r.Query)
		}
	}
}

// E.1: ≤ 180 days per request; a single-day chunk is read as the two-day range ending on it and the
// extra day is dropped.
func TestHTTPClient_DoraDaily_ChunksAndSingleDayRule(t *testing.T) {
	f, c := newServer(t, func(r gqlRequest) (int, string) { return 200, doraRows(r) })
	days, available, err := c.DoraDaily(context.Background(), "org/team", day("2026-04-25"), day("2026-10-22"), []string{"PRODUCTION"})
	if err != nil || !available {
		t.Fatalf("DoraDaily = available %v, err %v", available, err)
	}
	var ranges []string
	for _, r := range f.reqs() {
		ranges = append(ranges, varString(r, "startDate")+"→"+varString(r, "endDate"))
	}
	sort.Strings(ranges)
	if want := []string{"2026-04-24→2026-04-25", "2026-04-26→2026-10-22"}; !reflect.DeepEqual(ranges, want) {
		t.Errorf("requested ranges = %v, want %v", ranges, want)
	}
	if len(days) != 181 || days[0].Date != "2026-04-25" || days[180].Date != "2026-10-22" {
		t.Fatalf("got %d days (%s … %s), want the 181 days of the range, oldest first", len(days), days[0].Date, days[len(days)-1].Date)
	}
	for i := 1; i < len(days); i++ {
		if days[i].Date <= days[i-1].Date {
			t.Fatalf("days not strictly ascending at %d: %s after %s", i, days[i].Date, days[i-1].Date)
		}
	}
}

func TestHTTPClient_DoraDaily_TwelveMonthsThreeRequests(t *testing.T) {
	f, c := newServer(t, func(r gqlRequest) (int, string) { return 200, doraRows(r) })
	days, _, err := c.DoraDaily(context.Background(), "org/team", day("2025-10-01"), day("2026-10-22"), []string{"PRODUCTION"})
	if err != nil {
		t.Fatal(err)
	}
	var ranges []string
	for _, r := range f.reqs() {
		ranges = append(ranges, varString(r, "startDate")+"→"+varString(r, "endDate"))
	}
	sort.Strings(ranges)
	want := []string{"2025-10-01→2025-10-27", "2025-10-28→2026-04-25", "2026-04-26→2026-10-22"}
	if !reflect.DeepEqual(ranges, want) {
		t.Errorf("requested ranges = %v, want %v", ranges, want)
	}
	if len(days) != 387 {
		t.Errorf("got %d days, want 387", len(days))
	}
}

// E.1: all chunks are one logical read; any failed chunk fails it, GitLab's message verbatim.
func TestHTTPClient_DoraDaily_FailedChunkFailsTheRead(t *testing.T) {
	const msg = "You do not have permission to access dora metrics."
	_, c := newServer(t, func(r gqlRequest) (int, string) {
		if varString(r, "endDate") == "2026-04-25" {
			return 200, `{"errors":[{"message":"` + msg + `"}],"data":{"group":null}}`
		}
		return 200, doraRows(r)
	})
	days, _, err := c.DoraDaily(context.Background(), "org/team", day("2025-10-01"), day("2026-10-22"), []string{"PRODUCTION"})
	if err == nil || err.Error() != msg {
		t.Fatalf("err = %v, want verbatim %q", err, msg)
	}
	if len(days) != 0 {
		t.Errorf("a failed read returns no data, got %d days", len(days))
	}
}

// E.1: `dora: null` (licence or permission) — or no readable group — is a successful read with
// available = false.
func TestHTTPClient_DoraDaily_Unavailable(t *testing.T) {
	for name, body := range map[string]string{
		"dora null":  `{"data":{"group":{"dora":null}}}`,
		"group null": `{"data":{"group":null}}`,
	} {
		_, c := newServer(t, func(gqlRequest) (int, string) { return 200, body })
		days, available, err := c.DoraDaily(context.Background(), "org/team", day("2025-10-01"), day("2026-10-22"), []string{"PRODUCTION"})
		if err != nil || available || len(days) != 0 {
			t.Errorf("%s: DoraDaily = %d days, available %v, err %v; want none, false, nil", name, len(days), available, err)
		}
	}
}

// ---------------------------------------------------------------- DoraProjects

const projectsPage1 = `{"data":{"group":{"dora":{"projects":{"nodes":[
 {"fullPath":"org/team/api","name":"API","webUrl":"https://g/org/team/api",
  "dora":{"metrics":[{"deploymentFrequency":1.5,"leadTimeForChanges":7200,"timeToRestoreService":null,"changeFailureRate":0.1}]}}],
 "pageInfo":{"hasNextPage":true,"endCursor":"P1"}}}}}}`

const projectsPage2 = `{"data":{"group":{"dora":{"projects":{"nodes":[
 {"fullPath":"org/team/sub/web","name":"Web","webUrl":"https://g/org/team/sub/web","dora":{"metrics":[]}},
 {"fullPath":"org/team/docs","name":"Docs","webUrl":"https://g/org/team/docs","dora":null}],
 "pageInfo":{"hasNextPage":false,"endCursor":"P2"}}}}}}`

// E.6: group.dora.projects(includeSubgroups: true), every page, each project's ALL metrics.
func TestHTTPClient_DoraProjects(t *testing.T) {
	f, c := newServer(t, func(r gqlRequest) (int, string) {
		if varString(r, "after") == "P1" {
			return 200, projectsPage2
		}
		return 200, projectsPage1
	})
	got, err := c.DoraProjects(context.Background(), "org/team", day("2026-04-26"), day("2026-10-22"), []string{"PRODUCTION"})
	if err != nil {
		t.Fatal(err)
	}
	want := []gitlab.DoraProject{
		{FullPath: "org/team/api", Name: "API", WebURL: "https://g/org/team/api",
			Metrics: gitlab.DoraMetrics{DeploymentFrequency: fp(1.5), LeadTimeForChanges: fp(7200), ChangeFailureRate: fp(0.1)}},
		{FullPath: "org/team/sub/web", Name: "Web", WebURL: "https://g/org/team/sub/web"},
		{FullPath: "org/team/docs", Name: "Docs", WebURL: "https://g/org/team/docs"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("projects = %+v, want %+v", got, want)
	}
	rs := f.reqs()
	if len(rs) != 2 || rs[0].Variables["after"] != nil || varString(rs[1], "after") != "P1" {
		t.Fatalf("pagination: %d requests, after = %v / %v", len(rs), rs[0].Variables["after"], rs[len(rs)-1].Variables["after"])
	}
	for _, r := range rs {
		if varString(r, "fullPath") != "org/team" || varString(r, "startDate") != "2026-04-26" || varString(r, "endDate") != "2026-10-22" ||
			!reflect.DeepEqual(varStrings(r, "environmentTiers"), []string{"PRODUCTION"}) {
			t.Errorf("variables = %v", r.Variables)
		}
		for _, want := range []string{"dora", "projects(", "includeSubgroups: true", "interval: ALL", "webUrl", "pageInfo"} {
			if !strings.Contains(r.Query, want) {
				t.Errorf("query lacks %q:\n%s", want, r.Query)
			}
		}
	}
}

func TestHTTPClient_DoraProjects_UnavailableIsEmpty(t *testing.T) {
	for _, body := range []string{`{"data":{"group":{"dora":null}}}`, `{"data":{"group":null}}`} {
		_, c := newServer(t, func(gqlRequest) (int, string) { return 200, body })
		got, err := c.DoraProjects(context.Background(), "org/team", day("2026-04-26"), day("2026-10-22"), []string{"PRODUCTION"})
		if err != nil || got == nil || len(got) != 0 {
			t.Errorf("%s: projects = %#v, err %v; want [] and nil", body, got, err)
		}
	}
	const msg = "Date range must be shorter than 180 days."
	_, c := newServer(t, func(gqlRequest) (int, string) { return 200, `{"errors":[{"message":"` + msg + `"}]}` })
	if _, err := c.DoraProjects(context.Background(), "org/team", day("2026-04-26"), day("2026-10-22"), nil); err == nil || err.Error() != msg {
		t.Errorf("err = %v, want verbatim %q", err, msg)
	}
}

// ---------------------------------------------------------------- Incidents

func incidentNode(id int, closed string) string {
	closedAt := "null"
	if closed != "" {
		closedAt = fmt.Sprintf("%q", closed)
	}
	return fmt.Sprintf(`{"id":"gid://gitlab/Issue/%d","iid":"%d","title":"Incident %d","webUrl":"https://g/-/issues/%d","severity":"HIGH","createdAt":"2026-09-%02dT10:00:00Z","closedAt":%s}`,
		id, id, id, id, id, closedAt)
}

func issuesPage(next string, nodes ...string) string {
	hasNext := next != ""
	return fmt.Sprintf(`{"data":{"group":{"issues":{"nodes":[%s],"pageInfo":{"hasNextPage":%v,"endCursor":%q}}}}}`,
		strings.Join(nodes, ","), hasNext, next)
}

// openBeforeRange is an incident opened before the range start (2026-04-01) and still open.
const openBeforeRange = `{"id":"gid://gitlab/Issue/5","iid":"5","title":"Incident 5","webUrl":"https://g/-/issues/5","severity":null,"createdAt":"2026-01-15T08:00:00Z","closedAt":null}`

// E.6: group.issues(includeSubgroups: true, types: [INCIDENT]) created after the range start, the
// same closed after it, and the same still open (state: opened, no date), every page, merged by id.
func TestHTTPClient_Incidents(t *testing.T) {
	f, c := newServer(t, func(r gqlRequest) (int, string) {
		switch {
		case varString(r, "createdAfter") != "" && varString(r, "after") == "":
			return 200, issuesPage("A1", incidentNode(1, ""), incidentNode(2, "2026-09-03T12:30:00Z"))
		case varString(r, "createdAfter") != "":
			return 200, issuesPage("", incidentNode(3, ""))
		case varString(r, "state") == "opened": // incidents 1 and 3 again, and 5 (opened before the range)
			return 200, issuesPage("", incidentNode(1, ""), incidentNode(3, ""), openBeforeRange)
		default: // closed after: incident 2 again, and 4 (created before, closed in the range)
			return 200, issuesPage("", incidentNode(2, "2026-09-03T12:30:00Z"), incidentNode(4, "2026-09-05T00:00:00Z"))
		}
	})
	got, err := c.Incidents(context.Background(), "org/team", day("2026-04-01"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(got, func(i, j int) bool { return got[i].ID < got[j].ID })
	closed2, closed4 := "2026-09-03T12:30:00Z", "2026-09-05T00:00:00Z"
	want := []gitlab.Incident{
		{ID: "gid://gitlab/Issue/1", IID: "1", Title: "Incident 1", WebURL: "https://g/-/issues/1", Severity: "HIGH", CreatedAt: "2026-09-01T10:00:00Z"},
		{ID: "gid://gitlab/Issue/2", IID: "2", Title: "Incident 2", WebURL: "https://g/-/issues/2", Severity: "HIGH", CreatedAt: "2026-09-02T10:00:00Z", ClosedAt: &closed2},
		{ID: "gid://gitlab/Issue/3", IID: "3", Title: "Incident 3", WebURL: "https://g/-/issues/3", Severity: "HIGH", CreatedAt: "2026-09-03T10:00:00Z"},
		{ID: "gid://gitlab/Issue/4", IID: "4", Title: "Incident 4", WebURL: "https://g/-/issues/4", Severity: "HIGH", CreatedAt: "2026-09-04T10:00:00Z", ClosedAt: &closed4},
		{ID: "gid://gitlab/Issue/5", IID: "5", Title: "Incident 5", WebURL: "https://g/-/issues/5", CreatedAt: "2026-01-15T08:00:00Z"}, // severity null → ""
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("incidents = %+v, want %+v (merged by id)", got, want)
	}

	rs := f.reqs()
	if len(rs) != 4 {
		t.Fatalf("%d requests, want 4 (two created pages, one closed page, one open page)", len(rs))
	}
	var created, closed, open int
	for _, r := range rs {
		ca, cl, st := varString(r, "createdAfter"), varString(r, "closedAfter"), varString(r, "state")
		switch {
		case ca == "2026-04-01T00:00:00Z" && cl == "" && st == "":
			created++
		case cl == "2026-04-01T00:00:00Z" && ca == "" && st == "":
			closed++
		case st == "opened" && ca == "" && cl == "":
			open++
		default:
			t.Errorf("each request filters on exactly one of createdAfter / closedAfter = the range start, or state = opened, got %v", r.Variables)
		}
		if varString(r, "fullPath") != "org/team" {
			t.Errorf("fullPath = %v", r.Variables["fullPath"])
		}
		for _, want := range []string{"issues(", "types: [INCIDENT]", "includeSubgroups: true", "state: $state", "severity", "createdAt", "closedAt", "webUrl", "pageInfo"} {
			if !strings.Contains(r.Query, want) {
				t.Errorf("query lacks %q:\n%s", want, r.Query)
			}
		}
	}
	if created != 2 || closed != 1 || open != 1 {
		t.Errorf("created / closed / open requests = %d / %d / %d, want 2 / 1 / 1", created, closed, open)
	}
}

func TestHTTPClient_Incidents_EmptyAndErrors(t *testing.T) {
	_, c := newServer(t, func(gqlRequest) (int, string) { return 200, `{"data":{"group":null}}` })
	if got, err := c.Incidents(context.Background(), "org/none", day("2026-04-01")); err != nil || got == nil || len(got) != 0 {
		t.Errorf("missing group: %#v, %v; want [] and nil", got, err)
	}
	const msg = "Internal server error"
	_, c = newServer(t, func(r gqlRequest) (int, string) {
		if varString(r, "closedAfter") != "" {
			return 200, `{"errors":[{"message":"` + msg + `"}]}`
		}
		return 200, issuesPage("", incidentNode(1, ""))
	})
	if got, err := c.Incidents(context.Background(), "org/team", day("2026-04-01")); err == nil || err.Error() != msg || len(got) != 0 {
		t.Errorf("failed pass: %v, %v; want no data and %q verbatim", got, err, msg)
	}
	_, c = newServer(t, func(r gqlRequest) (int, string) {
		if varString(r, "state") != "" {
			return 200, `{"errors":[{"message":"` + msg + `"}]}`
		}
		return 200, issuesPage("", incidentNode(1, ""))
	})
	if got, err := c.Incidents(context.Background(), "org/team", day("2026-04-01")); err == nil || err.Error() != msg || len(got) != 0 {
		t.Errorf("failed open pass: %v, %v; want no data and %q verbatim", got, err, msg)
	}
}
