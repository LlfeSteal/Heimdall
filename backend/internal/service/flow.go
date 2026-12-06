package service

import (
	"context"
	"errors"
	"sync"
	"time"

	"heimdall/internal/api"
	"heimdall/internal/cache"
	"heimdall/internal/flow"
	"heimdall/internal/gitlab"
)

// Flow returns the flow of features and defects of the root group (Amendment G): its issues
// opened and closed per complete week, the last weeks against the usual flow, and each offered
// group's share. The issues are read once per label and once for the type INCIDENT (at most
// groups.MaxInFlight at a time), as one cached read; any failed read fails it, and a Groups
// error is returned verbatim. Lists are never nil.
func (s *Service) Flow(ctx context.Context, refresh bool) (api.Flow, error) {
	cards, err := s.Groups(ctx, false)
	if err != nil {
		return api.Flow{}, err
	}
	since := flow.Since(s.now())
	items, err := s.flow.Get(ctx, cache.Key("flow", s.root, since.Format(time.DateOnly)), refresh,
		within(s.readTimeout, func(ctx context.Context) ([]flow.Item, error) {
			return s.readFlow(ctx, since)
		}))
	if err != nil {
		return api.Flow{}, err
	}
	out := flow.Build(items, offeredTeams(cards), since)
	out.Labels = api.FlowLabels{Features: append([]string{}, s.featureLabels...), Defects: append([]string{}, s.defectLabels...)}
	return out, nil
}

// readFlow runs every flow read of the root group concurrently, the first failure cancelling the
// others, and classifies the issues (G.1).
func (s *Service) readFlow(ctx context.Context, since time.Time) ([]flow.Item, error) {
	filters := []gitlab.FlowFilter{}
	for _, l := range s.featureLabels {
		filters = append(filters, gitlab.FlowFilter{Label: l})
	}
	defectsFrom := len(filters)
	for _, l := range s.defectLabels {
		filters = append(filters, gitlab.FlowFilter{Label: l})
	}
	filters = append(filters, gitlab.FlowFilter{Incidents: true})

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make([][]gitlab.FlowIssue, len(filters))
	var (
		once     sync.Once
		firstErr error
	)
	failOpen(len(filters), func(i int) {
		issues, err := s.client.FlowIssues(ctx, s.root, filters[i], since)
		if err != nil {
			once.Do(func() { firstErr = err; cancel() })
			return
		}
		results[i] = issues
	}, func(i int, msg string) {
		once.Do(func() { firstErr = errors.New(msg); cancel() })
	})
	if firstErr != nil {
		return nil, firstErr
	}
	features, defects := []gitlab.FlowIssue{}, []gitlab.FlowIssue{}
	for i, r := range results {
		if i < defectsFrom {
			features = append(features, r...)
		} else {
			defects = append(defects, r...)
		}
	}
	return flow.Classify(features, defects), nil
}
