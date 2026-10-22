// Amendment E — the team's Performance view (DORA metrics), in place of the review grid: back control, range
// toolbar, then the four tiles (level 1) or one metric's zoom (level 2). The range and the open zoom belong
// to the review screen (kept across a round trip through `Iterations`); every read here follows the view's
// own refresh generation.
import type { UseQueryResult } from '@tanstack/react-query'
import type { Dora, DoraMetricKey, DoraMonths, GroupTile } from '../api/types'
import { useConfig, useDora } from '../api/queries'
import { MetricTile } from '../components/dora/MetricTile'
import { MetricZoom } from '../components/dora/MetricZoom'
import { RegionError } from '../components/dora/parts'
import { DORA_METRICS } from '../domain/doraFormat'
import { S } from '../strings'

const DORA_RANGES: readonly DoraMonths[] = [3, 6, 12]

interface Props {
  group: GroupTile
  term: string
  entry: number
  /** The view's refresh generation (> 0 ⇒ `refresh=1`). */
  gen: number
  months: DoraMonths
  onMonths: (months: DoraMonths) => void
  /** The zoomed metric, or null for the tiles. */
  metric: DoraMetricKey | null
  onMetric: (metric: DoraMetricKey | null) => void
  onBack: () => void
}

export function Performance({ group, term, entry, gen, months, onMonths, metric, onMetric, onBack }: Props) {
  const dora = useDora(group.fullPath, months, entry, gen)
  const config = useConfig()
  const range = dora.data?.range

  return (
    <div className="content performance-view" data-testid="performance-view">
      <div className="dora-toolbar">
        <button type="button" className="link-button" onClick={onBack}>
          {S.backToGroups(term)}
        </button>
        <div className="dora-range-controls">
          <div className="toggle-group" role="group" aria-label={DORA_RANGES.map(S.doraRangeOption).join(' / ')}>
            {DORA_RANGES.map((m) => (
              <button key={m} type="button" aria-pressed={m === months} onClick={() => onMonths(m)}>
                {S.doraRangeOption(m)}
              </button>
            ))}
          </div>
          <span className="dora-range muted" data-testid="dora-range">
            {range ? S.dateRange(range.start, range.end) : ''}
          </span>
        </div>
      </div>
      {metric ? (
        <MetricZoom
          metric={metric}
          group={group.fullPath}
          term={term}
          months={months}
          entry={entry}
          gen={gen}
          dora={dora}
          gitlabUrl={config.data?.gitlabUrl ?? ''}
          onClose={() => onMetric(null)}
        />
      ) : (
        <Tiles dora={dora} term={term} onOpen={onMetric} />
      )}
    </div>
  )
}

/** Level 1, with the view's states (E.5): skeleton tiles, the failure, unavailable, no deployment. */
function Tiles({ dora, term, onOpen }: { dora: UseQueryResult<Dora>; term: string; onOpen: (m: DoraMetricKey) => void }) {
  if (dora.isPending) {
    return (
      <div className="dora-tiles" aria-busy="true">
        {DORA_METRICS.map((m) => (
          <div key={m} className="skeleton skeleton-card dora-tile-placeholder" data-testid="dora-tile-placeholder" />
        ))}
      </div>
    )
  }
  if (dora.isError) return <RegionError text={dora.error.message} />
  const data = dora.data
  if (!data.available) {
    return (
      <div className="empty-state centre-placeholder">
        <p>{S.doraUnavailable(term)}</p>
      </div>
    )
  }
  const quiet = data.summary.deployments === 0 && data.summary.incidents === 0
  return (
    <>
      {quiet && <p className="dora-note muted">{S.doraNoDeployment}</p>}
      <div className="dora-tiles">
        {DORA_METRICS.map((m) => (
          <MetricTile key={m} metric={m} dora={data} onOpen={() => onOpen(m)} />
        ))}
      </div>
    </>
  )
}
