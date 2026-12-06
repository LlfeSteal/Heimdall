package gitlab_test

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"heimdall/internal/gitlab"
)

// SPEC Amendment G.3: the flow reads.

func flowNode(id int, closedAt string) string {
	closed := "null"
	if closedAt != "" {
		closed = fmt.Sprintf("%q", closedAt)
	}
	return fmt.Sprintf(`{"id":"gid://gitlab/Issue/%d","reference":"org/team/web#%d","createdAt":"2026-09-0%dT10:00:00Z","closedAt":%s}`, id, id, id, closed)
}

// group.issues(includeSubgroups: true) with the label (issue types ISSUE and INCIDENT) created
// after since, every page, then the same closed after since, merged by id.
func TestHTTPClient_FlowIssues(t *testing.T) {
	f, c := newServer(t, func(r gqlRequest) (int, string) {
		switch {
		case varString(r, "createdAfter") != "" && varString(r, "after") == "":
			return 200, issuesPage("P2", flowNode(1, ""), flowNode(2, "2026-09-05T08:00:00Z"))
		case varString(r, "createdAfter") != "":
			return 200, issuesPage("", flowNode(3, ""))
		default: // closed after: issue 2 again, and 4
			return 200, issuesPage("", flowNode(2, "2026-09-05T08:00:00Z"), flowNode(4, "2026-09-06T00:00:00Z"))
		}
	})
	got, err := c.FlowIssues(context.Background(), "org/delivery", gitlab.FlowFilter{Label: "type::bug"}, day("2026-06-08"))
	if err != nil {
		t.Fatal(err)
	}
	closed2, closed4 := "2026-09-05T08:00:00Z", "2026-09-06T00:00:00Z"
	want := []gitlab.FlowIssue{
		{ID: "gid://gitlab/Issue/1", Reference: "org/team/web#1", CreatedAt: "2026-09-01T10:00:00Z"},
		{ID: "gid://gitlab/Issue/2", Reference: "org/team/web#2", CreatedAt: "2026-09-02T10:00:00Z", ClosedAt: &closed2},
		{ID: "gid://gitlab/Issue/3", Reference: "org/team/web#3", CreatedAt: "2026-09-03T10:00:00Z"},
		{ID: "gid://gitlab/Issue/4", Reference: "org/team/web#4", CreatedAt: "2026-09-04T10:00:00Z", ClosedAt: &closed4},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("issues = %+v, want %+v (merged by id, first copy kept)", got, want)
	}
	rs := f.reqs()
	if len(rs) != 3 {
		t.Fatalf("%d requests, want 3 (two created pages, one closed page)", len(rs))
	}
	var created, closed int
	for _, r := range rs {
		switch ca, cl := varString(r, "createdAfter"), varString(r, "closedAfter"); {
		case ca == "2026-06-08T00:00:00Z" && cl == "":
			created++
		case cl == "2026-06-08T00:00:00Z" && ca == "":
			closed++
		default:
			t.Errorf("each request filters on exactly one of createdAfter / closedAfter = since, got %v", r.Variables)
		}
		if varString(r, "fullPath") != "org/delivery" || !reflect.DeepEqual(varStrings(r, "labelName"), []string{"type::bug"}) ||
			!reflect.DeepEqual(varStrings(r, "types"), []string{"ISSUE", "INCIDENT"}) {
			t.Errorf("variables = %v, want the root, the label and the types ISSUE, INCIDENT", r.Variables)
		}
		for _, want := range []string{"issues(", "includeSubgroups: true", "labelName: $labelName", "types: $types", "reference(full: true)", "createdAt", "closedAt", "pageInfo"} {
			if !strings.Contains(r.Query, want) {
				t.Errorf("query lacks %q:\n%s", want, r.Query)
			}
		}
	}
	if created != 2 || closed != 1 {
		t.Errorf("created / closed requests = %d / %d, want 2 / 1", created, closed)
	}
}

// The incidents filter: the type INCIDENT, no label.
func TestHTTPClient_FlowIssues_Incidents(t *testing.T) {
	f, c := newServer(t, func(gqlRequest) (int, string) { return 200, issuesPage("", flowNode(1, "")) })
	if _, err := c.FlowIssues(context.Background(), "org/delivery", gitlab.FlowFilter{Label: "ignored", Incidents: true}, day("2026-06-08")); err != nil {
		t.Fatal(err)
	}
	for _, r := range f.reqs() {
		if _, set := r.Variables["labelName"]; set || !reflect.DeepEqual(varStrings(r, "types"), []string{"INCIDENT"}) {
			t.Errorf("variables = %v, want types [INCIDENT] and no label", r.Variables)
		}
	}
}

func TestHTTPClient_FlowIssues_EmptyAndErrors(t *testing.T) {
	_, c := newServer(t, func(gqlRequest) (int, string) { return 200, `{"data":{"group":null}}` })
	if got, err := c.FlowIssues(context.Background(), "org/none", gitlab.FlowFilter{Label: "x"}, day("2026-06-08")); err != nil || got == nil || len(got) != 0 {
		t.Errorf("missing group: %#v, %v; want [] and nil", got, err)
	}
	const msg = "Internal server error"
	_, c = newServer(t, func(r gqlRequest) (int, string) {
		if varString(r, "closedAfter") != "" {
			return 200, `{"errors":[{"message":"` + msg + `"}]}`
		}
		return 200, issuesPage("", flowNode(1, ""))
	})
	if got, err := c.FlowIssues(context.Background(), "org/delivery", gitlab.FlowFilter{Label: "x"}, day("2026-06-08")); err == nil || err.Error() != msg || len(got) != 0 {
		t.Errorf("failed pass: %v, %v; want no data and %q verbatim", got, err, msg)
	}
}
