# Conformance checklist — Performance view (DORA), frontend (Amendment E)

Scope: SPEC Amendment E — E.4 (levels, tones, direction), E.5 (screen, states, wording), E.6 (what the
breakdown / incidents mean on screen), E.7 (formats), E.8 (JSON contract, `gitlabUrl`) — plus
"Implementation notes" (STYLEGUIDE.md precedence, `data-*` states mapped to tokens, no colour in code) and
§13 / §14.2 / §14.3 (verbatim errors, per-region states, what `Refresh` re-reads). SPEC wins over the plan.

Tags: **[M]** SPEC MUST / literal · **[A]** analyst decision (see "Ambiguities resolved") · **[V]** visual,
checked by the checker / e2e (not in jsdom). Test IDs: the first token of each test name.

| File | IDs |
|---|---|
| `frontend/src/domain/doraFormat.test.ts` | DF01–DF16 |
| `frontend/src/screens/Performance.test.tsx` | PF00–PF33 |

Run: `cd frontend && npx vitest run src/domain/doraFormat.test.ts src/screens/Performance.test.tsx`, then the
whole suite (`npx vitest run`, 441 existing tests must stay green) and `npx tsc -b --noEmit`, `npm run lint`.

Test-only helpers (never import from production code): `src/test/fixtures.ts` (DORA estate, `doraRange`,
`doraPeriod`, `doraMetrics`, `ALPHA_PROJECTS`, `ALPHA_INCIDENTS`, `GITLAB_URL`), `src/test/fakeApi.ts`
(serves `/api/dora`, `/api/dora/breakdown`, `/api/dora/incidents`, `/api/dora/teams`; `ApiCall.months`;
`count(path, { months })`), `src/test/chartMock.tsx` (now also mocks `Bar` and `Chart`; `chartIn(region)`,
`isBarChart`, `tooltipTextIn`, `annotationsOf`).

---

## Checklist

### Contract (E.8)

1. [M] `src/api/types.ts` mirrors E.8 exactly (names below, §B.2); `AppConfig.gitlabUrl: string`. — tsc
2. [M] `src/api/client.ts`: `getDora`, `getDoraBreakdown`, `getDoraIncidents` call `/api/dora`,
   `/api/dora/breakdown`, `/api/dora/incidents` with `group`, **`months` always sent (also 6)**, and
   `refresh=1` only when asked. — PF05, PF06, PF25–PF27
3. [M] `src/api/queries.ts`: `useDora`, `useDoraBreakdown`, `useDoraIncidents`; key holds group, months,
   entry and the refresh generation (like `useSprintBlocked`). — PF05, PF06, PF25–PF27
4. [A] The UI never reads `/api/dora/teams`. — PF25

### The switch (E.5)

5. [M] The team screen header carries a segmented switch `Iterations` / `Performance` (buttons with
   `aria-pressed`), `Iterations` selected on entry. — PF01
6. [A] `/api/dora` is not read while `Iterations` is shown. — PF01
7. [M] `Performance` replaces the iteration rail, the chart card and the right column (annotations, blocked
   issues); no score panel (neither header nor card). The header (title, group, `Refresh`, switch,
   appearance) stays. — PF02
8. [M] A `← Back to {{GROUP_TERM}}s` control heads the content (exactly one back control on screen) and
   returns to the group list. — PF03
9. [A] The mode is local state of the screen keyed by `entry`: re-entering a group starts on `Iterations`;
   going back to `Iterations` keeps the chosen iteration. — PF03, PF04

### Toolbar (E.2, E.5)

10. [M] A segmented range switch `3 months` / `6 months` / `12 months`, `6 months` selected; the range
    `{start} → {end}` (ISO dates from `/api/dora` `range`, §13 via `S.dateRange`). — PF05
11. [M] Changing the range re-reads `/api/dora` with `months=` (no `refresh`), and shows the new range and
    values. — PF06
12. [A] The toolbar stays visible in the zoom; changing the range there keeps the zoom open and re-reads its
    breakdown (and incidents) at the new range. — PF15

### Level 1 — tiles (E.4, E.5, E.7)

13. [M] Four tiles in this order: `Deployment frequency`, `Lead time for changes`, `Time to restore
    service`, `Change failure rate`. Each tile is one control (a `<button>` or `role="button"`). — PF07
14. [M] Each tile shows the summary value (E.7), then the level badge `Elite` / `High` / `Medium` / `Low`
    with `data-level` and `data-tone` (Elite/High → `good`, Medium → `caution`, Low → `poor`). — PF07, DF07
15. [M] The change line `{+n} % ({Mon} vs {Mon})` (whole percent, signed) with `data-tone` = `good` (better),
    `poor` (worse), `neutral` (0 %), by E.4 direction; none when the change is null. — PF07, PF08, DF09–DF11
16. [M] A monthly chart per tile: columns for deployment frequency, a line with dots for the three others;
    labels `Sep 2025` …; data = the monthly bucket values in GitLab units. — PF09
17. [M] Level thresholds drawn as faint horizontal bands (chartjs-plugin-annotation `box` entries whose
    edges sit on the E.4 bounds). — PF10, DF08
18. [M] Tooltip: the month and the formatted value; deployment frequency also `{n} deployments`; change
    failure rate also `{incidents} incidents / {deployments} deployments`; the month-to-date bucket says
    `month to date`. — PF11, DF15
19. [M][V] The month-to-date bucket is drawn lighter (token tint), bands faint, in light and dark.
20. [M] `BarController` / `BarElement` registered in `chartSetup.ts`. — PF09

### Level 2 — zoom (E.5)

21. [M] A tile opens its zoom, which replaces the tiles: breadcrumb `Performance › {Metric}`; the summary
    value and level as on the tile. — PF12
22. [M] The breadcrumb's first part returns to the tiles; the range is kept (no re-read at another
    range). — PF14
23. [M] Granularity switch `Weekly` / `Monthly`, `Weekly` selected; the chart at that granularity (same
    drawing as the tile, with axis titles: x `Week` / `Month`, y the metric name); week labels `Sep 1`
    (bucket start). Switching granularity issues no request. — PF13, DF04
24. [M] `Open in GitLab` → `{GITLAB_URL}/groups/{fullPath}/-/analytics/dashboards`, new tab, `rel` with
    `noopener`. — PF16, DF14
25. [A] No `Open in GitLab` link when `gitlabUrl` is `""` (mock mode). — PF33, DF14

### Breakdown (E.5, E.6)

26. [M] A `Breakdown` heading; a `Sub-{{GROUP_TERM}}s` table when the group is a card with tiles, then
    `Projects`; each row: name, the zoomed metric's value (E.7), its level badge. — PF17
27. [M] Rows sorted best first (E.4 direction), rows without a value last, then by name. — PF17, PF18, DF12
28. [M] Project names link to GitLab (`webUrl`, new tab); sub-team names are plain text. — PF17
29. [M] A row without a value shows `—` and no badge. — PF17, DF05
30. [M] Projects subtitle: `Last 180 days` when the read covers less than the range
    (`period.start !== range.start` — 6 and 12 months), else `{start} → {end}` of `period`. — PF19
31. [M] No sub-team table for a tile or a card without tiles. — PF20
32. [M] Breakdown with no row: `No project with DORA data in this period.` — PF20
33. [M] A sub-team whose read failed shows its `error` in its row (fail open), sorted last. — PF21

### Incidents (E.5, E.6)

34. [M] `Time to restore service` zoom: `Incidents ({n})` = the incidents closed in the range (newest first),
    then those still open. — PF22, DF13
35. [M] `Change failure rate` zoom: the incidents created in the range, newest first. — PF23, DF13
36. [M] Each incident is a row linking to GitLab (new tab): `#iid` (own element), the severity, the title
    (wrapped), `Opened {date}`, then `Closed {date} · open {duration}` or `Still open`. — PF22
37. [A] Severity: GitLab's enum capitalised (`CRITICAL` → `Critical`). — PF22, DF16
38. [M] Empty: `No incident in this period.` (heading `Incidents (0)` kept). — PF24
39. [A] No incident list, and no incidents read, for `Deployment frequency` / `Lead time for changes`. — PF24

### Reads and Refresh (E.1, E.5, §14.2)

40. [M] Breakdown and incidents are read only when a zoom opens (incidents: TTRS / CFR zooms only). — PF25
41. [M] Header `Refresh` in `Performance` re-reads the view's DORA reads with `refresh=1`: `/api/dora`, plus
    the open zoom's breakdown and incidents — and nothing else (no reports, iterations, groups, sprint
    blocked issues). — PF26, PF27

### States (E.5, §14.3) — each region on its own

42. [M] Loading `/api/dora`: four skeleton tiles. — PF28
43. [M] Failure: the error text verbatim, in the view; no tiles. — PF29
44. [M] `available: false`: *DORA metrics are not available for this {{GROUP_TERM}} (GitLab Ultimate and the
    Reporter role are required).*; no tiles. — PF29
45. [M] No deployment in the range (`deployments = 0` and `incidents = 0`): *No production deployment in this
    period.*, tiles still shown. — PF30
46. [M] Breakdown: skeleton rows while loading, its failure verbatim in its region; the zoom chart
    unaffected. — PF31
47. [M] Incidents: skeleton rows while loading, failure verbatim in its region; breakdown unaffected. — PF32

### Formats (E.7) — `src/domain/doraFormat.ts`

48. [M] Frequency `{v}/day` (v ≥ 1), `{v×7}/week` (v×7 ≥ 1), else `{v×30}/month`, one decimal; `0/day` for 0.
    — DF01
49. [M] Duration: whole `min` under an hour, one-decimal `h` under a day, else one-decimal `d`. — DF02
50. [M] Change failure rate: percent, one decimal, `8.3 %`. — DF03
51. [M] Month `Sep 2026`, week `Sep 14`. — DF04

### Visual (Implementation notes, STYLEGUIDE.md) — [V]

52. [V] States are `data-*` attributes (`data-level`, `data-tone` incl. `neutral`, `data-partial` if used,
    `aria-pressed`) mapped to tokens in `App.css`; no colour literal in components; the canvas reads tokens
    via `useChartTheme()` (new `ChartTheme` keys for the bands / tones). Light and dark.
53. [V] Tiles four in a row; two by two below 1100 px; one per row below 700 px.
54. [V] Segmented controls use the existing `.toggle-group`; skeletons use `.skeleton`; links open new tabs.
55. [M] Every literal comes from `src/strings.ts` (`S`); code style single quotes, no semicolons.

---

## Builder brief

### B.1 Files

| File | Change |
|---|---|
| `src/api/types.ts` | DORA types (B.2), `AppConfig.gitlabUrl` |
| `src/api/client.ts` | `getDora(group, months, refresh)`, `getDoraBreakdown(…)`, `getDoraIncidents(…)` (optional `getDoraTeams(months, refresh)`) |
| `src/api/queries.ts` | `useDora`, `useDoraBreakdown`, `useDoraIncidents` |
| `src/screens/IterationReview.tsx` | header switch `Iterations` / `Performance` (local state); in `Performance` render `<Performance …/>` instead of the `review-grid`; the screen's own refresh generation for the DORA reads (Refresh must not re-read reports / sprint blocked in this mode) |
| `src/screens/Performance.tsx` (new) | `export function Performance(props)`: back control, toolbar, tiles ⇄ zoom, states |
| `src/components/dora/MetricTile.tsx` | one tile (button) |
| `src/components/dora/DoraChart.tsx` | monthly / weekly chart (Bar for frequency, Line otherwise), bands, tooltip |
| `src/components/dora/MetricZoom.tsx` | breadcrumb, summary, granularity, chart, breakdown, incidents, Open in GitLab |
| `src/components/dora/Breakdown.tsx` | `Breakdown` heading, `Sub-{term}s` and `Projects` tables |
| `src/components/dora/IncidentList.tsx` | `Incidents (n)` |
| `src/domain/doraFormat.ts` (new) | formats, tones, sort, incident split, URL (B.3) |
| `src/components/chartSetup.ts` | register `BarController`, `BarElement`; add `ChartTheme` keys for bands / tones (e.g. `good`, `caution`, `poor` from `--on-track` / `--at-risk` / `--late`) |
| `src/strings.ts` | the keys of B.4 |
| `src/App.css` | `data-*` → tokens, tile grid (4 → 2 < 1100 px → 1 < 700 px), light and dark |

`Performance` reads the config through `useConfig()` (cached forever) for `gitlabUrl`. Charts MUST come from
`react-chartjs-2` (`<Line>`, `<Bar>` or `<Chart type=…>` — all three are mocked in jsdom).

### B.2 Types (`src/api/types.ts`) — exact names

```ts
export interface AppConfig { groupTerm: string; rootGroup: string; gitlabUrl: string }

export type DoraMonths = 3 | 6 | 12
export type DoraLevel = 'elite' | 'high' | 'medium' | 'low'
export type DoraMetricKey = 'deploymentFrequency' | 'leadTimeForChanges' | 'timeToRestoreService' | 'changeFailureRate'
export interface DoraValue { value: number | null; level: DoraLevel | null }
export interface DoraMetrics {
  deploymentFrequency: DoraValue; leadTimeForChanges: DoraValue
  timeToRestoreService: DoraValue; changeFailureRate: DoraValue
}
export interface DoraSummary extends DoraMetrics { deployments: number; incidents: number }
/** Percent | null per metric (newest complete month vs the one before). */
export type DoraChange = Record<DoraMetricKey, number | null>
export interface DoraRange { start: string; end: string }
export interface DoraBucket {
  start: string; end: string; partial: boolean; deployments: number; incidents: number
  deploymentFrequency: number | null; leadTimeForChanges: number | null
  timeToRestoreService: number | null; changeFailureRate: number | null
}
export interface Dora {
  available: boolean; tiers: string[]; range: DoraRange; summary: DoraSummary
  change: DoraChange; monthly: DoraBucket[]; weekly: DoraBucket[]
}
export interface DoraSubteam { fullPath: string; name: string; metrics: DoraMetrics | null; error: string | null }
export interface DoraProject { fullPath: string; name: string; webUrl: string; metrics: DoraMetrics }
export interface DoraBreakdown { period: DoraRange; subteams: DoraSubteam[]; projects: DoraProject[] }
export interface DoraIncident {
  iid: string; title: string; webUrl: string; severity: string
  createdAt: string; closedAt: string | null; openSeconds: number | null
}
export interface DoraIncidents { incidents: DoraIncident[] }
export interface TeamDora { fullPath: string; name: string; available: boolean; summary: DoraMetrics | null; error: string | null }
export interface DoraTeams { range: DoraRange; tiers: string[]; teams: TeamDora[] }
```

Units are GitLab's: frequency per day, durations in seconds, failure rate a fraction; `createdAt` /
`closedAt` ISO timestamps; `severity` GitLab's `IssuableSeverity` (`UNKNOWN`, `LOW`, `MEDIUM`, `HIGH`,
`CRITICAL`).

### B.3 Client, hooks, domain — exact names

```ts
// client.ts
getDora(group: string, months: DoraMonths, refresh: boolean): Promise<Dora>
getDoraBreakdown(group: string, months: DoraMonths, refresh: boolean): Promise<DoraBreakdown>
getDoraIncidents(group: string, months: DoraMonths, refresh: boolean): Promise<DoraIncidents>

// queries.ts — keys ['dora' | 'dora-breakdown' | 'dora-incidents', group, months, entry, gen]; gen > 0 ⇒ refresh=1
useDora(group: string, months: DoraMonths, entry: number, gen: number)
useDoraBreakdown(group: string, months: DoraMonths, entry: number, gen: number, enabled: boolean)
useDoraIncidents(group: string, months: DoraMonths, entry: number, gen: number, enabled: boolean)

// domain/doraFormat.ts
export const DORA_METRICS: readonly DoraMetricKey[]        // tile order
export const DORA_THRESHOLDS: Record<DoraMetricKey, [elite: number, high: number, medium: number]>
  // [1, 1/7, 1/30] · [86400, 604800, 2592000] · [3600, 86400, 604800] · [0.05, 0.1, 0.15]
export function formatFrequency(perDay: number): string    // '2.3/day' '1.5/week' '4.2/month' '0/day'
export function formatDuration(seconds: number): string    // '42 min' '3.5 h' '2.1 d'
export function formatFailureRate(fraction: number): string // '8.3 %'
export function formatMetric(metric: DoraMetricKey, value: number | null): string // null ⇒ S.doraNoValue
export function formatMonth(date: string): string          // 'Sep 2026'
export function formatWeek(date: string): string           // 'Sep 14'
export function formatSeverity(severity: string): string   // 'CRITICAL' ⇒ 'Critical'
export function levelTone(level: DoraLevel): Tone          // Tone from domain/colorScale
export type ChangeTone = Tone | 'neutral'                  // ('good' | 'poor' | 'neutral' are produced)
export function changeDirection(metric: DoraMetricKey, percent: number): 'better' | 'worse' | 'neutral'
export function changeTone(metric: DoraMetricKey, percent: number): ChangeTone
export function formatChange(percent: number, last: string, previous: string): string // '+12 % (Sep vs Aug)'
export function changeMonths(monthly: readonly DoraBucket[]): { last: string; previous: string } | null
export function sortBestFirst<T extends { name: string; metrics: DoraMetrics | null }>(rows: readonly T[], metric: DoraMetricKey): T[]
export function incidentsFor(metric: DoraMetricKey, incidents: readonly DoraIncident[], rangeStart: string): DoraIncident[]
export function isoDay(timestamp: string): string          // UTC 'YYYY-MM-DD'
export function gitlabDashboardUrl(gitlabUrl: string, fullPath: string): string | null // '' ⇒ null
```

Rules pinned by DF tests: `formatChange` / `changeDirection` / `changeTone` use `Math.round(percent)`; a
rounded 0 is `0 %` (no sign) and neutral; negatives use ASCII `-`. `formatDuration` picks the unit on the raw
seconds and rounds minutes with `Math.round`. `formatFrequency` gives `0/day` only for exactly 0.
`changeMonths` = the newest non-`partial` monthly bucket and the bucket before it (`start` dates).
`sortBestFirst` does not mutate; frequency descending, the others ascending; `metrics === null` or
`value === null` last; ties and the null group by `name` (`localeCompare`). `incidentsFor`: TTRS = closed on
or after `rangeStart` (UTC day) in input order, then the still-open ones in input order; CFR = created on or
after `rangeStart`; DF / LT = `[]`. `gitlabDashboardUrl` strips trailing `/` from `gitlabUrl`.

### B.4 Strings (`S`) — exact keys and values

```ts
modeIterations: 'Iterations',
modePerformance: 'Performance',            // also the breadcrumb's first part
doraRangeOption: (months: number) => `${months} months`,
doraMetric: {
  deploymentFrequency: 'Deployment frequency',
  leadTimeForChanges: 'Lead time for changes',
  timeToRestoreService: 'Time to restore service',
  changeFailureRate: 'Change failure rate',
},
doraLevel: { elite: 'Elite', high: 'High', medium: 'Medium', low: 'Low' },
doraNoValue: '—',
doraChange: (change: string, last: string, previous: string) => `${change} (${last} vs ${previous})`,
doraMonthToDate: 'month to date',
doraDeployments: (n: number) => `${n} deployment${n === 1 ? '' : 's'}`,
doraIncidentRatio: (incidents: number, deployments: number) =>
  `${incidents} incident${incidents === 1 ? '' : 's'} / ${deployments} deployment${deployments === 1 ? '' : 's'}`,
doraBreadcrumbSeparator: '›',
doraWeekly: 'Weekly',
doraMonthly: 'Monthly',
doraAxisWeek: 'Week',
doraAxisMonth: 'Month',
doraBreakdown: 'Breakdown',
doraSubteams: (term: string) => `Sub-${term}s`,
doraProjects: 'Projects',
doraLast180: 'Last 180 days',
doraIncidentsHeading: (n: number) => `Incidents (${n})`,
doraOpened: (date: string) => `Opened ${date}`,
doraClosed: (date: string, duration: string) => `Closed ${date} · open ${duration}`,
doraStillOpen: 'Still open',
doraNoIncident: 'No incident in this period.',
doraUnavailable: (term: string) =>
  `DORA metrics are not available for this ${term} (GitLab Ultimate and the Reporter role are required).`,
doraNoDeployment: 'No production deployment in this period.',
doraNoProject: 'No project with DORA data in this period.',
```

Reused: `S.backToGroups(term)`, `S.refresh`, `S.dateRange(start, end)` (toolbar range and the projects
period), `S.openInGitLab`. Month abbreviations (`Jan` … `Dec`) may live in `S` too (e.g. `doraMonthNames`);
they are English, fixed, never locale-dependent.

### B.5 Test hooks (DOM)

| Hook | Where | Contract |
|---|---|---|
| `review-header` (existing) | header | contains the switch buttons `Iterations` / `Performance` (`aria-pressed`) and `Refresh` |
| `performance-view` | the view's root | present as soon as `Performance` is selected (also while loading); contains the one back control |
| `dora-range` | toolbar | text `{start} → {end}` |
| range buttons | toolbar, inside `performance-view` | role button, names `3 months` / `6 months` / `12 months`, `aria-pressed` |
| `dora-tile-placeholder` ×4 | loading | skeleton tiles; gone once loaded |
| `dora-tile` ×4 | tiles | `<button>` (or `role="button"`), `data-metric="<DoraMetricKey>"`, contains the metric name, exactly ONE chart |
| `dora-value` | tile, zoom summary, each row | the formatted value |
| `dora-level` | tile, zoom summary, each row | badge text `Elite`…, `data-level`, `data-tone`; absent when the level is null |
| `dora-change` | tile | change line, `data-tone` `good` / `poor` / `neutral`; absent when the change is null |
| `dora-zoom` | level 2 root | `data-metric`; replaces the tiles |
| `dora-breadcrumb` | zoom | text `Performance › {Metric}`; its first part a button named `Performance` |
| `dora-zoom-summary` | zoom | holds `dora-value` + `dora-level` |
| granularity buttons | zoom | role button `Weekly` / `Monthly`, `aria-pressed` |
| `dora-zoom-chart` | zoom | holds exactly ONE chart; `options.scales.x.title` / `y.title` `{ display: true, text }` |
| `dora-breakdown` | zoom | heading `Breakdown`; holds the tables, `dora-breakdown-loading` (skeleton) and the error text |
| `dora-subteams` / `dora-projects` | breakdown | each with a heading (`Sub-{term}s` / `Projects`) and `dora-row` rows; `dora-projects` holds `dora-projects-period` and the empty literal |
| `dora-row` | table rows | `dora-row-name` (only the name; a link for projects), `dora-value`, `dora-level`; a failed sub-team row shows its `error` |
| `dora-incidents` | TTRS / CFR zoom only | heading `Incidents (n)`; `dora-incidents-loading`; error text; empty literal |
| `dora-incident` | incident rows | ONE link (`href` = `webUrl`, `target="_blank"`); `#iid` in its own element |
| `Open in GitLab` | zoom | role link, `target="_blank"`, `rel` containing `noopener`; absent when `gitlabUrl` is `""` |

Chart contract (via `chartIn(region)`): `data.labels` = `formatMonth` / `formatWeek` of each bucket
`start`; `data.datasets[0].data` = the bucket values of the metric in GitLab units (nulls kept as gaps);
deployment frequency drawn as bars (`<Bar>`, `<Chart type="bar">` or bar datasets), the others as lines with
points; `options.plugins.annotation.annotations` holds `type: 'box'` bands whose `yMin` / `yMax` include the
three `DORA_THRESHOLDS`; `options.plugins.tooltip.callbacks` produce the month (title — default is the axis
label), the formatted value, `{n} deployments` / `{i} incidents / {d} deployments`, and `month to date` for
the partial monthly bucket. Ticks may be formatted with the E.7 functions.

### B.6 Fixture facts the tests rely on (TODAY = 2026-03-12)

- Ranges: 3 → `2025-12-01 → 2026-03-12`; 6 → `2025-09-01 → 2026-03-12`; 12 → `2025-03-01 → 2026-03-12`.
- Alpha, 6 months: `1.4/day` Elite · `2.0 d` High · `2.3 d` Medium · `19.0 %` Low; changes `+27 %`, `-9 %`,
  `+25 %`, `0 %` (Feb vs Jan) → good, good, poor, neutral. 3 months: lead time `1.8 d`.
- Alpha projects (DF order): Web, Api, Mobile, Legacy, Docs; LT order: Web, Api, Legacy, Docs, Mobile.
  Sub-team: Team One (`1.7/week`, High). Period: last 180 days (`2025-09-14`) for 6 / 12, the range for 3.
- Alpha incidents (read order): #12 open (CRITICAL), #11 (4.5 h), #9 (2.0 d), #7 (created before the range,
  closed 2025-09-03, 14.0 d).
- Team One: no change on any tile. Beta: `available: false`. Xray: no deployment. Delta: card without tiles,
  no project, no incident.

---

## Ambiguities resolved

1. **When `/api/dora` is read** — only once `Performance` is shown, never in `Iterations` (PF01).
2. **What `Refresh` re-reads in `Performance`** — only the DORA reads on screen (`/api/dora`, plus the open
   zoom's breakdown and incidents), never reports / iterations / groups / sprint blocked issues; the view has
   its own generation (PF26, PF27). A read triggered after a Refresh by a range change or a zoom opening may
   carry `refresh=1` (gen-in-key pattern of `useSprintBlocked`): not tested either way.
3. **`months` on the wire** — always sent, including the default 6.
4. **Mode state** — local to the screen keyed by `entry`: re-entry starts on `Iterations`; the iteration
   selection survives a round trip. Whether the range / zoom survive a round trip through `Iterations` is
   free (recommended: keep them for the entry).
5. **Toolbar in the zoom** — shown at both levels; a range change in the zoom keeps the zoom (PF15).
6. **Range text** — §13 ISO dates `start → end` from the `/api/dora` `range` (`S.dateRange`).
7. **Null value** — `—` and no badge (tiles, zoom, rows). Badges use the API's `level`, never recomputed.
8. **Change line** — `Math.round`; `+` when positive, ASCII `-` when negative, `0 %` unsigned; the tone
   follows the rounded value (so ±0.4 % is neutral); months = newest non-partial monthly bucket vs the one
   before (`changeMonths`).
9. **E.7 edge cases** — only exactly 0 is `0/day` (a tiny positive frequency is `0.0/month`); duration unit
   chosen on the raw seconds, minutes rounded (`Math.round`).
10. **Week label** — the bucket's `start` as sent (a cut first week shows its cut start, e.g. `Mar 1` on 12
    months); no leading zero, no year.
11. **Chart units** — raw GitLab units in the datasets; bands at the raw thresholds; formatting only in ticks /
    tooltips. Bands are annotation-plugin boxes.
12. **Zoom axis titles** — x `Week` / `Month`, y the metric name (new literals; SPEC gives none).
13. **Tooltip counts** — pluralised (`1 deployment`, `1 incident`), SPEC's `{n} deployments` taken as the
    plural form. Weekly partial buckets carry no extra literal.
14. **Sub-team table** — shown iff the breakdown has sub-teams (the backend sends them only for a card with
    tiles); sub-team names are not links; a failed sub-team (`metrics: null`) sorts last and shows its
    `error`.
15. **Projects subtitle** — `period.start !== range.start` ⇒ `Last 180 days` (6 and 12 months: a 6-month range
    is 182–214 days), else `{period.start} → {period.end}` (orchestrator / backend analyst).
16. **Empty breakdown** — the literal sits in the Projects table whenever `projects` is empty.
17. **Incidents** — the frontend filters the read (created or closed in the range) with `range.start` of
    `/api/dora`, comparing UTC days; TTRS = closed in range then still open, CFR = created in range, both in
    read order (createdAt, newest first); `n` = rows shown; heading kept at 0; dates are UTC days; duration =
    `formatDuration(openSeconds)`; no list and no read for DF / LT.
18. **Severity** — GitLab's enum capitalised (`Critical`, `High`, `Medium`, `Low`, `Unknown`).
19. **`Open in GitLab`** — in the zoom only; trailing slash of `GITLAB_URL` stripped; hidden when
    `gitlabUrl` is `""` (mock mode).
20. **Unavailable / failure** — the literal or the error replaces the tiles (no skeleton left).
21. **`/api/dora/teams`** — typed (`DoraTeams`), served by the fake, never read by the UI. An unavailable team
    has a summary of null values; `summary: null` only with an `error`.
22. **Month bucket holding today** — always `partial: true`, even on the month's last day (backend analyst).
