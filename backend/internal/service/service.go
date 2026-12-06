// Package service composes the GitLab client, the §14.1 freshness cache and
// the pure packages into the backend operations behind the HTTP API: the
// three screen reads (Groups, Iterations, Reports), the Amendment C
// Predictability overview, the Amendment D blocked issues and the Amendment E
// DORA reads (Dora, DoraBreakdown, DoraIncidents, DoraTeams), the Amendment F
// pace (DoraPace) and the Amendment G flow (Flow). It implements api.Service.
//
// Caching (all through heimdall/internal/cache, one answer per question):
//
//	DescendantGroups(root)  key cache.Key("descendants", root)
//	Iterations(group)       key cache.Key("iterations", group)
//	Reports(group)          key cache.Key("reports", group)   ← normalised []api.IterationReport
//	SprintIssues(group, it) key cache.Key("sprint", group, it) ← it "" = the current sprints
//	DoraDaily(group, range) key cache.Key("dora", group, start, end)       ← {rows, available}
//	DoraProjects(group, p)  key cache.Key("doraProjects", group, start, end) ← p = the breakdown period
//	Incidents(group, since) key cache.Key("incidents", group, since)
//	FlowIssues(root, since) key cache.Key("flow", root, since)  ← every label's and the incidents' reads, classified
//
// A range (E.2) is a different question from another range of the same group.
// The breakdown's sub-teams and /api/dora/teams read each team through the
// SAME cached DoraDaily read as /api/dora.
//
// The §4.4 data check reads reports through the SAME cached Reports read that
// serves /api/reports, so loading the group list warms the chart data and a
// group is read at most once per freshness window (§4.4, §5.2).
//
// Refresh semantics (§14.2):
//   - Groups(refresh=true) forces BOTH the descendants read AND every
//     candidate's data-check Reports read;
//   - Reports(group, refresh=true) forces only that group's Reports read
//     (never the iteration list, never the group list);
//   - Iterations has NO refresh: it is always served through the cache;
//   - Predictability(refresh) passes refresh to Groups only: its per-team
//     reads are the data check's, already forced (or fresh) by then;
//   - Blocked(refresh) and SprintBlocked(refresh) force the sprint issue reads
//     only (statuses move faster than the group list);
//   - Dora, DoraBreakdown, DoraIncidents and DoraTeams (refresh) force their
//     DORA reads only (the breakdown: its projects AND its sub-teams' DAILY
//     reads), never the group list (E.1);
//   - Flow(refresh) forces its issue reads only, never the group list (G.3).
//
// "Today" for the DORA ranges (E.2) is the UTC day of Options.Now, the clock
// of the caches.
//
// Every GitLab read (one cache fetch) runs under its own deadline,
// Options.ReadTimeout; running out is a failed read and is not remembered.
//
// Errors are returned unwrapped (Error() verbatim from the client).
package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"heimdall/internal/api"
	"heimdall/internal/cache"
	"heimdall/internal/flow"
	"heimdall/internal/gitlab"
	"heimdall/internal/groups"
	"heimdall/internal/iterations"
	"heimdall/internal/predictability"
	"heimdall/internal/reports"
)

// Options configures a Service. Zero values select the defaults.
type Options struct {
	RootGroup     string           // A.2 ROOT_GROUP (required; surrounding "/" ignored, any case)
	Now           func() time.Time // cache clock; nil → time.Now
	TTL           time.Duration    // 0 → cache.DefaultTTL (5 min)
	CacheCapacity int              // per cache; 0 → cache.DefaultCapacity
	ReadTimeout   time.Duration    // deadline of one GitLab read; 0 → DefaultReadTimeout
	// BlockedStatuses are the GitLab statuses of a blocked issue (Amendment D), names compared
	// ignoring case; empty → DefaultBlockedStatuses.
	BlockedStatuses []string
	// DoraTiers are the deployment tiers counted by the DORA reads (Amendment E.1, GitLab
	// DeploymentTier values); empty → DefaultDoraTiers.
	DoraTiers []string
	// FlowFeatureLabels and FlowDefectLabels are the labels of a feature and of a defect
	// (Amendment G.1, an issue of the type INCIDENT is always a defect); empty →
	// DefaultFlowFeatureLabels, DefaultFlowDefectLabels.
	FlowFeatureLabels []string
	FlowDefectLabels  []string
}

// DefaultBlockedStatuses is the status of a blocked issue when none is configured.
var DefaultBlockedStatuses = []string{"Blocked"}

// The labels of a feature and of a defect when none are configured (Amendment G.1).
var (
	DefaultFlowFeatureLabels = []string{"type::feature"}
	DefaultFlowDefectLabels  = []string{"type::bug", "type::incident"}
)

// DefaultReadTimeout bounds one logical GitLab read (e.g. a group's ~50
// report requests), so a struggling GitLab cannot hold it open indefinitely.
const DefaultReadTimeout = 90 * time.Second

// Service is safe for concurrent use.
type Service struct {
	client      gitlab.Client
	root        string
	readTimeout time.Duration
	descendants *cache.Cache[[]gitlab.Group]
	iterations  *cache.Cache[[]api.Iteration]
	reports     *cache.Cache[[]api.IterationReport]
	sprints     *cache.Cache[[]gitlab.SprintIssue]
	blocked     []string

	now          func() time.Time
	doraTiers    []string
	dora         *cache.Cache[doraRead]
	doraProjects *cache.Cache[[]gitlab.DoraProject]
	incidents    *cache.Cache[[]gitlab.Incident]

	featureLabels []string
	defectLabels  []string
	flow          *cache.Cache[[]flow.Item]
}

// New builds a Service.
func New(client gitlab.Client, opts Options) *Service {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Service{
		client:      client,
		root:        strings.Trim(opts.RootGroup, "/"),
		readTimeout: cmp.Or(opts.ReadTimeout, DefaultReadTimeout),
		descendants: cache.New[[]gitlab.Group](opts.TTL, opts.CacheCapacity, opts.Now),
		iterations:  cache.New[[]api.Iteration](opts.TTL, opts.CacheCapacity, opts.Now),
		reports:     cache.New[[]api.IterationReport](opts.TTL, opts.CacheCapacity, opts.Now),
		sprints:     cache.New[[]gitlab.SprintIssue](opts.TTL, opts.CacheCapacity, opts.Now),
		blocked:     nonEmpty(opts.BlockedStatuses, DefaultBlockedStatuses),

		now:          opts.Now,
		doraTiers:    nonEmpty(opts.DoraTiers, DefaultDoraTiers),
		dora:         cache.New[doraRead](opts.TTL, opts.CacheCapacity, opts.Now),
		doraProjects: cache.New[[]gitlab.DoraProject](opts.TTL, opts.CacheCapacity, opts.Now),
		incidents:    cache.New[[]gitlab.Incident](opts.TTL, opts.CacheCapacity, opts.Now),

		featureLabels: nonEmpty(opts.FlowFeatureLabels, DefaultFlowFeatureLabels),
		defectLabels:  nonEmpty(opts.FlowDefectLabels, DefaultFlowDefectLabels),
		flow:          cache.New[[]flow.Item](opts.TTL, opts.CacheCapacity, opts.Now),
	}
}

func nonEmpty(values, fallback []string) []string {
	if len(values) == 0 {
		return append([]string{}, fallback...)
	}
	return append([]string{}, values...)
}

var _ api.Service = (*Service)(nil)

// Groups returns the screen-1 cards for Options.RootGroup (A.3):
// descendants → groups.Candidates → groups.CheckData (≤ 8 in flight,
// fail-open, read = s.reports) → groups.BuildCards. A descendants-read error
// is returned verbatim; data-check read errors are NOT errors (fail open).
// Never returns nil on success.
func (s *Service) Groups(ctx context.Context, refresh bool) ([]api.GroupCard, error) {
	descendants, err := s.descendants.Get(ctx, cache.Key("descendants", s.root), refresh,
		within(s.readTimeout, func(ctx context.Context) ([]gitlab.Group, error) {
			return s.client.DescendantGroups(ctx, s.root)
		}))
	if err != nil {
		return nil, err
	}

	candidates := groups.Candidates(s.root, descendants)
	paths := make([]string, len(candidates))
	for i, c := range candidates {
		paths[i] = c.Group.FullPath
	}
	passed := groups.CheckData(ctx, paths, groups.MaxInFlight,
		func(ctx context.Context, path string) ([]api.IterationReport, error) {
			return s.cachedReports(ctx, path, refresh)
		})
	return groups.BuildCards(candidates, passed), nil
}

// Iterations returns the group's iterations newest-first (§5.1, unfiltered —
// upcoming included). A missing group → empty slice, nil error. Never nil on
// success.
func (s *Service) Iterations(ctx context.Context, group string) ([]api.Iteration, error) {
	its, err := s.iterations.Get(ctx, cache.Key("iterations", group), false,
		within(s.readTimeout, func(ctx context.Context) ([]api.Iteration, error) {
			raw, err := s.client.Iterations(ctx, group)
			if err != nil {
				return nil, err
			}
			out := make([]api.Iteration, 0, len(raw))
			for _, it := range raw {
				out = append(out, reports.Iteration(it))
			}
			iterations.Sort(out)
			return out, nil
		}))
	if err != nil {
		return nil, err
	}
	return append([]api.Iteration{}, its...), nil
}

// Reports returns the group's ≤ 50 iteration reports, normalised
// (heimdall/internal/reports) and ordered newest-first (§5.1 rule). A missing
// group → empty slice, nil error. Never nil on success.
func (s *Service) Reports(ctx context.Context, group string, refresh bool) ([]api.IterationReport, error) {
	rs, err := s.cachedReports(ctx, group, refresh)
	if err != nil {
		return nil, err
	}
	return append([]api.IterationReport{}, rs...), nil
}

// Predictability returns the §11.2 score of every offered group (Amendment
// C): each card then its tiles, in Groups order, without duplicate paths.
// Each team's reports come from the same cached read as the §4.4 data check
// (≤ groups.MaxInFlight in flight), so nothing is read beyond the group list.
// A failed team read is NOT an error: that team has no score (fail open,
// like §4.4). A Groups error is returned verbatim. Teams is never nil.
func (s *Service) Predictability(ctx context.Context, refresh bool) (api.Predictability, error) {
	cards, err := s.Groups(ctx, refresh)
	if err != nil {
		return api.Predictability{}, err
	}

	teams := []api.TeamPredictability{}
	for _, tile := range offeredTeams(cards) {
		teams = append(teams, api.TeamPredictability{FullPath: tile.FullPath, Name: tile.Name})
	}

	slots := make(chan struct{}, groups.MaxInFlight)
	var wg sync.WaitGroup
	for i := range teams {
		slots <- struct{}{}
		wg.Add(1)
		go func(team *api.TeamPredictability) {
			defer func() {
				if recover() != nil {
					team.Score = nil // fail open, like groups.CheckData
				}
				<-slots
				wg.Done()
			}()
			if rs, err := s.cachedReports(ctx, team.FullPath, false); err == nil {
				team.Score = predictability.Score(rs)
			}
		}(&teams[i])
	}
	wg.Wait()

	return api.Predictability{
		Window:  predictability.Window,
		Teams:   teams,
		Summary: predictability.Summarize(teams),
	}, nil
}

// offeredTeams lists the offered groups (Amendments C and D): each card then its tiles, in
// Groups order, each path once.
func offeredTeams(cards []api.GroupCard) []api.GroupTile {
	teams := []api.GroupTile{}
	seen := map[string]bool{}
	add := func(tile api.GroupTile) {
		if !seen[tile.FullPath] {
			seen[tile.FullPath] = true
			teams = append(teams, tile)
		}
	}
	for _, card := range cards {
		add(card.GroupTile)
		for _, child := range card.Children {
			add(child)
		}
	}
	return teams
}

// Blocked returns, for every offered group (Amendment D), the open issues of its current
// sprints (its subgroups' included) whose GitLab status is a blocked one; the summary counts
// each issue once. The sprint titles come from the cached
// report read of the §4.4 data check. A failed team read is NOT an error: that team carries
// the message (fail open). A Groups error is returned verbatim. Teams is never nil.
func (s *Service) Blocked(ctx context.Context, refresh bool) (api.Blocked, error) {
	cards, err := s.Groups(ctx, false)
	if err != nil {
		return api.Blocked{}, err
	}
	tiles := offeredTeams(cards)
	teams := make([]api.TeamBlocked, len(tiles))

	slots := make(chan struct{}, groups.MaxInFlight)
	var wg sync.WaitGroup
	for i, tile := range tiles {
		teams[i] = api.TeamBlocked{FullPath: tile.FullPath, Name: tile.Name, Sprints: []string{}, Blocked: []api.BlockedIssue{}}
		slots <- struct{}{}
		wg.Add(1)
		go func(team *api.TeamBlocked) {
			defer func() {
				if r := recover(); r != nil {
					msg := fmt.Sprint(r)
					team.Error = &msg
				}
				<-slots
				wg.Done()
			}()
			if rs, err := s.cachedReports(ctx, team.FullPath, false); err == nil {
				for _, r := range rs {
					if r.State == "current" {
						team.Sprints = append(team.Sprints, r.Title)
					}
				}
			}
			issues, err := s.cachedSprintIssues(ctx, team.FullPath, "", refresh)
			if err != nil {
				msg := err.Error()
				team.Error = &msg
				return
			}
			team.OpenCount, team.Blocked = len(issues), s.blockedOf(issues)
		}(&teams[i])
	}
	wg.Wait()

	// A card's read includes its tiles' issues (includeDescendants): the total counts each
	// issue once.
	out := api.Blocked{Statuses: s.blocked, Teams: teams, Summary: api.BlockedSummary{TeamsTotal: len(teams)}}
	seen := map[string]bool{}
	for _, team := range teams {
		if len(team.Blocked) > 0 {
			out.Summary.TeamsWithBlocked++
		}
		for _, issue := range team.Blocked {
			if !seen[issue.WebURL] {
				seen[issue.WebURL] = true
				out.Summary.Blocked++
			}
		}
	}
	return out, nil
}

// SprintBlocked returns the blocked issues of one sprint of a group (Amendment D: the panel
// under the burndown chart). Errors are returned verbatim.
func (s *Service) SprintBlocked(ctx context.Context, group, iterationID string, refresh bool) (api.SprintBlocked, error) {
	issues, err := s.cachedSprintIssues(ctx, group, iterationID, refresh)
	if err != nil {
		return api.SprintBlocked{}, err
	}
	return api.SprintBlocked{Statuses: s.blocked, OpenCount: len(issues), Blocked: s.blockedOf(issues)}, nil
}

// blockedOf keeps the issues whose status is a blocked one, in GitLab's order.
func (s *Service) blockedOf(issues []gitlab.SprintIssue) []api.BlockedIssue {
	out := []api.BlockedIssue{}
	for _, issue := range issues {
		for _, status := range s.blocked {
			if issue.Status != "" && strings.EqualFold(issue.Status, status) {
				out = append(out, api.BlockedIssue{IID: issue.IID, Title: issue.Title, WebURL: issue.WebURL, Status: issue.Status})
				break
			}
		}
	}
	return out
}

// cachedSprintIssues is the cached read of a sprint's open issues ("" = the current ones).
func (s *Service) cachedSprintIssues(ctx context.Context, group, iterationID string, refresh bool) ([]gitlab.SprintIssue, error) {
	return s.sprints.Get(ctx, cache.Key("sprint", group, iterationID), refresh,
		within(s.readTimeout, func(ctx context.Context) ([]gitlab.SprintIssue, error) {
			return s.client.SprintIssues(ctx, group, iterationID)
		}))
}

// cachedReports is the single per-group report read shared by the chart and
// the §4.4 data check. The returned slice is the remembered one: read only.
func (s *Service) cachedReports(ctx context.Context, group string, refresh bool) ([]api.IterationReport, error) {
	return s.reports.Get(ctx, cache.Key("reports", group), refresh,
		within(s.readTimeout, func(ctx context.Context) ([]api.IterationReport, error) {
			raw, err := s.client.Reports(ctx, group)
			if err != nil {
				return nil, err
			}
			out := reports.Normalize(raw)
			iterations.SortReports(out)
			return out, nil
		}))
}

// within runs fetch under a deadline of d and reports an expired deadline in
// words, since GitLab itself said nothing.
func within[V any](d time.Duration, fetch func(context.Context) (V, error)) func(context.Context) (V, error) {
	return func(ctx context.Context) (V, error) {
		ctx, cancel := context.WithTimeout(ctx, d)
		defer cancel()
		v, err := fetch(ctx)
		if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			var zero V
			return zero, fmt.Errorf("GitLab did not answer within %s", d)
		}
		return v, err
	}
}
