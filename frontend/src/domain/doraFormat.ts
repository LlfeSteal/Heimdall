// Amendment E — DORA display formats (E.7), level tones and change direction (E.4), the change line, the
// breakdown order and the incident lists (E.5 / E.6), the GitLab link. Values arrive in GitLab's units
// (per day, seconds, fraction); everything here only formats or orders them — levels come from the API.
import type { DoraBucket, DoraIncident, DoraLevel, DoraMetricKey, DoraMetrics } from '../api/types'
import { S } from '../strings'
import type { Tone } from './colorScale'

/** Tile order (E.5). */
export const DORA_METRICS: readonly DoraMetricKey[] = [
  'deploymentFrequency',
  'leadTimeForChanges',
  'timeToRestoreService',
  'changeFailureRate',
]

const HOUR = 3_600
const DAY = 86_400

/** E.4 bounds between Elite / High, High / Medium and Medium / Low, in GitLab's units. */
export const DORA_THRESHOLDS: Record<DoraMetricKey, [elite: number, high: number, medium: number]> = {
  deploymentFrequency: [1, 1 / 7, 1 / 30],
  leadTimeForChanges: [DAY, 7 * DAY, 30 * DAY],
  timeToRestoreService: [HOUR, DAY, 7 * DAY],
  changeFailureRate: [0.05, 0.1, 0.15],
}

/** E.4 direction: a higher deployment frequency is better, a lower value for the three others. */
export const higherIsBetter = (metric: DoraMetricKey) => metric === 'deploymentFrequency'

/** `{v}/day` from one a day, else `{v×7}/week` from one a week, else `{v×30}/month`; `0/day` for 0. */
export function formatFrequency(perDay: number): string {
  if (perDay === 0) return S.doraPerDay('0')
  if (perDay >= 1) return S.doraPerDay(perDay.toFixed(1))
  if (perDay * 7 >= 1) return S.doraPerWeek((perDay * 7).toFixed(1))
  return S.doraPerMonth((perDay * 30).toFixed(1))
}

/** Whole minutes under an hour, one-decimal hours under a day, else one-decimal days (unit on the raw seconds). */
export function formatDuration(seconds: number): string {
  if (seconds < HOUR) return S.doraMinutes(String(Math.round(seconds / 60)))
  if (seconds < DAY) return S.doraHours((seconds / HOUR).toFixed(1))
  return S.doraDays((seconds / DAY).toFixed(1))
}

/** A fraction as a percent with one decimal: 0.083 → `8.3 %`. */
export function formatFailureRate(fraction: number): string {
  return S.doraPercent((fraction * 100).toFixed(1))
}

/** The E.7 format of a metric's value; `—` when unknown. */
export function formatMetric(metric: DoraMetricKey, value: number | null): string {
  if (value === null) return S.doraNoValue
  switch (metric) {
    case 'deploymentFrequency':
      return formatFrequency(value)
    case 'changeFailureRate':
      return formatFailureRate(value)
    default:
      return formatDuration(value)
  }
}

const monthName = (date: string) => S.doraMonthNames[Number(date.slice(5, 7)) - 1]

/** Month label of an ISO date: `Sep 2026`. */
export function formatMonth(date: string): string {
  return `${monthName(date)} ${date.slice(0, 4)}`
}

/** Week label of an ISO date (the bucket start): `Sep 14`, no leading zero, no year. */
export function formatWeek(date: string): string {
  return `${monthName(date)} ${Number(date.slice(8, 10))}`
}

/** GitLab's severity enum, capitalised: `CRITICAL` → `Critical`. */
export function formatSeverity(severity: string): string {
  return severity.charAt(0).toUpperCase() + severity.slice(1).toLowerCase()
}

/** E.4: Elite and High are good, Medium caution, Low poor. */
export function levelTone(level: DoraLevel): Tone {
  return level === 'elite' || level === 'high' ? 'good' : level === 'medium' ? 'caution' : 'poor'
}

export type ChangeTone = Tone | 'neutral'

/** The direction of a change, on the whole percent shown (±0.4 % reads `0 %`, neutral). */
export function changeDirection(metric: DoraMetricKey, percent: number): 'better' | 'worse' | 'neutral' {
  const n = Math.round(percent)
  if (n === 0) return 'neutral'
  return n > 0 === higherIsBetter(metric) ? 'better' : 'worse'
}

/** Better → good, worse → poor, 0 % → neutral. */
export function changeTone(metric: DoraMetricKey, percent: number): ChangeTone {
  const direction = changeDirection(metric, percent)
  return direction === 'better' ? 'good' : direction === 'worse' ? 'poor' : 'neutral'
}

/** The change line `{+n} % ({Mon} vs {Mon})`: whole percent, signed, ASCII minus, `0 %` unsigned. */
export function formatChange(percent: number, last: string, previous: string): string {
  const n = Math.round(percent)
  const signed = n > 0 ? `+${n}` : n < 0 ? String(n) : '0'
  return S.doraChange(S.doraPercent(signed), monthName(last), monthName(previous))
}

/** The months a change compares: the newest complete month and the one before it (null when fewer than two). */
export function changeMonths(monthly: readonly DoraBucket[]): { last: string; previous: string } | null {
  const i = monthly.findLastIndex((b) => !b.partial)
  if (i < 1) return null
  return { last: monthly[i].start, previous: monthly[i - 1].start }
}

/** Best first by the metric's direction; rows without a value (or whose read failed) last; ties by name. */
export function sortBestFirst<T extends { name: string; metrics: DoraMetrics | null }>(
  rows: readonly T[],
  metric: DoraMetricKey,
): T[] {
  const sign = higherIsBetter(metric) ? -1 : 1
  const valueOf = (row: T) => row.metrics?.[metric].value ?? null
  return [...rows].sort((a, b) => {
    const va = valueOf(a)
    const vb = valueOf(b)
    if (va === null || vb === null) {
      if (va !== vb) return va === null ? 1 : -1
    } else if (va !== vb) {
      return sign * (va - vb)
    }
    return a.name.localeCompare(b.name)
  })
}

/** The UTC calendar day of an ISO timestamp; `''` when it is empty or not a date (the row omits it). */
export function isoDay(timestamp: string): string {
  const ms = Date.parse(timestamp)
  return Number.isNaN(ms) ? '' : new Date(ms).toISOString().slice(0, 10)
}

/**
 * The incidents a zoom lists, in read order (createdAt, newest first): time to restore service = closed on or
 * after `rangeStart`, then the still-open ones; change failure rate = created on or after it; none otherwise.
 */
export function incidentsFor(metric: DoraMetricKey, incidents: readonly DoraIncident[], rangeStart: string): DoraIncident[] {
  if (metric === 'timeToRestoreService') {
    const closed = incidents.filter((i) => i.closedAt !== null && isoDay(i.closedAt) >= rangeStart)
    return [...closed, ...incidents.filter((i) => i.closedAt === null)]
  }
  if (metric === 'changeFailureRate') return incidents.filter((i) => isoDay(i.createdAt) >= rangeStart)
  return []
}

/** E.2 range start: the 1st of the month `months` months before `today`'s month (used until /api/dora answers). */
export function doraRangeStart(months: number, today: string): string {
  const [y, m] = today.split('-').map(Number)
  return new Date(Date.UTC(y, m - 1 - months, 1)).toISOString().slice(0, 10)
}

/** The group's GitLab analytics dashboards page; none without GITLAB_URL (mock mode). */
export function gitlabDashboardUrl(gitlabUrl: string, fullPath: string): string | null {
  if (!gitlabUrl) return null
  return `${gitlabUrl.replace(/\/+$/, '')}/groups/${fullPath}/-/analytics/dashboards`
}
