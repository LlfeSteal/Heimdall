// Amendment D — blocked issues: the card under the burndown chart and the group list's badges.
import { screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Blocked, SprintBlocked } from '../api/types'
import { S } from '../strings'
import { errorReply } from '../test/fakeApi'
import { ALPHA, TEAM1, estate } from '../test/fixtures'
import { openCard, renderApp, resetTestEnvironment } from '../test/renderApp'

vi.mock('react-chartjs-2', () => import('../test/chartMock'))

afterEach(resetTestEnvironment)

const ALPHA_LIVE = 'gid://gitlab/Iteration/107' // Alpha's current sprint (iid 7)

const issue = (iid: string, title: string, status = 'Blocked') => ({
  iid,
  title,
  webUrl: `https://gitlab.example.com/issues/${iid}`,
  status,
})

const sprint: SprintBlocked = {
  statuses: ['Blocked'],
  openCount: 6,
  blocked: [issue('41', 'Checkout fails on expired cards'), issue('43', 'Waiting for the sandbox', 'blocked')],
}

const blocked: Blocked = {
  statuses: ['Blocked'],
  teams: [
    {
      fullPath: ALPHA,
      name: 'Alpha',
      sprints: ['Sprint 7'],
      openCount: 6,
      blocked: sprint.blocked,
      error: null,
    },
    {
      fullPath: TEAM1,
      name: 'Team 1',
      sprints: [],
      openCount: 0,
      blocked: [],
      error: null,
    },
  ],
  summary: { blocked: 2, teamsWithBlocked: 1, teamsTotal: 2 },
}

describe('Amendment D — blocked issues', () => {
  it('BL01 the burndown view lists the sprint’s blocked issues, each a link to GitLab', async () => {
    const { api, user } = renderApp({
      estate: { ...estate, sprintBlocked: { [ALPHA_LIVE]: sprint } },
    })
    await openCard(user, 'Alpha')
    const card = await screen.findByTestId('blocked-issues')
    expect(await within(card).findByText(S.blockedCount(2, 6))).toBeInTheDocument()
    const items = within(card).getAllByTestId('blocked-item')
    expect(items).toHaveLength(2)
    const link = within(items[0]).getByRole('link')
    expect(link).toHaveAttribute('href', 'https://gitlab.example.com/issues/41')
    expect(link).toHaveAttribute('target', '_blank')
    expect(link).toHaveTextContent('#41BlockedCheckout fails on expired cards')
    expect(within(items[1]).getByText('blocked')).toBeInTheDocument() // GitLab's spelling
    expect(api.count('/api/iterations/blocked', { group: ALPHA })).toBe(1)
    expect(api.calls.find((c) => c.path === '/api/iterations/blocked')?.iteration).toBe(ALPHA_LIVE)
  })

  it('BL06 the card sits in the right column, under the annotations, not in the centre', async () => {
    const { user } = renderApp({ estate: { ...estate, sprintBlocked: { [ALPHA_LIVE]: sprint } } })
    await openCard(user, 'Alpha')
    const card = await screen.findByTestId('blocked-issues')
    expect(within(card).getByRole('heading', { name: S.blockedHeading(2) })).toBeInTheDocument()
    const annotations = screen.getByTestId('annotations-rail')
    expect(annotations.compareDocumentPosition(card) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(annotations.parentElement).toBe(card.parentElement)
    expect(card.closest('main')).toBeNull()
  })

  it('BL02 nothing blocked says so; the burnup view has no card', async () => {
    const { user } = renderApp()
    await openCard(user, 'Alpha')
    const card = await screen.findByTestId('blocked-issues')
    expect(await within(card).findByText(S.noBlocked)).toBeInTheDocument()
    const chart = await screen.findByTestId('chart-card')
    await user.click(await within(chart).findByRole('button', { name: S.viewBurnup }))
    await waitFor(() => expect(screen.queryByTestId('blocked-issues')).toBeNull())
  })

  it('BL03 a failed read shows its message in the card, verbatim', async () => {
    const { user } = renderApp({
      override: (call) => (call.path === '/api/iterations/blocked' ? errorReply('GitLab says no') : undefined),
    })
    await openCard(user, 'Alpha')
    const card = await screen.findByTestId('blocked-issues')
    expect(await within(card).findByText('GitLab says no')).toBeInTheDocument()
    expect(screen.getByTestId('chart-card')).toBeInTheDocument()
  })

  it('BL04 the group list badges the teams whose sprint holds blocked issues', async () => {
    renderApp({ estate: { ...estate, blocked } })
    const badge = await screen.findByTestId('blocked-badge')
    expect(badge).toHaveTextContent(S.blockedBadge(2))
    expect(badge).toHaveAttribute('title', '#41 Checkout fails on expired cards\n#43 Waiting for the sandbox')
    const alpha = screen.getAllByTestId('group-card').find((c) => within(c).queryByText('Alpha'))!
    expect(within(alpha).getByTestId('blocked-badge')).toBe(badge)
    expect(screen.getAllByTestId('blocked-badge')).toHaveLength(1)
  })

  it('BL05 a failed badge read leaves the list as it is (fail open)', async () => {
    renderApp({
      override: (call) => (call.path === '/api/blocked' ? errorReply('nope') : undefined),
    })
    expect(await screen.findAllByTestId('group-card')).not.toHaveLength(0)
    expect(screen.queryByTestId('blocked-badge')).toBeNull()
    expect(screen.queryByText('nope')).toBeNull()
  })
})
