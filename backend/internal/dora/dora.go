// Package dora turns a group's DAILY DORA rows (heimdall/internal/gitlab) into
// the Performance view's figures (SPEC Amendment E): the range (E.2), the
// buckets and their aggregation (E.3), the change of the newest complete month
// (E.3) and the performance levels (E.4). It is pure: no I/O, no clock — the
// caller passes today.
//
// Units are GitLab's throughout: deployments per day, seconds, and a fraction
// for the change failure rate.
package dora

import (
	"math"
	"sort"
	"time"

	"heimdall/internal/api"
	"heimdall/internal/gitlab"
)

// DefaultMonths is the range of the view when none is asked for (E.2).
const DefaultMonths = 6

// ValidMonths reports whether months is an offered range: 3, 6 or 12 (E.2).
func ValidMonths(months int) bool {
	return months == 3 || months == 6 || months == 12
}

// Range is the E.2 range ending today: the 1st of the month `months` months
// before today's month → today, both UTC midnights. today is taken as its UTC
// calendar day (ledger #9); its time of day is ignored.
func Range(today time.Time, months int) (start, end time.Time) {
	t := today.UTC()
	end = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	start = time.Date(t.Year(), t.Month()-time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	return start, end
}

// Metric names a DORA metric; the values are the E.8 JSON field names.
type Metric string

const (
	DeploymentFrequency  Metric = "deploymentFrequency"
	LeadTimeForChanges   Metric = "leadTimeForChanges"
	TimeToRestoreService Metric = "timeToRestoreService"
	ChangeFailureRate    Metric = "changeFailureRate"
)

// The E.4 performance levels, as the E.8 JSON values.
const (
	Elite  = "elite"
	High   = "high"
	Medium = "medium"
	Low    = "low"
)

const (
	hour = 3600.0
	day  = 24 * hour
)

// Level is the E.4 performance level of value v of metric m (DORA report
// thresholds). Deployment frequency is per day, the durations are seconds,
// the change failure rate is a fraction.
func Level(m Metric, v float64) string {
	switch m {
	case DeploymentFrequency:
		switch {
		case v >= 1:
			return Elite
		case v >= 1.0/7:
			return High
		case v >= 1.0/30:
			return Medium
		}
	case LeadTimeForChanges:
		switch {
		case v < day:
			return Elite
		case v <= 7*day:
			return High
		case v <= 30*day:
			return Medium
		}
	case TimeToRestoreService:
		switch {
		case v < hour:
			return Elite
		case v < day:
			return High
		case v <= 7*day:
			return Medium
		}
	case ChangeFailureRate:
		switch {
		case v <= 0.05:
			return Elite
		case v <= 0.10:
			return High
		case v <= 0.15:
			return Medium
		}
	}
	return Low
}

// Rated is the value v of metric m with its level; both nil when v is nil.
// The value is copied.
func Rated(m Metric, v *float64) api.DoraMetric {
	if v == nil {
		return api.DoraMetric{}
	}
	value, level := *v, Level(m, *v)
	return api.DoraMetric{Value: &value, Level: &level}
}

// FromGitLab rates the four values GitLab sent for a project (interval ALL, E.6).
func FromGitLab(m gitlab.DoraMetrics) api.DoraMetrics {
	return api.DoraMetrics{
		DeploymentFrequency:  Rated(DeploymentFrequency, m.DeploymentFrequency),
		LeadTimeForChanges:   Rated(LeadTimeForChanges, m.LeadTimeForChanges),
		TimeToRestoreService: Rated(TimeToRestoreService, m.TimeToRestoreService),
		ChangeFailureRate:    Rated(ChangeFailureRate, m.ChangeFailureRate),
	}
}

// Metrics rates the four values of a bucket.
func Metrics(b api.DoraBucket) api.DoraMetrics {
	return FromGitLab(gitlab.DoraMetrics{
		DeploymentFrequency:  b.DeploymentFrequency,
		LeadTimeForChanges:   b.LeadTimeForChanges,
		TimeToRestoreService: b.TimeToRestoreService,
		ChangeFailureRate:    b.ChangeFailureRate,
	})
}

// Aggregate is the E.3 bucket of the days [from, to] (UTC midnights): the
// rows dated outside it are ignored and a day without a row counts as a day
// without deployment, incident or duration. Partial is left false (Monthly
// and Weekly set it).
func Aggregate(days []gitlab.DoraDay, from, to time.Time) api.DoraBucket {
	first, last := from.Format(time.DateOnly), to.Format(time.DateOnly)
	b := api.DoraBucket{Start: first, End: last}
	var leadTimes, restoreTimes []float64
	for _, d := range days {
		if d.Date < first || d.Date > last {
			continue
		}
		deployments := value(d.DeploymentFrequency)
		b.Deployments += deployments
		if d.ChangeFailureRate != nil {
			b.Incidents += roundCount(*d.ChangeFailureRate * math.Max(deployments, 1))
		}
		if d.LeadTimeForChanges != nil {
			leadTimes = append(leadTimes, *d.LeadTimeForChanges)
		}
		if d.TimeToRestoreService != nil {
			restoreTimes = append(restoreTimes, *d.TimeToRestoreService)
		}
	}
	frequency := b.Deployments / float64(daysBetween(from, to)+1)
	b.DeploymentFrequency = &frequency
	b.LeadTimeForChanges = median(leadTimes)
	b.TimeToRestoreService = median(restoreTimes)
	if b.Deployments > 0 || b.Incidents > 0 {
		cfr := b.Incidents / math.Max(b.Deployments, 1)
		b.ChangeFailureRate = &cfr
	}
	return b
}

// Monthly is one bucket per calendar month touching [start, end], oldest
// first, each cut to the range. Never nil.
func Monthly(days []gitlab.DoraDay, start, end time.Time) []api.DoraBucket {
	return buckets(days, start, end, func(d time.Time) time.Time {
		return time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
	}, func(first time.Time) time.Time {
		return first.AddDate(0, 1, -1)
	})
}

// Weekly is one bucket per ISO week (Monday → Sunday) touching [start, end],
// oldest first, each cut to the range. Never nil.
func Weekly(days []gitlab.DoraDay, start, end time.Time) []api.DoraBucket {
	return buckets(days, start, end, func(d time.Time) time.Time {
		return d.AddDate(0, 0, -(int(d.Weekday())+6)%7) // back to Monday
	}, func(first time.Time) time.Time {
		return first.AddDate(0, 0, 6)
	})
}

// buckets cuts [start, end] into calendar periods: periodStart gives the first
// day of the period holding a day, periodEnd the last day of a period from its
// first. A bucket is partial when cut by the range, or when it holds end
// (today: its data are still coming in, E.3).
func buckets(days []gitlab.DoraDay, start, end time.Time, periodStart func(time.Time) time.Time, periodEnd func(time.Time) time.Time) []api.DoraBucket {
	out := []api.DoraBucket{}
	for first := periodStart(start); !first.After(end); first = periodEnd(first).AddDate(0, 0, 1) {
		from, to := first, periodEnd(first)
		partial := from.Before(start) || !to.Before(end)
		from, to = later(from, start), earlier(to, end)
		b := Aggregate(days, from, to)
		b.Partial = partial
		out = append(out, b)
	}
	return out
}

// Change is the E.3 change of each metric, in percent: the newest complete
// month against the month before it. A metric's change is nil when either
// value is nil or the previous one is 0, all nil without two months to compare.
func Change(monthly []api.DoraBucket) api.DoraChange {
	last := -1
	for i := len(monthly) - 1; i >= 0; i-- {
		if !monthly[i].Partial {
			last = i
			break
		}
	}
	if last < 1 {
		return api.DoraChange{}
	}
	cur, prev := monthly[last], monthly[last-1]
	return api.DoraChange{
		DeploymentFrequency:  percentChange(prev.DeploymentFrequency, cur.DeploymentFrequency),
		LeadTimeForChanges:   percentChange(prev.LeadTimeForChanges, cur.LeadTimeForChanges),
		TimeToRestoreService: percentChange(prev.TimeToRestoreService, cur.TimeToRestoreService),
		ChangeFailureRate:    percentChange(prev.ChangeFailureRate, cur.ChangeFailureRate),
	}
}

// Build is the GET /api/dora body of an available group over [start, end].
// Tiers is left nil: the service sets it.
func Build(days []gitlab.DoraDay, start, end time.Time) api.Dora {
	summary := Aggregate(days, start, end)
	monthly := Monthly(days, start, end)
	return api.Dora{
		Available: true,
		Range:     rangeOf(start, end),
		Summary: api.DoraSummary{
			DoraMetrics: Metrics(summary),
			Deployments: summary.Deployments,
			Incidents:   summary.Incidents,
		},
		Change:  Change(monthly),
		Monthly: monthly,
		Weekly:  Weekly(days, start, end),
	}
}

// Unavailable is the GET /api/dora body when GitLab answered `dora: null`:
// every value null, no bucket. Tiers is left nil: the service sets it.
func Unavailable(start, end time.Time) api.Dora {
	return api.Dora{
		Range:   rangeOf(start, end),
		Monthly: []api.DoraBucket{},
		Weekly:  []api.DoraBucket{},
	}
}

func rangeOf(start, end time.Time) api.DoraRange {
	return api.DoraRange{Start: start.Format(time.DateOnly), End: end.Format(time.DateOnly)}
}

func percentChange(prev, cur *float64) *float64 {
	if prev == nil || cur == nil || *prev == 0 {
		return nil
	}
	v := (*cur - *prev) / *prev * 100
	return &v
}

// median is the middle value, the mean of the two middle values for an even
// count; nil when there is none.
func median(values []float64) *float64 {
	if len(values) == 0 {
		return nil
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	n := len(sorted)
	m := sorted[n/2]
	if n%2 == 0 {
		m = (sorted[n/2-1] + sorted[n/2]) / 2
	}
	return &m
}

// roundCount rounds a day's incident count, half up, after absorbing the
// float noise of rate × deployments (1/3 × 3).
func roundCount(v float64) float64 {
	return math.Round(math.Round(v*1e6) / 1e6)
}

func value(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

func daysBetween(from, to time.Time) int {
	return int(math.Round(to.Sub(from).Hours() / 24))
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
