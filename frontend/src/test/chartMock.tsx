// Stand-in for react-chartjs-2 in jsdom (no canvas). Test files install it with
//   vi.mock('react-chartjs-2', () => import('../test/chartMock'))
// The production code MUST render its charts with `<Line data={…} options={…} />` from react-chartjs-2
// (both views); this mock records the props of the latest render so tests can assert the datasets,
// options (annotation plugin config, tooltip callbacks, title, onClick) exactly as Chart.js would get them.
// Test-only.
//
// Amendment E (DORA): `Bar` and `Chart` are mocked too, and EVERY rendered chart (Line, Bar, Chart) is kept in
// a registry, so a screen with several charts (the four tiles) can be inspected per chart: `chartIn(region)`
// returns the props of the one chart rendered inside `region`.
import { useId } from 'react'

export interface CapturedDataset {
  label: string
  data: unknown[]
  [key: string]: any
}

export interface CapturedLineProps {
  data: { labels?: unknown[]; datasets: CapturedDataset[] }
  options?: any
  plugins?: unknown[]
  [key: string]: any
}

const state: { last: CapturedLineProps | null; renders: number } = { last: null, renders: 0 }

/** Which react-chartjs-2 component rendered a chart. */
export type ChartKind = 'line' | 'bar' | 'chart'

export interface CapturedChart {
  kind: ChartKind
  props: CapturedLineProps
}

const registry = new Map<string, CapturedChart>()

function useCapture(kind: ChartKind, props: CapturedLineProps): string {
  const id = useId()
  registry.set(id, { kind, props })
  return id
}

export function Line(props: CapturedLineProps) {
  state.last = props
  state.renders += 1
  const id = useCapture('line', props)
  return <div data-testid="chart-line" data-chart-id={id} />
}

export function Bar(props: CapturedLineProps) {
  const id = useCapture('bar', props)
  return <div data-testid="chart-bar" data-chart-id={id} />
}

/** react-chartjs-2's generic `<Chart type=…>`. */
export function Chart(props: CapturedLineProps) {
  const id = useCapture('chart', props)
  return <div data-testid="chart-generic" data-chart-id={id} />
}

/** Clears the captured props (call in beforeEach). */
export function resetChartMock(): void {
  state.last = null
  state.renders = 0
  registry.clear()
}

/** The one chart (any kind) rendered inside `region`; throws when there is none or more than one. */
export function chartIn(region: HTMLElement): CapturedChart {
  const nodes = region.querySelectorAll<HTMLElement>('[data-chart-id]')
  if (nodes.length !== 1) throw new Error(`expected one chart in the region, found ${nodes.length}`)
  const found = registry.get(nodes[0].dataset.chartId!)
  if (!found) throw new Error('chart not captured')
  return found
}

/** True when the chart draws columns: a `<Bar>`, a `<Chart type="bar">`, or bar datasets. */
export function isBarChart(chart: CapturedChart): boolean {
  const { kind, props } = chart
  return (
    kind === 'bar' ||
    props.type === 'bar' ||
    (props.data.datasets.length > 0 && props.data.datasets.every((d) => d.type === 'bar'))
  )
}

const lines = (out: unknown): string[] =>
  out === undefined || out === null || out === '' ? [] : (Array.isArray(out) ? out : [out]).map(String)

/**
 * Every tooltip line Chart.js would show for the point at `index` of the first dataset: title (the axis label
 * when no `title` callback), beforeBody, label, afterLabel, afterBody, footer — joined by '\n'.
 */
export function tooltipTextIn(chart: CapturedChart, index: number): string {
  const { props } = chart
  const callbacks = props.options?.plugins?.tooltip?.callbacks ?? {}
  const dataset = props.data.datasets[0]
  const raw = dataset?.data?.[index] ?? null
  const label = props.data.labels?.[index]
  const item = {
    dataIndex: index,
    index,
    datasetIndex: 0,
    dataset,
    label,
    raw,
    parsed: { x: index, y: raw },
    formattedValue: String(raw),
    chart: {},
  }
  const items = [item]
  const out: string[] = []
  out.push(...(typeof callbacks.title === 'function' ? lines(callbacks.title(items)) : lines(label)))
  if (typeof callbacks.beforeBody === 'function') out.push(...lines(callbacks.beforeBody(items)))
  if (typeof callbacks.label === 'function') out.push(...lines(callbacks.label(item)))
  if (typeof callbacks.afterLabel === 'function') out.push(...lines(callbacks.afterLabel(item)))
  if (typeof callbacks.afterBody === 'function') out.push(...lines(callbacks.afterBody(items)))
  if (typeof callbacks.footer === 'function') out.push(...lines(callbacks.footer(items)))
  return out.join('\n')
}

/** chartjs-plugin-annotation entries of a captured chart (object map or array). */
export function annotationsOf(chart: CapturedChart): any[] {
  const a = chart.props.options?.plugins?.annotation?.annotations
  if (!a) return []
  return Array.isArray(a) ? a : Object.values(a)
}

/** Props of the most recent `<Line>` render; throws when no chart has been rendered. */
export function lastLineProps(): CapturedLineProps {
  if (!state.last) throw new Error('no <Line> chart has been rendered')
  return state.last
}

/** The dataset whose `label` (= legend entry, §3.2) equals `label`. */
export function datasetByLabel(label: string): CapturedDataset {
  const found = lastLineProps().data.datasets.find((d) => d.label === label)
  if (!found) throw new Error(`no dataset labelled ${label}`)
  return found
}

/** Legend entries, in dataset order. */
export function datasetLabels(): string[] {
  return lastLineProps().data.datasets.map((d) => d.label)
}

/** chartjs-plugin-annotation entries (`options.plugins.annotation.annotations`, object map or array). */
export function annotationEntries(): any[] {
  const a = lastLineProps().options?.plugins?.annotation?.annotations
  if (!a) return []
  return Array.isArray(a) ? a : Object.values(a)
}

/** Text of an annotation-plugin label entry's `content` (string | string[]), lines joined by '\n'. */
export function contentText(entry: any): string {
  const c = entry?.content ?? entry?.label?.content
  if (c === undefined || c === null) return ''
  return (Array.isArray(c) ? c : [c]).join('\n')
}

/** Simulates Chart.js calling `options.onClick(event, activeElements, chart)` on the point at `index`. */
export function clickChartAt(index: number): void {
  const props = lastLineProps()
  const onClick = props.options?.onClick
  if (typeof onClick !== 'function') throw new Error('options.onClick is not a function')
  const elements = [{ index, datasetIndex: 0, element: {} }]
  onClick({ type: 'click', native: null, x: 0, y: 0 }, elements, {})
}

/** Calls `options.plugins.tooltip.callbacks.footer` for the point at `index`; returns its lines joined by '\n'. */
export function tooltipFooterAt(index: number): string {
  const props = lastLineProps()
  const footer = props.options?.plugins?.tooltip?.callbacks?.footer
  if (typeof footer !== 'function') throw new Error('options.plugins.tooltip.callbacks.footer is not a function')
  const label = props.data.labels?.[index]
  const items = [{ dataIndex: index, index, datasetIndex: 0, label, parsed: { x: index, y: 0 }, raw: null }]
  const out = footer(items)
  if (out === undefined || out === null) return ''
  return (Array.isArray(out) ? out : [out]).join('\n')
}

/** Index of an ISO date on the chart's x axis (`data.labels`). */
export function indexOfDate(date: string): number {
  const i = (lastLineProps().data.labels ?? []).indexOf(date)
  if (i < 0) throw new Error(`date ${date} is not on the chart axis`)
  return i
}
