// Amendment D: in the right column, under the annotations (burndown view), the open issues of the selected
// sprint whose GitLab status is a blocked one, each a card linking to GitLab. Its own read: a failure shows
// here, never in the chart.
import type { UseQueryResult } from '@tanstack/react-query'
import type { SprintBlocked } from '../api/types'
import { S } from '../strings'

export function BlockedIssues({ query }: { query: UseQueryResult<SprintBlocked> }) {
  const data = query.data
  return (
    <aside className="rail blocked-rail" data-testid="blocked-issues" aria-busy={query.isPending || undefined}>
      <h2 className="rail-heading">{S.blockedHeading(data?.blocked.length ?? 0)}</h2>
      {data && (
        <p className="blocked-count muted">
          <span data-tone={data.blocked.length > 0 ? 'poor' : undefined}>
            {S.blockedCount(data.blocked.length, data.openCount)}
          </span>
          {' · '}
          {S.blockedStatuses(data.statuses)}
        </p>
      )}
      {query.isPending && <div className="skeleton skeleton-rows" data-testid="blocked-loading" />}
      {query.isError && <p className="error-text">{query.error.message}</p>}
      {data && data.blocked.length === 0 && <p className="muted">{S.noBlocked}</p>}
      {data && data.blocked.length > 0 && (
        <ul className="blocked-list">
          {data.blocked.map((issue) => (
            <li key={issue.webUrl} className="blocked-item" data-testid="blocked-item">
              <a href={issue.webUrl} target="_blank" rel="noopener noreferrer" title={S.openInGitLab}>
                <span className="blocked-iid">#{issue.iid}</span>
                <span className="blocked-status">{issue.status}</span>
                <span className="blocked-title">{issue.title}</span>
              </a>
            </li>
          ))}
        </ul>
      )}
    </aside>
  )
}
