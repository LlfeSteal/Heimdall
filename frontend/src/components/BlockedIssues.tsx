// Amendment D: under the burndown chart, the open issues of the selected sprint whose GitLab status is a
// blocked one, each a link to GitLab. Its own read: a failure shows here, never in the chart.
import type { UseQueryResult } from "@tanstack/react-query";
import type { SprintBlocked } from "../api/types";
import { S } from "../strings";

export function BlockedIssues({
  query,
}: {
  query: UseQueryResult<SprintBlocked>;
}) {
  const data = query.data;
  return (
    <section
      className="chart-card blocked-card"
      data-testid="blocked-issues"
      aria-busy={query.isPending || undefined}
    >
      <div className="blocked-head">
        <h3>{S.blockedHeading}</h3>
        {data && (
          <span
            className="blocked-count"
            data-tone={data.blocked.length > 0 ? "poor" : undefined}
          >
            {S.blockedCount(data.blocked.length, data.openCount)}
          </span>
        )}
        {data && (
          <span className="muted blocked-statuses">
            {S.blockedStatuses(data.statuses)}
          </span>
        )}
      </div>
      {query.isPending && (
        <div className="skeleton skeleton-rows" data-testid="blocked-loading" />
      )}
      {query.isError && <p className="error-text">{query.error.message}</p>}
      {data && data.blocked.length === 0 && (
        <p className="muted">{S.noBlocked}</p>
      )}
      {data && data.blocked.length > 0 && (
        <ul className="blocked-list">
          {data.blocked.map((issue) => (
            <li
              key={issue.webUrl}
              className="blocked-item"
              data-testid="blocked-item"
            >
              <a
                href={issue.webUrl}
                target="_blank"
                rel="noopener noreferrer"
                title={S.openInGitLab}
              >
                <span className="blocked-iid">#{issue.iid}</span>
                <span className="blocked-title">{issue.title}</span>
              </a>
              <span className="blocked-status">{issue.status}</span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
