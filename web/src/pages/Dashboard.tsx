import { useMemo, useState } from 'react'
import NumberFlow, { type Format } from '@number-flow/react'
import { Link } from 'react-router-dom'
import { Activity, AlertTriangle, ArrowRight, Coins, Download, KeyRound, Plug, TowerControl, Waypoints, Zap } from 'lucide-react'
import { useChannels, useLogsStats, useTokens, useUpdateStatus } from '../api/hooks'
import { Alert, Button, Card, ContentSwap, Empty, LoadError, PageHeader, PageSkeleton, StatusBadge } from '../components/ui'
import { TimeText } from '../components/ui-ext'
import { DataTable } from '../components/ui-ext'
import { FailoverCard } from '../components/FailoverCard'
import { UpdateDialog } from '../components/UpdateDialog'
import { channelStateTone, fmtInt, fmtMs, stateLabel, statusRank } from '../lib/format'

/** 概览 KPI 的今日 Token 用紧凑写法（12.3k / 4.5M），与 KPI 卡的视觉密度匹配。 */
function fmtTokensShort(n: number): string {
  if (n >= 1_000_000) return ` ${Number((n / 1_000_000).toFixed(1))}M `
  if (n >= 1_000) return ` ${Number((n / 1_000).toFixed(1))}k `
  return String(n)
}
import { upstreamLabel } from '../lib/upstream'
import { currentBasePath } from '../lib/runtime'
import { usePageTitle } from '../lib/usePageTitle'
import { t, tf } from '../lib/i18n'

export default function Dashboard() {
  usePageTitle(t('page.dashboard.title'))
  const channels = useChannels()
  const tokens = useTokens()
  const update = useUpdateStatus()
  const [updateOpen, setUpdateOpen] = useState(false)
  const todayStart = useMemo(() => {
    const d = new Date()
    d.setHours(0, 0, 0, 0)
    return d.toISOString()
  }, [])
  // 成功率/延迟来自后端全量聚合，而不是最新 100 条（T75 修复口径）。
  const stats = useLogsStats({ start: todayStart })

  const chs = useMemo(() => channels.data?.items ?? [], [channels.data?.items])
  const tokenItems = tokens.data?.items ?? []
  const s = stats.data?.stats

  const facts = useMemo(() => {
    const models = new Set<string>()
    chs.forEach((c) => (c.models || []).forEach((m) => models.add(m)))
    return {
      channels: chs.length,
      models: models.size,
      keys: chs.reduce((sum, c) => sum + c.key_count, 0),
    }
  }, [chs])

  // 额度预警：剩余 ≤20% 且设置了额度的令牌。
  const lowQuotaTokens = tokenItems.filter((tok) => tok.quota > 0 && tok.remaining_quota / tok.quota <= 0.2)
  const baseURL = `${window.location.origin}${currentBasePath() || ''}/v1`

  const updateBanner = update.data?.update_available ? (
    <Alert
      tone="info"
      title={tf('dashboard.update.available', { version: String(update.data.latest_version) })}
      action={
        <Button size="sm" onClick={() => setUpdateOpen(true)}>
          <Download size={14} /> {t('dashboard.update.now')}
        </Button>
      }
    >
      <p>{t('dashboard.update.desc')}</p>
      {update.data.release_url && (
        <a
          href={update.data.release_url}
          target="_blank"
          rel="noreferrer"
          className="mt-1 inline-block font-medium underline-offset-2 hover:underline"
        >
          {t('dashboard.update.notes')}
        </a>
      )}
    </Alert>
  ) : null

  const quotaBanner =
    lowQuotaTokens.length > 0 ? (
      <Alert
        tone="warning"
        action={
          <Link to="/tokens" className="font-medium underline underline-offset-2">
            {t('dashboard.lowQuota.adjust')}
          </Link>
        }
      >
        {tf('dashboard.lowQuota.title', { count: lowQuotaTokens.length })}
        {lowQuotaTokens
          .slice(0, 3)
          .map((tok) => tf('dashboard.lowQuota.item', { name: tok.name, remaining: fmtInt(tok.remaining_quota) }))
          .join(', ')}
        {lowQuotaTokens.length > 3 ? t('dashboard.lowQuota.more') : ''}
      </Alert>
    ) : null

  const pageHeader = (
    <PageHeader
      title={t('page.dashboard.title')}
      description={t('page.dashboard.desc')}
      actions={
        <span className="text-xs text-subtle">
          {update.isPending
            ? t('dashboard.version.checking')
            : update.data?.development
              ? t('dashboard.version.dev')
              : tf('dashboard.version.current', { version: String(update.data?.current_version ?? t('common.unknown')) })}
        </span>
      }
    />
  )

  // 引导状态机：零渠道 → 有渠道零 key → 零令牌 → 零请求；每一步保留上下文直到第一次成功请求。
  // 接口失败或仍在加载时不下结论：失败给可重试的错误态，避免把「没加载到」误报成「还没有」。
  const onboarding =
    channels.isError || tokens.isError ? (
      <LoadError
        error={channels.error ?? tokens.error}
        onRetry={() => {
          void channels.refetch()
          void tokens.refetch()
        }}
      />
    ) : channels.isPending || tokens.isPending ? null : chs.length === 0 ? (
      <Card className="p-10">
        <Empty
          icon={<TowerControl size={40} />}
          title={t('dashboard.welcome.title')}
          hint={t('dashboard.welcome.hint')}
          action={
            <Link to="/channels" className="inline-flex items-center gap-1 text-sm font-medium text-brand-text hover:underline">
              {t('dashboard.openChannels')} <ArrowRight size={12} aria-hidden="true" />
            </Link>
          }
        />
        <ol className="mx-auto max-w-md space-y-3 text-sm">
          {[
            { n: 1, text: t('dashboard.onboarding.step1'), to: '/channels' },
            { n: 2, text: t('dashboard.onboarding.step2'), to: '/channels' },
            { n: 3, text: t('dashboard.onboarding.step3'), to: '/tokens' },
            { n: 4, text: tf('dashboard.onboarding.step4', { url: baseURL }), to: null },
          ].map((step) => (
            <li key={step.n} className="flex items-center gap-3 rounded-lg border border-line px-4 py-3">
              <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-brand-subtle text-xs font-bold text-brand-text">
                {step.n}
              </span>
              <span className="flex-1 text-muted-foreground">{step.text}</span>
              {step.to && (
                <Link to={step.to} className="text-xs font-medium text-brand-text hover:underline">
                  {t('dashboard.onboarding.go')} <ArrowRight size={12} className="inline" aria-hidden="true" />
                </Link>
              )}
            </li>
          ))}
        </ol>
        <p className="mx-auto mt-3 max-w-md text-xs text-subtle">{t('dashboard.onboarding.backupHint')}</p>
      </Card>
    ) : facts.keys === 0 ? (
      <Card className="p-8">
        <Empty
          icon={<Plug size={36} />}
          title={t('dashboard.noKey.title')}
          hint={t('dashboard.noKey.hint')}
          action={
            <Link to="/channels" className="text-sm font-medium text-brand-text hover:underline">
              {t('dashboard.openChannels')} <ArrowRight size={12} className="inline" aria-hidden="true" />
            </Link>
          }
        />
      </Card>
    ) : tokenItems.length === 0 ? (
      <Card className="p-8">
        <Empty
          icon={<KeyRound size={36} />}
          title={t('dashboard.noToken.title')}
          hint={t('dashboard.noToken.hint')}
          action={
            <Link to="/tokens" className="text-sm font-medium text-brand-text hover:underline">
              {t('dashboard.openTokens')} <ArrowRight size={12} className="inline" aria-hidden="true" />
            </Link>
          }
        />
      </Card>
    ) : s && s.total === 0 ? (
      <Card className="p-6">
        <div className="flex flex-wrap items-center gap-3 text-sm">
          <Waypoints size={18} className="shrink-0 text-brand-text" aria-hidden="true" />
          <span className="text-foreground-soft">
            {/* 占位 URL 以 <code> 呈现：按 {url} 切片后拼装，文案本身仍走字典 */}
            {t('dashboard.noRequests.text')
              .split('{url}')
              .map((part, index, parts) => (
                <span key={index}>
                  {part}
                  {index < parts.length - 1 && <code className="rounded bg-surface-strong px-1.5 py-0.5 font-mono text-xs">{baseURL}</code>}
                </span>
              ))}
          </span>
          <Link to="/tokens" className="font-medium text-brand-text hover:underline">
            {t('dashboard.noRequests.tokens')}
          </Link>
        </div>
      </Card>
    ) : null

  const abnormal = [...chs].sort((a, b) => {
    const rank = statusRank(a.status) - statusRank(b.status)
    if (rank !== 0) return rank
    if (a.priority !== b.priority) return a.priority - b.priority
    return a.id - b.id
  })

  // KPI 卡片：纯数字走 number-flow 滚动，时长等非纯数字保持文本
  // 今日三张卡可点到用量页的「今天」（与概览同一本地日口径）；异常渠道卡不跳，渠道页没有 URL 预筛
  const kpis: ({ label: string; icon: typeof Activity; to?: string } & (
    { flow: number; suffix?: string; format?: Format } | { text: string }
  ))[] = [
    { label: t('dashboard.kpi.today'), flow: s?.total ?? 0, icon: Activity, to: '/usage?range=today' },
    // 接口给的是已乘 100 的百分数（87.5 = 87.5%），只补后缀，不再按 percent 格式化
    {
      label: t('dashboard.kpi.successRate'),
      flow: s?.success_rate ?? 0,
      suffix: '%',
      format: { maximumFractionDigits: 1 },
      icon: Zap,
      to: '/usage?range=today',
    },
    {
      label: t('dashboard.kpi.todayTokens'),
      text: s ? fmtTokensShort(s.tokens_in + s.tokens_out) : '—',
      icon: Coins,
      to: '/usage?range=today',
    },
    { label: t('dashboard.kpi.abnormal'), flow: chs.filter((c) => c.status !== 'active').length, icon: AlertTriangle },
  ]

  return (
    <div className="eg-page-stack">
      {pageHeader}
      <ContentSwap loading={channels.isPending} skeleton={<PageSkeleton />}>
        <div className="eg-page-stack">
          {/* 横幅紧跟页头：先知道"这是哪一页"，再读"这一页有什么要注意的" */}
          {updateBanner}
          {quotaBanner}
          {onboarding}

          {/* 事实条：列数与下方 KPI 网格同步，分段线落在卡片间隙上；1px 网格间隙透出容器底色即分隔线 */}
          <div className="grid grid-cols-2 gap-px overflow-hidden rounded-xl border border-line bg-line min-[1100px]:grid-cols-4">
            {[
              { value: facts.channels, label: t('dashboard.fact.channels') },
              { value: facts.models, label: t('dashboard.fact.models') },
              { value: facts.keys, label: t('dashboard.fact.keys') },
              { value: tokenItems.length, label: t('dashboard.fact.tokens') },
            ].map((item) => (
              <div key={item.label} className="flex min-w-0 items-baseline gap-2 bg-surface-soft px-4 py-3">
                <NumberFlow value={item.value} className="text-lg font-semibold tabular-nums text-foreground" />
                <span className="truncate text-sm text-muted-foreground">{item.label}</span>
              </div>
            ))}
          </div>

          {/* 今日卡片 */}
          {stats.isError && !stats.data && (
            <LoadError error={stats.error} onRetry={() => void stats.refetch()} title={t('loadFailed.stats')} />
          )}
          <div className="eg-grid eg-grid-kpi">
            {kpis.map((c) => {
              const body = (
                <>
                  <div className="flex items-center gap-2 text-xs text-muted-foreground transition-colors group-hover:text-brand-text">
                    <c.icon size={14} className="text-subtle" aria-hidden="true" />
                    {c.label}
                  </div>
                  <div className="mt-1 text-2xl font-bold text-foreground">
                    {/* 数字用 number-flow 滚动（自动尊重减少动态偏好）；非纯数字（时长）保持文本 */}
                    {'flow' in c ? <NumberFlow value={c.flow} suffix={c.suffix} format={c.format} /> : c.text}
                  </div>
                </>
              )
              return c.to ? (
                <Link key={c.label} to={c.to} className="group block rounded-xl outline-none focus-visible:ring-2 focus-visible:ring-brand">
                  <Card className="p-4">{body}</Card>
                </Link>
              ) : (
                <Card key={c.label} className="p-4">
                  {body}
                </Card>
              )
            })}
          </div>

          {/* 故障切换：今天网关挡了多少故障、挡成了没有；与日志「仅看发生过切换」同口径 */}
          <FailoverCard stats={s} />

          {/* 渠道健康列表（HealthSummaryStrip 模式） */}
          {chs.length > 0 && (
            <Card flush>
              <div className="eg-card-fluid flex items-center justify-between border-b border-line-soft">
                <h3 className="text-sm font-semibold text-foreground">{t('dashboard.health.title')}</h3>
                <Link to="/channels" className="text-xs text-brand-text hover:underline">
                  {t('dashboard.health.manage')}
                </Link>
              </div>
              <DataTable
                columns={[
                  { id: 'name', header: t('table.channel'), className: 'font-medium', sortKey: (c) => c.name, cell: (c) => c.name },
                  {
                    id: 'status',
                    header: t('table.status'),
                    sortKey: (c) => statusRank(c.status),
                    cell: (c) => (
                      <StatusBadge tone={channelStateTone(c.status)}>
                        <span title={c.last_probe_error || undefined}>{stateLabel(c.status)}</span>
                      </StatusBadge>
                    ),
                  },
                  {
                    id: 'type',
                    header: t('table.type'),
                    className: 'hidden text-muted-foreground min-[1120px]:table-cell',
                    sortKey: (c) => c.type,
                    cell: (c) => c.type,
                  },
                  {
                    id: 'priority',
                    header: t('table.priority'),
                    className: 'hidden min-[1200px]:table-cell',
                    sortKey: (c) => c.priority,
                    cell: (c) => c.priority,
                  },
                  {
                    id: 'keys',
                    header: t('table.keys'),
                    sortKey: (c) => c.available_key_count,
                    cell: (c) => (
                      <>
                        <span className="font-medium">{c.available_key_count}</span>
                        <span className="text-subtle"> / {c.key_count}</span>
                      </>
                    ),
                  },
                  {
                    id: 'models',
                    header: t('table.models'),
                    sortKey: (c) => (c.models || []).length,
                    cell: (c) => (c.models || []).length,
                  },
                  {
                    id: 'lastProbe',
                    header: t('table.lastProbe'),
                    className: 'hidden text-xs text-muted-foreground min-[1280px]:table-cell',
                    sortKey: (c) => c.last_probe_at ?? '',
                    cell: (c) =>
                      c.last_probe_at ? (
                        <>
                          <TimeText iso={c.last_probe_at} /> · {fmtMs(c.last_probe_latency_ms)}
                        </>
                      ) : (
                        t('common.notProbed')
                      ),
                  },
                  {
                    id: 'error',
                    header: t('table.errorSummary'),
                    className: 'hidden max-w-56 min-[1180px]:table-cell',
                    cell: (c) => (
                      <div
                        className="truncate text-xs text-subtle"
                        title={c.last_probe_error || undefined}
                        data-upstream={c.last_probe_error ? 'true' : undefined}
                      >
                        {c.last_probe_error ? upstreamLabel(c.last_probe_error) : '—'}
                      </div>
                    ),
                  },
                  {
                    id: 'updated',
                    header: t('table.updatedAt'),
                    className: 'hidden text-xs text-subtle min-[1280px]:table-cell',
                    sortKey: (c) => c.updated_at,
                    cell: (c) => <TimeText iso={c.updated_at} />,
                  },
                ]}
                rows={abnormal}
                rowKey={(c) => c.id}
                minWidth={620}
                className="lg:min-w-0"
              />
            </Card>
          )}
        </div>
      </ContentSwap>
      <UpdateDialog open={updateOpen} onClose={() => setUpdateOpen(false)} status={update.data} />
    </div>
  )
}
