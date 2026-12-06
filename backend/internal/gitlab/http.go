package gitlab

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"heimdall/internal/iterations"
)

// HTTPClient implements Client against a real GitLab GraphQL endpoint.
//
// Contract (pinned by http_test.go):
//   - every request is `POST {baseURL}/api/graphql` with a JSON body
//     `{"query": "...", "variables": {...}}`, `Content-Type: application/json`
//     and `Authorization: Bearer <token>`;
//   - the group path is always passed as the GraphQL variable `fullPath`
//     (`group(fullPath: $fullPath)` and, for reports, `report(fullPath: $fullPath)`);
//   - cursors are passed as the variable `after`;
//   - DescendantGroups queries contain `descendantGroups`; iteration-list
//     queries contain `iterations` with `includeAncestors: true` but NOT
//     `burnupTimeSeries`; report requests contain `burnupTimeSeries` and at
//     most ReportBatchSize `report(fullPath: $fullPath)` fields;
//   - Iterations is ONE request (first page only, ledger #2); Reports pages
//     through the whole list, keeps the newest MaxReportIterations (§5.1) and
//     fetches their reports with at most ReportConcurrency requests in flight;
//   - a 200 response whose `errors` array is non-empty is an ERROR (even if
//     `data` is partially present) whose message is the GitLab message verbatim
//     (several messages joined with "; ");
//   - a non-2xx response is an error; if the body is JSON with `errors[].message`
//     or a string `message`/`error` field, that text MUST appear in the error;
//   - redirects are refused (Go would replay the POST as a body-less GET);
//   - at most Options.MaxConcurrency requests are in flight across the whole
//     client (every read of every group shares the budget);
//   - 429/502/503/504 are retried, MaxAttempts attempts in total, waiting for
//     Retry-After (capped at MaxRetryWait) or a jittered backoff;
//   - DORA reads (Amendment E) pass `startDate` / `endDate` ("YYYY-MM-DD") and
//     `environmentTiers`: DoraDaily sends one request per DoraChunks chunk
//     (`interval: "DAILY"`; a single-day chunk [d, d] is requested as d−1 → d
//     and the extra day dropped), DoraProjects pages through
//     `dora.projects(includeSubgroups: true)` with each project's
//     `interval: ALL` metrics; Incidents pages through
//     `issues(includeSubgroups: true, types: [INCIDENT])` three times: with
//     `createdAfter`, with `closedAfter` (both RFC 3339), and with
//     `state: "opened"` (no date) — exactly one of the three variables sent
//     per request — merged by id;
//   - `data.group == null` → empty result, nil error (for DoraDaily, like
//     `dora: null`: available false).
type HTTPClient struct {
	baseURL string
	token   string
	http    *http.Client
	slots   chan struct{} // process-wide request limiter
}

// DefaultMaxConcurrency is the default process-wide cap on GitLab requests in
// flight (env GITLAB_MAX_CONCURRENCY).
const DefaultMaxConcurrency = 12

// Options tunes an HTTPClient. Zero values select the defaults.
type Options struct {
	MaxConcurrency int // GitLab requests in flight across the client; <= 0 → DefaultMaxConcurrency
}

// NewHTTPClient builds a client with default Options. baseURL is GITLAB_URL
// without trailing slash (a trailing slash MUST be tolerated). hc nil → a
// default client. hc is copied, so the caller's client is not modified.
func NewHTTPClient(baseURL, token string, hc *http.Client) *HTTPClient {
	return NewHTTPClientWithOptions(baseURL, token, hc, Options{})
}

// NewHTTPClientWithOptions is NewHTTPClient with explicit Options. When hc
// has no Transport, one that keeps enough idle connections for
// MaxConcurrency requests is used.
func NewHTTPClientWithOptions(baseURL, token string, hc *http.Client, opts Options) *HTTPClient {
	limit := opts.MaxConcurrency
	if limit <= 0 {
		limit = DefaultMaxConcurrency
	}
	client := http.Client{}
	if hc != nil {
		client = *hc
	}
	if client.Transport == nil {
		client.Transport = pooledTransport(limit)
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &HTTPClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		http:    &client,
		slots:   make(chan struct{}, limit),
	}
}

// pooledTransport avoids reconnecting for every request: Go's default keeps
// only 2 idle connections per host.
func pooledTransport(limit int) *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConnsPerHost = max(32, limit)
	t.MaxIdleConns = max(64, limit)
	return t
}

var _ Client = (*HTTPClient)(nil)

const (
	descendantsQuery = `query($fullPath: ID!, $after: String) {
  group(fullPath: $fullPath) {
    descendantGroups(first: 100, after: $after) {
      nodes { id fullPath name }
      pageInfo { hasNextPage endCursor }
    }
  }
}`

	iterationsQuery = `query($fullPath: ID!, $after: String) {
  group(fullPath: $fullPath) {
    iterations(first: 100, after: $after, includeAncestors: true, sort: CADENCE_AND_DUE_DATE_DESC) {
      nodes { id iid title startDate dueDate state }
      pageInfo { hasNextPage endCursor }
    }
  }
}`

	// sprintIssuesQuery reads the open issues of one sprint ($iterationId) or of
	// the current ones ($wildcard: CURRENT), with their status (Amendment D).
	sprintIssuesQuery = `query($fullPath: ID!, $after: String, $iterationId: [ID!], $wildcard: IterationWildcardId) {
  group(fullPath: $fullPath) {
    workItems(first: 100, after: $after, includeDescendants: true, state: opened, types: [ISSUE],
              iterationId: $iterationId, iterationWildcardId: $wildcard) {
      nodes {
        id iid title webUrl
        widgets {
          __typename
          ... on WorkItemWidgetStatus { status { name } }
          ... on WorkItemWidgetIteration { iteration { title } }
        }
      }
      pageInfo { hasNextPage endCursor }
    }
  }
}`

	// doraDailyQuery reads a group's DAILY DORA rows over one chunk (Amendment E.1).
	doraDailyQuery = `query($fullPath: ID!, $startDate: Date!, $endDate: Date!, $interval: DoraMetricBucketingInterval!,
      $environmentTiers: [DeploymentTier!]) {
  group(fullPath: $fullPath) {
    dora {
      metrics(startDate: $startDate, endDate: $endDate, interval: $interval, environmentTiers: $environmentTiers) {
        date deploymentFrequency leadTimeForChanges timeToRestoreService changeFailureRate
      }
    }
  }
}`

	// doraProjectsQuery reads the projects of a group and its subgroups, each with
	// its metrics over the whole period (Amendment E.6).
	doraProjectsQuery = `query($fullPath: ID!, $after: String, $startDate: Date!, $endDate: Date!, $environmentTiers: [DeploymentTier!]) {
  group(fullPath: $fullPath) {
    dora {
      projects(first: 100, after: $after, startDate: $startDate, endDate: $endDate, includeSubgroups: true) {
        nodes {
          fullPath name webUrl
          dora {
            metrics(startDate: $startDate, endDate: $endDate, interval: ALL, environmentTiers: $environmentTiers) {
              deploymentFrequency leadTimeForChanges timeToRestoreService changeFailureRate
            }
          }
        }
        pageInfo { hasNextPage endCursor }
      }
    }
  }
}`

	// incidentsQuery reads incidents created ($createdAfter) or closed
	// ($closedAfter) since a time, or still open ($state: opened); each request
	// sets exactly one of the three filters (Amendment E.6).
	incidentsQuery = `query($fullPath: ID!, $after: String, $createdAfter: Time, $closedAfter: Time, $state: IssuableState) {
  group(fullPath: $fullPath) {
    issues(first: 100, after: $after, includeSubgroups: true, types: [INCIDENT],
           createdAfter: $createdAfter, closedAfter: $closedAfter, state: $state) {
      nodes { id iid title webUrl severity createdAt closedAt }
      pageInfo { hasNextPage endCursor }
    }
  }
}`

	// flowIssuesQuery reads the issues of one flow filter (Amendment G.3), a
	// label ($labelName, issue types ISSUE and INCIDENT) or the type INCIDENT,
	// created ($createdAfter) or closed ($closedAfter) since a time; each
	// request sets exactly one of the two dates.
	flowIssuesQuery = `query($fullPath: ID!, $after: String, $labelName: [String], $types: [IssueType!], $createdAfter: Time, $closedAfter: Time) {
  group(fullPath: $fullPath) {
    issues(first: 100, after: $after, includeSubgroups: true, labelName: $labelName, types: $types,
           createdAfter: $createdAfter, closedAfter: $closedAfter) {
      nodes { id reference(full: true) createdAt closedAt }
      pageInfo { hasNextPage endCursor }
    }
  }
}`

	reportSelection = `report(fullPath: $fullPath) {
      burnupTimeSeries { date scopeCount scopeWeight completedCount completedWeight }
      stats {
        total { count weight }
        complete { count weight }
        incomplete { count weight }
      }
      error { code message }
    }`
)

// maxResponseBytes bounds how much of a GitLab response is read.
const maxResponseBytes = 64 << 20

type pageInfo struct {
	HasNextPage bool   `json:"hasNextPage"`
	EndCursor   string `json:"endCursor"`
}

// next returns the cursor of the following page, or nil when there is none.
// An empty cursor cannot advance; stopping avoids re-reading page one forever.
func (p pageInfo) next() *string {
	if !p.HasNextPage || p.EndCursor == "" {
		return nil
	}
	cursor := p.EndCursor
	return &cursor
}

type descendantsGroup struct {
	DescendantGroups struct {
		Nodes    []Group  `json:"nodes"`
		PageInfo pageInfo `json:"pageInfo"`
	} `json:"descendantGroups"`
}

type iterationsGroup struct {
	Iterations struct {
		Nodes    []Iteration `json:"nodes"`
		PageInfo pageInfo    `json:"pageInfo"`
	} `json:"iterations"`
}

type sprintIssuesGroup struct {
	WorkItems struct {
		Nodes []struct {
			ID      string `json:"id"`
			IID     string `json:"iid"`
			Title   string `json:"title"`
			WebURL  string `json:"webUrl"`
			Widgets []struct {
				Typename  string                  `json:"__typename"`
				Status    *struct{ Name string }  `json:"status"`
				Iteration *struct{ Title string } `json:"iteration"`
			} `json:"widgets"`
		} `json:"nodes"`
		PageInfo pageInfo `json:"pageInfo"`
	} `json:"workItems"`
}

type doraDailyGroup struct {
	Dora *struct {
		Metrics []DoraDay `json:"metrics"`
	} `json:"dora"`
}

type doraProjectsGroup struct {
	Dora *struct {
		Projects struct {
			Nodes []struct {
				FullPath string `json:"fullPath"`
				Name     string `json:"name"`
				WebURL   string `json:"webUrl"`
				Dora     *struct {
					Metrics []DoraMetrics `json:"metrics"`
				} `json:"dora"`
			} `json:"nodes"`
			PageInfo pageInfo `json:"pageInfo"`
		} `json:"projects"`
	} `json:"dora"`
}

type incidentsGroup struct {
	Issues struct {
		Nodes    []Incident `json:"nodes"`
		PageInfo pageInfo   `json:"pageInfo"`
	} `json:"issues"`
}

type flowIssuesGroup struct {
	Issues struct {
		Nodes    []FlowIssue `json:"nodes"`
		PageInfo pageInfo    `json:"pageInfo"`
	} `json:"issues"`
}

// DoraDaily — see Client. The chunks are requested concurrently (the
// process-wide limiter still applies); the first failure cancels the others.
func (c *HTTPClient) DoraDaily(ctx context.Context, groupFullPath string, start, end time.Time, tiers []string) ([]DoraDay, bool, error) {
	chunks := DoraChunks(start, end)
	rows := make([][]DoraDay, len(chunks))
	unavailable := make([]bool, len(chunks))
	g, gctx := errgroup.WithContext(ctx)
	for i, chunk := range chunks {
		g.Go(func() error {
			var err error
			rows[i], unavailable[i], err = c.doraChunk(gctx, groupFullPath, chunk, tiers)
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return nil, false, err
	}
	out := []DoraDay{}
	for i := range chunks {
		if unavailable[i] {
			return []DoraDay{}, false, nil
		}
		out = append(out, rows[i]...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	// Chunks do not overlap; this only guards against GitLab repeating a date.
	dedup := out[:0]
	for _, d := range out {
		if len(dedup) == 0 || dedup[len(dedup)-1].Date != d.Date {
			dedup = append(dedup, d)
		}
	}
	return dedup, true, nil
}

// doraChunk reads the DAILY rows of one chunk, keeping only the chunk's days.
// unavailable reports `dora: null` or `group: null`.
func (c *HTTPClient) doraChunk(ctx context.Context, group string, chunk DoraChunk, tiers []string) (rows []DoraDay, unavailable bool, err error) {
	from := chunk.Start
	if from.Equal(chunk.End) {
		from = from.AddDate(0, 0, -1) // GitLab wants the start before the end
	}
	first, last := chunk.Start.Format(time.DateOnly), chunk.End.Format(time.DateOnly)
	vars := map[string]any{
		"fullPath": group, "startDate": from.Format(time.DateOnly), "endDate": last,
		"interval": "DAILY", "environmentTiers": tiers,
	}
	g, err := queryGroup[doraDailyGroup](ctx, c, doraDailyQuery, vars)
	if err != nil {
		return nil, false, err
	}
	if g == nil || g.Dora == nil {
		return nil, true, nil
	}
	for _, d := range g.Dora.Metrics {
		if d.Date >= first && d.Date <= last {
			rows = append(rows, d)
		}
	}
	return rows, false, nil
}

// DoraProjects — see Client. A project's metrics are its first (only) ALL row.
func (c *HTTPClient) DoraProjects(ctx context.Context, groupFullPath string, start, end time.Time, tiers []string) ([]DoraProject, error) {
	out := []DoraProject{}
	var after *string
	for {
		vars := map[string]any{
			"fullPath": groupFullPath, "after": after, "startDate": start.Format(time.DateOnly),
			"endDate": end.Format(time.DateOnly), "environmentTiers": tiers,
		}
		g, err := queryGroup[doraProjectsGroup](ctx, c, doraProjectsQuery, vars)
		if err != nil {
			return nil, err
		}
		if g == nil || g.Dora == nil {
			return out, nil
		}
		for _, n := range g.Dora.Projects.Nodes {
			p := DoraProject{FullPath: n.FullPath, Name: n.Name, WebURL: n.WebURL}
			if n.Dora != nil && len(n.Dora.Metrics) > 0 {
				p.Metrics = n.Dora.Metrics[0]
			}
			out = append(out, p)
		}
		if after = g.Dora.Projects.PageInfo.next(); after == nil {
			return out, nil
		}
	}
}

// Incidents — see Client. The passes run one after the other: created since,
// closed since, still open (whenever opened); on a merge the first copy of an
// incident is kept.
func (c *HTTPClient) Incidents(ctx context.Context, groupFullPath string, since time.Time) ([]Incident, error) {
	sinceText := since.UTC().Format(time.RFC3339)
	passes := []map[string]any{{"createdAfter": sinceText}, {"closedAfter": sinceText}, {"state": "opened"}}
	out := []Incident{}
	seen := map[string]bool{}
	for _, filter := range passes {
		var after *string
		for {
			vars := map[string]any{"fullPath": groupFullPath, "after": after}
			for k, v := range filter {
				vars[k] = v
			}
			g, err := queryGroup[incidentsGroup](ctx, c, incidentsQuery, vars)
			if err != nil {
				return nil, err
			}
			if g == nil {
				return out, nil
			}
			for _, n := range g.Issues.Nodes {
				if !seen[n.ID] {
					seen[n.ID] = true
					out = append(out, n)
				}
			}
			if after = g.Issues.PageInfo.next(); after == nil {
				break
			}
		}
	}
	return out, nil
}

// FlowIssues — see Client. The passes run one after the other: created since,
// then closed since; on a merge the first copy of an issue is kept.
func (c *HTTPClient) FlowIssues(ctx context.Context, groupFullPath string, filter FlowFilter, since time.Time) ([]FlowIssue, error) {
	sinceText := since.UTC().Format(time.RFC3339)
	selection := map[string]any{"labelName": []string{filter.Label}, "types": []string{"ISSUE", "INCIDENT"}}
	if filter.Incidents {
		selection = map[string]any{"types": []string{"INCIDENT"}}
	}
	out := []FlowIssue{}
	seen := map[string]bool{}
	for _, date := range []string{"createdAfter", "closedAfter"} {
		var after *string
		for {
			vars := map[string]any{"fullPath": groupFullPath, "after": after, date: sinceText}
			for k, v := range selection {
				vars[k] = v
			}
			g, err := queryGroup[flowIssuesGroup](ctx, c, flowIssuesQuery, vars)
			if err != nil {
				return nil, err
			}
			if g == nil {
				return out, nil
			}
			for _, n := range g.Issues.Nodes {
				if !seen[n.ID] {
					seen[n.ID] = true
					out = append(out, n)
				}
			}
			if after = g.Issues.PageInfo.next(); after == nil {
				break
			}
		}
	}
	return out, nil
}

// SprintIssues — see Client.
func (c *HTTPClient) SprintIssues(ctx context.Context, groupFullPath, iterationID string) ([]SprintIssue, error) {
	out := []SprintIssue{}
	var after *string
	for {
		vars := map[string]any{"fullPath": groupFullPath, "after": after}
		if iterationID == "" {
			vars["wildcard"] = "CURRENT"
		} else {
			vars["iterationId"] = []string{iterationID}
		}
		g, err := queryGroup[sprintIssuesGroup](ctx, c, sprintIssuesQuery, vars)
		if err != nil {
			return nil, err
		}
		if g == nil {
			return out, nil
		}
		for _, n := range g.WorkItems.Nodes {
			issue := SprintIssue{ID: n.ID, IID: n.IID, Title: n.Title, WebURL: n.WebURL}
			for _, w := range n.Widgets {
				switch {
				case w.Typename == "WorkItemWidgetStatus" && w.Status != nil:
					issue.Status = w.Status.Name
				case w.Typename == "WorkItemWidgetIteration" && w.Iteration != nil:
					issue.Iteration = w.Iteration.Title
				}
			}
			out = append(out, issue)
		}
		if after = g.WorkItems.PageInfo.next(); after == nil {
			return out, nil
		}
	}
}

// DescendantGroups — see Client.
func (c *HTTPClient) DescendantGroups(ctx context.Context, rootFullPath string) ([]Group, error) {
	out := []Group{}
	var after *string
	for {
		vars := map[string]any{"fullPath": rootFullPath, "after": after}
		g, err := queryGroup[descendantsGroup](ctx, c, descendantsQuery, vars)
		if err != nil {
			return nil, err
		}
		if g == nil {
			return out, nil
		}
		out = append(out, g.DescendantGroups.Nodes...)
		if after = g.DescendantGroups.PageInfo.next(); after == nil {
			return out, nil
		}
	}
}

// Iterations — see Client. Only the first page is read (§5.1 known limit).
func (c *HTTPClient) Iterations(ctx context.Context, groupFullPath string) ([]Iteration, error) {
	its, _, err := c.iterationsPage(ctx, groupFullPath, nil)
	return its, err
}

// Reports — see Client. The read is split into small requests because one
// query asking for many reports exceeds GitLab's query complexity limit:
// (a) the whole lightweight iteration list, (b) its newest
// MaxReportIterations by the §5.1 rule, (c) their reports, ReportBatchSize per
// request with at most ReportConcurrency in flight, (d) assembled newest first.
func (c *HTTPClient) Reports(ctx context.Context, groupFullPath string) ([]IterationReport, error) {
	all, err := c.allIterations(ctx, groupFullPath)
	if err != nil {
		return nil, err
	}
	return c.reportsFor(ctx, groupFullPath, newest(all, MaxReportIterations))
}

func (c *HTTPClient) iterationsPage(ctx context.Context, group string, after *string) ([]Iteration, *string, error) {
	vars := map[string]any{"fullPath": group, "after": after}
	g, err := queryGroup[iterationsGroup](ctx, c, iterationsQuery, vars)
	if err != nil {
		return nil, nil, err
	}
	if g == nil {
		return []Iteration{}, nil, nil
	}
	return nonNil(g.Iterations.Nodes), g.Iterations.PageInfo.next(), nil
}

func (c *HTTPClient) allIterations(ctx context.Context, group string) ([]Iteration, error) {
	var all []Iteration
	var after *string
	for {
		page, next, err := c.iterationsPage(ctx, group, after)
		if err != nil {
			return nil, err
		}
		all = append(all, page...)
		if after = next; after == nil {
			return all, nil
		}
	}
}

// newest returns the first n of its in §5.1 newest-first order.
func newest(its []Iteration, n int) []Iteration {
	sorted := append([]Iteration(nil), its...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return iterations.Newer(sorted[i].StartDate, sorted[i].IID, sorted[j].StartDate, sorted[j].IID)
	})
	return sorted[:min(n, len(sorted))]
}

func (c *HTTPClient) reportsFor(ctx context.Context, group string, its []Iteration) ([]IterationReport, error) {
	out := make([]IterationReport, len(its))
	for i, it := range its {
		out[i].Iteration = it
	}
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(ReportConcurrency)
	for start := 0; start < len(out); start += ReportBatchSize {
		batch := out[start:min(start+ReportBatchSize, len(out))]
		g.Go(func() error { return c.fillReports(gctx, group, batch) })
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	return out, nil
}

// fillReports sets the Report of every element of batch from ONE request
// made of aliased `iteration(id:)` fields.
func (c *HTTPClient) fillReports(ctx context.Context, group string, batch []IterationReport) error {
	vars := map[string]any{"fullPath": group}
	for k, it := range batch {
		vars[fmt.Sprintf("id%d", k)] = it.ID
	}
	var data map[string]*struct {
		Report *Report `json:"report"`
	}
	if err := c.do(ctx, reportBatchQuery(len(batch)), vars, &data); err != nil {
		return err
	}
	for k := range batch {
		node := data[fmt.Sprintf("i%d", k)]
		// A null node (iteration deleted since the list, or not readable via
		// its own group) is a failed read, so §4.4 keeps the group.
		if node == nil {
			return fmt.Errorf("GitLab returned no data for iteration %s (deleted, or not readable with this token)", batch[k].ID)
		}
		batch[k].Report = node.Report
	}
	return nil
}

func reportBatchQuery(n int) string {
	var b strings.Builder
	b.WriteString("query($fullPath: String")
	for k := 0; k < n; k++ {
		fmt.Fprintf(&b, ", $id%d: IterationID!", k)
	}
	b.WriteString(") {\n")
	for k := 0; k < n; k++ {
		fmt.Fprintf(&b, "  i%d: iteration(id: $id%d) {\n    id\n    %s\n  }\n", k, k, reportSelection)
	}
	b.WriteString("}")
	return b.String()
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// queryGroup runs a query whose data is `{ group: G }` and returns the group,
// or nil when GitLab answered `group: null` (missing or inaccessible group).
func queryGroup[G any](ctx context.Context, c *HTTPClient, query string, vars map[string]any) (*G, error) {
	var data struct {
		Group *G `json:"group"`
	}
	if err := c.do(ctx, query, vars, &data); err != nil {
		return nil, err
	}
	return data.Group, nil
}

type gqlError struct {
	Message string `json:"message"`
}

type gqlResponse struct {
	Data   json.RawMessage `json:"data"`
	Errors []gqlError      `json:"errors"`
}

// Retry policy for overloaded or rate-limiting GitLab responses.
const (
	MaxAttempts  = 3
	MaxRetryWait = 10 * time.Second
	retryBackoff = 300 * time.Millisecond
)

// busyError is a retryable GitLab answer (429/502/503/504). Error() is the
// message the caller sees if retries run out.
type busyError struct {
	msg        string
	retryAfter time.Duration
	hasHint    bool
}

func (e *busyError) Error() string { return e.msg }

// wait is how long to pause before the next attempt (attempt counts from 1).
func (e *busyError) wait(attempt int) time.Duration {
	if e.hasHint {
		return min(e.retryAfter, MaxRetryWait)
	}
	backoff := float64(retryBackoff<<(attempt-1)) * (0.5 + rand.Float64())
	return min(time.Duration(backoff), MaxRetryWait)
}

// do POSTs one GraphQL request (retrying while GitLab is busy) and decodes
// `data` into out. Errors carry GitLab's own message verbatim whenever GitLab
// supplied one (§14.3).
func (c *HTTPClient) do(ctx context.Context, query string, vars map[string]any, out any) error {
	payload, err := json.Marshal(map[string]any{"query": query, "variables": vars})
	if err != nil {
		return err
	}
	for attempt := 1; ; attempt++ {
		err := c.attempt(ctx, payload, out)
		var busy *busyError
		if !errors.As(err, &busy) || attempt == MaxAttempts {
			return err
		}
		select {
		case <-time.After(busy.wait(attempt)):
		case <-ctx.Done():
			return err
		}
	}
}

func (c *HTTPClient) attempt(ctx context.Context, payload []byte, out any) error {
	select {
	case c.slots <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-c.slots }()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/graphql", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return err
	}

	switch {
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return fmt.Errorf("GitLab redirected the request to %q; set GITLAB_URL to GitLab's canonical address (redirects are not followed)",
			resp.Header.Get("Location"))
	case isBusy(resp.StatusCode):
		after, ok := parseRetryAfter(resp.Header.Get("Retry-After"), time.Now())
		return &busyError{msg: statusMessage(resp, body), retryAfter: after, hasHint: ok}
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return errors.New(statusMessage(resp, body))
	}

	var gr gqlResponse
	if err := json.Unmarshal(body, &gr); err != nil {
		return fmt.Errorf("GitLab returned an unreadable response: %w", err)
	}
	// A response that reports errors is an error even when partial data came with it.
	if msg := joinMessages(gr.Errors); msg != "" {
		return errors.New(msg)
	}
	if len(gr.Data) == 0 || string(gr.Data) == "null" {
		return nil
	}
	if err := json.Unmarshal(gr.Data, out); err != nil {
		return fmt.Errorf("GitLab returned an unreadable response: %w", err)
	}
	return nil
}

func isBusy(status int) bool {
	switch status {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// statusMessage is GitLab's explanation of a non-2xx answer, else its status.
func statusMessage(resp *http.Response, body []byte) string {
	if msg := upstreamMessage(body); msg != "" {
		return msg
	}
	return "GitLab responded " + resp.Status
}

// parseRetryAfter reads a Retry-After header: delay-seconds or an HTTP date.
func parseRetryAfter(v string, now time.Time) (time.Duration, bool) {
	if v == "" {
		return 0, false
	}
	if secs, err := strconv.Atoi(v); err == nil && secs >= 0 {
		return time.Duration(secs) * time.Second, true
	}
	if at, err := http.ParseTime(v); err == nil {
		return max(at.Sub(now), 0), true
	}
	return 0, false
}

func joinMessages(errs []gqlError) string {
	if len(errs) == 0 {
		return ""
	}
	msgs := make([]string, len(errs))
	for i, e := range errs {
		msgs[i] = e.Message
	}
	if msg := strings.Join(msgs, "; "); strings.Trim(msg, "; ") != "" {
		return msg
	}
	return "GitLab reported an error without a message"
}

// upstreamMessage extracts GitLab's explanation from a non-2xx body: GraphQL
// `errors[].message`, or a REST-style `message` / `error` string.
func upstreamMessage(body []byte) string {
	var v struct {
		Errors  []gqlError `json:"errors"`
		Message any        `json:"message"`
		Error   any        `json:"error"`
	}
	if json.Unmarshal(body, &v) != nil {
		return ""
	}
	if msg := joinMessages(v.Errors); msg != "" {
		return msg
	}
	for _, m := range []any{v.Message, v.Error} {
		if s, ok := m.(string); ok && s != "" {
			return s
		}
	}
	return ""
}
