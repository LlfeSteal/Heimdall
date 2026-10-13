// Package api exposes the HTTP contract. These structs mirror frontend/src/api/types.ts exactly.
package api

type AppConfig struct {
	GroupTerm string `json:"groupTerm"`
	RootGroup string `json:"rootGroup"`
}

type GroupTile struct {
	FullPath string `json:"fullPath"`
	Name     string `json:"name"`
	Segment  string `json:"segment"`
}

type GroupCard struct {
	GroupTile
	Children []GroupTile `json:"children"`
}

type Iteration struct {
	ID        string  `json:"id"`
	IID       string  `json:"iid"`
	Title     string  `json:"title"`
	StartDate *string `json:"startDate"`
	DueDate   *string `json:"dueDate"`
	State     string  `json:"state"`
}

type SeriesPoint struct {
	Date      string  `json:"date"`
	Committed float64 `json:"committed"`
	Delivered float64 `json:"delivered"`
	Remaining float64 `json:"remaining"`
}

type Total struct {
	Weight float64 `json:"weight"`
	Count  float64 `json:"count"`
}

type Totals struct {
	Committed  Total `json:"committed"`
	Delivered  Total `json:"delivered"`
	InProgress Total `json:"inProgress"`
}

type Report struct {
	Series []SeriesPoint `json:"series"`
	Totals Totals        `json:"totals"`
}

type IterationReport struct {
	Iteration
	Report *Report `json:"report"`
	// ReportError is GitLab's verbatim reason when it refused to build this
	// iteration's report (TimeboxReport.error), else nil (JSON null).
	ReportError *string `json:"reportError"`
}

type ErrorBody struct {
	Error string `json:"error"`
}

// PredictabilityScore is a team's §11.2 predictability score.
type PredictabilityScore struct {
	// AverageDeviation is the mean of |committed − delivered| / committed: a FRACTION (0.0875).
	AverageDeviation float64 `json:"averageDeviation"`
	// AverageDifference is the mean of committed − delivered, SIGNED points (positive ⇒ under-delivered).
	AverageDifference float64 `json:"averageDifference"`
	// MedianVelocity is the median of the delivered workloads.
	MedianVelocity float64 `json:"medianVelocity"`
	// CompliantShare is the PERCENT (0…100) of iterations whose deviation is strictly below 10 %.
	CompliantShare float64 `json:"compliantShare"`
	AnalysedCount  int     `json:"analysedCount"`
}

// TeamPredictability is one offered group (card or tile) and its score; Score is nil when it
// has none (§11.2 "No score").
type TeamPredictability struct {
	FullPath string               `json:"fullPath"`
	Name     string               `json:"name"`
	Score    *PredictabilityScore `json:"score"`
}

// PredictabilitySummary averages the scored teams, each team weighing the same. The averages
// are nil when no team is scored.
type PredictabilitySummary struct {
	TeamsScored      int      `json:"teamsScored"`
	TeamsTotal       int      `json:"teamsTotal"`
	AverageDeviation *float64 `json:"averageDeviation"` // a FRACTION, like PredictabilityScore's
	CompliantShare   *float64 `json:"compliantShare"`   // a PERCENT
}

// Predictability is the body of GET /api/predictability (Amendment C).
type Predictability struct {
	Window  int                   `json:"window"` // closed iterations scored per team (§2.3: 4)
	Teams   []TeamPredictability  `json:"teams"`
	Summary PredictabilitySummary `json:"summary"`
}
