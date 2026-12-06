package dora

import (
	"math"
	"time"

	"heimdall/internal/api"
	"heimdall/internal/gitlab"
)

// The Amendment F windows: the last PaceCurrentWeeks complete ISO weeks against the median of
// the PaceBaselineWeeks complete weeks before them. Within PaceStableBand percent, the pace is
// stable.
const (
	PaceCurrentWeeks  = 4
	PaceBaselineWeeks = 12
	PaceStableBand    = 2.0
)

// PaceMonths is the range read for the pace: the default one, so the read is shared with the
// Performance view (it holds more than PaceCurrentWeeks + PaceBaselineWeeks complete weeks).
const PaceMonths = DefaultMonths

// Pace is the Amendment F pace of the counted teams, each given by its Weekly buckets over the
// same range: Weeks, Current, Baseline, Change, Trend and TeamsCounted are set, the rest is left
// to the caller. Partial weeks are left out. Change and Trend are nil without both full windows.
func Pace(teams [][]api.DoraBucket) api.DoraPace {
	out := api.DoraPace{Weeks: []api.DoraPaceWeek{}, TeamsCounted: len(teams)}
	if len(teams) == 0 {
		return out
	}
	totals := map[string]float64{}
	for _, weekly := range teams {
		for _, b := range weekly {
			if !b.Partial {
				totals[b.Start] += b.Deployments
			}
		}
	}
	n := float64(len(teams))
	for _, b := range teams[0] {
		if !b.Partial {
			perTeam := totals[b.Start] / n
			out.Weeks = append(out.Weeks, api.DoraPaceWeek{Start: b.Start, End: b.End, Deployments: totals[b.Start], PerTeam: &perTeam})
		}
	}
	if keep := PaceCurrentWeeks + PaceBaselineWeeks; len(out.Weeks) > keep {
		out.Weeks = out.Weeks[len(out.Weeks)-keep:]
	}
	split := max(len(out.Weeks)-PaceCurrentWeeks, 0)
	out.Baseline = paceWindow(out.Weeks[:split], n, median)
	out.Current = paceWindow(out.Weeks[split:], n, mean)
	if out.Baseline.Weeks == PaceBaselineWeeks && out.Current.Weeks == PaceCurrentWeeks {
		out.Change, out.Trend = paceTrend(*out.Current.PerTeam, *out.Baseline.PerTeam)
	}
	return out
}

// TeamPace is one team's pace from its Weekly buckets: deployments per week over Current and
// Baseline, and their Change and Trend.
func TeamPace(weekly []api.DoraBucket) (current, baseline, change *float64, trend *string) {
	p := Pace([][]api.DoraBucket{weekly})
	return p.Current.PerTeam, p.Baseline.PerTeam, p.Change, p.Trend
}

// paceWindow is a run of weeks and its deployments per week, aggregated by agg over the weeks'
// totals; per team divides by the n counted teams.
func paceWindow(weeks []api.DoraPaceWeek, n float64, agg func([]float64) *float64) api.DoraPaceWindow {
	w := api.DoraPaceWindow{Weeks: len(weeks)}
	if len(weeks) == 0 {
		return w
	}
	values := make([]float64, len(weeks))
	for i, week := range weeks {
		values[i] = week.Deployments
	}
	total := agg(values)
	perTeam := *total / n
	w.Start, w.End, w.Total, w.PerTeam = &weeks[0].Start, &weeks[len(weeks)-1].End, total, &perTeam
	return w
}

// paceTrend compares current to baseline: the change in percent, "stable" within PaceStableBand,
// both ends included. Without history (a baseline of 0) there is nothing to compare: 0 %, stable.
func paceTrend(current, baseline float64) (*float64, *string) {
	change := 0.0
	if baseline != 0 {
		change = (current - baseline) / baseline * 100
	}
	return &change, trendOf(change, PaceStableBand)
}

// trendOf is "stable" within ±band (both ends included, float noise absorbed), else "up" or "down".
func trendOf(change, band float64) *string {
	trend := "down"
	switch rounded := math.Round(change*1e6) / 1e6; {
	case math.Abs(rounded) <= band:
		trend = "stable"
	case rounded > 0:
		trend = "up"
	}
	return &trend
}

// PaceMetrics is F.5: the lead time, time to restore and change failure rate of days (one team's,
// or the counted teams' together) over the pace's windows, each aggregated as an E.3 bucket
// (medians of the daily durations; incidents / deployments). A window without any restore has a
// time to restore of 0 (nothing to restore). Changes: the lead time's is relative, in percent;
// the time to restore's is the difference, in seconds (1 min → 0 is −60); the rate's is the
// difference of the rates, in percent (11.4 % → 0 % is −11.4). Stable within PaceStableBand (of
// the relative change for the durations); without history (no baseline value, or 0) the Change
// is 0, stable. Change and Trend are nil without both full windows or a current value.
func PaceMetrics(days []gitlab.DoraDay, current, baseline api.DoraPaceWindow) (leadTime, timeToRestore, changeFailureRate api.DoraPaceMetric) {
	cur, base := windowBucket(days, current), windowBucket(days, baseline)
	full := current.Weeks == PaceCurrentWeeks && baseline.Weeks == PaceBaselineWeeks
	metric := func(c, b *float64, compare func(c, b float64) (*float64, *string)) api.DoraPaceMetric {
		m := api.DoraPaceMetric{Current: c, Baseline: b}
		if full && c != nil {
			usual := 0.0 // no history: nothing to compare
			if b != nil {
				usual = *b
			}
			m.Change, m.Trend = compare(*c, usual)
		}
		return m
	}
	restored := func(w api.DoraPaceWindow, v *float64) *float64 {
		if v == nil && w.Start != nil {
			zero := 0.0
			return &zero
		}
		return v
	}
	return metric(cur.LeadTimeForChanges, base.LeadTimeForChanges, paceTrend),
		metric(restored(current, cur.TimeToRestoreService), restored(baseline, base.TimeToRestoreService), durationTrend),
		metric(cur.ChangeFailureRate, base.ChangeFailureRate, rateTrend)
}

// durationTrend compares two durations by their difference, in seconds, its trend by the relative
// change as paceTrend. Without history (a baseline of 0): 0, stable.
func durationTrend(current, baseline float64) (*float64, *string) {
	_, trend := paceTrend(current, baseline)
	change := 0.0
	if baseline != 0 {
		change = current - baseline
	}
	return &change, trend
}

// rateTrend compares two rates (fractions) by their difference, in percent: 0.114 → 0 is −11.4,
// stable within PaceStableBand. Without history (a baseline of 0): 0, stable, as paceTrend.
func rateTrend(current, baseline float64) (*float64, *string) {
	change := 0.0
	if baseline != 0 {
		change = (current - baseline) * 100
	}
	return &change, trendOf(change, PaceStableBand)
}

// windowBucket aggregates days over a window's dates; an empty bucket without a week.
func windowBucket(days []gitlab.DoraDay, w api.DoraPaceWindow) api.DoraBucket {
	if w.Start == nil || w.End == nil {
		return api.DoraBucket{}
	}
	from, errFrom := time.Parse(time.DateOnly, *w.Start)
	to, errTo := time.Parse(time.DateOnly, *w.End)
	if errFrom != nil || errTo != nil {
		return api.DoraBucket{}
	}
	return Aggregate(days, from, to)
}

func mean(values []float64) *float64 {
	if len(values) == 0 {
		return nil
	}
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	m := sum / float64(len(values))
	return &m
}

// Mean, Median and Trend are F.2's window aggregates and F.3's comparison, shared with the flow of
// Amendment G.
func Mean(values []float64) *float64 { return mean(values) }

// Median — see Mean.
func Median(values []float64) *float64 { return median(values) }

// Trend — see Mean: the change of current against baseline in percent and its trend, "stable"
// within PaceStableBand; 0 %, stable, without history (a baseline of 0).
func Trend(current, baseline float64) (*float64, *string) { return paceTrend(current, baseline) }
