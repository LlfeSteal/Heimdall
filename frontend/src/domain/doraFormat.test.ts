// Amendment E — DORA display formats (E.7), level tones and change direction (E.4), the change line (E.5),
// breakdown order (E.5), incident lists (E.5/E.6) and the GitLab link (E.5). Conformance:
// docs/conformance/dora-frontend.md (IDs DF01–DF16).
import { describe, expect, it } from 'vitest'
import type { DoraBucket, DoraIncident, DoraMetricKey, DoraMetrics } from '../api/types'
import { S } from '../strings'
import {
  DORA_METRICS,
  DORA_THRESHOLDS,
  changeDirection,
  changeMonths,
  changeTone,
  formatChange,
  formatDuration,
  formatFailureRate,
  formatFrequency,
  formatMetric,
  formatMonth,
  formatSeverity,
  formatWeek,
  gitlabDashboardUrl,
  incidentsFor,
  isoDay,
  levelTone,
  sortBestFirst,
} from './doraFormat'

const H = 3_600
const D = 86_400

describe('E.7 deployment frequency', () => {
  it('DF01 `/day` from 1 a day, else `/week` from 1 a week, else `/month` — one decimal; `0/day` for 0', () => {
    expect(formatFrequency(0)).toBe('0/day')
    expect(formatFrequency(1)).toBe('1.0/day')
    expect(formatFrequency(2.34)).toBe('2.3/day')
    expect(formatFrequency(12)).toBe('12.0/day')
    // just under one a day ⇒ per week (v × 7)
    expect(formatFrequency(0.99)).toBe('6.9/week')
    expect(formatFrequency(0.5)).toBe('3.5/week')
    // exactly one a week
    expect(formatFrequency(1 / 7)).toBe('1.0/week')
    // just under one a week ⇒ per month (v × 30)
    expect(formatFrequency(0.14)).toBe('4.2/month')
    expect(formatFrequency(1 / 30)).toBe('1.0/month')
    expect(formatFrequency(0.01)).toBe('0.3/month')
    // a tiny positive value still says `/month` (only 0 itself is `0/day`)
    expect(formatFrequency(0.001)).toBe('0.0/month')
  })
})

describe('E.7 durations', () => {
  it('DF02 whole `min` under an hour, one-decimal `h` under a day, else one-decimal `d`', () => {
    expect(formatDuration(0)).toBe('0 min')
    expect(formatDuration(90)).toBe('2 min') // 1.5 min rounds to 2
    expect(formatDuration(2_520)).toBe('42 min')
    expect(formatDuration(3_540)).toBe('59 min')
    expect(formatDuration(H)).toBe('1.0 h')
    expect(formatDuration(3.5 * H)).toBe('3.5 h')
    expect(formatDuration(23 * H)).toBe('23.0 h')
    expect(formatDuration(D)).toBe('1.0 d')
    expect(formatDuration(2.1 * D)).toBe('2.1 d')
    expect(formatDuration(30 * D)).toBe('30.0 d')
  })
})

describe('E.7 change failure rate and labels', () => {
  it('DF03 change failure rate: a fraction shown as a percent with one decimal', () => {
    expect(formatFailureRate(0.083)).toBe('8.3 %')
    expect(formatFailureRate(0)).toBe('0.0 %')
    expect(formatFailureRate(0.05)).toBe('5.0 %')
    expect(formatFailureRate(1)).toBe('100.0 %')
  })

  it('DF04 month label `Sep 2026`, week label `Sep 14` (from the bucket start, UTC, no leading zero)', () => {
    expect(formatMonth('2026-09-01')).toBe('Sep 2026')
    expect(formatMonth('2025-12-01')).toBe('Dec 2025')
    expect(formatMonth('2026-01-31')).toBe('Jan 2026')
    expect(formatWeek('2026-09-14')).toBe('Sep 14')
    expect(formatWeek('2026-03-02')).toBe('Mar 2')
    expect(formatWeek('2025-12-29')).toBe('Dec 29')
  })

  it('DF05 formatMetric dispatches on the metric; a null value is `—`', () => {
    expect(formatMetric('deploymentFrequency', 0.5)).toBe('3.5/week')
    expect(formatMetric('leadTimeForChanges', 3.5 * H)).toBe('3.5 h')
    expect(formatMetric('timeToRestoreService', 2_520)).toBe('42 min')
    expect(formatMetric('changeFailureRate', 0.083)).toBe('8.3 %')
    for (const m of DORA_METRICS) expect(formatMetric(m, null)).toBe(S.doraNoValue)
    expect(S.doraNoValue).toBe('—')
  })

  it('DF06 the four metrics in tile order, with their E.5 names', () => {
    expect(DORA_METRICS).toEqual(['deploymentFrequency', 'leadTimeForChanges', 'timeToRestoreService', 'changeFailureRate'])
    expect(DORA_METRICS.map((m) => S.doraMetric[m])).toEqual([
      'Deployment frequency',
      'Lead time for changes',
      'Time to restore service',
      'Change failure rate',
    ])
  })
})

describe('E.4 levels and change direction', () => {
  it('DF07 Elite and High are good, Medium caution, Low poor; badges read `Elite` / `High` / `Medium` / `Low`', () => {
    expect(levelTone('elite')).toBe('good')
    expect(levelTone('high')).toBe('good')
    expect(levelTone('medium')).toBe('caution')
    expect(levelTone('low')).toBe('poor')
    expect(S.doraLevel).toEqual({ elite: 'Elite', high: 'High', medium: 'Medium', low: 'Low' })
  })

  it('DF08 thresholds (the level bands) in GitLab units: per day, seconds, fraction — elite, high, medium bounds', () => {
    expect(DORA_THRESHOLDS.deploymentFrequency).toEqual([1, 1 / 7, 1 / 30])
    expect(DORA_THRESHOLDS.leadTimeForChanges).toEqual([D, 7 * D, 30 * D])
    expect(DORA_THRESHOLDS.timeToRestoreService).toEqual([H, D, 7 * D])
    expect(DORA_THRESHOLDS.changeFailureRate).toEqual([0.05, 0.1, 0.15])
  })

  it('DF09 higher deployment frequency is better; lower is better for the three others; 0 % is neutral', () => {
    expect(changeDirection('deploymentFrequency', 12)).toBe('better')
    expect(changeDirection('deploymentFrequency', -12)).toBe('worse')
    for (const m of ['leadTimeForChanges', 'timeToRestoreService', 'changeFailureRate'] as DoraMetricKey[]) {
      expect(changeDirection(m, 12)).toBe('worse')
      expect(changeDirection(m, -12)).toBe('better')
    }
    // the tone follows the WHOLE percent shown: ±0.4 % reads `0 %` ⇒ neutral
    for (const m of DORA_METRICS) {
      expect(changeDirection(m, 0)).toBe('neutral')
      expect(changeDirection(m, 0.4)).toBe('neutral')
      expect(changeDirection(m, -0.4)).toBe('neutral')
    }
    expect(changeTone('deploymentFrequency', 12)).toBe('good')
    expect(changeTone('deploymentFrequency', -12)).toBe('poor')
    expect(changeTone('changeFailureRate', 12)).toBe('poor')
    expect(changeTone('leadTimeForChanges', -8.7)).toBe('good')
    expect(changeTone('timeToRestoreService', 0.3)).toBe('neutral')
  })
})

describe('E.5 change line', () => {
  it('DF10 `{+n} % ({Mon} vs {Mon})`: whole percent, signed, ASCII minus, `0 %` unsigned', () => {
    expect(formatChange(12, '2026-09-01', '2026-08-01')).toBe('+12 % (Sep vs Aug)')
    expect(formatChange(12.4, '2026-09-01', '2026-08-01')).toBe('+12 % (Sep vs Aug)')
    expect(formatChange(26.9, '2026-02-01', '2026-01-01')).toBe('+27 % (Feb vs Jan)')
    expect(formatChange(-7.6, '2026-09-01', '2026-08-01')).toBe('-8 % (Sep vs Aug)')
    expect(formatChange(-0.4, '2026-01-01', '2025-12-01')).toBe('0 % (Jan vs Dec)')
    expect(formatChange(0, '2026-01-01', '2025-12-01')).toBe('0 % (Jan vs Dec)')
    expect(formatChange(250, '2026-01-01', '2025-12-01')).toBe('+250 % (Jan vs Dec)')
  })

  it('DF11 the compared months: the newest complete month and the one before it (null when fewer than two)', () => {
    const b = (start: string, partial: boolean) => ({ start, partial }) as DoraBucket
    const monthly = [b('2025-12-01', false), b('2026-01-01', false), b('2026-02-01', false), b('2026-03-01', true)]
    expect(changeMonths(monthly)).toEqual({ last: '2026-02-01', previous: '2026-01-01' })
    expect(changeMonths(monthly.slice(0, 2))).toEqual({ last: '2026-01-01', previous: '2025-12-01' })
    expect(changeMonths([b('2026-02-01', false), b('2026-03-01', true)])).toBeNull()
    expect(changeMonths([])).toBeNull()
  })
})

describe('E.5 breakdown order', () => {
  const metrics = (df: number | null, lt: number | null): DoraMetrics => ({
    deploymentFrequency: { value: df, level: null },
    leadTimeForChanges: { value: lt, level: null },
    timeToRestoreService: { value: null, level: null },
    changeFailureRate: { value: null, level: null },
  })
  const rows = [
    { name: 'Mobile', metrics: metrics(0.9, null) },
    { name: 'Docs', metrics: metrics(null, null) },
    { name: 'Web', metrics: metrics(2.1, 72_000) },
    { name: 'Legacy', metrics: metrics(0, 864_000) },
    { name: 'Failed', metrics: null }, // a sub-team whose read failed (E.6, fail open)
    { name: 'Api', metrics: metrics(0.9, 259_200) },
  ]

  it('DF12 best first by the zoomed metric’s direction, rows without a value last, ties and the rest by name', () => {
    const names = (m: DoraMetricKey) => sortBestFirst(rows, m).map((r) => r.name)
    expect(names('deploymentFrequency')).toEqual(['Web', 'Api', 'Mobile', 'Legacy', 'Docs', 'Failed'])
    expect(names('leadTimeForChanges')).toEqual(['Web', 'Api', 'Legacy', 'Docs', 'Failed', 'Mobile'])
    expect(names('changeFailureRate')).toEqual(['Api', 'Docs', 'Failed', 'Legacy', 'Mobile', 'Web'])
    // pure: the input keeps its order
    expect(rows.map((r) => r.name)).toEqual(['Mobile', 'Docs', 'Web', 'Legacy', 'Failed', 'Api'])
  })
})

describe('E.5 / E.6 incident lists', () => {
  const inc = (iid: string, createdAt: string, closedAt: string | null): DoraIncident => ({
    iid,
    title: `Incident ${iid}`,
    webUrl: `https://gitlab.example.com/i/${iid}`,
    severity: 'HIGH',
    createdAt,
    closedAt,
    openSeconds: closedAt ? (Date.parse(closedAt) - Date.parse(createdAt)) / 1000 : null,
  })
  // As the read returns them: createdAt, newest first.
  const all = [
    inc('12', '2026-03-10T08:00:00Z', null),
    inc('11', '2026-02-20T09:00:00Z', '2026-02-20T13:30:00Z'),
    inc('10', '2026-02-01T09:00:00Z', null),
    inc('9', '2026-01-05T10:00:00Z', '2026-01-07T10:00:00Z'),
    inc('7', '2025-08-20T10:00:00Z', '2025-09-03T10:00:00Z'),
  ]

  it('DF13 time to restore service: closed in the range (newest first), then still open; change failure rate: created in the range', () => {
    const iids = (m: DoraMetricKey, start: string) => incidentsFor(m, all, start).map((i) => i.iid)
    expect(iids('timeToRestoreService', '2025-09-01')).toEqual(['11', '9', '7', '12', '10'])
    expect(iids('changeFailureRate', '2025-09-01')).toEqual(['12', '11', '10', '9'])
    // a closing day equal to the range start is inside the range
    expect(iids('timeToRestoreService', '2025-09-03')).toEqual(['11', '9', '7', '12', '10'])
    expect(iids('timeToRestoreService', '2025-09-04')).toEqual(['11', '9', '12', '10'])
    expect(iids('changeFailureRate', '2026-02-01')).toEqual(['12', '11', '10'])
    // the two other metrics list no incident
    expect(incidentsFor('deploymentFrequency', all, '2025-09-01')).toEqual([])
    expect(incidentsFor('leadTimeForChanges', all, '2025-09-01')).toEqual([])
  })

  it('DF14 dates are the UTC day of a timestamp; the GitLab dashboards link joins GITLAB_URL without a double slash, none without GITLAB_URL', () => {
    expect(isoDay('2026-02-20T13:30:00Z')).toBe('2026-02-20')
    expect(isoDay('2026-02-20T23:30:00-02:00')).toBe('2026-02-21')
    expect(gitlabDashboardUrl('https://gitlab.example.com', 'org/delivery/alpha')).toBe(
      'https://gitlab.example.com/groups/org/delivery/alpha/-/analytics/dashboards',
    )
    expect(gitlabDashboardUrl('https://gitlab.example.com/', 'org/a')).toBe(
      'https://gitlab.example.com/groups/org/a/-/analytics/dashboards',
    )
    // mock mode (`gitlabUrl: ""`): no link
    expect(gitlabDashboardUrl('', 'org/a')).toBeNull()
  })

  it('DF16 severity: GitLab’s enum capitalised (`CRITICAL` → `Critical`)', () => {
    expect(formatSeverity('CRITICAL')).toBe('Critical')
    expect(formatSeverity('HIGH')).toBe('High')
    expect(formatSeverity('MEDIUM')).toBe('Medium')
    expect(formatSeverity('LOW')).toBe('Low')
    expect(formatSeverity('UNKNOWN')).toBe('Unknown')
  })

  it('DF15 tooltip counts are pluralised', () => {
    expect(S.doraDeployments(47)).toBe('47 deployments')
    expect(S.doraDeployments(1)).toBe('1 deployment')
    expect(S.doraIncidentRatio(8, 47)).toBe('8 incidents / 47 deployments')
    expect(S.doraIncidentRatio(1, 1)).toBe('1 incident / 1 deployment')
    expect(S.doraIncidentRatio(0, 0)).toBe('0 incidents / 0 deployments')
  })
})

describe('follow-ups', () => {
  it('DF17 isoDay degrades on an empty or unreadable timestamp (no throw, empty day)', () => {
    expect(isoDay('')).toBe('')
    expect(isoDay('not a date')).toBe('')
    expect(isoDay('2026-02-20T13:30:00Z')).toBe('2026-02-20')
  })
})
