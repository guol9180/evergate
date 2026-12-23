import { useState } from 'react'
import { parseAsInteger, parseAsIsoDateTime, parseAsString, useQueryState } from 'nuqs'
import { endOfDay, startOfDay } from 'date-fns'
import type { DateRange } from 'react-day-picker'
import { Download, RefreshCw, RotateCcw, ScrollText } from 'lucide-react'
import { buildLogQuery, downloadAdminFile, useChannels, useLogModels, useLogs, useTokens } from '../api/hooks'
import {
  Badge,
  Button,
  Card,
  Checkbox,
  ContentSwap,
  Empty,
  Field,
  IconButton,
  LoadError,
  PageHeader,
  Pagination,
  Select,
  SkeletonRows,
  Switch,
  Tooltip,
} from '../components/ui'
import { DataTable, DataTableColumnToggle, type DataTableColumn, DateRangePicker, TimeText } from '../components/ui-ext'
import type { ColumnVisibilityState } from '@tanstack/react-table'
import { notify } from '../components/Toaster'
import { lastAttempt } from '../components/RetryTimeline'
import type { RequestLog } from '../api/types'
import { fmtMs, statusTone } from '../lib/format'
import { usePageTitle } from '../lib/usePageTitle'
import { modelFacetOptions } from '../lib/logModels'
import { t, tf } from '../lib/i18n'
import { LogDrawer, SourceBadge, type DetailFilter } from './LogsDetail'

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
  const effectivePageSize = pageSize >= 1 && pageSize <= 100 ? pageSize : 20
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
  const logs = useLogs({ ...filters, page, page_size: effectivePageSize }, autoRefresh ? AUTO_REFRESH_MS : false)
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
  const totalPages = Math.max(1, Math.ceil(total / effectivePageSize))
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
          pageSize={effectivePageSize}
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
