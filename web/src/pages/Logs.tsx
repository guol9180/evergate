import { type ReactNode, useState } from 'react'
import { parseAsInteger, parseAsIsoDateTime, parseAsString, useQueryState } from 'nuqs'
import { endOfDay, startOfDay } from 'date-fns'
import type { DateRange } from 'react-day-picker'
import { ArrowRight, ChevronDown, ChevronUp, Copy, Download, Filter, RefreshCw, RotateCcw, ScrollText } from 'lucide-react'
import { buildLogQuery, downloadAdminFile, useChannels, useLogModels, useLogs, useTokens } from '../api/hooks'
import {
  Alert,
  Badge,
  Button,
  Card,
  Checkbox,
  ContentSwap,
  CopyButton,
  Disclosure,
  Empty,
  Field,
  IconButton,
  LoadError,
  PageHeader,
  Pagination,
  Select,
  SkeletonRows,
  StatusBadge,
  Switch,
  Tooltip,
} from '../components/ui'
import { TimeText } from '../components/ui-ext'
import { DataTable, DataTableColumnToggle, type DataTableColumn, DateRangePicker, Drawer } from '../components/ui-ext'
import type { ColumnVisibilityState } from '@tanstack/react-table'
import { notify } from '../components/Toaster'
import RetryTimeline, { lastAttempt } from '../components/RetryTimeline'
import type { RequestLog } from '../api/types'
import { describeUpstreamError, fmtDateTimeFull, fmtInt, fmtMs, httpStatusTone, kindText, kindTone, statusTone } from '../lib/format'
import { copyText } from '../lib/clipboard'
import { usePageTitle } from '../lib/usePageTitle'
import { modelFacetOptions } from '../lib/logModels'
import { colon, t, tf, type MessageKey } from '../lib/i18n'
import { upstreamSummary } from '../lib/upstream'

const AUTO_REFRESH_MS = 5000

// 筛选条件写在 URL 里（可分享、可前进后退）：字符串项空值不写入，页码 / 每页为正整数，自定义区间拆成 from / to 两个 ISO 时间
// nuqs 2.10 的 hook 只接一个 options 对象：解析器展开进去；history=push 让每次筛选都成为可回退的历史记录
const url = { history: 'push' as const }

// 日志时间以 UTC 存储；筛选输入用本地日期，提交时转 RFC3339 区间。
function startOfDayRFC3339(date: Date | undefined): string | undefined {
  return date ? startOfDay(date).toISOString() : undefined
}

function endOfDayRFC3339(date: Date | undefined): string | undefined {
  return date ? endOfDay(date).toISOString() : undefined
}

/** 时间范围快捷项：今天 / 近 7 天 / 近 30 天，自定义时才展开日期范围选择器。 */
type Range = '' | 'today' | '7d' | '30d' | 'custom'

function rangeStartRFC3339(range: Range, startDate: Date | undefined): string | undefined {
  switch (range) {
    case 'today': {
      const d = new Date()
      d.setHours(0, 0, 0, 0)
      return d.toISOString()
    }
    case '7d':
      return new Date(Date.now() - 7 * 86_400_000).toISOString()
    case '30d':
      return new Date(Date.now() - 30 * 86_400_000).toISOString()
    case 'custom':
      return startOfDayRFC3339(startDate)
    default:
      return undefined
  }
}

/** 详情里「按此筛选」只改对应条件，其余保留。 */
type DetailFilter = { channel_id?: string; token_id?: string; model?: string }

export default function Logs() {
  usePageTitle(t('page.logs.title'))
  const [model, setModel] = useQueryState('model', { ...parseAsString.withDefault(''), ...url })
  const [status, setStatus] = useQueryState('status', { ...parseAsString.withDefault(''), ...url })
  const [channelId, setChannelId] = useQueryState('channel', { ...parseAsString.withDefault(''), ...url })
  const [tokenId, setTokenId] = useQueryState('token', { ...parseAsString.withDefault(''), ...url })
  // 仅看发生过切换（渠道 / key / 模型切换）：与概览故障切换事实条同一口径
  const [switched, setSwitched] = useQueryState('switched', { ...parseAsString.withDefault(''), ...url })
  const [range, setRange] = useQueryState('range', { ...parseAsString.withDefault(''), ...url })
  const [customFrom, setCustomFrom] = useQueryState('from', { ...parseAsIsoDateTime, ...url })
  const [customTo, setCustomTo] = useQueryState('to', { ...parseAsIsoDateTime, ...url })
  const [page, setPage] = useQueryState('page', { ...parseAsInteger.withDefault(1), ...url })
  const [pageSize, setPageSize] = useQueryState('size', { ...parseAsInteger.withDefault(20), ...url })
  const custom: DateRange | undefined = customFrom ? { from: customFrom, to: customTo ?? undefined } : undefined
  const setCustom = (next: DateRange | undefined) => {
    void setCustomFrom(next?.from ?? null)
    void setCustomTo(next?.to ?? null)
  }
  const [exporting, setExporting] = useState(false)
  const [selected, setSelected] = useState<RequestLog | null>(null)
  const [autoRefresh, setAutoRefresh] = useState(false)
  const [columnVisibility, setColumnVisibility] = useState<ColumnVisibilityState>({})
  const [refreshing, setRefreshing] = useState(false)
  const channels = useChannels()
  const tokens = useTokens()

  const filters = {
    model: model || undefined,
    status: status || undefined,
    channel_id: channelId || undefined,
    token_id: tokenId || undefined,
    switched: switched || undefined,
    start: rangeStartRFC3339(range as Range, custom?.from),
    end: range === 'custom' ? endOfDayRFC3339(custom?.to) : undefined,
  }
  const logs = useLogs({ ...filters, page, page_size: pageSize }, autoRefresh ? AUTO_REFRESH_MS : false)
  // 模型候选跟随其他筛选：只列当前范围内真实出现过的模型，用户不必记得精确模型名
  const modelFacets = useLogModels({
    status: filters.status,
    channel_id: filters.channel_id,
    token_id: filters.token_id,
    switched: filters.switched,
    start: filters.start,
    end: filters.end,
  })
  const modelOptions = modelFacetOptions(modelFacets.data?.items ?? [], model)

  const total = logs.data?.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / pageSize))
  const resetPage =
    <T,>(setter: (v: T) => void) =>
    (v: T) => {
      setter(v)
      setPage(1)
    }
  const hasFilters = Boolean(model || status || channelId || tokenId || range || switched)
  const reset = () => {
    setModel('')
    setStatus('')
    setChannelId('')
    setTokenId('')
    setSwitched('')
    setRange('')
    setCustom(undefined)
    setPage(1)
  }
  // 自定义区间由范围日历选择：点在起点之前的日子会重新起算，倒置区间在选择器结构上不可能出现
  const pickCustom = (next: DateRange | undefined) => {
    setCustom(next)
    setPage(1)
  }
  // 轮询期间的 isFetching 不算「手动刷新」：只有用户点了按钮才转圈
  const refresh = async () => {
    setRefreshing(true)
    try {
      await logs.refetch()
    } finally {
      setRefreshing(false)
    }
  }
  const applyDetailFilter = (patch: DetailFilter) => {
    if (patch.channel_id !== undefined) resetPage(setChannelId)(patch.channel_id)
    if (patch.token_id !== undefined) resetPage(setTokenId)(patch.token_id)
    if (patch.model !== undefined) resetPage(setModel)(patch.model)
    setSelected(null)
  }

  const exportCsv = async () => {
    setExporting(true)
    try {
      await downloadAdminFile(`/admin/api/logs/export?${buildLogQuery(filters)}`, 'evergate-logs.csv')
    } catch (err) {
      notify.error(err, t('logs.exportFailed'))
    } finally {
      setExporting(false)
    }
  }

  const columns: DataTableColumn<RequestLog>[] = [
    {
      id: 'time',
      header: t('table.time'),
      className: 'whitespace-nowrap text-xs text-muted-foreground',
      sortKey: (l) => l.created_at,
      cell: (l) => <TimeText iso={l.created_at} />,
    },
    {
      id: 'model',
      header: t('table.model'),
      className: 'font-medium',
      sortKey: (l) => l.model,
      cell: (l) => (
        <>
          {l.model}
          {l.original_model && l.original_model !== l.model && (
            <Badge tone="warning" className="ml-2">
              {tf('logs.originalModel', { model: l.original_model })}
            </Badge>
          )}
          <SourceBadge source={l.source} className="ml-2" />
        </>
      ),
    },
    {
      id: 'channel',
      header: t('table.channel'),
      className: 'hidden min-[1120px]:table-cell',
      hideable: true,
      // 失败请求没有「命中渠道」：列表直接给最后尝试的渠道，不必点开详情
      cell: (l) => {
        const last = l.status_code >= 400 ? lastAttempt(l.retry_trace) : null
        return l.channel_name ? (
          <span className="text-muted-foreground">{l.channel_name}</span>
        ) : last?.channel_name ? (
          <span className="inline-flex items-center gap-1 text-warning-text" title={t('logs.list.lastAttempt')}>
            <RotateCcw size={12} aria-hidden="true" />
            {last.channel_name}
          </span>
        ) : (
          '—'
        )
      },
    },
    {
      id: 'status',
      header: t('table.status'),
      sortKey: (l) => l.status_code,
      cell: (l) => <span className={`font-semibold ${statusTone(l.status_code)}`}>{l.status_code}</span>,
    },
    {
      id: 'firstToken',
      header: t('table.firstToken'),
      className: 'hidden min-[1080px]:table-cell',
      hideable: true,
      sortKey: (l) => l.first_token_ms,
      cell: (l) => fmtMs(l.first_token_ms || undefined),
    },
    { id: 'totalMs', header: t('table.totalMs'), sortKey: (l) => l.total_ms, cell: (l) => fmtMs(l.total_ms || undefined) },
    {
      id: 'tokens',
      header: t('table.tokens'),
      headerTitle: t('table.tokensTitle'),
      className: 'text-xs text-muted-foreground',
      sortKey: (l) => l.total_tokens,
      cell: (l) => `${l.prompt_tokens}/${l.completion_tokens}`,
    },
    {
      id: 'token',
      header: t('table.token'),
      className: 'hidden text-xs text-muted-foreground min-[1180px]:table-cell',
      hideable: true,
      cell: (l) => l.token_name || '—',
    },
    {
      id: 'retry',
      header: t('table.retry'),
      className: 'hidden min-[1240px]:table-cell',
      hideable: true,
      sortKey: (l) => l.retry_trace?.length ?? 0,
      cell: (l) =>
        (l.retry_trace?.length ?? 0) > 1 ? <Badge tone="warning">{tf('logs.retryCount', { n: l.retry_trace!.length })}</Badge> : '—',
    },
    {
      // 可见的详情入口：整行点击保留，按钮把事件截住，避免与行点击叠成两次打开
      id: 'actions',
      header: t('table.actions'),
      className: 'w-12 text-right',
      cell: (l) => (
        <IconButton
          label={t('logs.detail.open')}
          side="top"
          onClick={(event) => {
            event.stopPropagation()
            setSelected(l)
          }}
        >
          <ScrollText size={14} />
        </IconButton>
      ),
    },
  ]

  return (
    <div className="eg-page-stack">
      <PageHeader
        title={t('page.logs.title')}
        description={t('page.logs.desc')}
        actions={
          <>
            <DataTableColumnToggle
              columns={columns}
              visibility={columnVisibility}
              onChange={setColumnVisibility}
              label={t('table.columns')}
            />
            <Tooltip side="bottom" content={t('logs.autoRefreshHint')}>
              <label
                htmlFor="logs-auto-refresh"
                className="flex h-9 cursor-pointer items-center gap-2 rounded-md border border-line-strong bg-surface px-2.5 text-xs text-foreground-soft transition-colors hover:bg-surface-soft"
              >
                <Switch id="logs-auto-refresh" checked={autoRefresh} onChange={setAutoRefresh} label={t('logs.autoRefresh')} />
                {t('logs.autoRefresh')}
              </label>
            </Tooltip>
            <Tooltip side="bottom" content={total === 0 ? t('logs.exportEmpty') : t('logs.exportTitle')}>
              <Button variant="outline" loading={exporting} disabled={total === 0} onClick={() => void exportCsv()}>
                <Download size={14} /> {t('common.export')}
              </Button>
            </Tooltip>
            <Button variant="outline" className="min-w-[92px]" loading={refreshing} onClick={() => void refresh()}>
              <RefreshCw size={14} />
              {t('common.refresh')}
            </Button>
          </>
        }
      />
      {/* 筛选栏全部可选可重置：模型 / 渠道 / 令牌 / 状态用下拉，时间用快捷范围，不再让用户手敲精确值 */}
      <Card>
        <div className="eg-grid eg-grid-auto items-end">
          <Field label={t('logs.filter.model')}>
            <Select
              value={model}
              onValueChange={resetPage(setModel)}
              aria-label={t('logs.filter.model')}
              options={[{ value: '', label: t('logs.filter.allModels') }, ...modelOptions]}
            />
          </Field>
          <Field label={t('logs.filter.status')}>
            <Select
              value={status}
              onValueChange={resetPage(setStatus)}
              aria-label={t('logs.filter.status')}
              options={[
                { value: '', label: t('logs.filter.all') },
                { value: 'success', label: t('logs.filter.success') },
                { value: 'error', label: t('logs.filter.error') },
                { value: '200', label: t('logs.filter.200') },
                { value: '401', label: t('logs.filter.401') },
                { value: '429', label: t('logs.filter.429') },
                { value: '503', label: t('logs.filter.503') },
              ]}
            />
          </Field>
          <Field label={t('logs.filter.channel')}>
            <Select
              value={channelId}
              onValueChange={resetPage(setChannelId)}
              aria-label={t('logs.filter.channel')}
              options={[
                { value: '', label: t('logs.filter.allChannels') },
                ...(channels.data?.items ?? []).map((c) => ({
                  value: String(c.id),
                  label: `${c.name}${tf('common.idSuffix', { id: c.id })}`,
                })),
              ]}
            />
          </Field>
          <Field label={t('logs.filter.token')}>
            <Select
              value={tokenId}
              onValueChange={resetPage(setTokenId)}
              aria-label={t('logs.filter.token')}
              options={[
                { value: '', label: t('logs.filter.allTokens') },
                ...(tokens.data?.items ?? []).map((token) => ({
                  value: String(token.id),
                  label: `${token.name}${tf('common.idSuffix', { id: token.id })}`,
                })),
              ]}
            />
          </Field>
          <Field label={t('logs.filter.range')}>
            <Select
              value={range}
              onValueChange={(value) => {
                resetPage(setRange)(value as Range)
                if (value !== 'custom') setCustom(undefined)
              }}
              aria-label={t('logs.filter.range')}
              options={[
                { value: '', label: t('logs.filter.rangeAll') },
                { value: 'today', label: t('logs.filter.rangeToday') },
                { value: '7d', label: t('logs.filter.range7d') },
                { value: '30d', label: t('logs.filter.range30d') },
                { value: 'custom', label: t('logs.filter.rangeCustom') },
              ]}
            />
          </Field>
          <label className="flex h-9 items-center gap-2 text-sm text-foreground">
            <Checkbox
              checked={switched === '1'}
              onCheckedChange={(checked) => resetPage(setSwitched)(checked === true ? '1' : '')}
              aria-label={t('logs.filter.switched')}
            />
            <span className="text-muted-foreground">{t('logs.filter.switched')}</span>
          </label>
          {range === 'custom' && (
            <Field label={t('logs.filter.dateRange')} className="sm:col-span-2">
              <DateRangePicker value={custom} onChange={pickCustom} clearable />
            </Field>
          )}
          {/* 重置与页头按钮同规格（h-9 outline），靠右对齐到输入框底边；筛选即时生效不必再提示 */}
          <div className="flex justify-end">
            <Button variant="outline" disabled={!hasFilters} onClick={reset}>
              <RotateCcw size={14} /> {t('logs.filter.reset')}
            </Button>
          </div>
        </div>
        {range === 'custom' && <p className="mt-2 text-xs text-subtle">{t('logs.filter.tzHint')}</p>}
      </Card>

      <Card>
        <ContentSwap loading={logs.isPending} skeleton={<SkeletonRows rows={8} className="eg-card-fluid" />}>
          {/* 首次加载失败给可重试的错误态；带上一批数据的后台刷新失败保留旧表格，不闪成空表 */}
          {logs.isError && !logs.data ? (
            <LoadError error={logs.error} onRetry={() => void logs.refetch()} />
          ) : logs.data?.items.length === 0 ? (
            <Empty
              icon={<ScrollText size={36} />}
              filtered={hasFilters}
              title={t(hasFilters ? 'empty.filtered.logs.title' : 'empty.logs.title')}
              hint={t(hasFilters ? 'empty.filtered.logs.hint' : 'empty.logs.hint')}
              action={
                hasFilters ? (
                  <Button size="sm" variant="outline" onClick={reset}>
                    {t('common.clearFilters')}
                  </Button>
                ) : undefined
              }
            />
          ) : (
            <DataTable
              columns={columns}
              rows={logs.data?.items ?? []}
              rowKey={(l) => l.id}
              minWidth={720}
              onRowClick={setSelected}
              rowProps={() => ({ 'aria-haspopup': 'dialog' })}
              rowClassName={(l) => (selected?.id === l.id ? 'bg-brand-subtle' : '')}
              columnVisibility={columnVisibility}
              onColumnVisibilityChange={setColumnVisibility}
              scrollToTopOn={page}
            />
          )}
        </ContentSwap>
        <Pagination
          page={page}
          totalPages={totalPages}
          total={total}
          pageSize={pageSize}
          onPageChange={setPage}
          onPageSizeChange={(size) => {
            setPageSize(size)
            setPage(1)
          }}
        />
      </Card>

      <LogDrawer log={selected} onClose={() => setSelected(null)} onFilter={applyDetailFilter} />
    </div>
  )
}

function LogDrawer({ log, onClose, onFilter }: { log: RequestLog | null; onClose: () => void; onFilter: (patch: DetailFilter) => void }) {
  return (
    <Drawer open={!!log} onClose={onClose} title={tf('logs.detail.title', { id: log?.id ?? '' })} wide>
      {log && <LogDetail key={log.id} log={log} onFilter={onFilter} />}
    </Drawer>
  )
}

// 日志详情：摘要带先回答「成败 / 模型 / 渠道 / 耗时 / 成本」；下方分组只放摘要带没有的信息，同一事实不出现第二次。
function LogDetail({ log, onFilter }: { log: RequestLog; onFilter: (patch: DetailFilter) => void }) {
  const ok = log.status_code >= 200 && log.status_code < 400
  const failed = !ok
  const tone = httpStatusTone(log.status_code)
  const last = lastAttempt(log.retry_trace)
  const channelID = log.channel_id || last?.channel_id
  const keyID = log.key_id || last?.key_id
  // 失败请求没有命中渠道，摘要带直接给最后尝试的渠道并标注
  const channelLabel =
    log.channel_name ||
    (last?.channel_name ? tf('logs.detail.lastAttemptOf', { channel: last.channel_name, note: t('logs.detail.lastAttempt') }) : '')
  const chain = modelChain(log)
  // 顶层错误为空（如上游 400 直通只落在轨迹里）时，用最后一次真实尝试的错误兜底，历史日志同样能看到原因
  const errorType = log.error_type || last?.error_type || ''
  const errorMessage = log.error_message || last?.error_message || ''
  const upstream = describeUpstreamError(errorMessage)
  // 上游 request_id 单独拎出来：找供应商工单时直接复制
  const upstreamRequestId = /request_id["':\s]+([A-Za-z0-9-]{8,})/i.exec(errorMessage)?.[1]
  // 成功但输入 / 输出 token 均为 0：上游没有返回 usage，Token 数字不可信（口径与用量页 no_usage_requests 一致）
  const noUsage = ok && (log.prompt_tokens || 0) + (log.completion_tokens || 0) === 0
  const attempts = log.retry_trace ?? []
  const client = shortClient(log.user_agent)
  // 失败请求不结算 usage：Token 一律显示「—」，不用 0 冒充已知值
  const tokenCell = (n: number | null | undefined) => (failed ? '—' : fmtInt(n))
  const tint =
    tone === 'success'
      ? 'border-success-border bg-success-subtle'
      : tone === 'warning'
        ? 'border-warning-border bg-warning-subtle'
        : 'border-danger-border bg-danger-subtle'
  const copyDiagnostics = async () => {
    const copied = await copyText(diagnosticsText(log, { type: errorType, message: errorMessage }, chain, channelLabel, keyID))
    notify.success(copied ? t('common.copied') : t('toast.failed'))
  }
  // 2xx 上的 error_type 是结算标记（usage_missing 等）：只写日志、不影响使用，用中性「结算说明」呈现，不冒充失败（T206）
  const settlementOnly = ok && (errorType !== '' || errorMessage !== '')
  const errorSection =
    errorType || errorMessage ? (
      <Disclosure
        title={settlementOnly ? t('logs.section.settlement') : t('logs.section.error')}
        badge={
          <Badge tone={kindTone(errorType)} compact>
            {kindText(errorType)}
          </Badge>
        }
      >
        <Alert
          tone={settlementOnly ? 'neutral' : 'danger'}
          data-upstream="true"
          title={settlementOnly ? kindText(errorType) || undefined : (upstreamSummary(upstream.text) ?? undefined)}
          action={errorMessage ? <CopyButton compact value={errorMessage} label={t('logs.error.copy')} /> : undefined}
        >
          {!settlementOnly && upstream.code && (
            <div className="mb-1">
              <Badge tone="neutral" compact>
                {tf('retry.upstreamCode', { code: upstream.code })}
              </Badge>
            </div>
          )}
          {upstreamRequestId && (
            <div className="mb-2 flex flex-wrap items-center gap-1.5 text-xs">
              <span className="text-subtle">{t('logs.detail.requestId')}</span>
              <code className="break-all font-mono text-foreground-soft">{upstreamRequestId}</code>
              <CopyButton compact value={upstreamRequestId} label={t('common.copy')} side="left" />
            </div>
          )}
          {upstream.text ? <ErrorBlock text={upstream.text} /> : null}
        </Alert>
      </Disclosure>
    ) : null

  // 分区顺序即排障顺序：摘要（成败 / 模型 / 渠道 / 耗时）→ 错误（为什么失败）→ 重试轨迹（在哪一步）→ 用量（消耗多少）→ 上下文（谁发的）
  return (
    <div className="space-y-[var(--eg-control-gap)]">
      <section className={`rounded-lg border p-3 ${tint}`}>
        <div className="flex flex-wrap items-center gap-2">
          <StatusBadge tone={tone}>
            {log.status_code} {ok ? t('logs.detail.success') : t('logs.detail.failed')}
          </StatusBadge>
          {log.stream && (
            <Badge tone="neutral" compact>
              {t('log.field.stream')}
            </Badge>
          )}
          <SourceBadge source={log.source} compact />
          <span className="text-xs text-muted-foreground">
            <TimeText iso={log.created_at} />
          </span>
          <span className="ml-auto font-mono text-xs text-subtle">#{log.id}</span>
        </div>
        <div className="mt-2 flex flex-wrap items-center gap-1.5">
          {chain.map((seg, i) => (
            <span key={`${seg.role}-${seg.model}`} className="inline-flex items-center gap-1">
              {i > 0 && <ArrowRight size={12} className="text-subtle" aria-hidden="true" />}
              <span
                title={
                  seg.role === 'original'
                    ? t('log.field.originalModel')
                    : seg.role === 'upstream'
                      ? t('table.upstreamModel')
                      : t('table.model')
                }
                className={`break-all font-mono text-sm ${seg.role === 'public' ? 'font-semibold text-foreground' : 'text-muted-foreground'}`}
              >
                {seg.model}
              </span>
            </span>
          ))}
          <CopyButton compact value={log.upstream_model || log.model} label={t('common.copy')} side="bottom" />
        </div>
        <div className="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
          <span>
            {t('table.channel')}
            {colon()}
            <span className="font-medium text-foreground-soft">{channelLabel || '—'}</span>
          </span>
          <span>
            {t('log.field.keyId')} <span className="font-medium text-foreground-soft">{keyID ? `#${keyID}` : '—'}</span>
          </span>
          <span>
            {t('table.token')}
            {colon()}
            <span className="font-medium text-foreground-soft">{log.token_name || '—'}</span>
          </span>
          {client && (
            <span>
              {t('logs.detail.client')}
              {colon()}
              <span className="font-medium text-foreground-soft">{client}</span>
            </span>
          )}
        </div>
        <dl className="mt-3 grid grid-cols-3 gap-2">
          <SummaryStat label={t('table.firstToken')} value={fmtMs(log.first_token_ms || undefined)} />
          <SummaryStat label={t('table.totalMs')} value={fmtMs(log.total_ms || undefined)} />
          <SummaryStat label={t('log.field.totalTokens')} value={failed ? '—' : fmtInt(log.total_tokens || 0)} />
        </dl>
        <div className="mt-3 flex flex-wrap gap-2 border-t border-line-strong/50 pt-3">
          <Button size="sm" variant="outline" className="bg-surface" onClick={() => void copyDiagnostics()}>
            <Copy size={12} /> {t('logs.detail.copyDiagnostics')}
          </Button>
          {channelID ? (
            <Button size="sm" variant="outline" className="bg-surface" onClick={() => onFilter({ channel_id: String(channelID) })}>
              <Filter size={12} /> {t('logs.detail.filterChannel')}
            </Button>
          ) : null}
          {log.token_id ? (
            <Button size="sm" variant="outline" className="bg-surface" onClick={() => onFilter({ token_id: String(log.token_id) })}>
              <Filter size={12} /> {t('logs.detail.filterToken')}
            </Button>
          ) : null}
          <Button size="sm" variant="outline" className="bg-surface" onClick={() => onFilter({ model: log.model })}>
            <Filter size={12} /> {t('logs.detail.filterModel')}
          </Button>
        </div>
      </section>

      {errorSection}

      <Disclosure
        title={t('logs.trace.title')}
        badge={
          attempts.length > 1 ? (
            <Badge tone="warning" compact>
              {tf('logs.retryCount', { n: attempts.length })}
            </Badge>
          ) : undefined
        }
      >
        <RetryTimeline attempts={log.retry_trace} />
      </Disclosure>

      <Disclosure title={t('logs.section.usage')}>
        <div className="grid grid-cols-3 gap-2">
          <TokenStat label={t('log.field.promptTokens')} value={tokenCell(log.prompt_tokens)} />
          <TokenStat label={t('log.field.completionTokens')} value={tokenCell(log.completion_tokens)} />
          <TokenStat label={t('log.field.totalTokens')} value={tokenCell(log.total_tokens || 0)} />
          {!!log.cached_tokens && <TokenStat label={t('log.field.cachedTokens')} value={fmtInt(log.cached_tokens)} />}
          {!!log.cache_write_tokens && <TokenStat label={t('log.field.cacheWriteTokens')} value={fmtInt(log.cache_write_tokens)} />}
          {!!log.reasoning_tokens && <TokenStat label={t('log.field.reasoningTokens')} value={fmtInt(log.reasoning_tokens)} />}
        </div>
        {failed ? (
          <Alert tone="neutral" className="mt-2">
            <p>{t('logs.detail.failedNoUsage')}</p>
          </Alert>
        ) : noUsage ? (
          <Alert tone="neutral" className="mt-2">
            <p>{t('logs.detail.noUsage')}</p>
          </Alert>
        ) : null}
      </Disclosure>

      <Disclosure title={t('logs.section.context')} defaultOpen={false}>
        <FieldGrid
          rows={[
            { label: t('logs.detail.time'), value: fmtDateTimeFull(log.created_at) },
            { label: t('logs.detail.timeUtc'), value: log.created_at, mono: true, copy: log.created_at },
            { label: t('log.field.clientIP'), value: log.ip || '—', mono: true, copy: log.ip || undefined },
            { label: t('log.field.userAgent'), value: log.user_agent || '—', mono: true, copy: log.user_agent || undefined, wide: true },
            { label: t('log.field.configOverride'), value: log.config_override || '—', mono: true, wide: true },
            { label: t('log.field.tokenId'), value: log.token_id ? `#${log.token_id}` : '—' },
          ]}
        />
      </Disclosure>
    </div>
  )
}

/** 客户端短名：UA 第一段（`Codex Desktop/0.174.0-alpha.17 (Windows …)` → `Codex Desktop/0.174.0-alpha.17`），全文留在请求上下文。 */
function shortClient(ua: string | null | undefined): string {
  const head = (ua ?? '').split(' (')[0].trim()
  return head.length > 48 ? `${head.slice(0, 48)}…` : head
}

/** 诊断信息纯文本：贴到工单 / 聊天里就能看懂一条请求的来龙去脉；不含任何密钥（令牌名不是密钥）。 */
function diagnosticsText(
  log: RequestLog,
  error: { type: string; message: string },
  chain: { model: string }[],
  channelLabel: string,
  keyID: number | undefined,
): string {
  const ok = log.status_code >= 200 && log.status_code < 400
  const lines = [
    tf('logs.detail.title', { id: log.id }),
    `${t('logs.detail.timeUtc')}: ${log.created_at}`,
    `${t('table.status')}: ${log.status_code} ${ok ? t('logs.detail.success') : t('logs.detail.failed')}${log.stream ? ` · ${t('log.field.stream')}` : ''}`,
    `${t('table.model')}: ${chain.map((seg) => seg.model).join(' → ')}`,
    `${t('table.channel')}: ${channelLabel || '—'}${keyID ? ` · ${t('log.field.keyId')} #${keyID}` : ''}`,
    `${t('table.token')}: ${log.token_name || '—'}`,
    `${t('log.field.userAgent')}: ${log.user_agent || '—'}`,
    `${t('log.field.clientIP')}: ${log.ip || '—'}`,
    `${t('table.firstToken')}: ${fmtMs(log.first_token_ms || undefined)} · ${t('table.totalMs')}: ${fmtMs(log.total_ms || undefined)}`,
    `${t('log.field.totalTokens')}: ${ok ? fmtInt(log.total_tokens || 0) : '—'} (${t('log.field.promptTokens')} ${ok ? fmtInt(log.prompt_tokens) : '—'} / ${t('log.field.completionTokens')} ${ok ? fmtInt(log.completion_tokens) : '—'})`,
  ]
  if (error.type || error.message) {
    lines.push(`${t('logs.section.error')}: ${error.type ? kindText(error.type) : ''}`.trim())
    if (error.message) lines.push(error.message)
  }
  const attempts = log.retry_trace ?? []
  if (attempts.length > 0) lines.push(`${t('logs.trace.title')}:`)
  for (const a of attempts) {
    const head = [
      tf('retry.attempt', { n: a.attempt }),
      a.channel_name || '—',
      a.key_id ? `key #${a.key_id}` : '',
      a.status_code ? `HTTP ${a.status_code}` : '',
      fmtMs(a.elapsed_ms),
    ]
      .filter(Boolean)
      .join(' · ')
    const reason =
      a.error_type || a.error_message
        ? `\n    ${[a.error_type ? kindText(a.error_type) : '', a.error_message ?? ''].filter(Boolean).join(' ')}`
        : ''
    lines.push(`  ${head}${reason}`)
  }
  return lines.join('\n')
}
/** 模型映射链：原始模型（仅降级时存在）→ 对外模型 → 上游模型；相邻重名合并。 */
function modelChain(log: RequestLog): { model: string; role: 'original' | 'public' | 'upstream' }[] {
  const chain: { model: string; role: 'original' | 'public' | 'upstream' }[] = [{ model: log.model, role: 'public' }]
  if (log.original_model && log.original_model !== log.model) chain.unshift({ model: log.original_model, role: 'original' })
  if (log.upstream_model && log.upstream_model !== log.model) chain.push({ model: log.upstream_model, role: 'upstream' })
  return chain
}

/** 非 API 来源的请求（调试台 / 令牌验证）在列表行与详情页打来源徽标；API 来源不标。 */
const SOURCE_BADGE_KEYS: Record<string, MessageKey> = {
  playground: 'log.source.playground',
  token_verify: 'log.source.token_verify',
}

function SourceBadge({ source, compact = false, className = '' }: { source?: string; compact?: boolean; className?: string }) {
  const key = source ? SOURCE_BADGE_KEYS[source] : undefined
  if (!key) return null
  return (
    <Badge tone="brand" compact={compact} className={className}>
      {t(key)}
    </Badge>
  )
}

function SummaryStat({ label, value, muted = false }: { label: string; value: string; muted?: boolean }) {
  return (
    <div className="rounded-md bg-surface px-2.5 py-1.5">
      <dt className="text-[11px] text-subtle">{label}</dt>
      <dd className={`mt-0.5 text-sm font-semibold tabular-nums ${muted ? 'text-warning-text' : 'text-foreground'}`}>{value}</dd>
    </div>
  )
}

function TokenStat({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-md bg-surface-soft px-2.5 py-1.5">
      <div className="text-[11px] text-subtle">{label}</div>
      <div className="mt-0.5 text-sm font-semibold tabular-nums text-foreground">{value}</div>
    </div>
  )
}

type FieldRow = { label: string; value: ReactNode; mono?: boolean; copy?: string; wide?: boolean }

/** 键值网格：单列标签 / 单列值，窄屏单列、宽屏两列；带 copy 的行在值旁给出复制图标。 */
function FieldGrid({ rows }: { rows: FieldRow[] }) {
  return (
    <dl className="grid grid-cols-1 gap-x-4 text-xs sm:grid-cols-2">
      {rows.map((row) => (
        <div
          key={row.label}
          className={`group flex min-w-0 items-center justify-between gap-3 border-b border-line-soft py-1.5 ${row.wide ? 'sm:col-span-2' : ''}`}
        >
          <dt className="shrink-0 text-subtle">{row.label}</dt>
          <dd className="flex min-w-0 items-center gap-1">
            <span className={`min-w-0 break-all text-right text-foreground-soft ${row.mono ? 'font-mono text-[11px]' : 'tabular-nums'}`}>
              {row.value}
            </span>
            {row.copy && (
              <CopyButton compact value={row.copy} className="opacity-60 group-hover:opacity-100 group-focus-within:opacity-100" />
            )}
          </dd>
        </div>
      ))}
    </dl>
  )
}

/** 错误正文：超过 240 字先折叠为 6 行，可展开；与重试轨迹的尝试级错误同一口径（T204）。 */
function ErrorBlock({ text }: { text: string }) {
  const [expanded, setExpanded] = useState(false)
  const long = text.length > 240
  return (
    <>
      <div
        data-upstream="true"
        className={`whitespace-pre-wrap break-all font-mono text-[11px] leading-5 ${long && !expanded ? 'line-clamp-6' : ''}`}
      >
        {text}
      </div>
      {long && (
        <Button
          size="sm"
          variant="ghost"
          className="mt-1 -ml-2 h-7 px-2 text-[11px]"
          aria-expanded={expanded}
          onClick={() => setExpanded(!expanded)}
        >
          {expanded ? <ChevronUp size={12} /> : <ChevronDown size={12} />}
          {expanded ? t('logs.error.collapse') : t('logs.error.expand')}
        </Button>
      )}
    </>
  )
}
