// Amendment E — the team's `Performance` view (DORA metrics): switch, toolbar, tiles, zoom, breakdown,
// incidents, states, and what each control reads. Conformance: docs/conformance/dora-frontend.md (PF00–PF33).
import { screen, waitFor, within } from '@testing-library/react'
import type userEvent from '@testing-library/user-event'
import { Chart } from 'chart.js'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Dora, DoraBreakdown, DoraMetricKey } from '../api/types'
import '../components/chartSetup'
import { S } from '../strings'
import { annotationsOf, chartIn, isBarChart, tooltipTextIn } from '../test/chartMock'
import { deferred, errorReply, type Reply } from '../test/fakeApi'
import type { DoraIncident } from '../api/types'
import { ALPHA, ALPHA_INCIDENTS, DELTA, GITLAB_URL, TEAM1, doraRange, estate, incidentsSince } from '../test/fixtures'
import { findRow, openCard, openTile, renderApp, resetTestEnvironment, selectIteration, term, waitForChart } from '../test/renderApp'

vi.mock('react-chartjs-2', () => import('../test/chartMock'))

afterEach(resetTestEnvironment)

type User = ReturnType<typeof userEvent.setup>

const header = () => screen.getByTestId('review-header')
const view = () => screen.getByTestId('performance-view')
const modeButton = (name: string) => within(header()).getByRole('button', { name })

async function showPerformance(user: User): Promise<HTMLElement> {
  await user.click(modeButton(S.modePerformance))
  return screen.findByTestId('performance-view')
}

async function openPerformance(user: User, card = 'Alpha'): Promise<HTMLElement> {
  await openCard(user, card)
  return showPerformance(user)
}

async function findTiles(): Promise<HTMLElement[]> {
  return screen.findAllByTestId('dora-tile')
}

const tileOf = (metric: DoraMetricKey) => {
  const found = screen.getAllByTestId('dora-tile').find((t) => t.getAttribute('data-metric') === metric)
  if (!found) throw new Error(`no tile for ${metric}`)
  return found
}

async function openZoom(user: User, metric: DoraMetricKey): Promise<HTMLElement> {
  await findTiles()
  await user.click(tileOf(metric))
  return screen.findByTestId('dora-zoom')
}

const rangeButton = (months: 3 | 6 | 12) => within(view()).getByRole('button', { name: S.doraRangeOption(months) })
const rowNames = (table: HTMLElement) =>
  within(table)
    .getAllByTestId('dora-row')
    .map((r) => within(r).getByTestId('dora-row-name').textContent)

const alpha6 = estate.dora![ALPHA][6]

describe('E.5 the `Iterations` / `Performance` switch', () => {
  it('PF01 the header carries `Iterations` / `Performance`; `Iterations` on entry; no DORA read meanwhile', async () => {
    const { api, user } = renderApp()
    await openCard(user, 'Alpha')
    await waitForChart()
    expect(modeButton(S.modeIterations)).toHaveAttribute('aria-pressed', 'true')
    expect(modeButton(S.modePerformance)).toHaveAttribute('aria-pressed', 'false')
    expect(S.modeIterations).toBe('Iterations')
    expect(S.modePerformance).toBe('Performance')
    expect(screen.getByTestId('iteration-rail')).toBeInTheDocument()
    expect(screen.queryByTestId('performance-view')).toBeNull()
    expect(api.count('/api/dora')).toBe(0)
    expect(api.count('/api/dora/breakdown')).toBe(0)
    expect(api.count('/api/dora/incidents')).toBe(0)
  })

  it('PF02 `Performance` replaces rail, chart card and right column; no score panel, no blocked issues', async () => {
    const { user } = renderApp()
    await openCard(user, 'Alpha')
    await waitForChart()
    expect(screen.getByTestId('blocked-issues')).toBeInTheDocument()
    await showPerformance(user)
    expect(modeButton(S.modePerformance)).toHaveAttribute('aria-pressed', 'true')
    expect(modeButton(S.modeIterations)).toHaveAttribute('aria-pressed', 'false')
    await findTiles()
    expect(screen.queryByTestId('iteration-rail')).toBeNull()
    expect(screen.queryByTestId('chart-card')).toBeNull()
    expect(screen.queryByTestId('annotations-rail')).toBeNull()
    expect(screen.queryByTestId('blocked-issues')).toBeNull()
    expect(screen.queryByTestId('score-panel')).toBeNull()
    // the header stays: product title, group, Refresh
    expect(within(header()).getByRole('button', { name: S.refresh })).toBeInTheDocument()
  })

  it('PF03 a `← Back to {term}s` control heads the content and returns to the list; re-entering starts on `Iterations`', async () => {
    const { user } = renderApp()
    await openPerformance(user)
    const backs = screen.getAllByRole('button', { name: S.backToGroups(term) })
    expect(backs).toHaveLength(1)
    expect(view()).toContainElement(backs[0])
    await user.click(backs[0])
    expect(await screen.findAllByTestId('group-card')).not.toHaveLength(0)
    await openCard(user, 'Alpha')
    expect(modeButton(S.modeIterations)).toHaveAttribute('aria-pressed', 'true')
    expect(screen.queryByTestId('performance-view')).toBeNull()
  })

  it('PF04 back to `Iterations`: rail and chart return with the chosen iteration still selected', async () => {
    const { user } = renderApp()
    await openCard(user, 'Alpha')
    await selectIteration(user, 'Sprint 5')
    await showPerformance(user)
    await findTiles()
    await user.click(modeButton(S.modeIterations))
    expect(await findRow('Sprint 5')).toHaveAttribute('aria-current', 'true')
    expect(await screen.findByTestId('chart-card')).toBeInTheDocument()
    expect(screen.queryByTestId('performance-view')).toBeNull()
  })
})

describe('E.5 toolbar — range', () => {
  it('PF05 `3 months` / `6 months` / `12 months`, 6 selected; the range `{start} → {end}`; read with months=6', async () => {
    const { api, user } = renderApp()
    await openPerformance(user)
    await findTiles()
    expect(S.doraRangeOption(3)).toBe('3 months')
    expect(S.doraRangeOption(12)).toBe('12 months')
    expect(rangeButton(3)).toHaveAttribute('aria-pressed', 'false')
    expect(rangeButton(6)).toHaveAttribute('aria-pressed', 'true')
    expect(rangeButton(12)).toHaveAttribute('aria-pressed', 'false')
    expect(screen.getByTestId('dora-range')).toHaveTextContent('2025-09-01 → 2026-03-12')
    const reads = api.calls.filter((c) => c.path === '/api/dora')
    expect(reads).toHaveLength(1)
    expect(reads[0]).toMatchObject({ group: ALPHA, months: 6, refresh: false })
  })

  it('PF06 changing the range re-reads with months= (no refresh) and shows the new range and values', async () => {
    const { api, user } = renderApp()
    await openPerformance(user)
    await findTiles()
    expect(within(tileOf('leadTimeForChanges')).getByTestId('dora-value')).toHaveTextContent('2.0 d')
    await user.click(rangeButton(3))
    await waitFor(() => expect(api.count('/api/dora', { group: ALPHA, months: 3, refresh: false })).toBe(1))
    await waitFor(() => expect(screen.getByTestId('dora-range')).toHaveTextContent('2025-12-01 → 2026-03-12'))
    expect(rangeButton(3)).toHaveAttribute('aria-pressed', 'true')
    expect(rangeButton(6)).toHaveAttribute('aria-pressed', 'false')
    await waitFor(() => expect(within(tileOf('leadTimeForChanges')).getByTestId('dora-value')).toHaveTextContent('1.8 d'))
    expect(api.count('/api/dora', { refresh: true })).toBe(0)
  })
})

describe('E.5 level 1 — four tiles', () => {
  it('PF07 four tiles, in order, each a control showing value, level badge (tone) and change line (tone)', async () => {
    const { user } = renderApp()
    await openPerformance(user)
    const tiles = await findTiles()
    expect(tiles.map((t) => t.getAttribute('data-metric'))).toEqual([
      'deploymentFrequency',
      'leadTimeForChanges',
      'timeToRestoreService',
      'changeFailureRate',
    ])
    const expected = [
      { name: 'Deployment frequency', value: '1.4/day', level: 'Elite', key: 'elite', tone: 'good', change: '+27 % (Feb vs Jan)', changeTone: 'good' },
      { name: 'Lead time for changes', value: '2.0 d', level: 'High', key: 'high', tone: 'good', change: '-9 % (Feb vs Jan)', changeTone: 'good' },
      { name: 'Time to restore service', value: '2.3 d', level: 'Medium', key: 'medium', tone: 'caution', change: '+25 % (Feb vs Jan)', changeTone: 'poor' },
      { name: 'Change failure rate', value: '19.0 %', level: 'Low', key: 'low', tone: 'poor', change: '0 % (Feb vs Jan)', changeTone: 'neutral' },
    ]
    tiles.forEach((tile, i) => {
      const e = expected[i]
      expect(tile.tagName === 'BUTTON' || tile.getAttribute('role') === 'button').toBe(true)
      expect(tile).toHaveTextContent(e.name)
      expect(within(tile).getByTestId('dora-value')).toHaveTextContent(e.value)
      const level = within(tile).getByTestId('dora-level')
      expect(level).toHaveTextContent(e.level)
      expect(level).toHaveAttribute('data-level', e.key)
      expect(level).toHaveAttribute('data-tone', e.tone)
      const change = within(tile).getByTestId('dora-change')
      expect(change).toHaveTextContent(e.change)
      expect(change).toHaveAttribute('data-tone', e.changeTone)
    })
  })

  it('PF08 no change line when the change is null (a tile: Team One)', async () => {
    const { user } = renderApp()
    await openTile(user, 'Team One')
    await showPerformance(user)
    const tiles = await findTiles()
    expect(tiles).toHaveLength(4)
    for (const t of tiles) expect(within(t).queryByTestId('dora-change')).toBeNull()
    expect(within(tileOf('deploymentFrequency')).getByTestId('dora-value')).toHaveTextContent('1.7/week')
    expect(within(tileOf('changeFailureRate')).getByTestId('dora-level')).toHaveTextContent('Medium')
  })

  it('PF09 monthly charts: columns for deployment frequency, lines for the others; raw values; month labels', async () => {
    const { user } = renderApp()
    await openPerformance(user)
    await findTiles()
    const labels = ['Sep 2025', 'Oct 2025', 'Nov 2025', 'Dec 2025', 'Jan 2026', 'Feb 2026', 'Mar 2026']
    for (const metric of ['deploymentFrequency', 'leadTimeForChanges', 'timeToRestoreService', 'changeFailureRate'] as const) {
      const chart = chartIn(tileOf(metric))
      expect(isBarChart(chart)).toBe(metric === 'deploymentFrequency')
      expect(chart.props.data.labels).toEqual(labels)
      expect(chart.props.data.datasets[0].data).toEqual(alpha6.monthly.map((b) => b[metric]))
    }
    // Bar charts need BarController / BarElement in the tree-shaken registration (chartSetup.ts).
    expect(() => Chart.registry.getController('bar')).not.toThrow()
    expect(() => Chart.registry.getElement('bar')).not.toThrow()
  })

  it('PF10 level thresholds drawn as horizontal bands (annotation boxes) at the E.4 bounds, in GitLab units', async () => {
    const { user } = renderApp()
    await openPerformance(user)
    await findTiles()
    const bounds: Record<DoraMetricKey, number[]> = {
      deploymentFrequency: [1, 1 / 7, 1 / 30],
      leadTimeForChanges: [86_400, 604_800, 2_592_000],
      timeToRestoreService: [3_600, 86_400, 604_800],
      changeFailureRate: [0.05, 0.1, 0.15],
    }
    for (const [metric, values] of Object.entries(bounds) as [DoraMetricKey, number[]][]) {
      const boxes = annotationsOf(chartIn(tileOf(metric))).filter((a) => a.type === 'box')
      expect(boxes.length).toBeGreaterThanOrEqual(3)
      const edges = boxes.flatMap((b) => [b.yMin, b.yMax]).filter((v) => typeof v === 'number')
      for (const v of values) expect(edges.some((e) => Math.abs(e - v) < 1e-9)).toBe(true)
    }
  })

  it('PF11 tooltips: month and formatted value; deployments; incidents / deployments; `month to date`', async () => {
    const { user } = renderApp()
    await openPerformance(user)
    await findTiles()
    const feb = 5
    const mar = 6
    const df = tooltipTextIn(chartIn(tileOf('deploymentFrequency')), feb)
    expect(df).toContain('Feb 2026')
    expect(df).toContain('1.7/day')
    expect(df).toContain('47 deployments')
    expect(df).not.toContain(S.doraMonthToDate)
    const cfr = tooltipTextIn(chartIn(tileOf('changeFailureRate')), feb)
    expect(cfr).toContain('Feb 2026')
    expect(cfr).toContain('17.0 %')
    expect(cfr).toContain('8 incidents / 47 deployments')
    const ttrs = tooltipTextIn(chartIn(tileOf('timeToRestoreService')), feb)
    expect(ttrs).toContain('Feb 2026')
    expect(ttrs).toContain('2.5 d')
    expect(S.doraMonthToDate).toBe('month to date')
    for (const metric of ['deploymentFrequency', 'leadTimeForChanges', 'timeToRestoreService', 'changeFailureRate'] as const) {
      const text = tooltipTextIn(chartIn(tileOf(metric)), mar)
      expect(text).toContain('Mar 2026')
      expect(text).toContain('month to date')
    }
  })
})

describe('E.5 level 2 — a metric’s zoom', () => {
  it('PF12 a tile opens its zoom: breadcrumb `Performance › {Metric}`, summary value and level, `Weekly` selected', async () => {
    const { user } = renderApp()
    await openPerformance(user)
    const zoom = await openZoom(user, 'leadTimeForChanges')
    expect(zoom).toHaveAttribute('data-metric', 'leadTimeForChanges')
    expect(screen.queryAllByTestId('dora-tile')).toHaveLength(0)
    expect(screen.getByTestId('dora-breadcrumb')).toHaveTextContent(/^\s*Performance\s*›\s*Lead time for changes\s*$/)
    const summary = within(zoom).getByTestId('dora-zoom-summary')
    expect(within(summary).getByTestId('dora-value')).toHaveTextContent('2.0 d')
    expect(within(summary).getByTestId('dora-level')).toHaveTextContent('High')
    expect(within(zoom).getByRole('button', { name: S.doraWeekly })).toHaveAttribute('aria-pressed', 'true')
    expect(within(zoom).getByRole('button', { name: S.doraMonthly })).toHaveAttribute('aria-pressed', 'false')
    expect(S.doraWeekly).toBe('Weekly')
    expect(S.doraMonthly).toBe('Monthly')
  })

  it('PF13 weekly chart (week labels, axis titles), `Monthly` switches it — without any request', async () => {
    const { api, user } = renderApp()
    await openPerformance(user)
    const zoom = await openZoom(user, 'deploymentFrequency')
    const chartRegion = () => within(zoom).getByTestId('dora-zoom-chart')
    let chart = chartIn(chartRegion())
    expect(isBarChart(chart)).toBe(true)
    expect(chart.props.data.labels).toHaveLength(alpha6.weekly.length)
    expect(chart.props.data.labels?.[0]).toBe('Sep 1')
    expect(chart.props.data.labels?.at(-1)).toBe('Mar 9')
    expect(chart.props.data.datasets[0].data).toEqual(alpha6.weekly.map((b) => b.deploymentFrequency))
    expect(chart.props.options.scales.x.title).toMatchObject({ display: true, text: S.doraAxisWeek })
    expect(chart.props.options.scales.y.title).toMatchObject({ display: true, text: 'Deployment frequency' })
    const before = api.calls.length
    await user.click(within(zoom).getByRole('button', { name: S.doraMonthly }))
    await waitFor(() => expect(chartIn(chartRegion()).props.data.labels).toHaveLength(alpha6.monthly.length))
    chart = chartIn(chartRegion())
    expect(chart.props.data.labels?.[0]).toBe('Sep 2025')
    expect(chart.props.options.scales.x.title).toMatchObject({ display: true, text: S.doraAxisMonth })
    expect(within(zoom).getByRole('button', { name: S.doraMonthly })).toHaveAttribute('aria-pressed', 'true')
    expect(api.calls.length).toBe(before)
    expect(S.doraAxisWeek).toBe('Week')
    expect(S.doraAxisMonth).toBe('Month')
  })

  it('PF14 the breadcrumb’s first part returns to the tiles, the range kept (no re-read at another range)', async () => {
    const { api, user } = renderApp()
    await openPerformance(user)
    await findTiles()
    await user.click(rangeButton(12))
    await waitFor(() => expect(screen.getByTestId('dora-range')).toHaveTextContent('2025-03-01 → 2026-03-12'))
    await openZoom(user, 'changeFailureRate')
    await user.click(within(screen.getByTestId('dora-breadcrumb')).getByRole('button', { name: S.modePerformance }))
    expect(await findTiles()).toHaveLength(4)
    expect(screen.queryByTestId('dora-zoom')).toBeNull()
    expect(rangeButton(12)).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByTestId('dora-range')).toHaveTextContent('2025-03-01 → 2026-03-12')
    const doraReads = api.calls.filter((c) => c.path.startsWith('/api/dora'))
    expect(doraReads.filter((c) => c.months !== 6 && c.months !== 12)).toHaveLength(0)
    expect(doraReads.filter((c) => c.path === '/api/dora' && c.months === 6)).toHaveLength(1)
  })

  it('PF15 changing the range inside a zoom keeps the zoom and re-reads its breakdown with the new months', async () => {
    const { api, user } = renderApp()
    await openPerformance(user)
    const zoom = await openZoom(user, 'deploymentFrequency')
    await within(zoom).findAllByTestId('dora-row')
    await user.click(rangeButton(3))
    await waitFor(() => expect(api.count('/api/dora/breakdown', { group: ALPHA, months: 3 })).toBe(1))
    expect(screen.getByTestId('dora-zoom')).toHaveAttribute('data-metric', 'deploymentFrequency')
    await waitFor(() =>
      expect(within(screen.getByTestId('dora-projects')).getByTestId('dora-projects-period')).toHaveTextContent(
        '2025-12-01 → 2026-03-12',
      ),
    )
  })

  it('PF16 `Open in GitLab` — the group’s analytics dashboards, new tab', async () => {
    const { user } = renderApp()
    await openPerformance(user)
    const zoom = await openZoom(user, 'timeToRestoreService')
    const link = within(zoom).getByRole('link', { name: S.openInGitLab })
    expect(link).toHaveAttribute('href', `${GITLAB_URL}/groups/${ALPHA}/-/analytics/dashboards`)
    expect(link).toHaveAttribute('target', '_blank')
    expect(link.getAttribute('rel') ?? '').toContain('noopener')
  })
})

describe('E.5 `Open in GitLab` without GITLAB_URL', () => {
  it('PF33 mock mode (`gitlabUrl: ""`): no `Open in GitLab` link', async () => {
    const { user } = renderApp({ estate: { ...estate, config: { ...estate.config, gitlabUrl: '' } } })
    await openPerformance(user)
    const zoom = await openZoom(user, 'timeToRestoreService')
    await within(zoom).findAllByTestId('dora-row')
    expect(within(zoom).queryByRole('link', { name: S.openInGitLab })).toBeNull()
  })
})

describe('E.5 / E.6 breakdown', () => {
  it('PF17 a card with tiles: `Sub-{term}s` then `Projects`, best first, no value last, then by name', async () => {
    const { user } = renderApp()
    await openPerformance(user)
    const zoom = await openZoom(user, 'deploymentFrequency')
    const breakdown = within(zoom).getByTestId('dora-breakdown')
    expect(within(breakdown).getByRole('heading', { name: S.doraBreakdown })).toBeInTheDocument()
    expect(S.doraBreakdown).toBe('Breakdown')
    const subteams = await within(breakdown).findByTestId('dora-subteams')
    const projects = within(breakdown).getByTestId('dora-projects')
    expect(subteams.compareDocumentPosition(projects) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(within(subteams).getByRole('heading', { name: `Sub-${term}s` })).toBeInTheDocument()
    expect(within(projects).getByRole('heading', { name: S.doraProjects })).toBeInTheDocument()
    expect(S.doraSubteams(term)).toBe('Sub-ARTs')
    expect(S.doraProjects).toBe('Projects')

    expect(rowNames(subteams)).toEqual(['Team One'])
    const team = within(subteams).getByTestId('dora-row')
    expect(within(team).getByTestId('dora-value')).toHaveTextContent('1.7/week')
    expect(within(team).getByTestId('dora-level')).toHaveTextContent('High')

    expect(rowNames(projects)).toEqual(['Web', 'Api', 'Mobile', 'Legacy', 'Docs'])
    const rows = within(projects).getAllByTestId('dora-row')
    const web = within(rows[0]).getByRole('link', { name: 'Web' })
    expect(web).toHaveAttribute('href', `${GITLAB_URL}/${ALPHA}/web`)
    expect(web).toHaveAttribute('target', '_blank')
    expect(within(rows[0]).getByTestId('dora-value')).toHaveTextContent('2.1/day')
    expect(within(rows[0]).getByTestId('dora-level')).toHaveAttribute('data-tone', 'good')
    expect(within(rows[1]).getByTestId('dora-value')).toHaveTextContent('6.3/week')
    expect(within(rows[3]).getByTestId('dora-value')).toHaveTextContent('0/day')
    expect(within(rows[3]).getByTestId('dora-level')).toHaveTextContent('Low')
    // no value: `—`, no badge
    expect(within(rows[4]).getByTestId('dora-value')).toHaveTextContent(S.doraNoValue)
    expect(within(rows[4]).queryByTestId('dora-level')).toBeNull()
    // sub-team names are not links
    expect(within(team).queryByRole('link')).toBeNull()
  })

  it('PF18 the order follows the zoomed metric (lower lead time is better)', async () => {
    const { user } = renderApp()
    await openPerformance(user)
    const zoom = await openZoom(user, 'leadTimeForChanges')
    const projects = await within(zoom).findByTestId('dora-projects')
    await within(projects).findAllByTestId('dora-row')
    expect(rowNames(projects)).toEqual(['Web', 'Api', 'Legacy', 'Docs', 'Mobile'])
    const rows = within(projects).getAllByTestId('dora-row')
    expect(within(rows[0]).getByTestId('dora-value')).toHaveTextContent('20.0 h')
    expect(within(rows[2]).getByTestId('dora-value')).toHaveTextContent('10.0 d')
    expect(within(rows[2]).getByTestId('dora-level')).toHaveTextContent('Medium')
  })

  it('PF19 the projects subtitle: `Last 180 days` when the range is longer (6, 12 months), else `{start} → {end}`', async () => {
    const { user } = renderApp()
    await openPerformance(user)
    const zoom = await openZoom(user, 'deploymentFrequency')
    const period = () => within(within(zoom).getByTestId('dora-projects')).getByTestId('dora-projects-period')
    await waitFor(() => expect(period()).toHaveTextContent(S.doraLast180))
    expect(S.doraLast180).toBe('Last 180 days')
    await user.click(rangeButton(12))
    await waitFor(() => expect(screen.getByTestId('dora-range')).toHaveTextContent('2025-03-01 → 2026-03-12'))
    await waitFor(() => expect(period()).toHaveTextContent(/^\s*Last 180 days\s*$/))
    await user.click(rangeButton(3))
    await waitFor(() => expect(period()).toHaveTextContent('2025-12-01 → 2026-03-12'))
  })

  it('PF20 no `Sub-{term}s` table for a tile or a card without tiles; an empty breakdown says so', async () => {
    const { user } = renderApp()
    await openTile(user, 'Team One')
    await showPerformance(user)
    let zoom = await openZoom(user, 'deploymentFrequency')
    expect(await within(zoom).findAllByTestId('dora-row')).toHaveLength(1)
    expect(within(zoom).queryByTestId('dora-subteams')).toBeNull()
    expect(within(zoom).queryByRole('heading', { name: S.doraSubteams(term) })).toBeNull()

    await user.click(screen.getByRole('button', { name: S.backToGroups(term) }))
    await openPerformance(user, 'Delta')
    zoom = await openZoom(user, 'deploymentFrequency')
    expect(await within(zoom).findByText(S.doraNoProject)).toBeInTheDocument()
    expect(S.doraNoProject).toBe('No project with DORA data in this period.')
    expect(within(zoom).queryByTestId('dora-subteams')).toBeNull()
    expect(within(zoom).queryAllByTestId('dora-row')).toHaveLength(0)
  })

  it('PF21 a sub-team whose read failed shows its message in its row (fail open), after the others', async () => {
    const body: DoraBreakdown = structuredClone(estate.doraBreakdown![ALPHA][6])
    body.subteams.push({ fullPath: `${ALPHA}/team-2`, name: 'Team Two', metrics: null, error: 'Forbidden: team-2' })
    const { user } = renderApp({
      override: (c) => (c.path === '/api/dora/breakdown' ? { body } : undefined),
    })
    await openPerformance(user)
    const zoom = await openZoom(user, 'deploymentFrequency')
    const subteams = await within(zoom).findByTestId('dora-subteams')
    expect(rowNames(subteams)).toEqual(['Team One', 'Team Two'])
    const failed = within(subteams).getAllByTestId('dora-row')[1]
    expect(failed).toHaveTextContent('Forbidden: team-2')
    expect(within(failed).queryByTestId('dora-level')).toBeNull()
    // the projects are unaffected
    expect(within(within(zoom).getByTestId('dora-projects')).getAllByTestId('dora-row')).toHaveLength(5)
  })
})

describe('E.5 / E.6 incidents', () => {
  it('PF22 time to restore service: `Incidents (n)`, closed in the range then still open, each a GitLab link', async () => {
    const { user } = renderApp()
    await openPerformance(user)
    const zoom = await openZoom(user, 'timeToRestoreService')
    const section = await within(zoom).findByTestId('dora-incidents')
    expect(await within(section).findByRole('heading', { name: S.doraIncidentsHeading(4) })).toBeInTheDocument()
    expect(S.doraIncidentsHeading(4)).toBe('Incidents (4)')
    const rows = within(section).getAllByTestId('dora-incident')
    expect(rows.map((r) => within(r).getByText(/^#\d+$/).textContent)).toEqual(['#11', '#9', '#7', '#12'])
    expect(rows[0]).toHaveTextContent('High') // GitLab's HIGH, capitalised
    expect(rows[0]).toHaveTextContent('Login latency spike')
    expect(rows[0]).toHaveTextContent('Opened 2026-02-20')
    expect(rows[0]).toHaveTextContent('Closed 2026-02-20 · open 4.5 h')
    expect(rows[1]).toHaveTextContent('Closed 2026-01-07 · open 2.0 d')
    expect(rows[2]).toHaveTextContent('Opened 2025-08-20')
    expect(rows[2]).toHaveTextContent('Closed 2025-09-03 · open 14.0 d')
    expect(rows[3]).toHaveTextContent('Critical')
    expect(rows[3]).toHaveTextContent('Opened 2026-03-10')
    expect(rows[3]).toHaveTextContent(S.doraStillOpen)
    expect(rows[3]).not.toHaveTextContent('Closed')
    expect(S.doraStillOpen).toBe('Still open')
    const link = within(rows[0]).getByRole('link')
    expect(link).toHaveAttribute('href', `${GITLAB_URL}/${ALPHA}/web/-/issues/11`)
    expect(link).toHaveAttribute('target', '_blank')
  })

  it('PF23 change failure rate: the incidents created in the range, newest first', async () => {
    const { user } = renderApp()
    await openPerformance(user)
    const zoom = await openZoom(user, 'changeFailureRate')
    const section = await within(zoom).findByTestId('dora-incidents')
    expect(await within(section).findByRole('heading', { name: S.doraIncidentsHeading(3) })).toBeInTheDocument()
    const rows = within(section).getAllByTestId('dora-incident')
    expect(rows.map((r) => within(r).getByText(/^#\d+$/).textContent)).toEqual(['#12', '#11', '#9'])
  })

  it('PF24 no incident list for deployment frequency / lead time; an empty list says so', async () => {
    const { api, user } = renderApp()
    await openPerformance(user)
    let zoom = await openZoom(user, 'deploymentFrequency')
    await within(zoom).findAllByTestId('dora-row')
    expect(within(zoom).queryByTestId('dora-incidents')).toBeNull()
    await user.click(within(screen.getByTestId('dora-breadcrumb')).getByRole('button', { name: S.modePerformance }))
    zoom = await openZoom(user, 'leadTimeForChanges')
    await within(zoom).findAllByTestId('dora-row')
    expect(within(zoom).queryByTestId('dora-incidents')).toBeNull()
    expect(api.count('/api/dora/incidents')).toBe(0)

    await user.click(screen.getByRole('button', { name: S.backToGroups(term) }))
    await openPerformance(user, 'Delta')
    zoom = await openZoom(user, 'timeToRestoreService')
    const section = await within(zoom).findByTestId('dora-incidents')
    expect(await within(section).findByText(S.doraNoIncident)).toBeInTheDocument()
    expect(S.doraNoIncident).toBe('No incident in this period.')
    expect(within(section).getByRole('heading', { name: S.doraIncidentsHeading(0) })).toBeInTheDocument()
    expect(within(section).queryAllByTestId('dora-incident')).toHaveLength(0)
  })
})

describe('E.5 / E.6 / §14.2 what is read', () => {
  it('PF25 breakdown and incidents are read only when a zoom opens; never /api/dora/teams', async () => {
    const { api, user } = renderApp()
    await openPerformance(user)
    await findTiles()
    expect(api.count('/api/dora/breakdown')).toBe(0)
    expect(api.count('/api/dora/incidents')).toBe(0)
    const zoom = await openZoom(user, 'deploymentFrequency')
    await within(zoom).findAllByTestId('dora-row')
    expect(api.count('/api/dora/breakdown', { group: ALPHA, months: 6, refresh: false })).toBe(1)
    expect(api.count('/api/dora/incidents')).toBe(0)
    await user.click(within(screen.getByTestId('dora-breadcrumb')).getByRole('button', { name: S.modePerformance }))
    const ttrs = await openZoom(user, 'timeToRestoreService')
    await within(ttrs).findAllByTestId('dora-incident')
    expect(api.count('/api/dora/incidents', { group: ALPHA, months: 6, refresh: false })).toBeGreaterThanOrEqual(1)
    expect(api.count('/api/dora/teams')).toBe(0)
    expect(api.count('/api/dora', { refresh: true })).toBe(0)
  })

  it('PF26 header `Refresh` on the tiles re-reads /api/dora with refresh=1 — nothing else', async () => {
    const refreshed: Dora = structuredClone(alpha6)
    refreshed.summary.deploymentFrequency = { value: 2.5, level: 'elite' }
    const { api, user } = renderApp({
      override: (c) => (c.path === '/api/dora' && c.refresh ? { body: refreshed } : undefined),
    })
    await openPerformance(user)
    await findTiles()
    const before = {
      reports: api.count('/api/reports'),
      iterations: api.count('/api/iterations'),
      groups: api.count('/api/groups'),
      sprint: api.count('/api/iterations/blocked'),
    }
    await user.click(within(header()).getByRole('button', { name: S.refresh }))
    await waitFor(() => expect(api.count('/api/dora', { group: ALPHA, months: 6, refresh: true })).toBe(1))
    await waitFor(() => expect(within(tileOf('deploymentFrequency')).getByTestId('dora-value')).toHaveTextContent('2.5/day'))
    expect(api.count('/api/dora/breakdown')).toBe(0)
    expect(api.count('/api/dora/incidents')).toBe(0)
    expect(api.count('/api/reports')).toBe(before.reports)
    expect(api.count('/api/reports', { refresh: true })).toBe(0)
    expect(api.count('/api/iterations')).toBe(before.iterations)
    expect(api.count('/api/groups')).toBe(before.groups)
    expect(api.count('/api/iterations/blocked')).toBe(before.sprint)
  })

  it('PF27 `Refresh` in a zoom re-reads the view’s DORA reads (summary, breakdown, incidents) with refresh=1', async () => {
    const { api, user } = renderApp()
    await openPerformance(user)
    const zoom = await openZoom(user, 'timeToRestoreService')
    await within(zoom).findAllByTestId('dora-incident')
    await within(zoom).findAllByTestId('dora-row')
    await user.click(within(header()).getByRole('button', { name: S.refresh }))
    await waitFor(() => expect(api.count('/api/dora', { group: ALPHA, months: 6, refresh: true })).toBe(1))
    await waitFor(() => expect(api.count('/api/dora/breakdown', { group: ALPHA, months: 6, refresh: true })).toBe(1))
    await waitFor(() => expect(api.count('/api/dora/incidents', { group: ALPHA, months: 6, refresh: true })).toBe(1))
    expect(api.count('/api/reports', { refresh: true })).toBe(0)
    expect(api.count('/api/groups', { refresh: true })).toBe(0)
    expect(screen.getByTestId('dora-zoom')).toHaveAttribute('data-metric', 'timeToRestoreService')
  })
})

describe('E.5 states (each region on its own)', () => {
  it('PF28 loading: skeleton tiles; then the tiles', async () => {
    const hold = deferred<Reply>()
    const { user } = renderApp({ override: (c) => (c.path === '/api/dora' ? hold.promise : undefined) })
    const performance = await openPerformance(user)
    const placeholders = await within(performance).findAllByTestId('dora-tile-placeholder')
    expect(placeholders).toHaveLength(4)
    expect(screen.queryAllByTestId('dora-tile')).toHaveLength(0)
    hold.resolve({ body: alpha6 })
    expect(await findTiles()).toHaveLength(4)
    expect(screen.queryAllByTestId('dora-tile-placeholder')).toHaveLength(0)
  })

  it('PF29 failure: the error text verbatim in the view; unavailable: the E.5 literal; no tiles in either', async () => {
    const { user } = renderApp({
      override: (c) =>
        c.path === '/api/dora' && c.group === ALPHA ? errorReply('Date range must be shorter than 180 days.') : undefined,
    })
    let performance = await openPerformance(user)
    expect(await within(performance).findByText('Date range must be shorter than 180 days.')).toBeInTheDocument()
    expect(screen.queryAllByTestId('dora-tile')).toHaveLength(0)

    await user.click(screen.getByRole('button', { name: S.backToGroups(term) }))
    performance = await openPerformance(user, 'Beta')
    const literal = S.doraUnavailable(term)
    expect(literal).toBe(
      'DORA metrics are not available for this ART (GitLab Ultimate and the Reporter role are required).',
    )
    expect(await within(performance).findByText(literal)).toBeInTheDocument()
    expect(screen.queryAllByTestId('dora-tile')).toHaveLength(0)
    expect(screen.queryAllByTestId('dora-tile-placeholder')).toHaveLength(0)
  })

  it('PF30 no deployment in the range: the literal, tiles still shown (`0/day`, `—`)', async () => {
    const { user } = renderApp()
    await openTile(user, 'Xray')
    const performance = await showPerformance(user)
    expect(await within(performance).findByText(S.doraNoDeployment)).toBeInTheDocument()
    expect(S.doraNoDeployment).toBe('No production deployment in this period.')
    expect(await findTiles()).toHaveLength(4)
    expect(within(tileOf('deploymentFrequency')).getByTestId('dora-value')).toHaveTextContent('0/day')
    for (const m of ['leadTimeForChanges', 'timeToRestoreService', 'changeFailureRate'] as const) {
      expect(within(tileOf(m)).getByTestId('dora-value')).toHaveTextContent(S.doraNoValue)
      expect(within(tileOf(m)).queryByTestId('dora-level')).toBeNull()
    }
  })

  it('PF31 breakdown: skeleton rows while loading, its failure verbatim in its region — the zoom chart unaffected', async () => {
    const hold = deferred<Reply>()
    const { user } = renderApp({ override: (c) => (c.path === '/api/dora/breakdown' ? hold.promise : undefined) })
    await openPerformance(user)
    const zoom = await openZoom(user, 'deploymentFrequency')
    const breakdown = within(zoom).getByTestId('dora-breakdown')
    expect(await within(breakdown).findByTestId('dora-breakdown-loading')).toBeInTheDocument()
    expect(within(zoom).getByTestId('dora-zoom-chart')).toBeInTheDocument()
    hold.resolve(errorReply('You do not have permission to access dora metrics.'))
    expect(await within(breakdown).findByText('You do not have permission to access dora metrics.')).toBeInTheDocument()
    expect(within(breakdown).queryByTestId('dora-breakdown-loading')).toBeNull()
    expect(() => chartIn(within(zoom).getByTestId('dora-zoom-chart'))).not.toThrow()
  })

  it('PF32 incidents: skeleton rows while loading, its failure verbatim in its region', async () => {
    const hold = deferred<Reply>()
    const { user } = renderApp({ override: (c) => (c.path === '/api/dora/incidents' ? hold.promise : undefined) })
    await openPerformance(user)
    const zoom = await openZoom(user, 'changeFailureRate')
    const section = within(zoom).getByTestId('dora-incidents')
    expect(await within(section).findByTestId('dora-incidents-loading')).toBeInTheDocument()
    hold.resolve(errorReply('GitLab incidents unavailable'))
    expect(await within(section).findByText('GitLab incidents unavailable')).toBeInTheDocument()
    // the breakdown is its own region
    expect(await within(within(zoom).getByTestId('dora-projects')).findAllByTestId('dora-row')).toHaveLength(5)
  })
})

// Fixture sanity (keeps the expectations above honest if the fixtures move).
describe('fixtures', () => {
  it('PF00 TEAM1 and DELTA fixtures are what the tests assume', () => {
    expect(estate.dora![TEAM1][6].change.deploymentFrequency).toBeNull()
    expect(estate.doraBreakdown![DELTA][6].projects).toHaveLength(0)
    expect(alpha6.range).toEqual({ start: '2025-09-01', end: '2026-03-12' })
  })
})

// Checker follow-ups (orchestrator, after the amended E.6).
describe('follow-ups', () => {
  it('PF34 `refresh=1` goes with the first read after a Refresh only: a reopened zoom / a round trip reads through the cache', async () => {
    const { api, user } = renderApp()
    await openPerformance(user)
    await findTiles()
    await user.click(within(header()).getByRole('button', { name: S.refresh }))
    await waitFor(() => expect(api.count('/api/dora', { refresh: true })).toBe(1))
    await findTiles()
    let zoom = await openZoom(user, 'deploymentFrequency')
    await within(zoom).findAllByTestId('dora-row')
    await user.click(within(screen.getByTestId('dora-breadcrumb')).getByRole('button', { name: S.modePerformance }))
    zoom = await openZoom(user, 'deploymentFrequency')
    await waitFor(() => expect(api.count('/api/dora/breakdown')).toBe(2))
    const reads = api.calls.filter((c) => c.path === '/api/dora/breakdown')
    expect(reads[1].refresh).toBe(false)
    // Iterations ↔ Performance: /api/dora is read again, through the cache.
    await user.click(modeButton(S.modeIterations))
    await showPerformance(user)
    await waitFor(() => expect(api.count('/api/dora')).toBe(3))
    expect(api.count('/api/dora', { refresh: true })).toBe(1)
  })

  it('PF35 the incidents heading has no count while loading or after a failure', async () => {
    const hold = deferred<Reply>()
    const { user } = renderApp({ override: (c) => (c.path === '/api/dora/incidents' ? hold.promise : undefined) })
    await openPerformance(user)
    const zoom = await openZoom(user, 'timeToRestoreService')
    const section = within(zoom).getByTestId('dora-incidents')
    await within(section).findByTestId('dora-incidents-loading')
    expect(within(section).getByRole('heading', { name: S.doraIncidents })).toBeInTheDocument()
    expect(within(section).queryByRole('heading', { name: /\(\d+\)/ })).toBeNull()
    hold.resolve(errorReply('GitLab incidents unavailable'))
    await within(section).findByText('GitLab incidents unavailable')
    expect(within(section).getByRole('heading', { name: S.doraIncidents })).toBeInTheDocument()
    expect(within(section).queryByRole('heading', { name: /\(\d+\)/ })).toBeNull()
  })

  it('PF36 amended E.6: an incident opened before the range and still open is listed by TTRS (still open), not by CFR', async () => {
    const old: DoraIncident = {
      iid: '3',
      title: 'Nightly backup never completes',
      webUrl: `${GITLAB_URL}/${ALPHA}/web/-/issues/3`,
      severity: 'MEDIUM',
      createdAt: '2025-06-01T09:00:00Z',
      closedAt: null,
      openSeconds: null,
    }
    expect(incidentsSince([...ALPHA_INCIDENTS, old], doraRange(6).start).incidents.map((i) => i.iid)).toContain('3')
    const { user } = renderApp({
      override: (c) =>
        c.path === '/api/dora/incidents'
          ? { body: incidentsSince([...ALPHA_INCIDENTS, old], doraRange(c.months ?? 6).start) }
          : undefined,
    })
    await openPerformance(user)
    let zoom = await openZoom(user, 'timeToRestoreService')
    let section = await within(zoom).findByTestId('dora-incidents')
    await within(section).findByRole('heading', { name: S.doraIncidentsHeading(5) })
    const iids = () => within(section).getAllByTestId('dora-incident').map((r) => within(r).getByText(/^#\d+$/).textContent)
    expect(iids()).toEqual(['#11', '#9', '#7', '#12', '#3'])
    const last = within(section).getAllByTestId('dora-incident')[4]
    expect(last).toHaveTextContent('Opened 2025-06-01')
    expect(last).toHaveTextContent(S.doraStillOpen)

    await user.click(within(screen.getByTestId('dora-breadcrumb')).getByRole('button', { name: S.modePerformance }))
    zoom = await openZoom(user, 'changeFailureRate')
    section = await within(zoom).findByTestId('dora-incidents')
    await within(section).findByRole('heading', { name: S.doraIncidentsHeading(3) })
    expect(iids()).toEqual(['#12', '#11', '#9'])
  })

  it('PF37 an incident without severity has no severity pill; an unreadable timestamp omits its date', async () => {
    const odd: DoraIncident = {
      iid: '40',
      title: 'Unclassified outage',
      webUrl: `${GITLAB_URL}/${ALPHA}/web/-/issues/40`,
      severity: '',
      createdAt: '',
      closedAt: null,
      openSeconds: null,
    }
    const { user } = renderApp({
      override: (c) => (c.path === '/api/dora/incidents' ? { body: { incidents: [odd] } } : undefined),
    })
    await openPerformance(user)
    const zoom = await openZoom(user, 'timeToRestoreService')
    const row = await within(zoom).findByTestId('dora-incident')
    expect(row).toHaveTextContent('Unclassified outage')
    expect(row).toHaveTextContent(S.doraStillOpen)
    expect(row).not.toHaveTextContent('Opened')
    expect(row.querySelector('.dora-severity')).toBeNull()
  })

  it('PF38 a tile’s chart is hidden from assistive technology (the tile is named once); the zoom chart keeps its label', async () => {
    const { user } = renderApp()
    await openPerformance(user)
    await findTiles()
    for (const metric of ['deploymentFrequency', 'changeFailureRate'] as const) {
      const props = chartIn(tileOf(metric)).props
      expect(props['aria-hidden']).toBe(true)
      expect(props['aria-label']).toBeUndefined()
    }
    const zoom = await openZoom(user, 'leadTimeForChanges')
    expect(chartIn(within(zoom).getByTestId('dora-zoom-chart')).props['aria-label']).toBe('Lead time for changes')
  })
})
