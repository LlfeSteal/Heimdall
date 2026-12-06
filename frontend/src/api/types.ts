// HTTP contract between the Go backend and the frontend. See docs/SPEC.md "Implementation notes".
// The Go structs in backend/internal/api mirror these exactly (same JSON field names).

export interface AppConfig {
  groupTerm: string
  rootGroup: string
  /** The configured GITLAB_URL (Amendment E: `Open in GitLab`); `""` in mock mode. */
  gitlabUrl: string
}

export interface GroupTile {
  fullPath: string
  name: string
  /** The group's own last path segment. */
  segment: string
}

export interface GroupCard extends GroupTile {
  children: GroupTile[]
}

/** `upcoming` and `closed` carry meaning; any other value is a live iteration (§5.3). */
export type IterationState = 'upcoming' | 'current' | 'closed' | (string & {})

export interface Iteration {
  id: string
  /** Iteration number, unique within a group only (§10.2). */
  iid: string
  title: string
  startDate: string | null
  dueDate: string | null
  state: IterationState
}

export interface SeriesPoint {
  date: string
  committed: number
  delivered: number
  /** committed − delivered, never clamped (§7.1). */
  remaining: number
}

export interface Total {
  weight: number
  count: number
}

export interface Report {
  series: SeriesPoint[]
  totals: {
    committed: Total
    delivered: Total
    inProgress: Total
  }
}

export interface IterationReport extends Iteration {
  report: Report | null
  /** GitLab's verbatim reason when it refused to build this iteration's report (TimeboxReport.error), else null. */
  reportError: string | null
}

export interface ApiError {
  error: string
}

/**
 * GET /api/predictability (SPEC Amendment C) — computed server-side by backend/internal/predictability,
 * a port of src/domain/predictability.ts (same shape as its PredictabilityScore). Not used by the UI.
 */
export interface PredictabilityScore {
  /** Mean of |committed − delivered| / committed — a FRACTION (e.g. 0.0875). */
  averageDeviation: number
  /** Mean of (committed − delivered) — SIGNED points; positive ⇒ under-delivered. */
  averageDifference: number
  /** Median of the DELIVERED workloads. */
  medianVelocity: number
  /** Share of iterations whose deviation is strictly below 10 % — a PERCENT (0…100). */
  compliantShare: number
  analysedCount: number
}

/** One offered group (card or tile); `score` is null when it has none (§11.2 "No score"). */
export interface TeamPredictability {
  fullPath: string
  name: string
  score: PredictabilityScore | null
}

/** Mean over the scored teams, each team weighing the same; averages are null when no team is scored. */
export interface PredictabilitySummary {
  teamsScored: number
  teamsTotal: number
  /** A FRACTION, like PredictabilityScore.averageDeviation. */
  averageDeviation: number | null
  /** A PERCENT (0…100). */
  compliantShare: number | null
}

export interface Predictability {
  /** Closed iterations scored per team (§2.3: 4). */
  window: number
  teams: TeamPredictability[]
  summary: PredictabilitySummary
}

/** An open issue of a sprint whose GitLab status is a blocked one (Amendment D). */
export interface BlockedIssue {
  iid: string
  title: string
  webUrl: string
  /** As GitLab writes it. */
  status: string
}

/** GET /api/iterations/blocked: the blocked issues of one sprint. */
export interface SprintBlocked {
  /** The statuses counted as blocked. */
  statuses: string[]
  /** Open issues in the sprint. */
  openCount: number
  blocked: BlockedIssue[]
}

/** One offered group and the blocked issues of its current sprint; `error` when its read failed. */
export interface TeamBlocked {
  fullPath: string
  name: string
  sprints: string[]
  openCount: number
  blocked: BlockedIssue[]
  error: string | null
}

/** GET /api/blocked (Amendment D). */
export interface Blocked {
  statuses: string[]
  teams: TeamBlocked[]
  summary: { blocked: number; teamsWithBlocked: number; teamsTotal: number }
}

// ---------------------------------------------------------------------------------------------------------
// Amendment E — DORA metrics (E.8). Units are GitLab's: frequency per day, durations in seconds, failure rate
// a fraction; dates ISO `YYYY-MM-DD`, incident timestamps ISO instants.

export type DoraMonths = 3 | 6 | 12
export type DoraLevel = 'elite' | 'high' | 'medium' | 'low'
export type DoraMetricKey = 'deploymentFrequency' | 'leadTimeForChanges' | 'timeToRestoreService' | 'changeFailureRate'

/** A value and its E.4 level (both null when the value is unknown). */
export interface DoraValue {
  value: number | null
  level: DoraLevel | null
}

export interface DoraMetrics {
  deploymentFrequency: DoraValue
  leadTimeForChanges: DoraValue
  timeToRestoreService: DoraValue
  changeFailureRate: DoraValue
}

export interface DoraSummary extends DoraMetrics {
  deployments: number
  incidents: number
}

/** Percent | null per metric (newest complete month vs the one before). */
export type DoraChange = Record<DoraMetricKey, number | null>

export interface DoraRange {
  start: string
  end: string
}

/** One month or ISO week of the range (E.3); `partial` when cut or holding today. */
export interface DoraBucket {
  start: string
  end: string
  partial: boolean
  deployments: number
  incidents: number
  deploymentFrequency: number | null
  leadTimeForChanges: number | null
  timeToRestoreService: number | null
  changeFailureRate: number | null
}

/** GET /api/dora — `available: false` ⇒ null summary values and empty lists. */
export interface Dora {
  available: boolean
  tiers: string[]
  range: DoraRange
  summary: DoraSummary
  change: DoraChange
  monthly: DoraBucket[]
  weekly: DoraBucket[]
}

/** A tile of the zoomed card; `metrics: null` with its `error` when its read failed (fail open, E.6). */
export interface DoraSubteam {
  fullPath: string
  name: string
  metrics: DoraMetrics | null
  error: string | null
}

export interface DoraProject {
  fullPath: string
  name: string
  webUrl: string
  metrics: DoraMetrics
}

/** GET /api/dora/breakdown — `period` is what the projects read covers (the range or its last 180 days). */
export interface DoraBreakdown {
  period: DoraRange
  subteams: DoraSubteam[]
  projects: DoraProject[]
}

export interface DoraIncident {
  iid: string
  title: string
  webUrl: string
  /** GitLab's IssuableSeverity: UNKNOWN, LOW, MEDIUM, HIGH, CRITICAL. */
  severity: string
  createdAt: string
  closedAt: string | null
  openSeconds: number | null
}

/**
 * GET /api/dora/incidents — created or closed in the range, plus those opened before it and still open (E.6);
 * createdAt newest first.
 */
export interface DoraIncidents {
  incidents: DoraIncident[]
}

/** GET /api/dora/teams (the cross-team overview built elsewhere) — never read by the UI. */
export interface TeamDora {
  fullPath: string
  name: string
  available: boolean
  summary: DoraMetrics | null
  error: string | null
}

export interface DoraTeams {
  range: DoraRange
  tiers: string[]
  teams: TeamDora[]
}

/** Amendment F — a run of complete ISO weeks and its deployments per week; null without a week or a counted team. */
export interface DoraPaceWindow {
  start: string | null
  end: string | null
  weeks: number
  perTeam: number | null
  total: number | null
}

export interface DoraPaceWeek {
  start: string
  end: string
  deployments: number
  perTeam: number | null
}

export type DoraPaceTrend = 'up' | 'down' | 'stable'

/** Amendment F.5 — current and baseline in seconds (a FRACTION for the rate; 0 without any restore); change: the lead
 * time's relative in PERCENT, the time to restore's the difference in SECONDS, the rate's the difference in PERCENT. */
export interface DoraPaceMetric {
  current: number | null
  baseline: number | null
  change: number | null
  /** The direction of the value. */
  trend: DoraPaceTrend | null
}

export interface DoraPaceTeam {
  fullPath: string
  name: string
  available: boolean
  current: number | null
  baseline: number | null
  /** PERCENT */
  change: number | null
  trend: DoraPaceTrend | null
  leadTime: DoraPaceMetric
  timeToRestore: DoraPaceMetric
  changeFailureRate: DoraPaceMetric
  error: string | null
}

/** GET /api/dora/pace (Amendment F, read by Odin) — never read by the UI. */
export interface DoraPace {
  range: DoraRange
  tiers: string[]
  weeks: DoraPaceWeek[]
  current: DoraPaceWindow
  baseline: DoraPaceWindow
  /** PERCENT, current against baseline */
  change: number | null
  trend: DoraPaceTrend | null
  leadTime: DoraPaceMetric
  timeToRestore: DoraPaceMetric
  changeFailureRate: DoraPaceMetric
  teamsCounted: number
  teamsTotal: number
  teams: DoraPaceTeam[]
}

/** A week's issues of one kind (Amendment G): opened (created) and closed in it. */
export interface FlowCount {
  opened: number
  closed: number
}

export interface FlowWeek {
  start: string
  end: string
  features: FlowCount
  defects: FlowCount
}

export interface FlowWindow {
  start: string
  end: string
  weeks: number
}

/** Issues per week: current (mean of its weeks) against baseline (median of its weeks). */
export interface FlowMetric {
  current: number
  baseline: number
  /** PERCENT */
  change: number
  trend: DoraPaceTrend
}

export interface FlowFigures {
  opened: FlowMetric
  closed: FlowMetric
}

/** One offered group's share: the issues of the projects under it and under no deeper group. */
export interface FlowTeam {
  fullPath: string
  name: string
  features: FlowFigures
  defects: FlowFigures
}

/** GET /api/flow (Amendment G, read by Odin) — never read by the UI. */
export interface Flow {
  range: DoraRange
  labels: { features: string[]; defects: string[] }
  weeks: FlowWeek[]
  current: FlowWindow
  baseline: FlowWindow
  features: FlowFigures
  defects: FlowFigures
  teams: FlowTeam[]
}
