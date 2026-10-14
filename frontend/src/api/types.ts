// HTTP contract between the Go backend and the frontend. See docs/SPEC.md "Implementation notes".
// The Go structs in backend/internal/api mirror these exactly (same JSON field names).

export interface AppConfig {
  groupTerm: string;
  rootGroup: string;
}

export interface GroupTile {
  fullPath: string;
  name: string;
  /** The group's own last path segment. */
  segment: string;
}

export interface GroupCard extends GroupTile {
  children: GroupTile[];
}

/** `upcoming` and `closed` carry meaning; any other value is a live iteration (§5.3). */
export type IterationState = "upcoming" | "current" | "closed" | (string & {});

export interface Iteration {
  id: string;
  /** Iteration number, unique within a group only (§10.2). */
  iid: string;
  title: string;
  startDate: string | null;
  dueDate: string | null;
  state: IterationState;
}

export interface SeriesPoint {
  date: string;
  committed: number;
  delivered: number;
  /** committed − delivered, never clamped (§7.1). */
  remaining: number;
}

export interface Total {
  weight: number;
  count: number;
}

export interface Report {
  series: SeriesPoint[];
  totals: {
    committed: Total;
    delivered: Total;
    inProgress: Total;
  };
}

export interface IterationReport extends Iteration {
  report: Report | null;
  /** GitLab's verbatim reason when it refused to build this iteration's report (TimeboxReport.error), else null. */
  reportError: string | null;
}

export interface ApiError {
  error: string;
}

/**
 * GET /api/predictability (SPEC Amendment C) — computed server-side by backend/internal/predictability,
 * a port of src/domain/predictability.ts (same shape as its PredictabilityScore). Not used by the UI.
 */
export interface PredictabilityScore {
  /** Mean of |committed − delivered| / committed — a FRACTION (e.g. 0.0875). */
  averageDeviation: number;
  /** Mean of (committed − delivered) — SIGNED points; positive ⇒ under-delivered. */
  averageDifference: number;
  /** Median of the DELIVERED workloads. */
  medianVelocity: number;
  /** Share of iterations whose deviation is strictly below 10 % — a PERCENT (0…100). */
  compliantShare: number;
  analysedCount: number;
}

/** One offered group (card or tile); `score` is null when it has none (§11.2 "No score"). */
export interface TeamPredictability {
  fullPath: string;
  name: string;
  score: PredictabilityScore | null;
}

/** Mean over the scored teams, each team weighing the same; averages are null when no team is scored. */
export interface PredictabilitySummary {
  teamsScored: number;
  teamsTotal: number;
  /** A FRACTION, like PredictabilityScore.averageDeviation. */
  averageDeviation: number | null;
  /** A PERCENT (0…100). */
  compliantShare: number | null;
}

export interface Predictability {
  /** Closed iterations scored per team (§2.3: 4). */
  window: number;
  teams: TeamPredictability[];
  summary: PredictabilitySummary;
}

/** An open issue of a sprint whose GitLab status is a blocked one (Amendment D). */
export interface BlockedIssue {
  iid: string;
  title: string;
  webUrl: string;
  /** As GitLab writes it. */
  status: string;
}

/** GET /api/iterations/blocked: the blocked issues of one sprint. */
export interface SprintBlocked {
  /** The statuses counted as blocked. */
  statuses: string[];
  /** Open issues in the sprint. */
  openCount: number;
  blocked: BlockedIssue[];
}

/** One offered group and the blocked issues of its current sprint; `error` when its read failed. */
export interface TeamBlocked {
  fullPath: string;
  name: string;
  sprints: string[];
  openCount: number;
  blocked: BlockedIssue[];
  error: string | null;
}

/** GET /api/blocked (Amendment D). */
export interface Blocked {
  statuses: string[];
  teams: TeamBlocked[];
  summary: { blocked: number; teamsWithBlocked: number; teamsTotal: number };
}
