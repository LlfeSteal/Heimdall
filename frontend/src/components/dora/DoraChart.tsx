// Amendment E — one metric over time (E.5): columns for deployment frequency, a line with dots for the three
// others; the level thresholds as faint bands behind; the bucket holding today drawn lighter. Raw GitLab units
// in the datasets and bands; formatting only in ticks and tooltips. Tiles show it small; the zoom adds axis titles.
import type { ChartData, ChartOptions, ScriptableLineSegmentContext, TooltipItem } from 'chart.js'
import type { AnnotationOptions } from 'chartjs-plugin-annotation'
import { useMemo } from 'react'
import { Bar, Line } from 'react-chartjs-2'
import type { DoraBucket, DoraMetricKey } from '../../api/types'
import { DORA_THRESHOLDS, formatMetric, formatMonth, formatWeek, higherIsBetter } from '../../domain/doraFormat'
import { S } from '../../strings'
import { type ChartTheme, axisStyle, tint, tooltipStyle, useChartTheme } from '../chartSetup'

export type Granularity = 'month' | 'week'

interface Props {
  metric: DoraMetricKey
  buckets: readonly DoraBucket[]
  granularity: Granularity
  /** The zoom's bigger chart: axis titles and more ticks. */
  zoom?: boolean
  /** Hidden from assistive technology (inside a tile, whose name already says what it is). */
  decorative?: boolean
}

type Values = (number | null)[]

export function DoraChart({ metric, buckets, granularity, zoom = false, decorative = false }: Props) {
  const theme = useChartTheme()
  const options = useMemo(
    () => chartOptions(metric, buckets, granularity, zoom, theme),
    [metric, buckets, granularity, zoom, theme],
  )
  const a11y = decorative ? { 'aria-hidden': true } : { role: 'img', 'aria-label': S.doraMetric[metric] }
  const bar = metricIsBar(metric)
  const data = useMemo(
    () => (bar ? columns(metric, buckets, granularity, theme) : line(metric, buckets, granularity, theme)),
    [bar, metric, buckets, granularity, theme],
  )
  // Both kinds share the options (scales, tooltip, bands); only the dataset differs.
  if (bar) {
    return (
      <Bar
        data={data as ChartData<'bar', Values, string>}
        options={options as ChartOptions<'bar'>}
        {...a11y}
      />
    )
  }
  return <Line data={data as ChartData<'line', Values, string>} options={options} {...a11y} />
}

const metricIsBar = (metric: DoraMetricKey) => metric === 'deploymentFrequency'

const labelOf = (granularity: Granularity) => (granularity === 'month' ? formatMonth : formatWeek)

/** The bucket still filling up (it holds today): the last one when partial — never a range-cut first week. */
const isFilling = (buckets: readonly DoraBucket[], i: number) => i === buckets.length - 1 && buckets[i].partial

const labelsOf = (buckets: readonly DoraBucket[], granularity: Granularity) =>
  buckets.map((b) => labelOf(granularity)(b.start))

/** The accent, lighter on the bucket still filling up. */
const coloursOf = (buckets: readonly DoraBucket[], t: ChartTheme) => {
  const light = tint(t.accent, 0.4)
  return buckets.map((_, i) => (isFilling(buckets, i) ? light : t.accent))
}

function columns(
  metric: DoraMetricKey,
  buckets: readonly DoraBucket[],
  granularity: Granularity,
  t: ChartTheme,
): ChartData<'bar', Values, string> {
  return {
    labels: labelsOf(buckets, granularity),
    datasets: [
      {
        label: S.doraMetric[metric],
        data: buckets.map((b) => b[metric]),
        backgroundColor: coloursOf(buckets, t),
        borderRadius: 4,
        maxBarThickness: 28,
      },
    ],
  }
}

function line(
  metric: DoraMetricKey,
  buckets: readonly DoraBucket[],
  granularity: Granularity,
  t: ChartTheme,
): ChartData<'line', Values, string> {
  const colours = coloursOf(buckets, t)
  const light = tint(t.accent, 0.4)
  return {
    labels: labelsOf(buckets, granularity),
    datasets: [
      {
        label: S.doraMetric[metric],
        data: buckets.map((b) => b[metric]),
        borderColor: t.accent,
        backgroundColor: t.accent,
        borderWidth: 2,
        // The segment into the bucket still filling up is as light as its dot.
        segment: {
          borderColor: (ctx: ScriptableLineSegmentContext) => (isFilling(buckets, ctx.p1DataIndex) ? light : undefined),
        },
        pointBackgroundColor: colours,
        pointBorderColor: colours,
        pointRadius: 3,
        pointHoverRadius: 5,
        spanGaps: false, // a bucket without a value is a gap
      },
    ],
  }
}

function chartOptions(
  metric: DoraMetricKey,
  buckets: readonly DoraBucket[],
  granularity: Granularity,
  zoom: boolean,
  t: ChartTheme,
): ChartOptions<'line'> {
  const axis = axisStyle(t)
  const axisTitle = (text: string) => ({
    display: true,
    text,
    color: t.textSecondary,
    font: { family: t.font, size: 12 },
  })
  return {
    responsive: true,
    maintainAspectRatio: false,
    animation: false,
    interaction: { mode: 'index', intersect: false },
    scales: {
      x: {
        ...axis,
        grid: { display: false },
        ticks: { ...axis.ticks, maxRotation: 0, autoSkip: true, autoSkipPadding: 8 },
        ...(zoom ? { title: axisTitle(granularity === 'month' ? S.doraAxisMonth : S.doraAxisWeek) } : {}),
      },
      y: {
        ...axis,
        beginAtZero: true,
        ticks: {
          ...axis.ticks,
          maxTicksLimit: zoom ? 6 : 3,
          callback: (value: string | number) => formatMetric(metric, Number(value)),
        },
        ...(zoom ? { title: axisTitle(S.doraMetric[metric]) } : {}),
      },
    },
    plugins: {
      legend: { display: false },
      tooltip: {
        ...tooltipStyle(t),
        callbacks: {
          title: (items: TooltipItem<'line'>[]) => (items.length ? labelOf(granularity)(buckets[items[0].dataIndex].start) : ''),
          label: (item: TooltipItem<'line'>) => formatMetric(metric, buckets[item.dataIndex]?.[metric] ?? null),
          afterLabel: (item: TooltipItem<'line'>) => tooltipDetails(metric, buckets, item.dataIndex, granularity),
        },
      },
      annotation: { annotations: levelBands(metric, t) },
    },
  }
}

/** Counts behind the value, and `month to date` on the month still filling up. */
function tooltipDetails(metric: DoraMetricKey, buckets: readonly DoraBucket[], i: number, granularity: Granularity): string[] {
  const b = buckets[i]
  if (!b) return []
  const lines: string[] = []
  if (metric === 'deploymentFrequency') lines.push(S.doraDeployments(b.deployments))
  if (metric === 'changeFailureRate') lines.push(S.doraIncidentRatio(b.incidents, b.deployments))
  if (granularity === 'month' && b.partial) lines.push(S.doraMonthToDate)
  return lines
}

/**
 * The four E.4 levels as faint horizontal bands (best → worst), edges on the thresholds; an open end reaches the
 * plot edge. The bands never stretch the axis: they show where the values sit, not where the levels end.
 */
function levelBands(metric: DoraMetricKey, t: ChartTheme): Record<string, AnnotationOptions> {
  const [elite, high, medium] = DORA_THRESHOLDS[metric]
  const up = higherIsBetter(metric)
  // [from, to] per level, best first; `undefined` = the plot edge.
  const spans: [number | undefined, number | undefined][] = up
    ? [[elite, undefined], [high, elite], [medium, high], [undefined, medium]]
    : [[undefined, elite], [elite, high], [high, medium], [medium, undefined]]
  const fills = [tint(t.good, 0.1), tint(t.good, 0.05), tint(t.caution, 0.08), tint(t.poor, 0.07)]
  const levels = ['elite', 'high', 'medium', 'low'] as const
  const bands: Record<string, AnnotationOptions> = {}
  spans.forEach(([a, b], i) => {
    bands[`band-${levels[i]}`] = {
      type: 'box',
      yMin: a,
      yMax: b,
      backgroundColor: fills[i],
      borderWidth: 0,
      adjustScaleRange: false,
      drawTime: 'beforeDatasetsDraw',
    }
  })
  return bands
}
