// Amendment E level 2 / E.6: the zoomed metric per sub-team (a card with tiles) and per project, best first.
// Its own read: loading and failure stay in this region, the zoom chart is unaffected.
import type { UseQueryResult } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import type { DoraBreakdown, DoraMetricKey, DoraMetrics } from '../../api/types'
import { sortBestFirst } from '../../domain/doraFormat'
import { S } from '../../strings'
import { DoraFigure, RegionError, SkeletonRows } from './parts'

interface Props {
  metric: DoraMetricKey
  term: string
  query: UseQueryResult<DoraBreakdown>
  /** The view's range start: a projects period that starts elsewhere is the range's last 180 days. */
  rangeStart: string
}

export function Breakdown({ metric, term, query, rangeStart }: Props) {
  const data = query.data
  return (
    <section className="dora-section" data-testid="dora-breakdown" aria-busy={query.isPending || undefined}>
      <h3 className="dora-section-heading">{S.doraBreakdown}</h3>
      {query.isPending && <SkeletonRows testId="dora-breakdown-loading" />}
      {query.isError && <RegionError text={query.error.message} />}
      {data && data.subteams.length > 0 && (
        <div className="dora-table" data-testid="dora-subteams">
          <div className="dora-table-head">
            <h4 className="rail-heading">{S.doraSubteams(term)}</h4>
          </div>
          <ul className="dora-rows">
            {sortBestFirst(data.subteams, metric).map((team) => (
              <Row key={team.fullPath} name={team.name} metric={metric} metrics={team.metrics} error={team.error} />
            ))}
          </ul>
        </div>
      )}
      {data && (
        <div className="dora-table" data-testid="dora-projects">
          <div className="dora-table-head">
            <h4 className="rail-heading">{S.doraProjects}</h4>
            <span className="dora-period muted" data-testid="dora-projects-period">
              {data.period.start !== rangeStart ? S.doraLast180 : S.dateRange(data.period.start, data.period.end)}
            </span>
          </div>
          {data.projects.length === 0 ? (
            <p className="muted dora-empty">{S.doraNoProject}</p>
          ) : (
            <ul className="dora-rows">
              {sortBestFirst(data.projects, metric).map((project) => (
                <Row
                  key={project.fullPath}
                  name={
                    <a href={project.webUrl} target="_blank" rel="noopener noreferrer">
                      {project.name}
                    </a>
                  }
                  metric={metric}
                  metrics={project.metrics}
                  error={null}
                />
              ))}
            </ul>
          )}
        </div>
      )}
    </section>
  )
}

interface RowProps {
  name: ReactNode
  metric: DoraMetricKey
  metrics: DoraMetrics | null
  /** A sub-team whose read failed (fail open, E.6): its message instead of the value. */
  error: string | null
}

function Row({ name, metric, metrics, error }: RowProps) {
  return (
    <li className="dora-row" data-testid="dora-row">
      <span className="dora-row-name" data-testid="dora-row-name">
        {name}
      </span>
      {error !== null ? (
        <span className="dora-row-error error-text">{error}</span>
      ) : (
        <DoraFigure metric={metric} value={metrics?.[metric] ?? { value: null, level: null }} />
      )}
    </li>
  )
}
