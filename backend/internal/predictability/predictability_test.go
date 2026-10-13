package predictability

import (
	"math"
	"testing"

	"heimdall/internal/api"
)

// scored is a closed iteration with a report (committed, delivered), like testkit.ts' scored().
func scored(committed, delivered float64) api.IterationReport {
	return api.IterationReport{
		Iteration: api.Iteration{State: "closed"},
		Report: &api.Report{Totals: api.Totals{
			Committed: api.Total{Weight: committed},
			Delivered: api.Total{Weight: delivered},
		}},
	}
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-12 }

// §15.3 conformance vector, newest first: (committed, delivered) = (50,45) (40,40) (30,24) (20,21).
func vector() []api.IterationReport {
	return []api.IterationReport{scored(50, 45), scored(40, 40), scored(30, 24), scored(20, 21)}
}

func TestConformanceVector(t *testing.T) {
	s := Score(vector())
	if s == nil {
		t.Fatal("want a score")
	}
	if !near(s.AverageDeviation, 0.0875) || !near(s.AverageDifference, 2.5) || s.MedianVelocity != 32 ||
		s.CompliantShare != 50 || s.AnalysedCount != 4 {
		t.Errorf("got %+v, want 0.0875 / 2.5 / 32 / 50 / 4", *s)
	}
}

func TestOnlyTheFourMostRecentClosedIterations(t *testing.T) {
	current := api.IterationReport{Iteration: api.Iteration{State: "current"}, Report: scored(10, 0).Report}
	upcoming := api.IterationReport{Iteration: api.Iteration{State: "upcoming"}}
	reports := append([]api.IterationReport{upcoming, current}, vector()...)
	reports = append(reports, scored(100, 0)) // a fifth closed iteration: out of the window
	s := Score(reports)
	if s == nil || s.AnalysedCount != 4 || !near(s.AverageDeviation, 0.0875) {
		t.Errorf("got %+v, want the vector's score only", s)
	}
}

func TestSkipsMissingReportsAndZeroCommitment(t *testing.T) {
	noReport := api.IterationReport{Iteration: api.Iteration{State: "closed"}}
	s := Score([]api.IterationReport{noReport, scored(0, 5), scored(10, 10)})
	if s == nil || s.AnalysedCount != 1 || s.AverageDeviation != 0 || s.CompliantShare != 100 {
		t.Errorf("got %+v", s)
	}
	// Skipped iterations still use up the window: only the 4 first closed ones are looked at.
	if s := Score([]api.IterationReport{noReport, noReport, noReport, noReport, scored(10, 10)}); s != nil {
		t.Errorf("got %+v, want no score", *s)
	}
}

func TestNoScore(t *testing.T) {
	if s := Score(nil); s != nil {
		t.Errorf("no iteration: got %+v", *s)
	}
	open := api.IterationReport{Iteration: api.Iteration{State: "current"}, Report: scored(10, 5).Report}
	if s := Score([]api.IterationReport{open}); s != nil {
		t.Errorf("no closed iteration: got %+v", *s)
	}
}

func TestCompliantIsStrictlyBelowTenPercent(t *testing.T) {
	// Exactly 10 % is not compliant, even computed with float noise (0.1 from 100/90 sums).
	if s := Score([]api.IterationReport{scored(100, 90)}); s.CompliantShare != 0 {
		t.Errorf("10 %%: got %v %% compliant", s.CompliantShare)
	}
	if s := Score([]api.IterationReport{scored(100, 90.5)}); s.CompliantShare != 100 {
		t.Errorf("9.5 %%: got %v %% compliant", s.CompliantShare)
	}
}

func TestSummarize(t *testing.T) {
	a := &api.PredictabilityScore{AverageDeviation: 0.1, CompliantShare: 50}
	b := &api.PredictabilityScore{AverageDeviation: 0.2, CompliantShare: 100}
	s := Summarize([]api.TeamPredictability{{Score: a}, {Score: nil}, {Score: b}})
	if s.TeamsScored != 2 || s.TeamsTotal != 3 || s.AverageDeviation == nil || !near(*s.AverageDeviation, 0.15) || *s.CompliantShare != 75 {
		t.Errorf("got %+v", s)
	}
	none := Summarize([]api.TeamPredictability{{}})
	if none.TeamsScored != 0 || none.TeamsTotal != 1 || none.AverageDeviation != nil || none.CompliantShare != nil {
		t.Errorf("no team scored: got %+v", none)
	}
}

func TestMedian(t *testing.T) {
	if got := median([]float64{45, 21, 40, 24}); got != 32 {
		t.Errorf("even: %v", got)
	}
	if got := median([]float64{3, 1, 2}); got != 2 {
		t.Errorf("odd: %v", got)
	}
	if got := median(nil); got != 0 {
		t.Errorf("empty: %v", got)
	}
}
