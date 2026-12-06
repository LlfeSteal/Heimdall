// Package mock provides an in-memory gitlab.Client with call counters and
// concurrency instrumentation (tests) plus realistic fixture data for
// ROOT_GROUP = org/delivery (tests and GITLAB_MOCK=1 dev mode).
//
// This is test infrastructure and is FULLY implemented; the builder should not
// need to change it.
package mock

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"heimdall/internal/gitlab"
	"heimdall/internal/iterations"
)

// Method names accepted by Calls / SetError.
const (
	MethodDescendantGroups = "DescendantGroups"
	MethodIterations       = "Iterations"
	MethodReports          = "Reports"
	MethodSprintIssues     = "SprintIssues"
	MethodDoraDaily        = "DoraDaily"
	MethodDoraProjects     = "DoraProjects"
	MethodIncidents        = "Incidents"
	MethodFlowIssues       = "FlowIssues"
)

// Fake is an in-memory GitLab. Behaviour mirrors the real GraphQL API:
//   - unknown group → empty slice, nil error (`group: null`);
//   - group paths are matched case-insensitively (stored data, SetError);
//     call counters are kept per path exactly as called;
//   - Reports returns the newest gitlab.MaxReportIterations items by the §5.1
//     rule (like *gitlab.HTTPClient), in stored order;
//   - Iterations returns all stored iterations (without reports), stored order;
//   - DescendantGroups returns the stored list verbatim (no filtering);
//   - DoraDaily returns the stored rows dated in [start, end], oldest first; a
//     group never set has no row and available false (`group: null`);
//   - DoraProjects returns the stored list; Incidents the stored incidents
//     created or closed at or after since, or still open, stored order;
//   - FlowIssues returns the stored flow items matching the filter (a label,
//     ignoring case, or Incident) created or closed at or after since, stored
//     order.
//
// Every call is counted per (method, path) BEFORE any delay/gate, so a call
// that is blocked is already visible in Calls.
type Fake struct {
	mu          sync.Mutex
	descendants map[string][]gitlab.Group
	iterations  map[string][]gitlab.IterationReport
	issues      map[string][]gitlab.SprintIssue // key: path + "\x00" + iteration ID
	dora        map[string]doraData
	projects    map[string][]gitlab.DoraProject
	incidents   map[string][]gitlab.Incident
	flow        map[string][]FlowItem
	flowCalls   map[string][]gitlab.FlowFilter // path → every FlowIssues filter, in call order
	flowSince   map[string]time.Time           // path → the last FlowIssues call's since
	doraCalls   map[string]doraCall            // key method+"\x00"+path: the last DoraDaily / DoraProjects call
	since       map[string]time.Time           // path → the last Incidents call's since
	errs        map[string]error               // key method+"\x00"+path; method "" = any
	delay       time.Duration
	gate        chan struct{}
	calls       map[string]int
	inFlight    map[string]int
	maxInFlight map[string]int
}

// NewFake returns an empty fake.
func NewFake() *Fake {
	return &Fake{
		descendants: map[string][]gitlab.Group{},
		iterations:  map[string][]gitlab.IterationReport{},
		issues:      map[string][]gitlab.SprintIssue{},
		dora:        map[string]doraData{},
		projects:    map[string][]gitlab.DoraProject{},
		incidents:   map[string][]gitlab.Incident{},
		flow:        map[string][]FlowItem{},
		flowCalls:   map[string][]gitlab.FlowFilter{},
		flowSince:   map[string]time.Time{},
		doraCalls:   map[string]doraCall{},
		since:       map[string]time.Time{},
		errs:        map[string]error{},
		calls:       map[string]int{},
		inFlight:    map[string]int{},
		maxInFlight: map[string]int{},
	}
}

var _ gitlab.Client = (*Fake)(nil)

// SetDescendants sets what DescendantGroups(root) returns.
func (f *Fake) SetDescendants(root string, gs []gitlab.Group) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.descendants[pathKey(root)] = append([]gitlab.Group(nil), gs...)
}

// SetIterations sets the iterations (with reports) of a group.
func (f *Fake) SetIterations(group string, its []gitlab.IterationReport) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.iterations[pathKey(group)] = append([]gitlab.IterationReport(nil), its...)
}

// SetSprintIssues sets the open issues of the group's sprint iterationID.
func (f *Fake) SetSprintIssues(group, iterationID string, issues []gitlab.SprintIssue) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.issues[pathKey(group)+"\x00"+iterationID] = append([]gitlab.SprintIssue{}, issues...)
}

type doraData struct {
	days      []gitlab.DoraDay
	available bool
}

type doraCall struct {
	start, end time.Time
	tiers      []string
}

// SetDora makes the group's DORA metrics available with these DAILY rows (nil = no row).
func (f *Fake) SetDora(group string, days []gitlab.DoraDay) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dora[pathKey(group)] = doraData{days: append([]gitlab.DoraDay{}, days...), available: true}
}

// SetDoraUnavailable makes GitLab answer `dora: null` for the group (licence or permission).
func (f *Fake) SetDoraUnavailable(group string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dora[pathKey(group)] = doraData{}
}

// SetDoraProjects sets what DoraProjects(group) returns.
func (f *Fake) SetDoraProjects(group string, ps []gitlab.DoraProject) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.projects[pathKey(group)] = append([]gitlab.DoraProject{}, ps...)
}

// SetIncidents sets the incidents of the group (and its subgroups).
func (f *Fake) SetIncidents(group string, is []gitlab.Incident) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.incidents[pathKey(group)] = append([]gitlab.Incident{}, is...)
}

// FlowItem is a stored issue of the flow reads (Amendment G): its labels and whether it is of the
// type INCIDENT decide which FlowIssues filters return it.
type FlowItem struct {
	gitlab.FlowIssue
	Labels   []string
	Incident bool
}

// SetFlowIssues sets the issues the group's FlowIssues reads (its subgroups' included) filter.
func (f *Fake) SetFlowIssues(group string, items []FlowItem) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.flow[pathKey(group)] = append([]FlowItem{}, items...)
}

// FlowFilters returns the filters of every FlowIssues call for group, in call order.
func (f *Fake) FlowFilters(group string) []gitlab.FlowFilter {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]gitlab.FlowFilter{}, f.flowCalls[pathKey(group)]...)
}

// LastFlowSince returns the since of the last FlowIssues call for group.
func (f *Fake) LastFlowSince(group string) time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.flowSince[pathKey(group)]
}

// LastDoraRange returns the arguments of the last DoraDaily or DoraProjects (method) call for
// group; zero values when there was none.
func (f *Fake) LastDoraRange(method, group string) (start, end time.Time, tiers []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.doraCalls[method+"\x00"+pathKey(group)]
	return c.start, c.end, c.tiers
}

// LastIncidentsSince returns the since of the last Incidents call for group.
func (f *Fake) LastIncidentsSince(group string) time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.since[pathKey(group)]
}

// SetError makes method (or every method when method == "") fail for path
// with err. err == nil clears it.
func (f *Fake) SetError(method, path string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	k := method + "\x00" + pathKey(path)
	if err == nil {
		delete(f.errs, k)
		return
	}
	f.errs[k] = err
}

// SetDelay makes every call sleep d (after being counted).
func (f *Fake) SetDelay(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.delay = d
}

// Hold makes every subsequent call block (after being counted) until the
// returned release func is called. Use it to create simultaneous requests.
func (f *Fake) Hold() (release func()) {
	ch := make(chan struct{})
	f.mu.Lock()
	f.gate = ch
	f.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			f.mu.Lock()
			if f.gate == ch {
				f.gate = nil
			}
			f.mu.Unlock()
			close(ch)
		})
	}
}

// Calls returns how many times method was called for path.
func (f *Fake) Calls(method, path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[method+"\x00"+path]
}

// TotalCalls returns how many times method was called, all paths together.
func (f *Fake) TotalCalls(method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[method]
}

// MaxInFlight returns the highest number of simultaneous calls of method
// observed since creation / ResetCounters.
func (f *Fake) MaxInFlight(method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.maxInFlight[method]
}

// ResetCounters zeroes all call counters and in-flight maxima.
func (f *Fake) ResetCounters() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = map[string]int{}
	f.maxInFlight = map[string]int{}
}

func (f *Fake) enter(ctx context.Context, method, path string) (func(), error) {
	f.mu.Lock()
	f.calls[method+"\x00"+path]++
	f.calls[method]++
	f.inFlight[method]++
	if f.inFlight[method] > f.maxInFlight[method] {
		f.maxInFlight[method] = f.inFlight[method]
	}
	delay, gate := f.delay, f.gate
	err := f.errs[method+"\x00"+pathKey(path)]
	if err == nil {
		err = f.errs["\x00"+pathKey(path)]
	}
	f.mu.Unlock()
	leave := func() {
		f.mu.Lock()
		f.inFlight[method]--
		f.mu.Unlock()
	}
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return leave, ctx.Err()
		}
	}
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return leave, ctx.Err()
		}
	}
	return leave, err
}

// DescendantGroups implements gitlab.Client.
func (f *Fake) DescendantGroups(ctx context.Context, root string) ([]gitlab.Group, error) {
	leave, err := f.enter(ctx, MethodDescendantGroups, root)
	defer leave()
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]gitlab.Group{}, f.descendants[pathKey(root)]...), nil
}

// Iterations implements gitlab.Client.
func (f *Fake) Iterations(ctx context.Context, group string) ([]gitlab.Iteration, error) {
	leave, err := f.enter(ctx, MethodIterations, group)
	defer leave()
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	src := f.iterations[pathKey(group)]
	out := make([]gitlab.Iteration, 0, len(src))
	for _, it := range src {
		out = append(out, it.Iteration)
	}
	return out, nil
}

// Reports implements gitlab.Client.
func (f *Fake) Reports(ctx context.Context, group string) ([]gitlab.IterationReport, error) {
	leave, err := f.enter(ctx, MethodReports, group)
	defer leave()
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return newestInStoredOrder(f.iterations[pathKey(group)], gitlab.MaxReportIterations), nil
}

// SprintIssues implements gitlab.Client: the issues stored for iterationID,
// or for every stored iteration of the group whose state is "current".
func (f *Fake) SprintIssues(ctx context.Context, group, iterationID string) ([]gitlab.SprintIssue, error) {
	leave, err := f.enter(ctx, MethodSprintIssues, group)
	defer leave()
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []gitlab.SprintIssue{}
	if iterationID != "" {
		return append(out, f.issues[pathKey(group)+"\x00"+iterationID]...), nil
	}
	for _, it := range f.iterations[pathKey(group)] {
		if it.State == "current" {
			out = append(out, f.issues[pathKey(group)+"\x00"+it.ID]...)
		}
	}
	return out, nil
}

// DoraDaily implements gitlab.Client.
func (f *Fake) DoraDaily(ctx context.Context, group string, start, end time.Time, tiers []string) ([]gitlab.DoraDay, bool, error) {
	f.recordDoraCall(MethodDoraDaily, group, start, end, tiers)
	leave, err := f.enter(ctx, MethodDoraDaily, group)
	defer leave()
	if err != nil {
		return nil, false, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	data := f.dora[pathKey(group)]
	first, last := start.Format(time.DateOnly), end.Format(time.DateOnly)
	out := []gitlab.DoraDay{}
	for _, d := range data.days {
		if d.Date >= first && d.Date <= last {
			out = append(out, d)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out, data.available, nil
}

// DoraProjects implements gitlab.Client.
func (f *Fake) DoraProjects(ctx context.Context, group string, start, end time.Time, tiers []string) ([]gitlab.DoraProject, error) {
	f.recordDoraCall(MethodDoraProjects, group, start, end, tiers)
	leave, err := f.enter(ctx, MethodDoraProjects, group)
	defer leave()
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]gitlab.DoraProject{}, f.projects[pathKey(group)]...), nil
}

// Incidents implements gitlab.Client.
func (f *Fake) Incidents(ctx context.Context, group string, since time.Time) ([]gitlab.Incident, error) {
	f.mu.Lock()
	f.since[pathKey(group)] = since
	f.mu.Unlock()
	leave, err := f.enter(ctx, MethodIncidents, group)
	defer leave()
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []gitlab.Incident{}
	for _, in := range f.incidents[pathKey(group)] {
		if in.ClosedAt == nil || notBefore(in.CreatedAt, since) || notBefore(*in.ClosedAt, since) {
			out = append(out, in)
		}
	}
	return out, nil
}

// FlowIssues implements gitlab.Client.
func (f *Fake) FlowIssues(ctx context.Context, group string, filter gitlab.FlowFilter, since time.Time) ([]gitlab.FlowIssue, error) {
	f.mu.Lock()
	f.flowSince[pathKey(group)] = since
	f.flowCalls[pathKey(group)] = append(f.flowCalls[pathKey(group)], filter)
	f.mu.Unlock()
	leave, err := f.enter(ctx, MethodFlowIssues, group)
	defer leave()
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []gitlab.FlowIssue{}
	for _, it := range f.flow[pathKey(group)] {
		matches := it.Incident
		if !filter.Incidents {
			matches = false
			for _, l := range it.Labels {
				matches = matches || strings.EqualFold(l, filter.Label)
			}
		}
		if matches && (notBefore(it.CreatedAt, since) || (it.ClosedAt != nil && notBefore(*it.ClosedAt, since))) {
			out = append(out, it.FlowIssue)
		}
	}
	return out, nil
}

func (f *Fake) recordDoraCall(method, group string, start, end time.Time, tiers []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.doraCalls[method+"\x00"+pathKey(group)] = doraCall{start: start, end: end, tiers: append([]string(nil), tiers...)}
}

// notBefore reports whether the RFC 3339 time ts is at or after t (false when unreadable).
func notBefore(ts string, t time.Time) bool {
	at, err := time.Parse(time.RFC3339, ts)
	return err == nil && !at.Before(t)
}

// newestInStoredOrder keeps the n newest of src (§5.1 rule) without
// reordering them.
func newestInStoredOrder(src []gitlab.IterationReport, n int) []gitlab.IterationReport {
	if len(src) <= n {
		return append([]gitlab.IterationReport{}, src...)
	}
	idx := make([]int, len(src))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		x, y := src[idx[a]], src[idx[b]]
		return iterations.Newer(x.StartDate, x.IID, y.StartDate, y.IID)
	})
	keep := idx[:n]
	sort.Ints(keep)
	out := make([]gitlab.IterationReport, 0, n)
	for _, i := range keep {
		out = append(out, src[i])
	}
	return out
}

func pathKey(path string) string { return strings.ToLower(path) }
