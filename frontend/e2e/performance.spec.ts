// Performance view — a team's DORA metrics over time, against the mock backend (SPEC Amendment E).
import { ALPHA, expect, gotoGroupList, openCard, openTile, shot, test } from './helpers'

const METRICS = ['Deployment frequency', 'Lead time for changes', 'Time to restore service', 'Change failure rate']

/** Every canvas of the view painted something (a blank canvas has a single colour). */
async function canvasesPainted(page: import('@playwright/test').Page) {
  return page.evaluate(() =>
    [...document.querySelectorAll('canvas')].map((c) => {
      const ctx = c.getContext('2d')!
      const { data } = ctx.getImageData(0, 0, c.width, c.height)
      const colours = new Set<number>()
      for (let i = 0; i < data.length; i += 16) colours.add((data[i] << 24) | (data[i + 1] << 16) | (data[i + 2] << 8) | data[i + 3])
      return colours.size
    }),
  )
}

async function openPerformance(page: import('@playwright/test').Page) {
  await page.getByTestId('review-header').getByRole('button', { name: 'Performance' }).click()
  await expect(page.getByTestId('performance-view')).toBeVisible()
}

test.describe('E-P performance', () => {
  test('E-P1 a card shows four painted tiles over 6 months, with levels and the range', async ({ page, request }) => {
    const res = await request.get(`http://localhost:8080/api/dora?group=${encodeURIComponent(ALPHA)}&months=6`)
    expect(res.ok()).toBeTruthy()
    const dora = await res.json()

    await gotoGroupList(page)
    await openCard(page, 'alpha')
    await expect(page.getByTestId('review-header').getByRole('button', { name: 'Iterations' })).toHaveAttribute('aria-pressed', 'true')
    await openPerformance(page)

    const view = page.getByTestId('performance-view')
    await expect(view.getByRole('button', { name: '← Back to Teams' })).toBeVisible()
    await expect(page.getByTestId('iteration-rail')).toHaveCount(0)
    await expect(view.getByTestId('dora-range').getByRole('button', { name: '6 months' })).toHaveAttribute('aria-pressed', 'true')
    await expect(view).toContainText(`${dora.range.start} → ${dora.range.end}`)

    const tiles = view.getByTestId('dora-tile')
    await expect(tiles).toHaveCount(4)
    for (const [i, name] of METRICS.entries()) await expect(tiles.nth(i)).toContainText(name)
    await expect(view.getByTestId('dora-level')).toHaveCount(4)

    await expect(page.locator('canvas')).toHaveCount(4)
    for (const colours of await canvasesPainted(page)) expect(colours).toBeGreaterThan(5)
    await shot(page, 'performance-tiles')
  })

  test('E-P2 a zoom shows the weekly chart, the breakdown and the incidents, and returns to the tiles', async ({ page }) => {
    await gotoGroupList(page)
    await openCard(page, 'alpha')
    await openPerformance(page)
    await page.getByTestId('performance-view').getByRole('button', { name: '12 months' }).click()

    await page.getByTestId('dora-tile').nth(2).click()
    const zoom = page.getByTestId('dora-zoom')
    await expect(zoom).toHaveAttribute('data-metric', 'timeToRestoreService')
    await expect(zoom.getByTestId('dora-breadcrumb')).toContainText('Time to restore service')
    await expect(zoom.getByRole('button', { name: 'Weekly' })).toHaveAttribute('aria-pressed', 'true')
    await expect(page.locator('canvas')).toHaveCount(1)
    expect((await canvasesPainted(page))[0]).toBeGreaterThan(5)

    const breakdown = zoom.getByTestId('dora-breakdown')
    await expect(breakdown.getByTestId('dora-subteams')).toBeVisible()
    await expect(breakdown.getByTestId('dora-projects-period')).toHaveText('Last 180 days')
    await expect(breakdown.getByTestId('dora-projects').getByTestId('dora-row').first()).toBeVisible()

    const incidents = zoom.getByTestId('dora-incidents')
    await expect(incidents.getByTestId('dora-incident').first()).toBeVisible()
    await expect(incidents).toContainText('Still open')
    // Mock mode has no GITLAB_URL: no dashboard link.
    await expect(zoom.getByRole('link', { name: 'Open in GitLab' })).toHaveCount(0)
    await shot(page, 'performance-zoom')

    await zoom.getByTestId('dora-breadcrumb').getByRole('button', { name: 'Performance' }).click()
    await expect(page.getByTestId('dora-tile')).toHaveCount(4)
    await expect(page.getByRole('button', { name: '12 months' })).toHaveAttribute('aria-pressed', 'true')
  })

  test('E-P3 a tile has no sub-teams; an unavailable team says why', async ({ page }) => {
    await gotoGroupList(page)
    await openTile(page, 'team-1')
    await openPerformance(page)
    await page.getByTestId('dora-tile').first().click()
    await expect(page.getByTestId('dora-breakdown').getByTestId('dora-projects')).toBeVisible()
    await expect(page.getByTestId('dora-subteams')).toHaveCount(0)

    await page.getByTestId('performance-view').getByRole('button', { name: '← Back to Teams' }).click()
    await openCard(page, 'beta')
    await openPerformance(page)
    await expect(page.getByTestId('performance-view')).toContainText(
      'DORA metrics are not available for this Team (GitLab Ultimate and the Reporter role are required).',
    )
    await expect(page.getByTestId('dora-tile')).toHaveCount(0)
  })

  test('E-P4 dark appearance and narrow widths keep the tiles readable', async ({ page }) => {
    await gotoGroupList(page)
    await openCard(page, 'alpha')
    await openPerformance(page)
    await page.evaluate(() => document.documentElement.setAttribute('data-theme', 'dark'))
    await shot(page, 'performance-tiles-dark')

    const columns = async () =>
      page.getByTestId('dora-tile').evaluateAll((els) => new Set(els.map((e) => Math.round(e.getBoundingClientRect().left))).size)
    expect(await columns()).toBe(4)
    await page.setViewportSize({ width: 1000, height: 1000 })
    await expect.poll(columns).toBe(2)
    await page.setViewportSize({ width: 600, height: 1000 })
    await expect.poll(columns).toBe(1)
    await shot(page, 'performance-tiles-narrow')
  })
})
