// Amendment E level 2: one metric's zoom — breadcrumb, summary, the weekly / monthly chart, `Open in GitLab`,
// then the breakdown and (time to restore service, change failure rate) the incidents. Breakdown and incidents
// are read only while the zoom is open; each region shows its own loading and failure.
import type { UseQueryResult } from '@tanstack/react-query'
import { useState } from 'react'
import type { Dora, DoraMetricKey, DoraMonths } from '../../api/types'
import { useDoraBreakdown, useDoraIncidents } from '../../api/queries'
import { todayUtc } from '../../domain/dates'
import { doraRangeStart, gitlabDashboardUrl } from '../../domain/doraFormat'
import { S } from '../../strings'
import { Breakdown } from './Breakdown'
import { DoraChart, type Granularity } from './DoraChart'
import { IncidentList } from './IncidentList'
import { DoraFigure, RegionError } from './parts'

interface Props {
  metric: DoraMetricKey
  group: string
  term: string
  months: DoraMonths
  entry: number
  /** The Performance view's refresh generation. */
  gen: number
  dora: UseQueryResult<Dora>
  gitlabUrl: string
  onClose: () => void
}

const withIncidents = (metric: DoraMetricKey) => metric === 'timeToRestoreService' || metric === 'changeFailureRate'

export function MetricZoom({ metric, group, term, months, entry, gen, dora, gitlabUrl, onClose }: Props) {
  const [granularity, setGranularity] = useState<Granularity>('week')
  const breakdown = useDoraBreakdown(group, months, entry, gen, true)
  const incidents = useDoraIncidents(group, months, entry, gen, withIncidents(metric))
  // The range of /api/dora; while it is (re-)read, the same E.2 range computed here.
  const rangeStart = dora.data?.range.start ?? doraRangeStart(months, todayUtc())
  const dashboards = gitlabDashboardUrl(gitlabUrl, group)
  const name = S.doraMetric[metric]

  return (
    <section className="dora-zoom" data-testid="dora-zoom" data-metric={metric}>
      <div className="dora-breadcrumb" data-testid="dora-breadcrumb">
        <button type="button" className="link-button" onClick={onClose}>
          {S.modePerformance}
        </button>
        <span className="dora-breadcrumb-separator" aria-hidden="true">
          {S.doraBreadcrumbSeparator}
        </span>
        <h2 className="dora-breadcrumb-current">{name}</h2>
      </div>

      <div className="chart-card dora-zoom-card">
        <div className="dora-zoom-head">
          <div className="dora-zoom-summary" data-testid="dora-zoom-summary">
            {dora.data?.available && <DoraFigure metric={metric} value={dora.data.summary[metric]} />}
          </div>
          <div className="toggle-group" role="group" aria-label={`${S.doraWeekly} / ${S.doraMonthly}`}>
            <button type="button" aria-pressed={granularity === 'week'} onClick={() => setGranularity('week')}>
              {S.doraWeekly}
            </button>
            <button type="button" aria-pressed={granularity === 'month'} onClick={() => setGranularity('month')}>
              {S.doraMonthly}
            </button>
          </div>
          {dashboards && (
            <a className="dora-gitlab-link" href={dashboards} target="_blank" rel="noopener noreferrer">
              {S.openInGitLab}
            </a>
          )}
        </div>
        <div className="dora-zoom-chart" data-testid="dora-zoom-chart">
          {dora.isPending ? (
            <div className="skeleton skeleton-chart" aria-busy="true" />
          ) : dora.isError ? (
            <RegionError text={dora.error.message} />
          ) : !dora.data.available ? (
            <p className="muted">{S.doraUnavailable(term)}</p>
          ) : (
            <div className="chart-canvas dora-zoom-canvas">
              <DoraChart
                metric={metric}
                buckets={granularity === 'week' ? dora.data.weekly : dora.data.monthly}
                granularity={granularity}
                zoom
              />
            </div>
          )}
        </div>
      </div>

      <div className="dora-zoom-details">
        <Breakdown metric={metric} term={term} query={breakdown} rangeStart={rangeStart} />
        {withIncidents(metric) && <IncidentList metric={metric} query={incidents} rangeStart={rangeStart} />}
      </div>
    </section>
  )
}
