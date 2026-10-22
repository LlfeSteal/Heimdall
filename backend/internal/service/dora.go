package service

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"heimdall/internal/api"
	"heimdall/internal/cache"
	"heimdall/internal/dora"
	"heimdall/internal/gitlab"
	"heimdall/internal/groups"
)

// DefaultDoraTiers are the deployment tiers counted when none is configured (Amendment E.1).
var DefaultDoraTiers = []string{"PRODUCTION"}

// doraRead is one remembered DAILY read: the rows, or available false for `dora: null`.
type doraRead struct {
	days      []gitlab.DoraDay
	available bool
}

// Dora returns the Performance view of a group over the E.2 range of months (Amendment E.3):
// its summary, change, monthly and weekly buckets, or the unavailable body when GitLab has no
// DORA data for it. The group list is never read. Errors are returned verbatim.
func (s *Service) Dora(ctx context.Context, group string, months int, refresh bool) (api.Dora, error) {
	start, end := dora.Range(s.now(), months)
	read, err := s.cachedDora(ctx, group, start, end, refresh)
	if err != nil {
		return api.Dora{}, err
	}
	return s.doraBody(read, start, end), nil
}

// DoraBreakdown returns the Amendment E.6 breakdown of a group: when it is a card with tiles,
// one sub-team per tile (card order) with its summary from the tile's own cached DORA read
// (a failed read carries its message: fail open), then the projects of the group and its
// subgroups over the range, or its last DoraMaxRangeDays days when longer. A failed group list
// only loses the sub-teams; a failed projects read fails the call. Lists are never nil.
func (s *Service) DoraBreakdown(ctx context.Context, group string, months int, refresh bool) (api.DoraBreakdown, error) {
	start, end := dora.Range(s.now(), months)
	periodStart := start
	if days := int(end.Sub(start).Hours()/24) + 1; days > gitlab.DoraMaxRangeDays {
		periodStart = end.AddDate(0, 0, 1-gitlab.DoraMaxRangeDays)
	}
	out := api.DoraBreakdown{
		Period:   api.DoraRange{Start: periodStart.Format(time.DateOnly), End: end.Format(time.DateOnly)},
		Subteams: []api.DoraSubteam{},
		Projects: []api.DoraProject{},
	}

	if cards, err := s.Groups(ctx, false); err == nil {
		for _, card := range cards {
			if card.FullPath == group {
				for _, tile := range card.Children {
					out.Subteams = append(out.Subteams, api.DoraSubteam{FullPath: tile.FullPath, Name: tile.Name})
				}
				break
			}
		}
	}
	failOpen(len(out.Subteams), func(i int) {
		team := &out.Subteams[i]
		read, err := s.cachedDora(ctx, team.FullPath, start, end, refresh)
		if err != nil {
			team.Error = errorText(err)
			return
		}
		metrics := s.doraBody(read, start, end).Summary.DoraMetrics
		team.Metrics = &metrics
	}, func(i int, msg string) { out.Subteams[i].Error, out.Subteams[i].Metrics = &msg, nil })

	projects, err := s.doraProjects.Get(ctx, cache.Key("doraProjects", group, out.Period.Start, out.Period.End), refresh,
		within(s.readTimeout, func(ctx context.Context) ([]gitlab.DoraProject, error) {
			return s.client.DoraProjects(ctx, group, periodStart, end, s.doraTiers)
		}))
	if err != nil {
		return api.DoraBreakdown{}, err
	}
	for _, p := range projects {
		out.Projects = append(out.Projects, api.DoraProject{
			FullPath: p.FullPath, Name: p.Name, WebURL: p.WebURL, Metrics: dora.FromGitLab(p.Metrics),
		})
	}
	return out, nil
}

// DoraIncidents returns the incidents of a group and its subgroups created or closed since the
// range start (Amendment E.6), newest created first, each with its open time when closed.
// Errors are returned verbatim. Incidents is never nil.
func (s *Service) DoraIncidents(ctx context.Context, group string, months int, refresh bool) (api.DoraIncidents, error) {
	since, _ := dora.Range(s.now(), months)
	incidents, err := s.incidents.Get(ctx, cache.Key("incidents", group, since.Format(time.DateOnly)), refresh,
		within(s.readTimeout, func(ctx context.Context) ([]gitlab.Incident, error) {
			return s.client.Incidents(ctx, group, since)
		}))
	if err != nil {
		return api.DoraIncidents{}, err
	}

	type dated struct {
		api.DoraIncident
		created time.Time
	}
	rows := make([]dated, 0, len(incidents))
	for _, in := range incidents {
		row := dated{DoraIncident: api.DoraIncident{
			IID: in.IID, Title: in.Title, WebURL: in.WebURL, Severity: in.Severity,
			CreatedAt: in.CreatedAt, ClosedAt: in.ClosedAt,
		}}
		row.created, _ = time.Parse(time.RFC3339, in.CreatedAt)
		if in.ClosedAt != nil {
			if closed, err := time.Parse(time.RFC3339, *in.ClosedAt); err == nil && !row.created.IsZero() {
				seconds := closed.Sub(row.created).Seconds()
				row.OpenSeconds = &seconds
			}
		}
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].created.After(rows[j].created) })

	out := api.DoraIncidents{Incidents: make([]api.DoraIncident, len(rows))}
	for i, row := range rows {
		out.Incidents[i] = row.DoraIncident
	}
	return out, nil
}

// DoraTeams returns every offered group (Amendment E.8, Amendment C order: each card then its
// tiles) with its summary over the range, from the same cached reads as Dora
// (≤ groups.MaxInFlight in flight). A failed team read is NOT an error: that team carries the
// message and no summary (fail open). A Groups error is returned verbatim. Teams and Tiers are
// never nil.
func (s *Service) DoraTeams(ctx context.Context, months int, refresh bool) (api.DoraTeams, error) {
	cards, err := s.Groups(ctx, false)
	if err != nil {
		return api.DoraTeams{}, err
	}
	start, end := dora.Range(s.now(), months)
	tiles := offeredTeams(cards)
	teams := make([]api.DoraTeam, len(tiles))
	for i, tile := range tiles {
		teams[i] = api.DoraTeam{FullPath: tile.FullPath, Name: tile.Name}
	}
	failOpen(len(teams), func(i int) {
		team := &teams[i]
		read, err := s.cachedDora(ctx, team.FullPath, start, end, refresh)
		if err != nil {
			team.Error = errorText(err)
			return
		}
		summary := s.doraBody(read, start, end).Summary.DoraMetrics
		team.Available, team.Summary = read.available, &summary
	}, func(i int, msg string) { teams[i].Error, teams[i].Summary, teams[i].Available = &msg, nil, false })

	return api.DoraTeams{
		Range: api.DoraRange{Start: start.Format(time.DateOnly), End: end.Format(time.DateOnly)},
		Tiers: append([]string{}, s.doraTiers...),
		Teams: teams,
	}, nil
}

// cachedDora is the single DAILY read of a group over [start, end], shared by every DORA route.
// The remembered rows are read only.
func (s *Service) cachedDora(ctx context.Context, group string, start, end time.Time, refresh bool) (doraRead, error) {
	key := cache.Key("dora", group, start.Format(time.DateOnly), end.Format(time.DateOnly))
	return s.dora.Get(ctx, key, refresh,
		within(s.readTimeout, func(ctx context.Context) (doraRead, error) {
			days, available, err := s.client.DoraDaily(ctx, group, start, end, s.doraTiers)
			return doraRead{days: days, available: available}, err
		}))
}

// doraBody aggregates a read (dora.Build, or dora.Unavailable) and reports the tiers counted.
func (s *Service) doraBody(read doraRead, start, end time.Time) api.Dora {
	body := dora.Unavailable(start, end)
	if read.available {
		body = dora.Build(read.days, start, end)
	}
	body.Tiers = append([]string{}, s.doraTiers...)
	return body
}

// failOpen runs read(i) for every i < n, at most groups.MaxInFlight at a time, and waits. A read
// that panics is reported to failed with the panic's text instead of crashing the request.
func failOpen(n int, read func(i int), failed func(i int, msg string)) {
	slots := make(chan struct{}, groups.MaxInFlight)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		slots <- struct{}{}
		wg.Add(1)
		go func(i int) {
			defer func() {
				if r := recover(); r != nil {
					failed(i, fmt.Sprint(r))
				}
				<-slots
				wg.Done()
			}()
			read(i)
		}(i)
	}
	wg.Wait()
}

func errorText(err error) *string {
	msg := err.Error()
	return &msg
}
