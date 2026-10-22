// Contract-shaped fixtures for the screens wave (docs/conformance/screens.md).
// Test-only: never import from production code.
//
// Estate (ROOT_GROUP org/delivery, GROUP_TERM ART) — what GET /api/groups returns, 3 cards / 5 groups:
//   alpha  (card)  ── team-1 (tile)
//   beta   (card)  ── x      (tile)
//   delta  (card, no tiles)
//
// Iterations per group (GET /api/iterations, newest-first, UNFILTERED — upcoming included):
//   alpha  : 8 upcoming · 7 current (live, dates relative to `today`) · 6 5 4 3 2 closed
//            closed 6,5,4,3 reproduce the §15.3 vector (50,45) (40,40) (30,24) (20,21); 2 is a 200-pt outlier
//   beta   : 7 current (already finished: today's remaining 0) · 6 closed, committed 0 · 5 closed with
//            reportError · 4 closed, report with EMPTY series · 3 closed, report null and no reportError
//   team-1 : 4 upcoming · 3 2 1 closed            (no live iteration: auto-select = first NON-upcoming)
//   x      : 2 upcoming · 1 upcoming              (all upcoming: nothing selected, no closed ⇒ no score read)
//   delta  : none
// alpha and beta both have an iteration with iid 7 (and 6, 5, 4, 3): annotations must not leak (§10.2).
//
// DORA (Amendment E; see the DORA section at the end), per group and per months ∈ {3, 6, 12}:
//   alpha  : available, a card WITH a tile (sub-team team-1), 5 projects, 4 incidents
//   team-1 : available (a tile), no complete-month change (January has no deployment and no value)
//   beta   : available: false (no GitLab Ultimate)
//   x      : available, no deployment and no incident in the range
//   delta  : available, a card WITHOUT tiles, no project with DORA data, no incident

import type {
  AppConfig,
  Blocked,
  Dora,
  DoraBreakdown,
  DoraBucket,
  DoraIncident,
  DoraIncidents,
  DoraLevel,
  DoraMetricKey,
  DoraMetrics,
  DoraMonths,
  DoraRange,
  DoraTeams,
  GroupCard,
  Iteration,
  IterationReport,
  Report,
  SeriesPoint,
  SprintBlocked,
} from '../api/types'

/** The injected "today" (UTC). Tests pin the clock to `${TODAY}T10:00:00.000Z`. */
export const TODAY = '2026-03-12'
export const NOW_ISO = `${TODAY}T10:00:00.000Z`

export const GITLAB_URL = 'https://gitlab.example.com'

export const CONFIG: AppConfig = { groupTerm: 'ART', rootGroup: 'org/delivery', gitlabUrl: GITLAB_URL }

export const ALPHA = 'org/delivery/alpha'
export const TEAM1 = 'org/delivery/alpha/team-1'
export const BETA = 'org/delivery/beta'
export const X = 'org/delivery/beta/x'
export const DELTA = 'org/delivery/delta'

export const GROUPS: GroupCard[] = [
  {
    fullPath: ALPHA,
    name: 'Alpha',
    segment: 'alpha',
    children: [{ fullPath: TEAM1, name: 'Team One', segment: 'team-1' }],
  },
  {
    fullPath: BETA,
    name: 'Beta',
    segment: 'beta',
    children: [{ fullPath: X, name: 'Xray', segment: 'x' }],
  },
  { fullPath: DELTA, name: 'Delta', segment: 'delta', children: [] },
]

/** Verbatim GitLab refusal carried by beta / iid 5 (shown as the chart region's error). */
export const REPORT_ERROR = 'You do not have permission to read the burnup chart of this timebox'

// ---------------------------------------------------------------------------------------------------------
// Builders

/** ISO date `offset` calendar days after `date` (UTC). */
export function addDaysIso(date: string, offset: number): string {
  return new Date(Date.parse(`${date}T00:00:00Z`) + offset * 86_400_000).toISOString().slice(0, 10)
}

/** Points on consecutive days from `start`, constant `committed`, the given delivered values. */
export function seriesFrom(start: string, committed: number, delivered: number[]): SeriesPoint[] {
  return delivered.map((d, i) => ({ date: addDaysIso(start, i), committed, delivered: d, remaining: committed - d }))
}

/** `n` points from `start`, delivered growing linearly from 0 to `finalDelivered` (one decimal). */
export function linearSeries(start: string, n: number, committed: number, finalDelivered: number): SeriesPoint[] {
  const delivered = Array.from({ length: n }, (_, i) => Math.round(((finalDelivered * i) / (n - 1)) * 10) / 10)
  return seriesFrom(start, committed, delivered)
}

export function report(series: SeriesPoint[], committed: number, delivered: number, inProgress: number): Report {
  return {
    series,
    totals: {
      committed: { weight: committed, count: 10 },
      delivered: { weight: delivered, count: 6 },
      inProgress: { weight: inProgress, count: 4 },
    },
  }
}

function emptyReport(): Report {
  return report([], 0, 0, 0)
}

function iteration(
  groupIndex: number,
  p: {
    iid: number
    title: string
    state: string
    startDate: string
    dueDate: string
    report: Report | null
    reportError?: string | null
  },
): IterationReport {
  return {
    id: `gid://gitlab/Iteration/${groupIndex * 100 + p.iid}`,
    iid: String(p.iid),
    title: p.title,
    state: p.state,
    startDate: p.startDate,
    dueDate: p.dueDate,
    report: p.report,
    reportError: p.reportError ?? null,
  }
}

/** The /api/iterations shape of a report entry (drops `report` / `reportError`). */
export function toIteration(r: IterationReport): Iteration {
  return { id: r.id, iid: r.iid, title: r.title, startDate: r.startDate, dueDate: r.dueDate, state: r.state }
}

export interface Estate {
  today: string
  config: AppConfig
  groups: GroupCard[]
  /** GET /api/reports?group= — newest-first IterationReport[] per group. */
  reports: Record<string, IterationReport[]>
  /** GET /api/iterations?group= — newest-first Iteration[] per group (same order as `reports`). */
  iterations: Record<string, Iteration[]>
  /** GET /api/blocked (Amendment D); nobody blocked when absent. */
  blocked?: Blocked
  /** GET /api/iterations/blocked?iteration= — per iteration id; nothing blocked when absent. */
  sprintBlocked?: Record<string, SprintBlocked>
  /** GET /api/dora?group=&months= (Amendment E) — per group, per months; unknown group ⇒ unavailable. */
  dora?: Record<string, Record<DoraMonths, Dora>>
  /** GET /api/dora/breakdown?group=&months= — per group, per months; unknown group ⇒ no row. */
  doraBreakdown?: Record<string, Record<DoraMonths, DoraBreakdown>>
  /** GET /api/dora/incidents?group=&months= — per group, per months; unknown group ⇒ none. */
  doraIncidents?: Record<string, Record<DoraMonths, DoraIncidents>>
}

/** Builds the whole estate with the live iterations placed relative to `today`. */
export function buildEstate(today: string = TODAY): Estate {
  const liveStart = addDaysIso(today, -10) // 2026-03-02 for the default TODAY
  const liveDue = addDaysIso(today, 3) // 2026-03-15
  const nextStart = addDaysIso(today, 4) // 2026-03-16
  const nextDue = addDaysIso(today, 17) // 2026-03-29
  const sprint = (k: number) => ({ startDate: addDaysIso(liveStart, -14 * k), dueDate: addDaysIso(liveDue, -14 * k) })

  const alpha: IterationReport[] = [
    iteration(1, { iid: 8, title: 'Sprint 8', state: 'upcoming', startDate: nextStart, dueDate: nextDue, report: emptyReport() }),
    iteration(1, {
      iid: 7,
      title: 'Sprint 7',
      state: 'current',
      startDate: liveStart,
      dueDate: liveDue,
      // 10 points, liveStart … yesterday; the "today" point comes from the totals (§7.2).
      report: report(seriesFrom(liveStart, 50, [0, 0, 3, 5, 8, 10, 10, 14, 16, 18]), 50, 20, 30),
    }),
    iteration(1, { iid: 6, title: 'Sprint 6', state: 'closed', ...sprint(1), report: report(linearSeries(sprint(1).startDate, 14, 50, 45), 50, 45, 5) }),
    iteration(1, { iid: 5, title: 'Sprint 5', state: 'closed', ...sprint(2), report: report(linearSeries(sprint(2).startDate, 14, 40, 40), 40, 40, 0) }),
    iteration(1, { iid: 4, title: 'Sprint 4', state: 'closed', ...sprint(3), report: report(linearSeries(sprint(3).startDate, 14, 30, 24), 30, 24, 6) }),
    iteration(1, { iid: 3, title: 'Sprint 3', state: 'closed', ...sprint(4), report: report(linearSeries(sprint(4).startDate, 14, 20, 21), 20, 21, 0) }),
    // Fifth closed iteration: a 200-point outlier that must stay outside the 4-iteration score window.
    iteration(1, { iid: 2, title: 'Sprint 2', state: 'closed', ...sprint(5), report: report(linearSeries(sprint(5).startDate, 14, 200, 10), 200, 10, 190) }),
  ]

  const beta: IterationReport[] = [
    iteration(2, {
      iid: 7,
      title: 'Cycle 7',
      state: 'current',
      startDate: liveStart,
      dueDate: liveDue,
      // Finished early: today's remaining (inProgress total) is 0 ⇒ forecast 0 ⇒ no orange label.
      report: report(seriesFrom(liveStart, 20, [0, 2, 5, 8, 11, 14, 17, 20, 20, 20]), 20, 20, 0),
    }),
    iteration(2, { iid: 6, title: 'Cycle 6', state: 'closed', ...sprint(1), report: report(linearSeries(sprint(1).startDate, 14, 0, 0), 0, 0, 0) }),
    iteration(2, { iid: 5, title: 'Cycle 5', state: 'closed', ...sprint(2), report: null, reportError: REPORT_ERROR }),
    iteration(2, { iid: 4, title: 'Cycle 4', state: 'closed', ...sprint(3), report: report([], 10, 10, 0) }),
    iteration(2, { iid: 3, title: 'Cycle 3', state: 'closed', ...sprint(4), report: null }),
  ]

  const team1: IterationReport[] = [
    iteration(3, { iid: 4, title: 'T1 Sprint 4', state: 'upcoming', startDate: nextStart, dueDate: nextDue, report: emptyReport() }),
    iteration(3, { iid: 3, title: 'T1 Sprint 3', state: 'closed', ...sprint(1), report: report(linearSeries(sprint(1).startDate, 14, 30, 27), 30, 27, 3) }),
    iteration(3, { iid: 2, title: 'T1 Sprint 2', state: 'closed', ...sprint(2), report: report(linearSeries(sprint(2).startDate, 14, 30, 30), 30, 30, 0) }),
    iteration(3, { iid: 1, title: 'T1 Sprint 1', state: 'closed', ...sprint(3), report: report(linearSeries(sprint(3).startDate, 14, 30, 25), 30, 25, 5) }),
  ]

  const x: IterationReport[] = [
    iteration(4, { iid: 2, title: 'X Sprint 2', state: 'upcoming', startDate: addDaysIso(nextStart, 14), dueDate: addDaysIso(nextDue, 14), report: emptyReport() }),
    iteration(4, { iid: 1, title: 'X Sprint 1', state: 'upcoming', startDate: nextStart, dueDate: nextDue, report: emptyReport() }),
  ]

  const reports: Record<string, IterationReport[]> = {
    [ALPHA]: alpha,
    [BETA]: beta,
    [TEAM1]: team1,
    [X]: x,
    [DELTA]: [],
  }
  const iterations = Object.fromEntries(Object.entries(reports).map(([k, v]) => [k, v.map(toIteration)]))
  return { today, config: CONFIG, groups: GROUPS, reports, iterations, ...buildDoraEstate(today) }
}

// ---------------------------------------------------------------------------------------------------------
// DORA (Amendment E). Contract-shaped: the backend aggregates (E.3) and levels (E.4); these fixtures only
// need to be realistic and deterministic. Values are in GitLab's units: per day, seconds, fraction.

export const DORA_MONTHS: readonly DoraMonths[] = [3, 6, 12]

const DAY_S = 86_400
const HOUR_S = 3_600

/** E.2: `end` = today, `start` = the 1st of the month `months` months before today's month. */
export function doraRange(months: number, today: string = TODAY): DoraRange {
  const [y, m] = today.split('-').map(Number)
  return { start: new Date(Date.UTC(y, m - 1 - months, 1)).toISOString().slice(0, 10), end: today }
}

/** Inclusive calendar days from `start` to `end`. */
export function daysInclusive(start: string, end: string): number {
  return Math.round((Date.parse(`${end}T00:00:00Z`) - Date.parse(`${start}T00:00:00Z`)) / 86_400_000) + 1
}

const THRESHOLDS: Record<DoraMetricKey, [number, number, number]> = {
  deploymentFrequency: [1, 1 / 7, 1 / 30],
  leadTimeForChanges: [DAY_S, 7 * DAY_S, 30 * DAY_S],
  timeToRestoreService: [HOUR_S, DAY_S, 7 * DAY_S],
  changeFailureRate: [0.05, 0.1, 0.15],
}

/** E.4 levels (fixture copy, used to label the fixture values the way the backend would). */
export function doraLevelOf(metric: DoraMetricKey, value: number | null): DoraLevel | null {
  if (value === null) return null
  const [elite, high, medium] = THRESHOLDS[metric]
  switch (metric) {
    case 'deploymentFrequency':
      return value >= elite ? 'elite' : value >= high ? 'high' : value >= medium ? 'medium' : 'low'
    case 'leadTimeForChanges':
      return value < elite ? 'elite' : value <= high ? 'high' : value <= medium ? 'medium' : 'low'
    case 'timeToRestoreService':
      return value < elite ? 'elite' : value < high ? 'high' : value <= medium ? 'medium' : 'low'
    case 'changeFailureRate':
      return value <= elite ? 'elite' : value <= high ? 'high' : value <= medium ? 'medium' : 'low'
  }
}

/** A Metrics object from raw values, levelled. */
export function doraMetrics(values: Record<DoraMetricKey, number | null>): DoraMetrics {
  const one = (k: DoraMetricKey) => ({ value: values[k], level: doraLevelOf(k, values[k]) })
  return {
    deploymentFrequency: one('deploymentFrequency'),
    leadTimeForChanges: one('leadTimeForChanges'),
    timeToRestoreService: one('timeToRestoreService'),
    changeFailureRate: one('changeFailureRate'),
  }
}

/** One period's raw figures. */
interface Figures {
  deployments: number
  incidents: number
  lead: number | null
  restore: number | null
}

const NOTHING: Figures = { deployments: 0, incidents: 0, lead: null, restore: null }

export function doraBucket(start: string, end: string, partial: boolean, f: Figures): DoraBucket {
  return {
    start,
    end,
    partial,
    deployments: f.deployments,
    incidents: f.incidents,
    deploymentFrequency: f.deployments / daysInclusive(start, end),
    leadTimeForChanges: f.lead,
    timeToRestoreService: f.restore,
    changeFailureRate: f.deployments === 0 && f.incidents === 0 ? null : f.incidents / Math.max(f.deployments, 1),
  }
}

const median = (values: number[]): number | null => {
  if (values.length === 0) return null
  const s = [...values].sort((a, b) => a - b)
  const mid = Math.floor(s.length / 2)
  return s.length % 2 ? s[mid] : (s[mid - 1] + s[mid]) / 2
}

const lastDayOfMonth = (monthStart: string) => {
  const [y, m] = monthStart.split('-').map(Number)
  return new Date(Date.UTC(y, m, 0)).toISOString().slice(0, 10)
}

/** Calendar months of the range, oldest first; the current month is partial (month to date). */
function monthlyOf(range: DoraRange, figures: (month: string) => Figures): DoraBucket[] {
  const out: DoraBucket[] = []
  for (let start = range.start; start <= range.end; start = addDaysIso(lastDayOfMonth(start), 1)) {
    const full = lastDayOfMonth(start)
    const end = full < range.end ? full : range.end
    // The month holding today is always partial (month to date), even on its last day.
    out.push(doraBucket(start, end, full >= range.end, figures(start.slice(0, 7))))
  }
  return out
}

/** ISO weeks (Monday → Sunday) touching the range, oldest first, cut to the range (partial when cut). */
function weeklyOf(range: DoraRange, figures: (week: number) => Figures): DoraBucket[] {
  const weekday = (new Date(`${range.start}T00:00:00Z`).getUTCDay() + 6) % 7 // Monday = 0
  const out: DoraBucket[] = []
  for (let monday = addDaysIso(range.start, -weekday), i = 0; monday <= range.end; monday = addDaysIso(monday, 7), i++) {
    const sunday = addDaysIso(monday, 6)
    const start = monday < range.start ? range.start : monday
    const end = sunday > range.end ? range.end : sunday
    out.push(doraBucket(start, end, start !== monday || end !== sunday, figures(i)))
  }
  return out
}

const percentChange = (last: number | null, previous: number | null) =>
  last === null || previous === null || previous === 0 ? null : ((last - previous) / previous) * 100

const METRIC_KEYS: DoraMetricKey[] = ['deploymentFrequency', 'leadTimeForChanges', 'timeToRestoreService', 'changeFailureRate']

/** A whole /api/dora body for a team profile (summary over the monthly figures, as the backend would). */
function doraOf(
  months: DoraMonths,
  today: string,
  month: (month: string) => Figures,
  week: (week: number) => Figures,
): Dora {
  const range = doraRange(months, today)
  const monthly = monthlyOf(range, month)
  const weekly = weeklyOf(range, week)
  const deployments = monthly.reduce((n, b) => n + b.deployments, 0)
  const incidents = monthly.reduce((n, b) => n + b.incidents, 0)
  const values = {
    deploymentFrequency: deployments / daysInclusive(range.start, range.end),
    leadTimeForChanges: median(monthly.flatMap((b) => (b.leadTimeForChanges === null ? [] : [b.leadTimeForChanges]))),
    timeToRestoreService: median(monthly.flatMap((b) => (b.timeToRestoreService === null ? [] : [b.timeToRestoreService]))),
    changeFailureRate: deployments === 0 && incidents === 0 ? null : incidents / Math.max(deployments, 1),
  }
  const complete = monthly.filter((b) => !b.partial)
  const [previous, last] = complete.slice(-2)
  const change = Object.fromEntries(
    METRIC_KEYS.map((k) => [k, previous && last ? percentChange(last[k], previous[k]) : null]),
  ) as Record<DoraMetricKey, number | null>
  return {
    available: true,
    tiers: ['PRODUCTION'],
    range,
    summary: { ...doraMetrics(values), deployments, incidents },
    change,
    monthly,
    weekly,
  }
}

/** The `available: false` body (E.8): summary values null, lists empty. */
export function unavailableDora(months: DoraMonths, today: string = TODAY): Dora {
  const none = { deploymentFrequency: null, leadTimeForChanges: null, timeToRestoreService: null, changeFailureRate: null }
  return {
    available: false,
    tiers: ['PRODUCTION'],
    range: doraRange(months, today),
    summary: { ...doraMetrics(none), deployments: 0, incidents: 0 },
    change: none,
    monthly: [],
    weekly: [],
  }
}

// Alpha's months, by `YYYY-MM` (TODAY = 2026-03-12 ⇒ February is the newest complete month, January the
// previous one). Earlier months follow `ALPHA_EARLIER`.
const ALPHA_MONTH: Record<string, Figures> = {
  '2025-09': { deployments: 38, incidents: 9, lead: 201_600, restore: 259_200 },
  '2025-10': { deployments: 42, incidents: 9, lead: 187_200, restore: 216_000 },
  '2025-11': { deployments: 40, incidents: 8, lead: 180_000, restore: 194_400 },
  '2025-12': { deployments: 35, incidents: 7, lead: 172_800, restore: 201_600 },
  '2026-01': { deployments: 41, incidents: 7, lead: 165_600, restore: 172_800 },
  '2026-02': { deployments: 47, incidents: 8, lead: 151_200, restore: 216_000 },
  '2026-03': { deployments: 20, incidents: 2, lead: 144_000, restore: 7_200 },
}
const ALPHA_EARLIER: Figures = { deployments: 31, incidents: 6, lead: 216_000, restore: 172_800 }

const alphaWeek = (i: number): Figures => ({
  deployments: 6 + (i % 5) * 2,
  incidents: i % 3,
  lead: 140_000 + (i % 4) * 20_000,
  restore: i % 3 === 0 ? null : 10_800 * (1 + (i % 6)),
})

// Team One: a small team; January had no deployment and no value (⇒ no change line on any tile).
const team1Month = (month: string): Figures =>
  month === '2026-01' ? NOTHING : { deployments: 8, incidents: 1, lead: 345_600, restore: 21_600 }
const team1Week = (i: number): Figures =>
  i % 2 ? NOTHING : { deployments: 4, incidents: i % 4 === 0 ? 1 : 0, lead: 345_600, restore: 21_600 }

const deltaMonth = (): Figures => ({ deployments: 3, incidents: 0, lead: 1_209_600, restore: null })
const deltaWeek = (i: number): Figures => (i % 3 ? NOTHING : { deployments: 2, incidents: 0, lead: 1_209_600, restore: null })

/** Alpha's projects (same in every range). Deployment frequency order: Web, Api = Mobile (name), Legacy, Docs. */
export const ALPHA_PROJECTS = [
  { name: 'Web', path: 'web', values: { deploymentFrequency: 2.1, leadTimeForChanges: 72_000, timeToRestoreService: 1_800, changeFailureRate: 0.04 } },
  { name: 'Api', path: 'api', values: { deploymentFrequency: 0.9, leadTimeForChanges: 259_200, timeToRestoreService: 14_400, changeFailureRate: 0.12 } },
  { name: 'Mobile', path: 'mobile', values: { deploymentFrequency: 0.9, leadTimeForChanges: null, timeToRestoreService: 172_800, changeFailureRate: 0.2 } },
  { name: 'Legacy', path: 'legacy', values: { deploymentFrequency: 0, leadTimeForChanges: 864_000, timeToRestoreService: null, changeFailureRate: null } },
  { name: 'Docs', path: 'docs', values: { deploymentFrequency: null, leadTimeForChanges: null, timeToRestoreService: null, changeFailureRate: null } },
] as const

const projectUrl = (path: string) => `${GITLAB_URL}/${ALPHA}/${path}`

/** E.6: the projects table covers the range, or its last 180 days when the range is longer. */
export function doraPeriod(months: DoraMonths, today: string = TODAY): DoraRange {
  const range = doraRange(months, today)
  return daysInclusive(range.start, range.end) > 180 ? { start: addDaysIso(today, -179), end: today } : range
}

const incident = (iid: string, title: string, severity: string, createdAt: string, closedAt: string | null): DoraIncident => ({
  iid,
  title,
  webUrl: `${GITLAB_URL}/${ALPHA}/web/-/issues/${iid}`,
  severity,
  createdAt,
  closedAt,
  openSeconds: closedAt === null ? null : (Date.parse(closedAt) - Date.parse(createdAt)) / 1000,
})

/**
 * Alpha's incidents, newest first (createdAt). #7 was created before every range and closed inside the
 * 6- and 12-month ranges: it counts for time to restore service, never for change failure rate.
 */
export const ALPHA_INCIDENTS: DoraIncident[] = [
  incident('12', 'Checkout returns 500 for every card payment', 'CRITICAL', '2026-03-10T08:00:00Z', null),
  incident('11', 'Login latency spike', 'HIGH', '2026-02-20T09:00:00Z', '2026-02-20T13:30:00Z'),
  incident('9', 'Payments queue stalled', 'MEDIUM', '2026-01-05T10:00:00Z', '2026-01-07T10:00:00Z'),
  incident('7', 'Search index corrupted', 'LOW', '2025-08-20T10:00:00Z', '2025-09-03T10:00:00Z'),
]

/**
 * What the backend reads for a range (E.6): created or closed on or after its start, and every incident still
 * open (also one opened before the range).
 */
export function incidentsSince(all: DoraIncident[], start: string): DoraIncidents {
  return {
    incidents: all.filter(
      (i) =>
        i.closedAt === null || i.createdAt.slice(0, 10) >= start || i.closedAt.slice(0, 10) >= start,
    ),
  }
}

const perMonths = <T>(build: (months: DoraMonths) => T): Record<DoraMonths, T> =>
  ({ 3: build(3), 6: build(6), 12: build(12) }) as Record<DoraMonths, T>

/** The DORA part of the estate (Amendment E), relative to `today`. */
export function buildDoraEstate(today: string = TODAY) {
  const alphaMonth = (m: string) => ALPHA_MONTH[m] ?? ALPHA_EARLIER
  const dora: Record<string, Record<DoraMonths, Dora>> = {
    [ALPHA]: perMonths((m) => doraOf(m, today, alphaMonth, alphaWeek)),
    [TEAM1]: perMonths((m) => doraOf(m, today, team1Month, team1Week)),
    [BETA]: perMonths((m) => unavailableDora(m, today)),
    [X]: perMonths((m) => doraOf(m, today, () => NOTHING, () => NOTHING)),
    [DELTA]: perMonths((m) => doraOf(m, today, deltaMonth, deltaWeek)),
  }
  const empty = (m: DoraMonths): DoraBreakdown => ({ period: doraPeriod(m, today), subteams: [], projects: [] })
  const doraBreakdown: Record<string, Record<DoraMonths, DoraBreakdown>> = {
    [ALPHA]: perMonths((m) => ({
      period: doraPeriod(m, today),
      subteams: [{ fullPath: TEAM1, name: 'Team One', metrics: dora[TEAM1][m].summary, error: null }],
      projects: ALPHA_PROJECTS.map((p) => ({
        fullPath: `${ALPHA}/${p.path}`,
        name: p.name,
        webUrl: projectUrl(p.path),
        metrics: doraMetrics(p.values),
      })),
    })),
    [TEAM1]: perMonths((m) => ({
      period: doraPeriod(m, today),
      subteams: [],
      projects: [
        {
          fullPath: `${TEAM1}/service`,
          name: 'Service',
          webUrl: `${GITLAB_URL}/${TEAM1}/service`,
          metrics: dora[TEAM1][m].summary,
        },
      ],
    })),
    [BETA]: perMonths(empty),
    [X]: perMonths(empty),
    [DELTA]: perMonths(empty),
  }
  const doraIncidents: Record<string, Record<DoraMonths, DoraIncidents>> = {
    [ALPHA]: perMonths((m) => incidentsSince(ALPHA_INCIDENTS, doraRange(m, today).start)),
  }
  return { dora, doraBreakdown, doraIncidents }
}

/** GET /api/dora/teams: every offered group — each card, then its tiles (Amendment C order). */
export function doraTeamsOf(e: Estate, months: DoraMonths): DoraTeams {
  const groups = e.groups.flatMap((card) => [card, ...card.children])
  return {
    range: doraRange(months, e.today),
    tiers: ['PRODUCTION'],
    teams: groups.map((g) => {
      const d = e.dora?.[g.fullPath]?.[months] ?? unavailableDora(months, e.today)
      // An unavailable team has a summary of null values; `summary: null` only on a failed read (error set).
      const summary: DoraMetrics = {
        deploymentFrequency: d.summary.deploymentFrequency,
        leadTimeForChanges: d.summary.leadTimeForChanges,
        timeToRestoreService: d.summary.timeToRestoreService,
        changeFailureRate: d.summary.changeFailureRate,
      }
      return { fullPath: g.fullPath, name: g.name, available: d.available, summary, error: null }
    }),
  }
}

export const estate: Estate = buildEstate(TODAY)

/** Finds one iteration report of the default estate. */
export function reportOf(group: string, iid: string, e: Estate = estate): IterationReport {
  const found = e.reports[group]?.find((r) => r.iid === iid)
  if (!found) throw new Error(`fixture: no iteration ${group} #${iid}`)
  return found
}

/**
 * §15.3 expectations for alpha's score panel (A.6 colours): closed 6,5,4,3 →
 * average deviation 0.0875 → `8.8 %` good · difference +2.5 → `+2.5 pts` caution ·
 * compliant 50 → `50 %` caution · median velocity 32 → `32.0 pts` (never coloured).
 */
export const ALPHA_SCORE = {
  averageDeviation: { text: '8.8 %', tone: 'good' },
  deliveryDiff: { text: '+2.5 pts', tone: 'caution' },
  compliant: { text: '50 %', tone: 'caution' },
  medianVelocity: { text: '32.0 pts' },
} as const
