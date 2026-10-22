// Amendment E level 2 / E.6: the incidents behind time to restore service (closed in the range, then still
// open) or change failure rate (created in the range), each a card linking to GitLab. Its own read.
import type { UseQueryResult } from '@tanstack/react-query'
import type { DoraIncident, DoraIncidents, DoraMetricKey } from '../../api/types'
import { formatDuration, formatSeverity, incidentsFor, isoDay } from '../../domain/doraFormat'
import { S } from '../../strings'
import { RegionError, SkeletonRows } from './parts'

interface Props {
  metric: DoraMetricKey
  query: UseQueryResult<DoraIncidents>
  rangeStart: string
}

export function IncidentList({ metric, query, rangeStart }: Props) {
  const rows = query.data ? incidentsFor(metric, query.data.incidents, rangeStart) : []
  return (
    <section className="dora-section" data-testid="dora-incidents" aria-busy={query.isPending || undefined}>
      {/* The count only once the read has answered: no `(0)` while loading or after a failure. */}
      <h3 className="dora-section-heading">{query.data ? S.doraIncidentsHeading(rows.length) : S.doraIncidents}</h3>
      {query.isPending && <SkeletonRows testId="dora-incidents-loading" />}
      {query.isError && <RegionError text={query.error.message} />}
      {query.data && rows.length === 0 && <p className="muted dora-empty">{S.doraNoIncident}</p>}
      {rows.length > 0 && (
        <ul className="dora-incident-list">
          {rows.map((incident) => (
            <Incident key={incident.webUrl} incident={incident} />
          ))}
        </ul>
      )}
    </section>
  )
}

function Incident({ incident }: { incident: DoraIncident }) {
  const { closedAt, openSeconds } = incident
  const opened = isoDay(incident.createdAt)
  const closed = closedAt === null ? '' : isoDay(closedAt)
  const duration = openSeconds === null ? S.doraNoValue : formatDuration(openSeconds)
  return (
    <li className="dora-incident" data-testid="dora-incident" data-open={closedAt === null || undefined}>
      <a href={incident.webUrl} target="_blank" rel="noopener noreferrer" title={S.openInGitLab}>
        <span className="dora-incident-iid">#{incident.iid}</span>{' '}
        {incident.severity && (
          <span className="dora-severity" data-severity={incident.severity.toLowerCase()}>
            {formatSeverity(incident.severity)}
          </span>
        )}{' '}
        <span className="dora-incident-title">{incident.title}</span>{' '}
        <span className="dora-incident-dates">
          {/* A timestamp that is not a date omits its date (isoDay gives ''). */}
          {opened && <span>{S.doraOpened(opened)}</span>}{' '}
          {closedAt === null ? <span>{S.doraStillOpen}</span> : closed && <span>{S.doraClosed(closed, duration)}</span>}
        </span>
      </a>
    </li>
  )
}
