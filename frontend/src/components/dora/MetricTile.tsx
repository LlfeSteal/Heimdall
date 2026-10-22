// Amendment E level 1: one metric's tile — name, summary value and level, the change line, the monthly chart.
// The whole tile is one control that opens the metric's zoom.
import type { Dora, DoraMetricKey } from '../../api/types'
import { changeMonths, changeTone, formatChange } from '../../domain/doraFormat'
import { S } from '../../strings'
import { DoraChart } from './DoraChart'
import { DoraFigure } from './parts'

interface Props {
  metric: DoraMetricKey
  dora: Dora
  onOpen: () => void
}

export function MetricTile({ metric, dora, onOpen }: Props) {
  const change = dora.change[metric]
  const months = changeMonths(dora.monthly)
  return (
    <button type="button" className="dora-tile" data-testid="dora-tile" data-metric={metric} onClick={onOpen}>
      <span className="dora-tile-name">{S.doraMetric[metric]}</span>
      <DoraFigure metric={metric} value={dora.summary[metric]} />
      {/* None when the change is null; the tone follows the whole percent shown (E.4). */}
      {change !== null && months && (
        <span className="dora-change" data-testid="dora-change" data-tone={changeTone(metric, change)}>
          {formatChange(change, months.last, months.previous)}
        </span>
      )}
      <span className="dora-tile-chart">
        {/* Decorative here: the tile's name already labels the button. */}
        <DoraChart metric={metric} buckets={dora.monthly} granularity="month" decorative />
      </span>
    </button>
  )
}
