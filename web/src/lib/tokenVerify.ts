import type { VerifyProtocol } from './clipboard'
import type { MessageKey } from './i18n'

/**
 * 「验证此令牌」：用刚创建的下游令牌走真实下游入口打一次最小请求——
 * 先按客户端协议取该令牌可见的模型目录，再发一条非流式请求；不签发管理员会话、不绕过令牌治理。
 * 请求头 X-EverGate-Source: token_verify 让网关把这次请求在日志里标成 token_verify。
 */
export interface VerifyUsage {
  prompt: number | null
  completion: number | null
  total: number | null
}

export type VerifyOutcome =
  | { ok: true; status: number; elapsedMs: number; model: string; usage: VerifyUsage }
  | { ok: false; status: number | null; elapsedMs: number; message: string; code: string | null }

const PROMPT = 'Reply with exactly: pong'
const SOURCE_HEADER = 'X-EverGate-Source'

function authHeaders(protocol: VerifyProtocol, apiKey: string): Record<string, string> {
  return protocol === 'anthropic' ? { 'x-api-key': apiKey, 'anthropic-version': '2023-06-01' } : { Authorization: `Bearer ${apiKey}` }
}

function pathOf(protocol: VerifyProtocol): string {
  if (protocol === 'responses') return '/responses'
  if (protocol === 'anthropic') return '/messages'
  return '/chat/completions'
}

function bodyOf(protocol: VerifyProtocol, model: string): Record<string, unknown> {
  // 不带 max_tokens：部分推理模型拒收该参数，验证请求的回复只有一个词，成本可忽略
  if (protocol === 'responses') return { model, input: PROMPT, stream: false, store: false }
  if (protocol === 'anthropic') return { model, max_tokens: 16, messages: [{ role: 'user', content: PROMPT }] }
  return { model, messages: [{ role: 'user', content: PROMPT }] }
}

/** OpenAI 与 Anthropic 的模型目录都是 data[].id（Gemini 目录不在验证范围内）。 */
export function extractModelIds(json: unknown): string[] {
  const data = (json as { data?: unknown })?.data
  if (!Array.isArray(data)) return []
  return data.map((item) => (item as { id?: unknown } | null)?.id).filter((id): id is string => typeof id === 'string' && id.length > 0)
}

export function usageOf(json: unknown): VerifyUsage {
  const usage = (json as { usage?: Record<string, unknown> })?.usage ?? {}
  const pick = (...keys: string[]): number | null => {
    for (const key of keys) {
      const value = usage[key]
      if (typeof value === 'number') return value
    }
    return null
  }
  return {
    prompt: pick('input_tokens', 'prompt_tokens'),
    completion: pick('output_tokens', 'completion_tokens'),
    total: pick('total_tokens'),
  }
}

function errorFromText(text: string, status: number): { message: string; code: string | null } {
  try {
    const json = JSON.parse(text) as { error?: { message?: unknown; code?: unknown } }
    const message = typeof json.error?.message === 'string' ? json.error.message : ''
    const code = typeof json.error?.code === 'string' ? json.error.code : null
    return { message: message || text || `HTTP ${status}`, code }
  } catch {
    return { message: text || `HTTP ${status}`, code: null }
  }
}

/** 验证失败时给用户可操作的提示：按稳定错误码优先，其次按状态码归类。 */
export function verifyHintKey(code: string | null, status: number | null): MessageKey | null {
  switch (code) {
    case 'invalid_token':
    case 'token_disabled':
    case 'token_expired':
    case 'ip_not_allowed':
      return 'tokens.verify.hint.invalidToken'
    case 'messages_native_required':
    case 'gemini_native_required':
      return 'tokens.verify.hint.nativeRequired'
    case 'all_channels_exhausted':
      return 'tokens.verify.hint.exhausted'
    case 'no_models':
      return 'tokens.verify.hint.noModels'
    case 'network':
      return 'tokens.verify.hint.network'
  }
  if (status === 401 || status === 403) return 'tokens.verify.hint.invalidToken'
  if (status === 429) return 'tokens.verify.hint.rateLimited'
  if (status === 503) return 'tokens.verify.hint.exhausted'
  return null
}

export async function verifyToken(protocol: VerifyProtocol, apiKey: string, baseURL: string): Promise<VerifyOutcome> {
  const started = performance.now()
  const elapsed = () => Math.round(performance.now() - started)
  const headers = authHeaders(protocol, apiKey)

  let model: string
  try {
    const resp = await fetch(`${baseURL}/models`, { headers })
    const text = await resp.text()
    if (!resp.ok) {
      const err = errorFromText(text, resp.status)
      return { ok: false, status: resp.status, elapsedMs: elapsed(), message: err.message, code: err.code }
    }
    const models = extractModelIds(JSON.parse(text))
    if (models.length === 0) {
      return { ok: false, status: resp.status, elapsedMs: elapsed(), message: 'no models visible to this token', code: 'no_models' }
    }
    model = models[0]
  } catch (err) {
    return { ok: false, status: null, elapsedMs: elapsed(), message: err instanceof Error ? err.message : String(err), code: 'network' }
  }

  try {
    const resp = await fetch(`${baseURL}${pathOf(protocol)}`, {
      method: 'POST',
      headers: { ...headers, 'Content-Type': 'application/json', [SOURCE_HEADER]: 'token_verify' },
      body: JSON.stringify(bodyOf(protocol, model)),
    })
    const text = await resp.text()
    if (!resp.ok) {
      const err = errorFromText(text, resp.status)
      return { ok: false, status: resp.status, elapsedMs: elapsed(), message: err.message, code: err.code }
    }
    const json = JSON.parse(text) as { model?: unknown }
    return {
      ok: true,
      status: resp.status,
      elapsedMs: elapsed(),
      model: typeof json.model === 'string' ? json.model : model,
      usage: usageOf(json),
    }
  } catch (err) {
    return { ok: false, status: null, elapsedMs: elapsed(), message: err instanceof Error ? err.message : String(err), code: 'network' }
  }
}
