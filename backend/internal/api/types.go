// Package api exposes the HTTP contract. These structs mirror frontend/src/api/types.ts exactly.
package api

type AppConfig struct {
	GroupTerm string `json:"groupTerm"`
	RootGroup string `json:"rootGroup"`
	// GitLabURL is the configured GITLAB_URL (the Performance view links to GitLab), "" in mock mode.
	GitLabURL string `json:"gitlabUrl"`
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

// BlockedIssue is an open issue of a sprint whose GitLab status is a blocked one (Amendment D).
type BlockedIssue struct {
	IID    string `json:"iid"`
	Title  string `json:"title"`
	WebURL string `json:"webUrl"`
	Status string `json:"status"` // as GitLab writes it
}

// SprintBlocked is the body of GET /api/iterations/blocked: the blocked issues of one sprint.
type SprintBlocked struct {
	Statuses  []string       `json:"statuses"`  // the statuses counted as blocked
	OpenCount int            `json:"openCount"` // open issues in the sprint
	Blocked   []BlockedIssue `json:"blocked"`
}

// TeamBlocked is one offered group (card or tile) and the blocked issues of its open sprint;
// Error is GitLab's message when that team's read failed (fail open).
type TeamBlocked struct {
	FullPath  string         `json:"fullPath"`
	Name      string         `json:"name"`
	Sprints   []string       `json:"sprints"` // titles of its current iterations
	OpenCount int            `json:"openCount"`
	Blocked   []BlockedIssue `json:"blocked"`
	Error     *string        `json:"error"`
}

// BlockedSummary totals the teams' blocked issues.
type BlockedSummary struct {
	Blocked          int `json:"blocked"`
	TeamsWithBlocked int `json:"teamsWithBlocked"`
	TeamsTotal       int `json:"teamsTotal"`
}

// Blocked is the body of GET /api/blocked (Amendment D).
type Blocked struct {
	Statuses []string       `json:"statuses"`
	Teams    []TeamBlocked  `json:"teams"`
	Summary  BlockedSummary `json:"summary"`
}

// DoraMetric is one DORA value with its performance level (Amendment E.4); both nil when GitLab
// has no value.
type DoraMetric struct {
	Value *float64 `json:"value"`
	Level *string  `json:"level"` // "elite" | "high" | "medium" | "low"
}

// DoraMetrics is the four rated DORA values.
type DoraMetrics struct {
	DeploymentFrequency  DoraMetric `json:"deploymentFrequency"`  // per day
	LeadTimeForChanges   DoraMetric `json:"leadTimeForChanges"`   // seconds
	TimeToRestoreService DoraMetric `json:"timeToRestoreService"` // seconds
	ChangeFailureRate    DoraMetric `json:"changeFailureRate"`    // a FRACTION
}

// DoraSummary is the whole range: its rated values and the counts behind them.
type DoraSummary struct {
	DoraMetrics
	Deployments float64 `json:"deployments"`
	Incidents   float64 `json:"incidents"`
}

// DoraChange is each metric's change in PERCENT, newest complete month against the one before it;
// nil when it cannot be computed.
type DoraChange struct {
	DeploymentFrequency  *float64 `json:"deploymentFrequency"`
	LeadTimeForChanges   *float64 `json:"leadTimeForChanges"`
	TimeToRestoreService *float64 `json:"timeToRestoreService"`
	ChangeFailureRate    *float64 `json:"changeFailureRate"`
}

// DoraBucket is one month or ISO week of the range (Amendment E.3), raw values. Start and End are
// YYYY-MM-DD, cut to the range; Partial when cut or holding today.
type DoraBucket struct {
	Start                string   `json:"start"`
	End                  string   `json:"end"`
	Partial              bool     `json:"partial"`
	Deployments          float64  `json:"deployments"`
	Incidents            float64  `json:"incidents"`
	DeploymentFrequency  *float64 `json:"deploymentFrequency"`
	LeadTimeForChanges   *float64 `json:"leadTimeForChanges"`
	TimeToRestoreService *float64 `json:"timeToRestoreService"`
	ChangeFailureRate    *float64 `json:"changeFailureRate"`
}

// DoraRange is a period of calendar days, both included (YYYY-MM-DD).
type DoraRange struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// Dora is the body of GET /api/dora (Amendment E.8). When GitLab has no DORA data for the group
// (licence or permission), Available is false, every value null and the lists empty.
type Dora struct {
	Available bool         `json:"available"`
	Tiers     []string     `json:"tiers"` // the deployment tiers counted
	Range     DoraRange    `json:"range"`
	Summary   DoraSummary  `json:"summary"`
	Change    DoraChange   `json:"change"`
	Monthly   []DoraBucket `json:"monthly"`
	Weekly    []DoraBucket `json:"weekly"`
}

// DoraSubteam is a tile of the card being viewed with its summary values; Metrics is nil and Error
// GitLab's message when its read failed (fail open).
type DoraSubteam struct {
	FullPath string       `json:"fullPath"`
	Name     string       `json:"name"`
	Metrics  *DoraMetrics `json:"metrics"`
	Error    *string      `json:"error"`
}

// DoraProject is a project of the group with GitLab's values over the breakdown period.
type DoraProject struct {
	FullPath string      `json:"fullPath"`
	Name     string      `json:"name"`
	WebURL   string      `json:"webUrl"`
	Metrics  DoraMetrics `json:"metrics"`
}

// DoraBreakdown is the body of GET /api/dora/breakdown (Amendment E.6). Period is the projects'
// period: the range, or its last 180 days when longer.
type DoraBreakdown struct {
	Period   DoraRange     `json:"period"`
	Subteams []DoraSubteam `json:"subteams"`
	Projects []DoraProject `json:"projects"`
}

// DoraIncident is an incident created or closed in the range. OpenSeconds is closedAt − createdAt
// for a closed incident, else nil.
type DoraIncident struct {
	IID         string   `json:"iid"`
	Title       string   `json:"title"`
	WebURL      string   `json:"webUrl"`
	Severity    string   `json:"severity"` // GitLab's value: UNKNOWN, LOW, MEDIUM, HIGH, CRITICAL
	CreatedAt   string   `json:"createdAt"`
	ClosedAt    *string  `json:"closedAt"`
	OpenSeconds *float64 `json:"openSeconds"`
}

// DoraIncidents is the body of GET /api/dora/incidents, newest first.
type DoraIncidents struct {
	Incidents []DoraIncident `json:"incidents"`
}

// DoraTeam is one offered group (card or tile) and its summary values; Summary is nil and Error
// GitLab's message when its read failed (fail open).
type DoraTeam struct {
	FullPath  string       `json:"fullPath"`
	Name      string       `json:"name"`
	Available bool         `json:"available"`
	Summary   *DoraMetrics `json:"summary"`
	Error     *string      `json:"error"`
}

// DoraTeams is the body of GET /api/dora/teams (Amendment E.8).
type DoraTeams struct {
	Range DoraRange  `json:"range"`
	Tiers []string   `json:"tiers"`
	Teams []DoraTeam `json:"teams"`
}

// DoraPaceWindow is a run of complete ISO weeks (Amendment F) and its deployments per week: per
// counted team, and for all of them. Both nil without a week or a counted team.
type DoraPaceWindow struct {
	Start   *string  `json:"start"`
	End     *string  `json:"end"`
	Weeks   int      `json:"weeks"`
	PerTeam *float64 `json:"perTeam"`
	Total   *float64 `json:"total"`
}

// DoraPaceWeek is one complete ISO week: the deployments of the counted teams, and per team.
type DoraPaceWeek struct {
	Start       string   `json:"start"`
	End         string   `json:"end"`
	Deployments float64  `json:"deployments"`
	PerTeam     *float64 `json:"perTeam"`
}

// DoraPaceMetric is one of the other three metrics over the pace's windows (Amendment F.5): the
// value of Current and of Baseline (seconds, or a FRACTION for the change failure rate; a time to
// restore of 0 without any restore), their Change (the lead time's relative, in PERCENT; the time
// to restore's the difference, in SECONDS; the change failure rate's the difference of the rates,
// in PERCENT) and the Trend of the value
// ("up" | "down" | "stable"). Values are nil for a window without any; Change and Trend nil
// without both full windows.
type DoraPaceMetric struct {
	Current  *float64 `json:"current"`
	Baseline *float64 `json:"baseline"`
	Change   *float64 `json:"change"`
	Trend    *string  `json:"trend"`
}

// DoraPaceTeam is one team's pace (deployments per week) and other metrics; Current, Baseline,
// Change and Trend are nil, and the metrics empty, when it is not counted (no DORA data, or
// Error: GitLab's message, fail open).
type DoraPaceTeam struct {
	FullPath          string         `json:"fullPath"`
	Name              string         `json:"name"`
	Available         bool           `json:"available"`
	Current           *float64       `json:"current"`
	Baseline          *float64       `json:"baseline"`
	Change            *float64       `json:"change"` // PERCENT
	Trend             *string        `json:"trend"`  // "up" | "down" | "stable"
	LeadTime          DoraPaceMetric `json:"leadTime"`
	TimeToRestore     DoraPaceMetric `json:"timeToRestore"`
	ChangeFailureRate DoraPaceMetric `json:"changeFailureRate"`
	Error             *string        `json:"error"`
}

// DoraPace is the body of GET /api/dora/pace (Amendment F): the teams' deployments per week over
// the last complete weeks (Current) against the usual pace (Baseline: the median week before).
type DoraPace struct {
	Range    DoraRange      `json:"range"`
	Tiers    []string       `json:"tiers"`
	Weeks    []DoraPaceWeek `json:"weeks"` // oldest first, Baseline's then Current's
	Current  DoraPaceWindow `json:"current"`
	Baseline DoraPaceWindow `json:"baseline"`
	Change   *float64       `json:"change"` // PERCENT, Current against Baseline
	Trend    *string        `json:"trend"`  // "up" | "down" | "stable"
	// The other three metrics of the counted teams' days together, over the same windows (F.5).
	LeadTime          DoraPaceMetric `json:"leadTime"`
	TimeToRestore     DoraPaceMetric `json:"timeToRestore"`
	ChangeFailureRate DoraPaceMetric `json:"changeFailureRate"`
	TeamsCounted      int            `json:"teamsCounted"`
	TeamsTotal        int            `json:"teamsTotal"`
	Teams             []DoraPaceTeam `json:"teams"`
}

// FlowCount is a week's issues of one kind (Amendment G): opened (created) and closed in it.
type FlowCount struct {
	Opened int `json:"opened"`
	Closed int `json:"closed"`
}

// FlowWeek is one complete ISO week of the flow.
type FlowWeek struct {
	Start    string    `json:"start"`
	End      string    `json:"end"`
	Features FlowCount `json:"features"`
	Defects  FlowCount `json:"defects"`
}

// FlowWindow is a run of complete ISO weeks of the flow (G.2): its first and last days.
type FlowWindow struct {
	Start string `json:"start"`
	End   string `json:"end"`
	Weeks int    `json:"weeks"`
}

// FlowMetric is issues per week over the windows (G.2): Current (the mean of its weeks), Baseline
// (the median of its weeks), Change (PERCENT) and Trend ("up" | "down" | "stable") of Current
// against Baseline, as Amendment F.3.
type FlowMetric struct {
	Current  float64 `json:"current"`
	Baseline float64 `json:"baseline"`
	Change   float64 `json:"change"`
	Trend    string  `json:"trend"`
}

// FlowFigures are one kind's opened and closed issues per week.
type FlowFigures struct {
	Opened FlowMetric `json:"opened"`
	Closed FlowMetric `json:"closed"`
}

// FlowTeam is one offered group's share of the flow (G.4): the issues of the projects it holds
// that no deeper offered group holds.
type FlowTeam struct {
	FullPath string      `json:"fullPath"`
	Name     string      `json:"name"`
	Features FlowFigures `json:"features"`
	Defects  FlowFigures `json:"defects"`
}

// FlowLabels are the labels counted (G.1): a defect's also include the type INCIDENT.
type FlowLabels struct {
	Features []string `json:"features"`
	Defects  []string `json:"defects"`
}

// Flow is the body of GET /api/flow (Amendment G): the issues of ROOT_GROUP opened and closed per
// week, features and defects (bugs and incidents), the last complete weeks (Current) against the
// usual flow (Baseline: the median week before).
type Flow struct {
	Range    DoraRange   `json:"range"` // the first day of the oldest week, the last of the newest
	Labels   FlowLabels  `json:"labels"`
	Weeks    []FlowWeek  `json:"weeks"` // oldest first, Baseline's then Current's
	Current  FlowWindow  `json:"current"`
	Baseline FlowWindow  `json:"baseline"`
	Features FlowFigures `json:"features"`
	Defects  FlowFigures `json:"defects"`
	Teams    []FlowTeam  `json:"teams"`
}
