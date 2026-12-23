import { useEffect, useRef, useState } from 'react'
import { arrayMove } from '@dnd-kit/sortable'
import { AlertTriangle, ChevronDown, ChevronRight, KeyRound, Pencil, Plug, Plus, RefreshCw, Trash2 } from 'lucide-react'
import {
  useBatchAddKeys,
  useChannel,
  useChannels,
  useDeleteChannel,
  useDeleteKey,
  useReorderChannels,
  useSyncChannelCatalog,
  useTestChannel,
  useToggleChannel,
  useUpdateKey,
} from '../api/hooks'
import {
  Badge,
  Button,
  Card,
  ConfirmDialog,
  ContentSwap,
  Empty,
  ErrorText,
  IconButton,
  LoadError,
  PageHeader,
  SkeletonRows,
  StatusBadge,
  Switch,
  Textarea,
  Tooltip,
} from '../components/ui'
import { TimeText } from '../components/ui-ext'
import { DataTable, DataTableColumnToggle, type DataTableColumn, NumberField } from '../components/ui-ext'
import { notify } from '../components/Toaster'
import ModelBreakerChips from '../components/ModelBreakerChips'
import type { Channel, ChannelCatalogDiff, ChannelDetail, TestResult } from '../api/types'
import type { ColumnVisibilityState } from '@tanstack/react-table'
import { PROTOCOL_LABELS, type BindableProtocol } from '../lib/channelPresets'
import { channelStateTone, fmtInt, fmtMs, fmtTime, formatRemainingSeconds, keyImportMessage, stateLabel, statusRank } from '../lib/format'
import { usePageTitle } from '../lib/usePageTitle'
import { t, tf } from '../lib/i18n'
import TestAllPanel from '../components/TestAllPanel'
import { errorMessage } from '../lib/errors'
import { upstreamLabel } from '../lib/upstream'
import { ChannelForm, protocolBadgeTone } from './ChannelForm'

export default function Channels() {
  usePageTitle(t('page.channels.title'))
  const channels = useChannels()
  const delChannel = useDeleteChannel()
  const delKey = useDeleteKey()
  const [editing, setEditing] = useState<Channel | 'new' | null>(null)
  const [expanded, setExpanded] = useState<number | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<Channel | null>(null)
  const [deleteKeyTarget, setDeleteKeyTarget] = useState<{ id: number; channelId: number; label: string } | null>(null)
  const [showTestAll, setShowTestAll] = useState(false)
  const toggle = useToggleChannel()
  const test = useTestChannel()
  const syncCatalog = useSyncChannelCatalog()
  // 每个渠道记住最近一次手动测试结果（单个 mutation 实例按 id 归档），不同行互不覆盖
  const [testResults, setTestResults] = useState<Record<number, TestResult>>({})
  const [columnVisibility, setColumnVisibility] = useState<ColumnVisibilityState>({})
  const columns: DataTableColumn<Channel>[] = [
    {
      id: 'expand',
      header: '',
      headerClassName: 'w-8',
      cell: (c) => (
        <IconButton
          label={expanded === c.id ? t('channels.collapseKeys') : t('channels.expandKeys')}
          onClick={() => setExpanded(expanded === c.id ? null : c.id)}
        >
          {expanded === c.id ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
        </IconButton>
      ),
    },
    {
      id: 'name',
      header: t('table.name'),
      className: 'max-w-[156px] font-medium',
      sortKey: (c) => c.name,
      cell: (c) => (
        <span className="block truncate" title={c.name}>
          {c.name}
        </span>
      ),
    },
    {
      id: 'status',
      header: t('table.status'),
      sortKey: (c) => statusRank(c.status),
      cell: (c) => {
        // 从未探测过的新渠道不能显示"正常"：状态列只反映健康度，探测前如实标注"未探测"
        const untested = !c.last_probe_at && c.status === 'active'
        const result = testResults[c.id]
        return (
          <div className="flex flex-col items-start gap-1">
            <StatusBadge tone={untested ? 'neutral' : channelStateTone(c.status)}>
              <span title={c.last_probe_error || undefined}>{untested ? t('common.notProbed') : stateLabel(c.status)}</span>
            </StatusBadge>
            {result && (
              <Badge
                compact
                tone={result.result === 'success' ? 'success' : result.result === 'inconclusive' ? 'neutral' : 'danger'}
                className="cursor-help"
                title={result.error || result.error_type || undefined}
              >
                {result.result === 'success'
                  ? tf('channels.test.success', { ms: result.latency_ms })
                  : result.result === 'inconclusive'
                    ? t('channels.test.inconclusive')
                    : t('channels.test.failed')}
              </Badge>
            )}
          </div>
        )
      },
    },
    {
      id: 'type',
      header: t('table.type'),
      className: 'hidden min-[1120px]:table-cell',
      hideable: true,
      sortKey: (c) => c.type,
      cell: (c) => <ChannelProtocolCell channel={c} />,
    },
    {
      id: 'priority',
      header: t('table.priority'),
      className: 'hidden min-[1180px]:table-cell',
      hideable: true,
      sortKey: (c) => c.priority,
      cell: (c) => c.priority,
    },
    // 权重只在同优先级多渠道间分流时才有意义；11 列在英文 1440 下最小内容宽已超出容器 21px，故放到 1500 起显示（列开关仍可手动打开）
    {
      id: 'weight',
      header: t('table.weight'),
      className: 'hidden min-[1500px]:table-cell',
      hideable: true,
      sortKey: (c) => c.weight,
      cell: (c) => c.weight,
    },
    {
      id: 'models',
      header: t('table.model'),
      sortKey: (c) => (c.models || []).length,
      cell: (c) => {
        const drift = catalogDrift(c.catalog_diff)
        return (
          <div>
            {(c.models || []).length}
            {drift && (
              <Tooltip side="top" content={<CatalogDriftDetail diff={c.catalog_diff} />}>
                <Badge compact tone="warning" className="mt-1 cursor-help">
                  <AlertTriangle size={11} /> {driftLabel(drift)}
                </Badge>
              </Tooltip>
            )}
          </div>
        )
      },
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
      id: 'lastProbe',
      header: t('table.lastProbe'),
      className: 'hidden max-w-44 min-[1360px]:table-cell',
      hideable: true,
      sortKey: (c) => c.last_probe_at ?? '',
      cell: (c) => (
        <div className="text-xs text-muted-foreground">
          {c.last_probe_at ? (
            <>
              <TimeText iso={c.last_probe_at} /> · {fmtMs(c.last_probe_latency_ms)}
            </>
          ) : (
            t('common.notProbed')
          )}
          {c.last_probe_error && (
            <div className="truncate text-xs text-subtle" title={c.last_probe_error} data-upstream="true">
              {c.last_probe_error}
            </div>
          )}
        </div>
      ),
    },
    {
      id: 'enabled',
      header: t('table.enabled'),
      cell: (c) => (
        <Switch
          checked={c.enabled}
          disabled={toggle.isPending && toggle.variables?.id === c.id}
          onChange={(enabled) => toggle.mutate({ id: c.id, enabled })}
          label={tf('channels.enableAria', { name: c.name })}
        />
      ),
    },
    {
      id: 'actions',
      header: <span className="block pr-2.5 text-right">{t('table.actions')}</span>,
      headerClassName: 'w-40',
      cell: (c) => (
        <div className="flex justify-end gap-1 whitespace-nowrap">
          <IconButton
            variant="outline"
            label={tf('channels.testAria', { name: c.name })}
            loading={test.isPending && test.variables === c.id}
            onClick={() => test.mutate(c.id, { onSuccess: (result) => setTestResults((prev) => ({ ...prev, [c.id]: result })) })}
          >
            <Plug size={13} />
          </IconButton>
          <IconButton
            variant="outline"
            label={tf('channels.catalog.syncAria', { name: c.name })}
            loading={syncCatalog.isPending && syncCatalog.variables === c.id}
            onClick={() =>
              syncCatalog.mutate(c.id, {
                onSuccess: ({ catalog_diff }) => {
                  const d = catalogDrift(catalog_diff)
                  if (!d) notify.success(t('channels.catalog.upToDate'))
                  else notify.info(tf('channels.catalog.synced', { added: d.added, removed: d.removed }))
                },
              })
            }
          >
            <RefreshCw size={13} />
          </IconButton>
          <IconButton label={tf('channels.editAria', { name: c.name })} onClick={() => setEditing(c)}>
            <Pencil size={13} />
          </IconButton>
          <IconButton label={tf('channels.deleteAria', { name: c.name })} danger onClick={() => setDeleteTarget(c)}>
            <Trash2 size={13} />
          </IconButton>
        </div>
      ),
    },
  ]

  // 列表按优先级排（越小越优先），同优先级再看状态；这样拖拽手柄的位置就对应调度顺序
  const items = [...(channels.data?.items ?? [])].sort(
    (a, b) => a.priority - b.priority || statusRank(a.status) - statusRank(b.status) || a.id - b.id,
  )
  const reorder = useReorderChannels()

  return (
    <div className="eg-page-stack">
      <PageHeader
        title={t('page.channels.title')}
        description={t('page.channels.desc')}
        actions={
          <>
            <DataTableColumnToggle
              columns={columns}
              visibility={columnVisibility}
              onChange={setColumnVisibility}
              label={t('table.columns')}
            />
            {/* 与「新建渠道」同尺寸：同一操作行里的按钮高度必须一致 */}
            <Button variant={showTestAll ? 'default' : 'outline'} onClick={() => setShowTestAll((v) => !v)} aria-pressed={showTestAll}>
              <Plug size={14} /> {t('common.testAll')}
            </Button>
            <Button onClick={() => setEditing('new')}>
              <Plus size={15} /> {t('page.channels.create')}
            </Button>
          </>
        }
      />
      {showTestAll && <TestAllPanel />}

      <Card>
        <ContentSwap loading={channels.isPending} skeleton={<SkeletonRows rows={4} className="eg-card-fluid" />}>
          {channels.isError ? (
            <LoadError error={channels.error} onRetry={() => void channels.refetch()} />
          ) : channels.data?.items.length === 0 ? (
            <Empty
              icon={<Plug size={36} />}
              title={t('empty.channels.title')}
              hint={t('empty.channels.hint')}
              action={
                <Button size="sm" onClick={() => setEditing('new')}>
                  <Plus size={14} /> {t('page.channels.create')}
                </Button>
              }
            />
          ) : (
            <DataTable
              columns={columns}
              rows={items}
              rowKey={(c) => c.id}
              minWidth={720}
              className="lg:min-w-0"
              columnVisibility={columnVisibility}
              onColumnVisibilityChange={setColumnVisibility}
              sortable={{
                onReorder: (from, to) => reorder.mutate(arrayMove(items, from, to).map((channel) => channel.id)),
                label: t('channels.reorder.handleAria'),
                hint: t('channels.reorder.hint'),
              }}
            />
          )}
        </ContentSwap>
      </Card>

      {expanded != null && (
        <KeysPanel channelId={expanded} onDeleteKey={(id, label) => setDeleteKeyTarget({ id, channelId: expanded, label })} />
      )}
      {editing && <ChannelForm channel={editing === 'new' ? null : editing} onClose={() => setEditing(null)} />}

      <ConfirmDialog
        open={deleteTarget != null}
        title={t('channels.delete.title')}
        danger
        confirmText={t('channels.delete.title')}
        loading={delChannel.isPending}
        message={tf('channels.delete.message', { name: deleteTarget?.name ?? '' })}
        onConfirm={() =>
          deleteTarget &&
          delChannel.mutate(deleteTarget.id, {
            onSuccess: () => {
              if (expanded === deleteTarget.id) setExpanded(null)
              notify.success(tf('toast.channel.deleted', { name: deleteTarget.name }))
              setDeleteTarget(null)
            },
          })
        }
        onCancel={() => setDeleteTarget(null)}
      />
      <ConfirmDialog
        open={deleteKeyTarget != null}
        title={t('channels.deleteKey.title')}
        danger
        confirmText={t('channels.deleteKey.confirm')}
        loading={delKey.isPending}
        message={tf('channels.deleteKey.message', { label: deleteKeyTarget?.label ?? '' })}
        onConfirm={() =>
          deleteKeyTarget &&
          delKey.mutate(
            { id: deleteKeyTarget.id, channelId: deleteKeyTarget.channelId },
            {
              onSuccess: () => {
                notify.success(t('toast.key.deleted'))
                setDeleteKeyTarget(null)
              },
            },
          )
        }
        onCancel={() => setDeleteKeyTarget(null)}
      />
    </div>
  )
}

/** 有差异才提示：新增 / 下线任一非零。 */
// 渠道列表类型列：单协议徽标 + 历史多协议标记（T170）
function ChannelProtocolCell({ channel }: { channel: Channel }) {
  const protocol = channelProtocolLabel(channel)
  return (
    <div className="flex flex-col gap-1">
      <span className="inline-block max-w-[96px] truncate text-muted-foreground" title={channel.type}>
        {channel.type}
      </span>
      <div className="flex flex-wrap items-center gap-1 whitespace-nowrap">
        {channel.legacy_multiprotocol ? (
          <>
            <Badge compact tone="warning" title={t('channels.legacy.desc')}>
              {t('channels.legacy.badge')}
            </Badge>
            {channel.supports_anthropic && (
              <Badge compact tone="brand">
                Messages
              </Badge>
            )}
            {channel.supports_responses && (
              <Badge compact tone="info">
                Responses
              </Badge>
            )}
            {channel.supports_gemini && (
              <Badge compact tone="success">
                Gemini
              </Badge>
            )}
          </>
        ) : (
          <Badge compact tone={protocolBadgeTone(protocol)}>
            {t(PROTOCOL_LABELS[protocol])}
          </Badge>
        )}
      </div>
    </div>
  )
}

// 渠道的对外协议：绑定的 protocol 优先；历史渠道按旧能力声明推断（Chat 为兜底）
function channelProtocolLabel(channel: Channel): BindableProtocol {
  if (channel.protocol) return channel.protocol
  if (channel.supports_gemini) return 'gemini'
  if (channel.supports_anthropic) return 'anthropic'
  if (channel.supports_responses) return 'responses'
  return 'chat'
}

function catalogDrift(diff: ChannelCatalogDiff | null | undefined): { added: number; removed: number } | null {
  if (!diff || !diff.checked_at) return null
  const added = (diff.added ?? []).length
  const removed = (diff.removed ?? []).length
  return added + removed > 0 ? { added, removed } : null
}

/** 只显示非零部分：+1、−2 或 +2 / −1。 */
function driftLabel(drift: { added: number; removed: number }): string {
  const parts: string[] = []
  if (drift.added > 0) parts.push(`+${drift.added}`)
  if (drift.removed > 0) parts.push(`−${drift.removed}`)
  return parts.join(' / ')
}

function CatalogDriftDetail({ diff }: { diff: ChannelCatalogDiff | null | undefined }) {
  if (!diff) return null
  const added = diff.added ?? []
  const removed = diff.removed ?? []
  return (
    // 气泡是反转色（.eg-tooltip 统一前景 / 背景字色），层级只用字重与透明度表达，不再写页面侧的 text-foreground-soft / text-subtle
    <div className="max-w-xs space-y-1.5 text-xs">
      <div className="font-semibold">{t('channels.catalog.driftTitle')}</div>
      {added.length > 0 && (
        <div>
          <div className="opacity-70">{tf('channels.catalog.added', { n: added.length })}</div>
          <div className="break-all font-mono text-[11px] opacity-90">{added.join(', ')}</div>
        </div>
      )}
      {removed.length > 0 && (
        <div>
          <div className="opacity-70">{tf('channels.catalog.removed', { n: removed.length })}</div>
          <div className="break-all font-mono text-[11px] opacity-90">{removed.join(', ')}</div>
        </div>
      )}
      <div className="pt-1 opacity-70">
        {tf('channels.catalog.checkedAt', { time: fmtTime(diff.checked_at), count: fmtInt(diff.upstream_count ?? 0) })}
      </div>
      <div className="opacity-70">{t('channels.catalog.hint')}</div>
    </div>
  )
}

// 渠道详情：key 管理（gpt-load GroupCredentialsTab 模式：展开行 + 批量导入 + 状态徽标）
function KeysPanel({ channelId, onDeleteKey }: { channelId: number; onDeleteKey: (id: number, label: string) => void }) {
  const detail = useChannel(channelId)
  const addKeys = useBatchAddKeys()
  const updateKey = useUpdateKey()
  const [keysText, setKeysText] = useState('')
  type ChannelKey = ChannelDetail['keys'][number]
  const columns: DataTableColumn<ChannelKey>[] = [
    { id: 'index', header: '#', cell: (_k, i) => <span className="text-subtle">{i + 1}</span> },
    {
      id: 'state',
      header: t('table.status'),
      // 冷却到期后状态要等下次调度才切回，这里按实时剩余时间判断：已到期就按"正常"展示
      cell: (k) => {
        const shownState = k.state === 'cooldown' && k.cooldown_remaining_sec <= 0 ? 'active' : k.state
        return <StatusBadge tone={channelStateTone(shownState)}>{stateLabel(shownState)}</StatusBadge>
      },
    },
    { id: 'weight', header: t('table.weight'), sortKey: (k) => k.weight, cell: (k) => k.weight },
    {
      id: 'fails',
      header: t('table.consecutiveFails'),
      sortKey: (k) => k.consecutive_fails,
      cell: (k) => <span className={k.consecutive_fails > 0 ? 'text-warning-text font-medium' : ''}>{k.consecutive_fails}</span>,
    },
    {
      id: 'level',
      header: t('table.backoffLevel'),
      className: 'hidden min-[1180px]:table-cell',
      sortKey: (k) => k.level,
      cell: (k) => `L${k.level}`,
    },
    {
      id: 'cooldown',
      header: t('table.cooldownRemaining'),
      sortKey: (k) => k.cooldown_remaining_sec,
      cell: (k) =>
        k.state === 'cooldown' && k.cooldown_remaining_sec > 0 ? (
          <span className="text-warning-text">{formatRemainingSeconds(k.cooldown_remaining_sec)}</span>
        ) : (
          '—'
        ),
    },
    {
      id: 'counts',
      header: t('table.successFail'),
      className: 'hidden text-xs text-muted-foreground min-[1220px]:table-cell',
      cell: (k) => `${k.success_count}/${k.fail_count}`,
    },
    {
      id: 'rpm',
      header: t('channels.keys.rpm'),
      className: 'hidden min-[1260px]:table-cell',
      cell: (k, i) => (
        <KeyRpmInput
          value={k.rpm_limit}
          disabled={updateKey.isPending && updateKey.variables?.id === k.id}
          label={tf('channels.keys.rpmAria', { n: i + 1 })}
          onCommit={(rpm_limit) => updateKey.mutate({ id: k.id, rpm_limit })}
        />
      ),
    },
    {
      id: 'lastError',
      header: t('table.lastError'),
      className: 'hidden max-w-48 text-xs text-subtle min-[1360px]:table-cell',
      cell: (k) => (
        <span className="block truncate" title={k.last_error}>
          {upstreamLabel(k.last_error) || '—'}
        </span>
      ),
    },
    {
      id: 'enabled',
      header: t('table.enabled'),
      cell: (k, i) => (
        <Switch
          checked={k.enabled}
          disabled={updateKey.isPending && updateKey.variables?.id === k.id}
          onChange={(enabled) => updateKey.mutate({ id: k.id, enabled })}
          label={tf('channels.enableKeyAria', { n: i + 1 })}
        />
      ),
    },
    {
      id: 'actions',
      header: <span className="block pr-2.5 text-right">{t('table.actions')}</span>,
      headerClassName: 'w-16',
      cell: (k, i) => (
        <div className="flex justify-end">
          <IconButton
            label={tf('channels.deleteKeyAria', { n: i + 1 })}
            danger
            onClick={() => onDeleteKey(k.id, tf('channels.deleteKeyLabel', { n: i + 1 }))}
          >
            <Trash2 size={13} />
          </IconButton>
        </div>
      ),
    },
  ]

  if (detail.isPending)
    return (
      <Card className="eg-card-fluid">
        <SkeletonRows rows={3} />
      </Card>
    )
  if (detail.isError)
    return (
      <Card className="p-4">
        <ErrorText>{errorMessage(detail.error)}</ErrorText>
      </Card>
    )

  return (
    <Card className="eg-expand-in">
      <h3 className="mb-3 text-sm font-semibold">{tf('channels.keys.title', { name: detail.data.channel.name })}</h3>
      <ModelBreakerChips breakers={detail.data.breakers ?? []} />
      {detail.data.keys.length === 0 ? (
        <Empty icon={<KeyRound size={20} />} title={t('channels.keys.emptyTitle')} hint={t('channels.keys.emptyHint')} />
      ) : (
        <DataTable columns={columns} rows={detail.data.keys} rowKey={(k) => k.id} minWidth={700} className="lg:min-w-0" />
      )}
      <div className="mt-4 rounded-lg border border-dashed border-line-strong p-3">
        <div className="mb-2 text-xs font-medium text-muted-foreground">{t('channels.import.title')}</div>
        <Textarea rows={3} value={keysText} onChange={(e) => setKeysText(e.target.value)} placeholder={'sk-xxxxxxx\nsk-yyyyyyy'} />
        <div className="mt-2 flex items-center gap-3">
          <Button
            size="sm"
            loading={addKeys.isPending}
            disabled={!keysText.trim()}
            onClick={() =>
              addKeys.mutate(
                { channelId, keys: keysText },
                {
                  onSuccess: (resp) => {
                    const result = keyImportMessage(resp)
                    notify[result.tone](result.text)
                    setKeysText('')
                  },
                },
              )
            }
          >
            {t('channels.import.button')}
          </Button>
        </div>
      </div>
    </Card>
  )
}

// 新建/编辑渠道弹窗：预设模式只开放模型列表 / API 地址 / API 密钥三项，其余由预设决定；
// 名称、上游协议、优先级 / 权重 / 超时、模型映射只在「切换为自定义」后出现（T91）。
/** key 的每分钟请求上限：失焦或回车提交，0 表示不限。 */
function KeyRpmInput({
  value,
  disabled,
  label,
  onCommit,
}: {
  value: number
  disabled: boolean
  label: string
  onCommit: (value: number) => void
}) {
  // React Aria 在失焦 / 回车时先夹取并回调 onChange，再轮到这里的 onBlur / onKeyDown，所以用 ref 读最新草稿
  const draftRef = useRef<number | null>(value)
  const [draft, setDraft] = useState<number | null>(value)
  // 回车提交后失焦会立刻再触发一次 commit：同一值在极短时间内只提交一次，失败后仍可重试
  const lastSentAt = useRef(0)
  useEffect(() => {
    draftRef.current = value
    setDraft(value)
  }, [value])
  const commit = () => {
    const next = draftRef.current
    if (next == null || next === value) {
      draftRef.current = value
      setDraft(value)
      return
    }
    if (Date.now() - lastSentAt.current < 400) return
    lastSentAt.current = Date.now()
    onCommit(next)
  }
  return (
    <NumberField
      size="sm"
      hideStepper
      className="w-20"
      value={draft}
      disabled={disabled}
      aria-label={label}
      minValue={0}
      step={1}
      placeholder="0"
      onChange={(next) => {
        draftRef.current = next
        setDraft(next)
      }}
      onBlur={commit}
      onKeyDown={(event) => {
        if (event.key === 'Enter') {
          event.preventDefault()
          commit()
        }
      }}
    />
  )
}
