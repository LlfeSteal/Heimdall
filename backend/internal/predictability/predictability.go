// Package predictability computes the §11.2 predictability score on the server, for
// GET /api/predictability (Amendment C). It is a faithful port of
// frontend/src/domain/predictability.ts (and the helpers of frontend/src/domain/stats.ts),
// which the UI keeps using: keep both in sync.
package predictability

import (
	"math"
	"sort"

	"heimdall/internal/api"
)

// Window is the §2.3 predictability window: the last 4 closed iterations.
const Window = 4

// CompliantThreshold: an iteration is compliant iff its deviation (a fraction) is STRICTLY
// below 0.10 (§2.3).
const CompliantThreshold = 0.1

// ClosedForScore is the §11.2 selector: the iterations whose state is "closed" from the
// NEWEST-FIRST list, at most the first max, in list order.
func ClosedForScore(reports []api.IterationReport, max int) []api.IterationReport {
	closed := make([]api.IterationReport, 0, max)
	for _, it := range reports {
		if len(closed) == max {
			break
		}
		if it.State == "closed" {
			closed = append(closed, it)
		}
	}
	return closed
}

// Score is the §11.2 score of a group from its newest-first reports: the Window most recently
// closed iterations, skipping those without a report or with no committed workload. nil when
// nothing is recorded ("No score", a distinct state, never zero).
func Score(reports []api.IterationReport) *api.PredictabilityScore {
	var deviations, differences, delivered []float64
	compliant := 0
	for _, it := range ClosedForScore(reports, Window) {
		if it.Report == nil || it.Report.Totals.Committed.Weight <= 0 {
			continue
		}
		c := it.Report.Totals.Committed.Weight
		d := it.Report.Totals.Delivered.Weight
		deviation := math.Abs(c-d) / c
		deviations = append(deviations, deviation)
		differences = append(differences, c-d)
		delivered = append(delivered, d)
		// Strict "< 10 %", compared after settling float noise so it cannot flip the boundary.
		if settle(deviation) < CompliantThreshold {
			compliant++
		}
	}
	if len(deviations) == 0 {
		return nil
	}
	return &api.PredictabilityScore{
		AverageDeviation:  mean(deviations),
		AverageDifference: mean(differences),
		MedianVelocity:    median(delivered),
		CompliantShare:    float64(compliant) / float64(len(deviations)) * 100,
		AnalysedCount:     len(deviations),
	}
}

// Summarize averages the scored teams (each team weighs the same).
func Summarize(teams []api.TeamPredictability) api.PredictabilitySummary {
	summary := api.PredictabilitySummary{TeamsTotal: len(teams)}
	var deviations, shares []float64
	for _, team := range teams {
		if team.Score != nil {
			deviations = append(deviations, team.Score.AverageDeviation)
			shares = append(shares, team.Score.CompliantShare)
		}
	}
	summary.TeamsScored = len(deviations)
	if len(deviations) > 0 {
		deviation, share := mean(deviations), mean(shares)
		summary.AverageDeviation, summary.CompliantShare = &deviation, &share
	}
	return summary
}

// settle rounds to 9 decimals so business thresholds are not flipped by floating-point noise.
func settle(x float64) float64 {
	return math.Round(x*1e9) / 1e9
}

// mean is the arithmetic mean; empty input → 0.
func mean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

// median of values (not mutated): odd count → the middle value, even count → the mean of the
// two middle values; empty input → 0.
func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}
