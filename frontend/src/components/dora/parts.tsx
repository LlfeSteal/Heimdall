// Amendment E — small pieces shared by the tiles, the zoom and the breakdown rows: a value with its level
// badge, a region's verbatim error and its skeleton rows (§14.3). States are data-* attributes; App.css maps
// them to tokens.
import type { DoraLevel, DoraMetricKey, DoraValue } from '../../api/types'
import { formatMetric, levelTone } from '../../domain/doraFormat'
import { S } from '../../strings'
import { WarningIcon } from '../Icons'

/** `Elite` / `High` / `Medium` / `Low`, in its tone (E.4). */
export function LevelBadge({ level }: { level: DoraLevel }) {
  return (
    <span className="dora-level" data-testid="dora-level" data-level={level} data-tone={levelTone(level)}>
      {S.doraLevel[level]}
    </span>
  )
}

/** The E.7 value, then its level badge — no badge when the level is null (`—`, E.5). */
export function DoraFigure({ metric, value }: { metric: DoraMetricKey; value: DoraValue }) {
  return (
    <span className="dora-figure">
      <span className="dora-value" data-testid="dora-value">
        {formatMetric(metric, value.value)}
      </span>
      {value.level && <LevelBadge level={value.level} />}
    </span>
  )
}

/** A failed read, its message verbatim, inside its own region. */
export function RegionError({ text }: { text: string }) {
  return (
    <div className="banner banner-compact" role="alert">
      <WarningIcon size={16} className="banner-icon" />
      <p className="error-text">{text}</p>
    </div>
  )
}

/** Skeleton rows while a region's read is in flight. */
export function SkeletonRows({ testId }: { testId: string }) {
  return (
    <div data-testid={testId} aria-busy="true">
      {[0, 1, 2].map((i) => (
        <div key={i} className="skeleton skeleton-row" />
      ))}
    </div>
  )
}
