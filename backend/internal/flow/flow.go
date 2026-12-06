// Package flow computes the flow of Amendment G: the issues opened and closed per complete ISO
// week, features and defects, the last weeks against the usual flow, with the windows and the
// trend of Amendment F (package dora). It is pure: no GitLab access, no clock.
package flow

import (
	"strings"
	"time"

	"heimdall/internal/api"
	"heimdall/internal/dora"
	"heimdall/internal/gitlab"
)

// Weeks is how many complete ISO weeks the flow reads (G.2): the current and baseline windows.
const Weeks = dora.PaceCurrentWeeks + dora.PaceBaselineWeeks

// Item is a classified issue (G.1): its project's full path, whether it is a defect, and its
// creation and closing times (Closed nil while open; a time GitLab sent unreadable is nil too).
type Item struct {
	Project string
	Defect  bool
	Created *time.Time
	Closed  *time.Time
}

// Since is the first day of the oldest week read: the Monday Weeks weeks before the current
// week's (UTC). The current week, which holds today, is partial and left out.
func Since(now time.Time) time.Time {
	t := now.UTC()
	today := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	monday := today.AddDate(0, 0, -(int(today.Weekday())+6)%7)
	return monday.AddDate(0, 0, -7*Weeks)
}

// Classify merges the issues read for the feature labels and for the defects (their labels and
// the type INCIDENT) into items, each issue once by ID: a defect when any defect read returned it,
// whatever its feature labels (G.1). Order: features' reads first, then defects', first seen.
func Classify(features, defects []gitlab.FlowIssue) []Item {
	defect := map[string]bool{}
	for _, is := range defects {
		defect[is.ID] = true
	}
	out := []Item{}
	seen := map[string]bool{}
	for _, is := range append(append([]gitlab.FlowIssue{}, features...), defects...) {
		if seen[is.ID] {
			continue
		}
		seen[is.ID] = true
		project, _, _ := strings.Cut(is.Reference, "#")
		item := Item{Project: project, Defect: defect[is.ID], Created: parse(&is.CreatedAt)}
		item.Closed = parse(is.ClosedAt)
		out = append(out, item)
	}
	return out
}

// Build is the G.4 body over the Weeks complete weeks from since (Since): every item counted in
// the totals; teams (the offered groups) each get the items of the projects under it and under no
// deeper team. Labels are left to the caller. Lists are never nil.
func Build(items []Item, teams []api.GroupTile, since time.Time) api.Flow {
	weeks := weekly(items, since)
	out := api.Flow{
		Range: api.DoraRange{Start: weeks[0].Start, End: weeks[len(weeks)-1].End},
		Weeks: weeks,
		Teams: []api.FlowTeam{},
	}
	split := len(weeks) - dora.PaceCurrentWeeks
	out.Baseline = api.FlowWindow{Start: weeks[0].Start, End: weeks[split-1].End, Weeks: split}
	out.Current = api.FlowWindow{Start: weeks[split].Start, End: weeks[len(weeks)-1].End, Weeks: dora.PaceCurrentWeeks}
	out.Features, out.Defects = figures(weeks)

	owned := make([][]Item, len(teams))
	for _, it := range items {
		if i := owner(teams, it.Project); i >= 0 {
			owned[i] = append(owned[i], it)
		}
	}
	for i, t := range teams {
		team := api.FlowTeam{FullPath: t.FullPath, Name: t.Name}
		team.Features, team.Defects = figures(weekly(owned[i], since))
		out.Teams = append(out.Teams, team)
	}
	return out
}

// weekly counts the items opened and closed in each of the Weeks weeks from since, oldest first.
func weekly(items []Item, since time.Time) []api.FlowWeek {
	weeks := make([]api.FlowWeek, Weeks)
	for i := range weeks {
		first := since.AddDate(0, 0, 7*i)
		weeks[i] = api.FlowWeek{Start: first.Format(time.DateOnly), End: first.AddDate(0, 0, 6).Format(time.DateOnly)}
	}
	week := func(t *time.Time) int { // the index of t's week, -1 outside
		if t == nil || t.Before(since) {
			return -1
		}
		i := int(t.Sub(since) / (7 * 24 * time.Hour))
		if i >= Weeks {
			return -1
		}
		return i
	}
	for _, it := range items {
		count := func(w *api.FlowWeek) *api.FlowCount {
			if it.Defect {
				return &w.Defects
			}
			return &w.Features
		}
		if i := week(it.Created); i >= 0 {
			count(&weeks[i]).Opened++
		}
		if i := week(it.Closed); i >= 0 {
			count(&weeks[i]).Closed++
		}
	}
	return weeks
}

// figures are the four G.2 metrics of the weeks: features and defects, opened and closed.
func figures(weeks []api.FlowWeek) (features, defects api.FlowFigures) {
	series := func(pick func(api.FlowWeek) int) api.FlowMetric {
		values := make([]float64, len(weeks))
		for i, w := range weeks {
			values[i] = float64(pick(w))
		}
		split := len(values) - dora.PaceCurrentWeeks
		m := api.FlowMetric{Current: *dora.Mean(values[split:]), Baseline: *dora.Median(values[:split])}
		change, trend := dora.Trend(m.Current, m.Baseline)
		m.Change, m.Trend = *change, *trend
		return m
	}
	features.Opened = series(func(w api.FlowWeek) int { return w.Features.Opened })
	features.Closed = series(func(w api.FlowWeek) int { return w.Features.Closed })
	defects.Opened = series(func(w api.FlowWeek) int { return w.Defects.Opened })
	defects.Closed = series(func(w api.FlowWeek) int { return w.Defects.Closed })
	return features, defects
}

// owner is the index of the deepest team holding project (paths compared ignoring case), -1 when
// none does.
func owner(teams []api.GroupTile, project string) int {
	best, depth := -1, -1
	p := strings.ToLower(project) + "/"
	for i, t := range teams {
		prefix := strings.ToLower(strings.Trim(t.FullPath, "/")) + "/"
		if strings.HasPrefix(p, prefix) && len(prefix) > depth {
			best, depth = i, len(prefix)
		}
	}
	return best
}

func parse(ts *string) *time.Time {
	if ts == nil {
		return nil
	}
	t, err := time.Parse(time.RFC3339, *ts)
	if err != nil {
		return nil
	}
	return &t
}
