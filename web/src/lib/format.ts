// 展示层格式化（存储 UTC，展示转本地时区——AGENTS 红线）
// 错误类别人话映射参照 gpt-load credential-failure-presenter 模式
import { format, isSameYear, isToday, isValid } from 'date-fns'
import { enUS, zhCN, type Locale as DateFnsLocale } from 'date-fns/locale'
import type { Tone } from './tone'
// 带 .ts 后缀：node --experimental-strip-types 跑单测时不做扩展名解析
import { colon, getLocale, t, tf, type MessageKey } from './i18n.ts'

/** date-fns 区域对象跟随界面语言：日历标题、星期与月份名据此本地化。 */
export function dateFnsLocale(): DateFnsLocale {
  return getLocale() === 'zh-CN' ? zhCN : enUS
}

/** 列表里的时间：今天只显时刻，同年显月日，跨年才带年份；完整时间放 title（fmtDateTimeFull）。 */
export function fmtTime(iso: string | null | undefined): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (!isValid(d)) return '—'
  return format(d, isToday(d) ? 'HH:mm' : isSameYear(d, new Date()) ? 'MM-dd' : 'yyyy-MM-dd')
}

/** 完整本地时间（yyyy-MM-dd HH:mm:ss），给列表时间列的 title 与详情面板用。 */
export function fmtDateTimeFull(iso: string | null | undefined): string {
  if (!iso) return '—'
  const d = new Date(iso)
  return isValid(d) ? format(d, 'yyyy-MM-dd HH:mm:ss') : '—'
}

export function fmtMs(ms: number | null | undefined): string {
  if (ms == null || ms === 0) return '—'
  // 均值可能是小数（如 2.4312…）：保留一位小数，整数不受影响
  if (ms < 1000) return `${Math.round(ms * 10) / 10}ms`
  return `${(ms / 1000).toFixed(2)}s`
}

export function fmtInt(n: number | null | undefined): string {
  if (n == null) return '—'
  return n.toLocaleString(getLocale())
}

/** 字节数 → 人类可读（B / KB / MB / GB），保留一位小数并去掉末尾 0。 */
export function fmtBytes(bytes: number | null | undefined): string {
  if (bytes == null) return '—'
  const units = ['B', 'KB', 'MB', 'GB']
  let value = bytes
  let unit = 0
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024
    unit++
  }
  const text = unit === 0 ? String(value) : value.toFixed(1).replace(/\.0$/, '')
  return `${text} ${units[unit]}`
}

/**
 * key 导入结果的统一文案（渠道 key 面板与新建渠道内联导入共用）：
 * 有新增走成功提示并附跳过数，全被跳过时明确告知没有新增，避免误以为导入成功。
 */
export function keyImportMessage(result: { added: number; duplicates?: number; invalid?: number }): {
  tone: 'success' | 'info'
  text: string
} {
  const duplicates = result.duplicates ?? 0
  const invalid = result.invalid ?? 0
  if (result.added === 0) {
    return { tone: 'info', text: tf('channels.import.nothingNew', { duplicates, invalid }) }
  }
  const skipped: string[] = []
  if (duplicates > 0) skipped.push(tf('channels.import.duplicates', { n: duplicates }))
  if (invalid > 0) skipped.push(tf('channels.import.invalid', { n: invalid }))
  return { tone: 'success', text: tf('channels.import.done', { n: result.added }) + (skipped.length ? ` · ${skipped.join(' · ')}` : '') }
}

export function cooldownRemaining(until: string | null | undefined): string | null {
  if (!until) return null
  const ms = new Date(until).getTime() - Date.now()
  if (ms <= 0) return null
  return formatRemainingSeconds(ms / 1000)
}

/** 把剩余秒数格式化为 12s / 3m05s / 1h20m；≤0 返回 null（表示不在冷却）。 */
export function formatRemainingSeconds(totalSec: number): string | null {
  if (!totalSec || totalSec <= 0) return null
  const sec = Math.ceil(totalSec)
  if (sec < 60) return `${sec}s`
  const min = Math.floor(sec / 60)
  if (min < 60) return `${min}m${sec % 60}s`
  return `${Math.floor(min / 60)}h${min % 60}m`
}

/**
 * 解析上游 / 网关错误文本：识别 `all upstream channels exhausted: {"error":{"code":"1305","message":"…"}}`
 * 与 OpenAI 风格 `{"error":{"message":"…"}}`，提取上游错误码与可读信息；无法解析时原样返回。
 */
export function describeUpstreamError(message: string | null | undefined): { code: string | null; text: string } {
  const raw = (message ?? '').trim()
  const start = raw.indexOf('{')
  if (start < 0) return { code: null, text: raw }
  const candidate = raw.slice(start)
  const lastBrace = candidate.lastIndexOf('}')
  const jsonText = lastBrace > 0 ? candidate.slice(0, lastBrace + 1) : candidate
  try {
    const parsed = JSON.parse(jsonText) as { error?: { code?: string | number; message?: string }; message?: string }
    const text = parsed.error?.message ?? parsed.message
    if (!text) return { code: null, text: raw }
    const prefix = raw.slice(0, start).replace(/:\s*$/, '').trim()
    return { code: parsed.error?.code != null ? String(parsed.error.code) : null, text: prefix ? `${prefix}${colon()}${text}` : text }
  } catch {
    return { code: null, text: raw }
  }
}

// 状态 → 语义色调（Tone 枚举唯一来源在 components/ui.tsx；此处只做业务状态到色调的映射）
export function channelStateTone(status: string): Tone {
  const tones: Record<string, Tone> = {
    active: 'success',
    half_open: 'info',
    cooldown: 'warning',
    disabled: 'danger',
    degraded: 'warning',
    down: 'danger',
    inconclusive: 'neutral',
  }
  return tones[status] ?? 'neutral'
}

export function tokenStatusTone(status: string): Tone {
  const tones: Record<string, Tone> = {
    active: 'success',
    disabled: 'neutral',
    expired: 'warning',
    exhausted: 'danger',
  }
  return tones[status] ?? 'neutral'
}

export function httpStatusTone(code: number): Tone {
  if (code >= 200 && code < 300) return 'success'
  if (code >= 400 && code < 500) return 'warning'
  return 'danger'
}

const tokenStatusKeys: Record<string, MessageKey> = {
  active: 'tokenStatus.active',
  disabled: 'tokenStatus.disabled',
  expired: 'tokenStatus.expired',
  exhausted: 'tokenStatus.exhausted',
}

export function tokenStatusLabel(status: string): string {
  const key = tokenStatusKeys[status]
  return key ? t(key) : status
}

const stateKeys: Record<string, MessageKey> = {
  active: 'keyState.active',
  half_open: 'keyState.half_open',
  cooldown: 'keyState.cooldown',
  disabled: 'keyState.disabled',
  degraded: 'keyState.degraded',
  down: 'keyState.down',
  inconclusive: 'keyState.inconclusive',
}

export function stateLabel(status: string): string {
  const key = stateKeys[status]
  return key ? t(key) : status
}

export function statusRank(status: string): number {
  const ranks: Record<string, number> = { down: 0, degraded: 1, inconclusive: 2, active: 3 }
  return ranks[status] ?? 1
}

// 错误类别 → 人话：retry.ErrorKind、令牌治理码、网关内部码与用量结算标记都在同一张表里，
// 覆盖面由 tests/errorCodes.test.ts 扫描 internal/relay 与 internal/retry 的稳定码强制（T174）。
export const kindKeys: Record<string, MessageKey> = {
  // 上游返回（retry.ErrorKind，与后端 T4a 分类学对齐）
  transient: 'kind.transient',
  rate_limited: 'kind.rate_limited',
  auth: 'kind.auth',
  model_unavailable: 'kind.model_unavailable',
  non_retryable: 'kind.non_retryable',
  content_policy: 'kind.content_policy',
  // 过程标记（熔断 / 降级 / 回退），不是失败原因本身
  model_breaker_open: 'kind.model_breaker_open',
  native_preferred: 'kind.native_preferred',
  budget_threshold: 'kind.budget_threshold',
  channel_exhausted: 'kind.channel_exhausted',
  responses_bridge_fallback: 'kind.responses_bridge_fallback',
  // 网关内部
  internal: 'kind.internal',
  server_error: 'kind.server_error',
  decrypt: 'kind.decrypt',
  quota_update_failed: 'kind.quota_update_failed',
  responses_bridge: 'kind.responses_bridge',
  responses_conversion_failed: 'kind.responses_conversion_failed',
  // 配置 / 协议能力缺失
  all_channels_exhausted: 'kind.all_channels_exhausted',
  channels_unavailable: 'kind.channels_unavailable',
  model_sequence_failed: 'kind.model_sequence_failed',
  responses_native_required: 'kind.responses_native_required',
  messages_native_required: 'kind.messages_native_required',
  gemini_native_required: 'kind.gemini_native_required',
  // 客户端请求
  invalid_request_error: 'kind.invalid_request_error',
  invalid_request_body: 'kind.invalid_request_body',
  invalid_request_config: 'kind.invalid_request_config',
  invalid_gemini_path: 'kind.invalid_gemini_path',
  api_key_in_query: 'kind.api_key_in_query',
  request_too_large: 'kind.request_too_large',
  // 令牌治理
  invalid_token: 'kind.invalid_token',
  token_disabled: 'kind.token_disabled',
  token_expired: 'kind.token_expired',
  ip_not_allowed: 'kind.ip_not_allowed',
  model_not_allowed: 'kind.model_not_allowed',
  quota_exceeded: 'kind.quota_exceeded',
  rpm_limit_exceeded: 'kind.rpm_limit_exceeded',
  concurrency_limit_exceeded: 'kind.concurrency_limit_exceeded',
  // 成功响应上的用量结算标记（未扣额度）
  usage_missing: 'kind.usage_missing',
  usage_zero: 'kind.usage_zero',
  client_disconnected_no_usage_charge: 'kind.client_disconnected_no_usage_charge',
}

export function kindText(kind: string): string {
  const key = kindKeys[kind]
  return key ? t(key) : kind || t('kind.success')
}

// 徽标色调按层级区分「谁来处理」：客户端 / 令牌 / 配置问题与结算标记用 warning（可行动），
// 网关内部错误用 danger，上游返回与过程标记用 neutral（不是调用方的错）；未知码保持 danger。
const neutralKinds = new Set([
  'transient',
  'rate_limited',
  'auth',
  'model_unavailable',
  'non_retryable',
  'content_policy',
  'model_breaker_open',
  'budget_threshold',
  'channel_exhausted',
  'responses_bridge_fallback',
])
const dangerKinds = new Set([
  'internal',
  'server_error',
  'decrypt',
  'quota_update_failed',
  'responses_bridge',
  'responses_conversion_failed',
])

export function kindTone(kind: string): Tone {
  if (neutralKinds.has(kind)) return 'neutral'
  if (dangerKinds.has(kind)) return 'danger'
  return 'warning'
}

const breakerStateKeys: Record<string, MessageKey> = {
  active: 'breakerState.active',
  open: 'breakerState.open',
  half_open: 'breakerState.half_open',
}

export function breakerStateLabel(state: string): string {
  const key = breakerStateKeys[state]
  return key ? t(key) : state
}

export function statusTone(code: number): string {
  if (code >= 200 && code < 300) return 'text-success-text'
  if (code >= 400 && code < 500) return 'text-warning-text'
  return 'text-danger-text'
}
