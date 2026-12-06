// Package gitlab is Heimdall's only door to GitLab. All access is GraphQL
// (POST {GITLAB_URL}/api/graphql, header "Authorization: Bearer <token>").
//
// The types below mirror the GitLab GraphQL schema 1:1 (field names are the
// GraphQL names, so a GraphQL node can be json-decoded straight into them).
// They are RAW: nullable GitLab fields are pointers; normalisation into the
// HTTP contract (heimdall/internal/api) happens in heimdall/internal/reports.
package gitlab

import (
	"context"
	"time"
)

// MaxReportIterations is the number of iterations the per-group report read
// returns (SPEC §5.2, §6: "up to 50"): the newest ones by the §5.1 rule.
const MaxReportIterations = 50

// ReportBatchSize is the most iteration reports requested in one GraphQL
// request. GitLab gives `Iteration.report` a complexity of 175 against a
// per-query maximum of 250 for authenticated users, so one report per request
// is all that reliably fits.
const ReportBatchSize = 1

// ReportConcurrency is the most report requests one report read keeps in
// flight.
const ReportConcurrency = 4

// IterationsPageSize is the page size of the lightweight iteration list.
const IterationsPageSize = 100

// DescendantsPageSize is the page size used while paginating descendantGroups
// (GitLab's maximum). Pagination continues until hasNextPage=false (A.3 #1,
// no cap).
const DescendantsPageSize = 100

// Group is a node of `group.descendantGroups`.
type Group struct {
	ID       string `json:"id"`
	FullPath string `json:"fullPath"`
	Name     string `json:"name"`
}

// Iteration is a node of `group.iterations` (without its report).
// GitLab may return a null title (automatic cadences); it decodes to "".
type Iteration struct {
	ID        string  `json:"id"`
	IID       string  `json:"iid"`
	Title     string  `json:"title"`
	StartDate *string `json:"startDate"`
	DueDate   *string `json:"dueDate"`
	State     string  `json:"state"`
}

// BurnupPoint is one element of `report.burnupTimeSeries`. Any nullable
// numeric field that is null normalises to 0.
type BurnupPoint struct {
	Date            string   `json:"date"`
	ScopeCount      *float64 `json:"scopeCount"`
	ScopeWeight     *float64 `json:"scopeWeight"`
	CompletedCount  *float64 `json:"completedCount"`
	CompletedWeight *float64 `json:"completedWeight"`
}

// CountWeight is `{ count weight }` inside report.stats.
type CountWeight struct {
	Count  *float64 `json:"count"`
	Weight *float64 `json:"weight"`
}

// ReportStats is `report.stats`.
type ReportStats struct {
	Total      *CountWeight `json:"total"`
	Complete   *CountWeight `json:"complete"`
	Incomplete *CountWeight `json:"incomplete"`
}

// ReportError is `report.error`: GitLab's reason for not building a report
// (e.g. code TOO_MANY_EVENTS). The series is then null.
type ReportError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Report is `iteration.report(fullPath: $fullPath)`.
type Report struct {
	BurnupTimeSeries []BurnupPoint `json:"burnupTimeSeries"`
	Stats            *ReportStats  `json:"stats"`
	Error            *ReportError  `json:"error"`
}

// IterationReport is an iteration node that also carries its report.
// Report is nil when GitLab returned `report: null` (this MUST be tolerated).
type IterationReport struct {
	Iteration
	Report *Report `json:"report"`
}

// SprintIssue is an open issue of a sprint (`group.workItems` filtered on an
// iteration), with its GitLab status (the Status widget; "" when it has none).
type SprintIssue struct {
	ID        string
	IID       string
	Title     string
	WebURL    string
	Status    string
	Iteration string // the sprint's title
}

// SprintIssuesPageSize is the page size of the sprint issues read.
const SprintIssuesPageSize = 100

// DoraMaxRangeDays is the longest range (calendar days, both ends included) one
// DORA metrics request covers: GitLab refuses ranges longer than 180 days
// (Amendment E.1), so longer ranges are read as several chunks (DoraChunks).
const DoraMaxRangeDays = 180

// DoraMetrics is the four values of a `DoraMetric` (Amendment E.1), in GitLab's
// units: deployments (per day for a DAILY row), seconds, seconds, a fraction.
// A null value stays nil.
type DoraMetrics struct {
	DeploymentFrequency  *float64 `json:"deploymentFrequency"`
	LeadTimeForChanges   *float64 `json:"leadTimeForChanges"`
	TimeToRestoreService *float64 `json:"timeToRestoreService"`
	ChangeFailureRate    *float64 `json:"changeFailureRate"`
}

// DoraDay is one row of `group.dora.metrics(interval: DAILY)`; Date is
// "YYYY-MM-DD".
type DoraDay struct {
	Date string `json:"date"`
	DoraMetrics
}

// DoraProject is a project of `group.dora.projects` with its metrics over the
// whole period (`interval: ALL`); all nil when GitLab sent `dora: null` or no
// row for it.
type DoraProject struct {
	FullPath string
	Name     string
	WebURL   string
	Metrics  DoraMetrics
}

// Incident is a node of `group.issues(types: [INCIDENT])`. Severity is GitLab's
// IssuableSeverity verbatim (UNKNOWN, LOW, MEDIUM, HIGH, CRITICAL; "" when
// null); the times are GitLab's ISO 8601 strings verbatim, ClosedAt nil while
// the incident is open.
type Incident struct {
	ID        string  `json:"id"`
	IID       string  `json:"iid"`
	Title     string  `json:"title"`
	WebURL    string  `json:"webUrl"`
	Severity  string  `json:"severity"`
	CreatedAt string  `json:"createdAt"`
	ClosedAt  *string `json:"closedAt"`
}

// FlowIssue is a node of a flow read (Amendment G): Reference is GitLab's
// `reference(full: true)` ("org/team/project#12"), the times GitLab's ISO 8601
// strings verbatim, ClosedAt nil while the issue is open.
type FlowIssue struct {
	ID        string  `json:"id"`
	Reference string  `json:"reference"`
	CreatedAt string  `json:"createdAt"`
	ClosedAt  *string `json:"closedAt"`
}

// FlowFilter selects the issues of one flow read (Amendment G.3): those carrying
// Label (issues and incidents), or, when Incidents is set, every issue of the
// type INCIDENT (Label ignored).
type FlowFilter struct {
	Label     string
	Incidents bool
}

// DoraChunk is the calendar days [Start, End] (UTC midnights, both included)
// covered by one DORA metrics request.
type DoraChunk struct{ Start, End time.Time }

// DoraChunks splits the days [start, end] into consecutive chunks of at most
// DoraMaxRangeDays days, newest first, starting from end (E.1). The oldest chunk
// may be a single day. Empty when start is after end.
func DoraChunks(start, end time.Time) []DoraChunk {
	var out []DoraChunk
	for e := end; !e.Before(start); e = e.AddDate(0, 0, -DoraMaxRangeDays) {
		s := e.AddDate(0, 0, 1-DoraMaxRangeDays)
		if s.Before(start) {
			s = start
		}
		out = append(out, DoraChunk{Start: s, End: e})
	}
	return out
}

// Client has exactly one method per logical GitLab read. Implementations:
// *HTTPClient (real GitLab) and *mock.Fake (tests, GITLAB_MOCK=1).
//
// Errors: the returned error's Error() string MUST be the underlying message
// verbatim (a GraphQL `errors[].message`, joined with "; " when there are
// several) — it travels unchanged to the HTTP `{ "error": ... }` body
// (SPEC §13 "underlying message quoted verbatim", §14.3).
type Client interface {
	// DescendantGroups returns ALL descendant groups of rootFullPath, following
	// pageInfo.endCursor until hasNextPage=false (A.3 #1). Nodes are returned in
	// the order GitLab sent them, unfiltered and not de-duplicated.
	// A missing/inaccessible root (`group: null`) → empty slice, nil error.
	DescendantGroups(ctx context.Context, rootFullPath string) ([]Group, error)

	// Iterations returns the group's iterations from ONE request (unpaginated,
	// SPEC §5.1 known limit / ledger #2), in GitLab's order (caller sorts).
	// A missing group (`group: null`) → empty slice, nil error (§5.1, §15.2).
	Iterations(ctx context.Context, groupFullPath string) ([]Iteration, error)

	// Reports is the ONE logical report read of a group (§5.2): its newest
	// MaxReportIterations iterations by the §5.1 rule, each with its report
	// scoped by `report(fullPath:)` to the same group. *HTTPClient performs it
	// as several small GraphQL requests (see HTTPClient.Reports); any failed
	// request fails the whole read. A missing group → empty slice, nil error.
	Reports(ctx context.Context, groupFullPath string) ([]IterationReport, error)

	// SprintIssues returns the OPEN issues of the group and its descendants in
	// one sprint (Amendment D): iterationID, or the group's current sprints
	// when iterationID is "". All pages are read. A missing group → empty
	// slice, nil error.
	SprintIssues(ctx context.Context, groupFullPath, iterationID string) ([]SprintIssue, error)

	// DoraDaily is the ONE logical DAILY DORA read of a group and its
	// subgroups' projects over the days [start, end] (Amendment E.1), for the
	// deployment tiers given. *HTTPClient performs it as one request per
	// DoraChunks chunk; any failed request fails the whole read. Rows are
	// returned oldest first, each date once. `dora: null` (licence or
	// permission) or a missing group → no row, available false, nil error.
	DoraDaily(ctx context.Context, groupFullPath string, start, end time.Time, tiers []string) (days []DoraDay, available bool, err error)

	// DoraProjects returns every project of the group and its subgroups (all
	// pages) with its DORA metrics over [start, end] (interval ALL, Amendment
	// E.6), in GitLab's order. start → end must fit DoraMaxRangeDays. `dora:
	// null` or a missing group → empty slice, nil error.
	DoraProjects(ctx context.Context, groupFullPath string, start, end time.Time, tiers []string) ([]DoraProject, error)

	// Incidents returns the incidents of the group and its subgroups created OR
	// closed at or after since, or still open whenever they were opened
	// (Amendment E.6): three filtered reads, all pages, merged by ID (first seen
	// kept). A missing group → empty slice, nil error.
	Incidents(ctx context.Context, groupFullPath string, since time.Time) ([]Incident, error)

	// FlowIssues returns the issues of the group and its subgroups matching
	// filter that were created OR closed at or after since (Amendment G.3): two
	// filtered reads, all pages, merged by ID (first seen kept). A missing group
	// → empty slice, nil error.
	FlowIssues(ctx context.Context, groupFullPath string, filter FlowFilter, since time.Time) ([]FlowIssue, error)
}
