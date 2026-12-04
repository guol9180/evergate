import { useMemo, useState } from 'react'
import { endOfDay, startOfDay, subDays } from 'date-fns'
import type { DateRange } from 'react-day-picker'
import { Link } from 'react-router-dom'
import { parseAsIsoDateTime, parseAsString, useQueryState } from 'nuqs'
import { BarChart3, Layers, RefreshCw } from 'lucide-react'
import { useChannels, useLogModels, useTokens, useUsageReport } from '../api/hooks'
import type { UsageDailyPoint, UsageDimensionRow, UsageHourlyPoint } from '../api/types'
import { bucketByLocalDay, localDateKey } from '../lib/usage'
import { Alert, Button, Card, Empty, Field, PageHeader, SegmentedControl, Select, Spinner } from '../components/ui'
import { DataTable, DateRangePicker } from '../components/ui-ext'
import { TREND_METRICS, TrendChart, type TrendMetric } from '../components/TrendChart'
import { fmtInt, fmtMs } from '../lib/format'
import { usePageTitle } from '../lib/usePageTitle'
import { modelFacetOptions } from '../lib/logModels'
import { t, tf } from '../lib/i18n'
import { errorMessage } from '../lib/errors'

type Dimension = 'channels' | 'models' | 'tokens'

/** 时间范围与日志页同一套取值：today / 7d / 30d 按本地日计算，custom 用 from / to 两个 ISO 时间。 */
type Range = 'today' | '7d' | '30d' | 'custom'

// 筛选写在 URL 里（可分享、刷新不丢、概览 KPI 可带参跳转）：空值不写入；history=push 让每次筛选都成为可回退的历史记录
const url = { history: 'push' as const }

/** 快捷范围按本地日展开；概览「今日」与本页 today 走同一条路径，口径一致。 */
function rangeDates(range: Range, customFrom: Date | null, customTo: Date | null): DateRange | undefined {
  if (range === 'custom') return customFrom ? { from: customFrom, to: customTo ?? undefined } : undefined
  const today = new Date()
  switch (range) {
    case 'today':
      return { from: today, to: today }
    case '30d':
      return { from: subDays(today, 29), to: today }
    default:
      return { from: subDays(today, 6), to: today }
  }
}

// 日期默认值与上限一律按本地日：toISOString 取的是 UTC 日期，东八区 0–8 点会落到昨天
export default function Usage() {
  usePageTitle(t('page.usage.title'))
  const [rangeKey, setRange] = useQueryState('range', { ...parseAsString.withDefault('7d'), ...url })
  const [customFrom, setCustomFrom] = useQueryState('from', { ...parseAsIsoDateTime, ...url })
  const [customTo, setCustomTo] = useQueryState('to', { ...parseAsIsoDateTime, ...url })
  const range = (['today', '7d', '30d', 'custom'] as const).includes(rangeKey as Range) ? (rangeKey as Range) : '7d'
  const dates = useMemo(() => rangeDates(range, customFrom, customTo), [range, customFrom, customTo])
  // 日期选择器只表达自定义区间：清空则退回默认近 7 天，避免向接口发空区间
  const pickDates = (next: DateRange | undefined) => {
    if (next?.from) {
      void setRange('custom')
      void setCustomFrom(next.from)
      void setCustomTo(next.to ?? null)
    } else {
      void setRange('7d')
      void setCustomFrom(null)
      void setCustomTo(null)
    }
  }
  const start = dates?.from ? localDateKey(dates.from) : ''
  const end = dates?.to ? localDateKey(dates.to) : ''
  const [channelID, setChannelID] = useQueryState('channel', { ...parseAsString.withDefault(''), ...url })
  const [model, setModel] = useQueryState('model', { ...parseAsString.withDefault(''), ...url })
  const [tokenID, setTokenID] = useQueryState('token', { ...parseAsString.withDefault(''), ...url })
  // 分布行下钻日志：时间范围与当前筛选一起带过去；合成行（未命中 / 调试台 / 已删除）没有可筛选的 id
  const logsHref = (dimension: Dimension, row: UsageDimensionRow) => {
    const params = new URLSearchParams()
    if (range === 'custom' && dates?.from) {
      params.set('from', startOfDay(dates.from).toISOString())
      if (dates.to) params.set('to', dates.to.toISOString())
    } else {
      params.set('range', range)
    }
    if (channelID && dimension !== 'channels') params.set('channel', channelID)
    if (model && dimension !== 'models') params.set('model', model)
    if (tokenID && dimension !== 'tokens') params.set('token', tokenID)
    if (row.name_kind) return null
    if (dimension === 'channels') params.set('channel', String(row.id))
    if (dimension === 'models') params.set('model', row.name)
    if (dimension === 'tokens') params.set('token', String(row.id))
    return `/logs?${params.toString()}`
  }
  const channels = useChannels()
  const tokens = useTokens()
  const report = useUsageReport({ start, end, channel_id: channelID, model, token_id: tokenID })
  // 模型候选与日志页同一口径：只列当前日期 / 渠道 / 令牌范围内真实出现过的模型，用户不必记得精确模型名
  const modelFacets = useLogModels({
    channel_id: channelID || undefined,
    token_id: tokenID || undefined,
    start: dates?.from ? startOfDay(dates.from).toISOString() : undefined,
    end: dates?.to ? endOfDay(dates.to).toISOString() : undefined,
  })
  const modelOptions = modelFacetOptions(modelFacets.data?.items ?? [], model)

  const chs = channels.data?.items ?? []
  const tks = tokens.data?.items ?? []
  const data = report.data
  // 小时点按本地日分桶后再补齐空天：与概览页「今天」同一口径
  const daily = useMemo(() => fillDailyGaps(bucketByLocalDay(data?.hourly ?? []), data?.start, data?.end), [data])
  const totals = data?.totals
  const successRate = totals?.requests ? (totals.success / totals.requests) * 100 : null
  // Token 总量只有在上游返回过 usage 时才可信：有请求但一条 usage 都没有就显示「—」，不用 0 冒充已知值
  const tokensKnown = totals != null && totals.requests > 0 && totals.tokens_in + totals.tokens_out > 0
  const avgTokens = totals?.requests ? (totals.tokens_in + totals.tokens_out) / totals.requests : null
  // 首 token 均值按小时样本数加权（均值不可直接相加）
  const firstToken = useMemo(() => weightedLatency(data?.hourly ?? []), [data])

  const rowsByDimension: Record<Dimension, UsageDimensionRow[]> = {
    channels: data?.top_channels ?? [],
    models: data?.top_models ?? [],
    tokens: data?.top_tokens ?? [],
  }

  return (
    <div className="eg-page-stack">
      <PageHeader
        title={t('page.usage.title')}
        description={t('page.usage.desc')}
        actions={
          <Button variant="outline" onClick={() => report.refetch()} loading={report.isFetching}>
            <RefreshCw size={14} /> {t('common.refresh')}
          </Button>
        }
      />

      <Card>
        <div className="eg-grid eg-grid-auto">
          <Field label={t('logs.filter.dateRange')} className="sm:col-span-2">
            <DateRangePicker value={dates} onChange={pickDates} max={new Date()} />
          </Field>
          <Field label={t('logs.filter.channel')}>
            <Select
              value={channelID}
              onValueChange={setChannelID}
              options={[{ value: '', label: t('logs.filter.allChannels') }, ...chs.map((ch) => ({ value: String(ch.id), label: ch.name }))]}
            />
          </Field>
          <Field label={t('logs.filter.model')}>
            <Select value={model} onValueChange={setModel} options={[{ value: '', label: t('logs.filter.allModels') }, ...modelOptions]} />
          </Field>
          <Field label={t('logs.filter.token')}>
            <Select
              value={tokenID}
              onValueChange={setTokenID}
              options={[
                { value: '', label: t('logs.filter.allTokens') },
                ...tks.map((token) => ({ value: String(token.id), label: token.name })),
              ]}
            />
          </Field>
        </div>
      </Card>

      {report.isError && <Alert tone="danger">{errorMessage(report.error)}</Alert>}

      {report.isPending ? (
        <div className="flex justify-center py-16">
          <Spinner className="h-6 w-6" />
        </div>
      ) : !data || !totals ? null : totals.requests === 0 ? (
        <Card className="p-8">
          <Empty icon={<Layers size={32} />} title={t('usage.empty')} />
        </Card>
      ) : (
        <>
          {(totals.no_usage_requests > 0 || !tokensKnown) && (
            <Alert tone="warning" title={tf('usage.noUsage.title', { n: fmtInt(totals.no_usage_requests) })}>
              <p>{t('usage.noUsage.body')}</p>
            </Alert>
          )}

          <div className="eg-grid eg-grid-kpi">
            <Metric
              label={t('usage.requests')}
              value={fmtInt(totals.requests)}
              hint={tf('usage.successCount', { n: fmtInt(totals.success) })}
            />
            <Metric
              label={t('dashboard.kpi.successRate')}
              value={successRate == null ? '—' : `${successRate.toFixed(1)}%`}
              hint="2xx / 3xx"
            />
            <Metric
              label={t('usage.tokens')}
              value={tokensKnown ? fmtInt(totals.tokens_in + totals.tokens_out) : '—'}
              warning={!tokensKnown}
              hint={
                tf('usage.tokensHint', { input: fmtInt(totals.tokens_in), output: fmtInt(totals.tokens_out) }) +
                (totals.cache_read_tokens ? tf('usage.tokensHintCached', { cached: fmtInt(totals.cache_read_tokens) }) : '') +
                (avgTokens != null ? tf('usage.tokensHintAvg', { n: fmtInt(Math.round(avgTokens)) }) : '')
              }
            />
            <Metric
              label={t('usage.firstToken')}
              value={firstToken.avg == null ? '—' : fmtMs(firstToken.avg)}
              hint={tf('usage.firstTokenHintKpi', {
                p50: firstToken.avg == null ? '—' : fmtMs(firstToken.avg),
                n: fmtInt(firstToken.samples),
              })}
            />
          </div>

          <TrendCard daily={daily} />

          <DistributionCard rowsByDimension={rowsByDimension} logsHref={logsHref} />
        </>
      )}
    </div>
  )
}

function Metric({ label, value, hint, warning }: { label: string; value: string; hint: string; warning?: boolean }) {
  return (
    <Card>
      <div className="text-xs text-muted-foreground">{label}</div>
      <div className={`mt-1 text-2xl font-bold ${warning ? 'text-warning-text' : 'text-foreground'}`}>{value}</div>
      <div className="mt-1 text-xs text-subtle">{hint}</div>
    </Card>
  )
}

// weightedLatency 把小时级首 token 均值按样本数加权成区间均值；无样本返回 nil。
function weightedLatency(points: UsageHourlyPoint[]): { avg: number | null; samples: number } {
  let weighted = 0
  let samples = 0
  for (const point of points) {
    if (point.first_token_avg_ms != null && point.first_token_samples) {
      weighted += point.first_token_avg_ms * point.first_token_samples
      samples += point.first_token_samples
    }
  }
  return { avg: samples ? weighted / samples : null, samples }
}

function TrendCard({ daily }: { daily: UsageDailyPoint[] }) {
  const [metric, setMetric] = useState<TrendMetric>('tokens')
  return (
    <Card className="flex flex-col">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="flex items-center gap-2 text-sm font-semibold">
          <BarChart3 size={15} className="text-brand-text" /> {t('usage.trend')}
        </h3>
        <SegmentedControl
          label={t('chart.metric.label')}
          value={metric}
          onChange={setMetric}
          options={TREND_METRICS.map((item) => ({ value: item.value, label: t(item.label) }))}
          size="sm"
          className="shrink-0"
        />
      </div>
      <div className="mt-2 flex items-center gap-3 text-xs text-subtle">
        <span className="flex items-center gap-1.5">
          <span className="h-2 w-2 rounded-sm bg-brand" />
          {t(`chart.metric.${metric}`)}
        </span>
        <span className="flex items-center gap-1.5">
          <span className="h-0.5 w-3.5 rounded bg-success-solid" />
          {t('chart.successRate')}
        </span>
      </div>
      {daily.length === 0 ? (
        <Empty title={t('empty.usage.title')} />
      ) : (
        <div className="mt-4 h-[clamp(224px,32vw,360px)]">
          <TrendChart data={daily} metric={metric} className="h-full" />
        </div>
      )}
    </Card>
  )
}

const DIMENSIONS: readonly { value: Dimension; label: Parameters<typeof t>[0] }[] = [
  { value: 'channels', label: 'usage.dim.channels' },
  { value: 'models', label: 'usage.dim.models' },
  { value: 'tokens', label: 'usage.dim.tokens' },
]

/** 用量分布：一张表按渠道 / 模型 / 令牌切换维度，替代此前三张并排 Top 卡。 */
function DistributionCard({
  rowsByDimension,
  logsHref,
}: {
  rowsByDimension: Record<Dimension, UsageDimensionRow[]>
  logsHref: (dimension: Dimension, row: UsageDimensionRow) => string | null
}) {
  const [dimension, setDimension] = useState<Dimension>('channels')
  const rows = rowsByDimension[dimension]
  return (
    <Card flush>
      <div className="eg-card-fluid flex flex-wrap items-center justify-between gap-2 border-b border-line-soft">
        <h3 className="flex items-center gap-2 text-sm font-semibold">
          <Layers size={15} className="text-brand-text" /> {t('usage.distribution')}
        </h3>
        <SegmentedControl
          label={t('usage.distribution')}
          value={dimension}
          onChange={setDimension}
          options={DIMENSIONS.map((item) => ({ value: item.value, label: t(item.label) }))}
          size="sm"
        />
      </div>
      {rows.length === 0 ? (
        <Empty title={t('empty.usage.title')} />
      ) : (
        <DataTable
          columns={[
            {
              id: 'name',
              header: t('table.name'),
              className: maxNameWidth(dimension),
              sortKey: (row) => dimensionName(row),
              cell: (row) => (
                <span className="block truncate" title={dimensionName(row)}>
                  {dimensionName(row)}
                </span>
              ),
            },
            { id: 'requests', header: t('table.requests'), sortKey: (row) => row.requests, cell: (row) => fmtInt(row.requests) },
            {
              id: 'successRate',
              header: t('dashboard.kpi.successRate'),
              sortKey: (row) => (row.requests ? row.success / row.requests : -1),
              cell: (row) => (row.requests ? `${((row.success / row.requests) * 100).toFixed(1)}%` : '—'),
            },
            { id: 'in', header: t('usage.input'), sortKey: (row) => row.tokens_in, cell: (row) => fmtInt(row.tokens_in) },
            { id: 'out', header: t('usage.output'), sortKey: (row) => row.tokens_out, cell: (row) => fmtInt(row.tokens_out) },
            {
              id: 'cache',
              header: t('usage.cached'),
              className: 'text-xs',
              sortKey: (row) => row.cache_read_tokens ?? 0,
              cell: (row) => fmtInt(row.cache_read_tokens ?? 0),
            },
            {
              id: 'avg',
              header: t('usage.avgPerRequest'),
              className: 'text-xs',
              headerTitle: t('usage.avgPerRequestHint'),
              sortKey: (row) => (row.requests ? (row.tokens_in + row.tokens_out) / row.requests : -1),
              cell: (row) => (row.requests ? fmtInt(Math.round((row.tokens_in + row.tokens_out) / row.requests)) : '—'),
            },
            {
              id: 'firstToken',
              header: t('table.firstToken'),
              headerTitle: t('usage.firstTokenHint'),
              className: 'text-xs',
              sortKey: (row) => row.first_token_avg_ms ?? -1,
              cell: (row) =>
                row.first_token_avg_ms == null ? (
                  <span className="text-subtle">—</span>
                ) : (
                  `${fmtMs(row.first_token_avg_ms)} / ${fmtMs(row.first_token_p50_ms ?? undefined)}`
                ),
            },
            {
              id: 'logs',
              header: t('usage.viewLogs'),
              className: 'text-right',
              cell: (row) => {
                const href = logsHref(dimension, row)
                return href ? (
                  <Link to={href} className="text-xs font-medium text-brand-text hover:underline">
                    {t('usage.viewLogs')}
                  </Link>
                ) : (
                  <span className="text-subtle">—</span>
                )
              },
            },
          ]}
          rows={rows}
          rowKey={(row) => `${row.id}-${row.name}`}
          minWidth={640}
        />
      )}
    </Card>
  )
}

// 模型 / 令牌名称可能很长；渠道名短一些。表格本身允许横向滚动，这里只限制名称列的截断宽度。
function maxNameWidth(dimension: Dimension): string {
  return dimension === 'channels' ? 'min-w-36 max-w-48 font-medium' : 'min-w-40 max-w-64 font-medium'
}

/**
 * 补齐所选日期区间内没有聚合记录的天，避免缺失日期在分类轴上被压缩（趋势失真）。
 * 超过 400 天不补齐，避免长时间范围生成过多 SVG 节点。
 */
function fillDailyGaps(points: UsageDailyPoint[], start?: string, end?: string): UsageDailyPoint[] {
  if (points.length === 0 || !start || !end) return points
  const startMs = Date.parse(`${start}T00:00:00Z`)
  const endMs = Date.parse(`${end}T00:00:00Z`)
  if (!Number.isFinite(startMs) || !Number.isFinite(endMs) || endMs < startMs) return points
  const days = Math.round((endMs - startMs) / 86_400_000) + 1
  if (days <= 0 || days > 400) return points
  const byDate = new Map(points.map((point) => [point.date, point]))
  return Array.from({ length: days }, (_, i) => {
    const date = new Date(startMs + i * 86_400_000).toISOString().slice(0, 10)
    return (
      byDate.get(date) ?? {
        date,
        requests: 0,
        success: 0,
        tokens_in: 0,
        tokens_out: 0,
        cache_read_tokens: 0,
        no_usage_requests: 0,
      }
    )
  })
}

// 服务端对合成行（未命中渠道 / 调试台无令牌 / 已删除）只打标不翻译，由前端按当前语言显示。
function dimensionName(row: UsageDimensionRow): string {
  if (row.name_kind === 'unattributed') return t('usage.row.unattributed')
  if (row.name_kind === 'playground') return t('usage.row.playground')
  if (row.name_kind === 'deleted') return tf('usage.row.deleted', { name: row.name })
  return row.name
}
