import { memo, useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Streamdown } from 'streamdown'
import 'streamdown/styles.css'
import { m } from 'motion/react'
import { Code2, FlaskConical, Play, Square, Trash2 } from 'lucide-react'
import { useChannels } from '../api/hooks'
import { runPlayground, type PlaygroundMeta, type PlaygroundTurn } from '../api/playground'
import RetryTimeline from '../components/RetryTimeline'
import {
  Alert,
  Badge,
  Button,
  Card,
  CopyButton,
  Disclosure,
  Empty,
  Field,
  IconButton,
  PageHeader,
  SegmentedControl,
  Select,
  SettingRow,
  Spinner,
  Textarea,
  UpstreamError,
} from '../components/ui'
import { CodeEditor, NumberField } from '../components/ui-ext'
import { fmtInt, fmtMs, fmtRequestCost, httpStatusTone } from '../lib/format'
import { errorMessage } from '../lib/errors'
import { code } from '../lib/codeHighlighter'
import { createLiveText, useLiveText, type LiveText } from '../lib/liveText'
import { usePageTitle } from '../lib/usePageTitle'
import { t, tf } from '../lib/i18n'

const MAX_PROMPT = 16000
const MAX_SYSTEM = 8000
/** 历史轮次上限与服务端 playgroundMaxTurns 一致 */
const MAX_TURNS = 40
type Protocol = 'chat' | 'responses' | 'anthropic' | 'gemini'
const PROTOCOLS: readonly { value: Protocol; label: string }[] = [
  { value: 'chat', label: 'Chat' },
  { value: 'responses', label: 'Responses' },
  { value: 'anthropic', label: 'Messages' },
  { value: 'gemini', label: 'Gemini' },
]

export default function Playground() {
  usePageTitle(t('page.playground.title'))
  const channels = useChannels()
  const [protocol, setProtocol] = useState<Protocol>('chat')
  const [model, setModel] = useState('')
  const [system, setSystem] = useState('')
  const [prompt, setPrompt] = useState('')
  const [stream, setStream] = useState(true)
  // 采样参数按字符串编辑，提交时转数字；留空 = 不下发（上游默认）
  const [temperature, setTemperature] = useState<number | null>(null)
  const [topP, setTopP] = useState<number | null>(null)
  const [maxTokens, setMaxTokens] = useState<number | null>(null)
  const [turns, setTurns] = useState<PlaygroundTurn[]>([])
  // 流式文本走外部缓冲：token 到达只追加，对话区每帧最多重渲染一次，页面本身（左侧表单）不重渲染
  const [live] = useState(createLiveText)
  const [meta, setMeta] = useState<PlaygroundMeta | null>(null)
  const [error, setError] = useState('')
  const [running, setRunning] = useState(false)
  const abortRef = useRef<AbortController | null>(null)

  const models = useMemo(() => {
    const set = new Set<string>()
    for (const channel of channels.data?.items ?? []) {
      if (!channel.enabled) continue
      for (const item of channel.models ?? []) set.add(item)
    }
    return [...set].sort()
  }, [channels.data])

  useEffect(() => {
    if (models.length === 0) return
    if (!model || !models.includes(model)) setModel(models[0])
  }, [models, model])

  // 离开页面自动中止在途请求，避免后台继续消耗上游额度
  useEffect(() => () => abortRef.current?.abort(), [])

  const resetConversation = useCallback(() => {
    setTurns([])
    live.reset()
    setMeta(null)
    setError('')
  }, [live])

  // 采样参数留空即不传；NumberField 已经保证是数字，不再做字符串换算
  function params(): { temperature?: number; top_p?: number; max_tokens?: number } {
    return { temperature: temperature ?? undefined, top_p: topP ?? undefined, max_tokens: maxTokens ?? undefined }
  }

  async function send() {
    if (running || !model || !prompt.trim()) return
    const userText = prompt.trim()
    const history = turns.slice(0, MAX_TURNS)
    const controller = new AbortController()
    abortRef.current = controller
    setRunning(true)
    setError('')
    live.reset()
    setMeta(null)
    setTurns([...history, { role: 'user', content: userText }])
    setPrompt('')
    let acc = ''
    try {
      const result = await runPlayground(
        { protocol, model, system: system.trim(), history, prompt: userText, stream, ...params() },
        {
          onDelta: (delta) => {
            acc += delta
            live.append(delta)
          },
          signal: controller.signal,
        },
      )
      setMeta(result.meta)
      const text = result.text || acc
      setTurns((current) => [...current, { role: 'assistant', content: text }])
      // 不在这里清空 live：store 通知走同步车道，会和 setTurns 分成两次提交；
      // 流式气泡改由 running 门控隐藏，缓冲留到下一次 send 开头再清
      if (result.streamError) {
        setError(result.streamError)
      } else if (result.meta && result.meta.status >= 400) {
        setError(result.meta.error_message || tf('playground.upstreamStatus', { status: result.meta.status }))
      } else if (!text && result.meta?.status === 200) {
        setError(t('playground.noText'))
      }
    } catch (err) {
      // 中断 / 失败时保留已生成的部分，作为一轮 assistant 消息留在对话里
      if (acc) setTurns((current) => [...current, { role: 'assistant', content: acc }])
      // 中止判定看信号与 AbortError，不依赖浏览器各自的英文报错串；其余错误按稳定 code 本地化
      if (controller.signal.aborted || (err instanceof DOMException && err.name === 'AbortError')) {
        setError(t('playground.aborted'))
      } else {
        setError(errorMessage(err))
      }
    } finally {
      abortRef.current = null
      setRunning(false)
    }
  }

  function stop() {
    abortRef.current?.abort()
  }

  // 流式期间至少有本轮 user 消息，turns 不会为空
  const showEmpty = turns.length === 0 && !error

  return (
    <div className="eg-page-stack">
      <PageHeader
        title={
          <span className="flex items-center gap-2">
            <FlaskConical size={18} /> {t('page.playground.title')}
          </span>
        }
        description={t('page.playground.desc')}
        actions={<Badge tone="brand">{t('playground.adminOnly')}</Badge>}
      />

      <div className="eg-grid lg:grid-cols-[clamp(280px,24vw,420px)_minmax(0,1fr)]">
        <Card className="min-w-0 self-start">
          <div className="space-y-[var(--eg-control-gap)]">
            <div>
              <div className="mb-1.5 text-sm font-medium text-foreground-soft">{t('playground.protocol')}</div>
              <SegmentedControl
                label={t('playground.protocol')}
                value={protocol}
                onChange={setProtocol}
                options={PROTOCOLS}
                disabled={running}
                className="grid w-full grid-cols-2 sm:grid-cols-4 lg:grid-cols-2"
              />
            </div>

            <Field label={t('playground.model')} hint={models.length === 0 ? t('playground.noModelsHint') : undefined}>
              <Select
                value={model}
                onValueChange={setModel}
                disabled={running || models.length === 0}
                options={
                  models.length === 0
                    ? [{ value: '', label: t('playground.noModels') }]
                    : models.map((item) => ({ value: item, label: item }))
                }
              />
            </Field>

            <div className="space-y-1.5">
              <div className="flex items-baseline justify-between">
                <span className="text-sm font-medium text-foreground-soft">
                  {t('playground.system')} <span className="font-normal text-subtle">{t('common.optional')}</span>
                </span>
                <span className="text-[11px] tabular-nums text-subtle">
                  {system.length}/{MAX_SYSTEM}
                </span>
              </div>
              <Textarea
                rows={3}
                value={system}
                maxLength={MAX_SYSTEM}
                onChange={(e) => setSystem(e.target.value)}
                placeholder={t('playground.systemPlaceholder')}
                disabled={running}
                aria-label={t('playground.system')}
              />
            </div>

            <Disclosure title={t('playground.params')} defaultOpen={false}>
              <div className="eg-grid eg-grid-auto-wide">
                <ParamField
                  label={t('playground.temperature')}
                  hint="0 – 2"
                  value={temperature}
                  onChange={setTemperature}
                  disabled={running}
                  minValue={0}
                  maxValue={2}
                  step={0.1}
                />
                <ParamField
                  label={t('playground.topP')}
                  hint="0 – 1"
                  value={topP}
                  onChange={setTopP}
                  disabled={running}
                  minValue={0}
                  maxValue={1}
                  step={0.05}
                />
                <ParamField
                  label={t('playground.maxTokens')}
                  hint="1 – 32768"
                  value={maxTokens}
                  onChange={setMaxTokens}
                  disabled={running}
                  minValue={1}
                  maxValue={32768}
                  step={1}
                />
              </div>
            </Disclosure>

            <SettingRow
              title={t('playground.stream')}
              description={t('playground.streamHint')}
              checked={stream}
              onChange={setStream}
              disabled={running}
              label={t('playground.stream')}
            />

            <div className="space-y-1.5">
              <div className="flex items-baseline justify-between">
                <span className="text-sm font-medium text-foreground-soft">{t('playground.user')}</span>
                <span className="text-[11px] tabular-nums text-subtle">
                  {prompt.length}/{MAX_PROMPT}
                </span>
              </div>
              <Textarea
                rows={5}
                value={prompt}
                maxLength={MAX_PROMPT}
                onChange={(e) => setPrompt(e.target.value)}
                placeholder={t('playground.userPlaceholder')}
                disabled={running}
                aria-label={t('playground.user')}
                onKeyDown={(e) => {
                  // Ctrl/⌘ + Enter 发送，Enter 保持换行（多行提示词更常见）
                  if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
                    e.preventDefault()
                    void send()
                  }
                }}
              />
            </div>

            <div className="flex gap-2 pt-0.5">
              <Button onClick={() => void send()} loading={running} disabled={!model || !prompt.trim()} className="flex-1">
                <Play size={14} />
                {t('common.send')}
              </Button>
              <Button variant="outline" onClick={stop} disabled={!running} aria-label={t('playground.stopAria')}>
                <Square size={13} /> {t('common.stop')}
              </Button>
            </div>
          </div>
        </Card>

        <Card flush className="flex min-w-0 flex-col overflow-hidden">
          <div
            className="flex flex-wrap items-center gap-2 border-b border-line-soft"
            style={{ padding: 'var(--eg-cell-y) var(--eg-card-pad)' }}
          >
            <h2 className="text-sm font-semibold text-foreground-soft">{t('playground.conversation')}</h2>
            <Badge tone="neutral">{protocolLabel(protocol)}</Badge>
            {meta && (
              <div className="ml-auto flex items-center gap-2">
                <Badge tone={httpStatusTone(meta.status)} className="font-semibold">
                  HTTP {meta.status}
                </Badge>
                <span className="text-[11px] text-subtle">{tf('playground.attempts', { n: meta.retry_trace.length })}</span>
              </div>
            )}
            <IconButton
              label={t('playground.reset')}
              side="top"
              variant="outline"
              disabled={running || turns.length === 0}
              onClick={resetConversation}
            >
              <Trash2 size={13} />
            </IconButton>
          </div>

          <ConversationThread live={live} turns={turns} error={error} running={running} empty={showEmpty} />

          {meta && <TracePanel meta={meta} />}
        </Card>
      </div>
    </div>
  )
}

/** 对话区：唯一订阅流式文本的地方（每帧最多重渲染一次），新内容到达时贴底滚动。 */
const ConversationThread = memo(function ConversationThread({
  live,
  turns,
  error,
  running,
  empty,
}: {
  live: LiveText
  turns: PlaygroundTurn[]
  error: string
  running: boolean
  empty: boolean
}) {
  const output = useLiveText(live)
  const boxRef = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const box = boxRef.current
    if (box) box.scrollTop = box.scrollHeight
  }, [output, turns])
  return (
    <div ref={boxRef} aria-live="polite" className="max-h-[52vh] min-h-[160px] overflow-auto" style={{ padding: 'var(--eg-card-pad)' }}>
      {error && (
        <Alert tone="danger" className="mb-3">
          <UpstreamError error={error} icon={false} />
        </Alert>
      )}
      {turns.map((turn, index) => (
        <TurnBubble key={index} author={turn.role} content={turn.content} />
      ))}
      {/* 流式气泡只在请求进行中显示：结束后缓冲不清空（避免同步通知与 setTurns 分成两次提交），由 running 隐藏 */}
      {output && running && <TurnBubble author="assistant" content={output} streaming />}
      {!output && running && (
        <div className="flex items-center gap-2 py-6 text-sm text-muted-foreground">
          <Spinner /> {t('playground.waiting')}
        </div>
      )}
      {empty && (
        <div className="py-6">
          <Empty icon={<FlaskConical size={34} />} title={t('empty.playground.title')} hint={t('empty.playground.hint')} />
        </div>
      )}
    </div>
  )
})

/** 追踪卡：用量 / 上游请求 / 重试时间线。memo 让左侧表单敲键时不重复做请求体 JSON 美化。 */
const TracePanel = memo(function TracePanel({ meta }: { meta: PlaygroundMeta }) {
  return (
    // 高度从不定到自适应：CSS 动画到不了 height:auto，用 motion 做一次性的展开（减少动态偏好下只留不透明度）
    <m.div
      initial={{ height: 0, opacity: 0 }}
      animate={{ height: 'auto', opacity: 1 }}
      transition={{ duration: 0.25, ease: 'easeOut' }}
      className="overflow-hidden border-t border-line-soft bg-surface-soft"
      style={{ padding: 'var(--eg-card-pad)' }}
    >
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">{t('playground.trace')}</h3>
        <span className="text-[11px] text-subtle">{t('playground.loggedFrom')}</span>
      </div>
      <div className="grid grid-cols-2 gap-x-4 gap-y-3 text-sm sm:grid-cols-4">
        <MetaItem label={t('table.channel')} value={meta.channel_name || '—'} hint={meta.channel_id ? `#${meta.channel_id}` : ''} />
        <MetaItem label={t('table.upstreamModel')} value={meta.upstream_model || '—'} />
        <MetaItem label={t('table.firstToken')} value={fmtMs(meta.first_token_ms || undefined)} />
        <MetaItem label={t('table.totalMs')} value={fmtMs(meta.total_ms || undefined)} />
      </div>
      <div className="mt-3 flex flex-wrap gap-1.5 text-[11px] text-muted-foreground">
        {meta.usage.usage_seen ? (
          <>
            <UsageChip label={t('usage.input')} value={fmtInt(meta.usage.prompt_tokens)} />
            <UsageChip label={t('usage.output')} value={fmtInt(meta.usage.completion_tokens)} />
            <UsageChip label={t('usage.total')} value={fmtInt(meta.usage.total_tokens)} />
            <UsageChip label={t('table.cost')} value={fmtRequestCost(meta.cost_micros, meta.cost_status)} />
            {meta.usage.cached_tokens > 0 && <UsageChip label={t('usage.cached')} value={fmtInt(meta.usage.cached_tokens)} />}
            {meta.usage.reasoning_tokens > 0 && <UsageChip label={t('usage.reasoning')} value={fmtInt(meta.usage.reasoning_tokens)} />}
          </>
        ) : (
          <span className="text-subtle">{t('playground.noUsage')}</span>
        )}
      </div>
      {meta.upstream_request && (
        <Disclosure
          title={
            <span className="flex items-center gap-1.5">
              <Code2 size={13} /> {t('playground.upstreamRequest')}
            </span>
          }
          badge={meta.upstream_request.truncated ? <Badge tone="warning">{t('playground.upstreamTruncated')}</Badge> : undefined}
          defaultOpen={false}
          className="mt-4 border-t border-line pt-3"
        >
          <div className="mb-2 break-all font-mono text-[11px] text-subtle">
            <span className="font-semibold text-foreground-soft">{meta.upstream_request.method}</span> {meta.upstream_request.url}
          </div>
          <CodeEditor
            value={prettyJSON(meta.upstream_request.body)}
            readOnly
            minHeight={80}
            maxHeight={256}
            ariaLabel={t('playground.upstreamRequest')}
          />
        </Disclosure>
      )}
      <div className="mt-4 border-t border-line pt-3">
        <h4 className="mb-3 text-xs font-semibold uppercase tracking-wide text-muted-foreground">{t('logs.trace.title')}</h4>
        <RetryTimeline attempts={meta.retry_trace} />
      </div>
    </m.div>
  )
})

/** 对话轮次：左侧角色标签 + 正文。assistant 用 streamdown 渲染 Markdown（流式光标、代码高亮、代码块复制），user 保持原文。 */
// author 决定气泡样式与渲染方式（assistant 走 Markdown）；它不是 ARIA role，别叫 role
const TurnBubble = memo(function TurnBubble({
  author,
  content,
  streaming,
}: {
  author: PlaygroundTurn['role']
  content: string
  streaming?: boolean
}) {
  const assistant = author === 'assistant'
  return (
    <div className={`mb-4 flex gap-3 ${assistant ? '' : 'flex-row-reverse'}`}>
      <span
        className={`mt-0.5 inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-full text-[10px] font-semibold ${assistant ? 'bg-brand/10 text-brand' : 'bg-surface-soft text-muted-foreground ring-1 ring-inset ring-line'}`}
      >
        {assistant ? 'A' : 'U'}
      </span>
      <div className={`group min-w-0 max-w-[88%] rounded-xl px-3.5 py-2.5 ${assistant ? 'bg-surface-soft' : 'bg-brand/10'}`}>
        <div className="mb-1 flex items-center gap-1 text-[11px] font-medium text-subtle">
          <span className="flex-1">{assistant ? t('playground.assistant') : t('playground.user')}</span>
          {assistant && !streaming && content && (
            <CopyButton
              compact
              value={content}
              label={t('common.copy')}
              side="top"
              className="opacity-0 transition-opacity group-hover:opacity-100 focus-visible:opacity-100"
            />
          )}
        </div>
        {assistant ? (
          <Streamdown
            mode="streaming"
            isAnimating={!!streaming}
            caret={streaming ? 'block' : undefined}
            plugins={{ code }}
            controls={{ code: { copy: true, download: false }, table: { copy: true, download: false, fullscreen: false } }}
            translations={{
              close: t('common.close'),
              copied: t('md.copied'),
              copyCode: t('md.copyCode'),
              externalLinkWarning: t('md.externalLinkWarning'),
              openExternalLink: t('md.openExternalLink'),
            }}
            className="eg-markdown"
          >
            {content}
          </Streamdown>
        ) : (
          <pre className="whitespace-pre-wrap break-words font-mono text-[13px] leading-6 text-foreground-soft">{content}</pre>
        )}
      </div>
    </div>
  )
})

function ParamField({
  label,
  hint,
  value,
  onChange,
  disabled,
  ...limits
}: {
  label: string
  hint: string
  value: number | null
  onChange: (value: number | null) => void
  disabled: boolean
  minValue: number
  maxValue: number
  step: number
}) {
  return (
    <Field label={label} hint={hint}>
      <NumberField value={value} onChange={onChange} disabled={disabled} aria-label={label} {...limits} />
    </Field>
  )
}

/** 上游请求体尽量按 JSON 缩进展示；截断后的残缺 JSON 原样显示。 */
function prettyJSON(text: string): string {
  try {
    return JSON.stringify(JSON.parse(text), null, 2)
  } catch {
    return text
  }
}

function protocolLabel(protocol: Protocol): string {
  switch (protocol) {
    case 'responses':
      return 'Responses API'
    case 'anthropic':
      return 'Anthropic Messages'
    case 'gemini':
      return 'Gemini API'
    default:
      return 'Chat Completions'
  }
}

function UsageChip({ label, value }: { label: string; value: string }) {
  return (
    <span className="inline-flex items-center gap-1 rounded-md bg-surface px-2 py-1 ring-1 ring-inset ring-line">
      <span className="text-subtle">{label}</span>
      <span className="font-medium tabular-nums text-foreground-soft">{value}</span>
    </span>
  )
}

function MetaItem({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <div className="min-w-0">
      <div className="text-[11px] text-subtle">{label}</div>
      <div className="break-all tabular-nums text-foreground-soft">
        {value}
        {hint && <span className="ml-1 text-xs text-subtle">{hint}</span>}
      </div>
    </div>
  )
}
