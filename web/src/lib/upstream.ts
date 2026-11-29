// 带 .ts 后缀：node --experimental-strip-types 跑单测时不做扩展名解析
import { t, tf, type MessageKey } from './i18n.ts'

/** 上游 / 网络错误的归类：决定人话摘要用哪条文案；unknown 表示无法归类，调用方直接展示原文。 */
export type UpstreamKind = 'cancelled' | 'timeout' | 'auth' | 'rate_limited' | 'tls' | 'connect' | 'server' | 'bad_response' | 'unknown'

// 顺序即优先级：越具体的越靠前（TLS 握手超时归 tls 而不是 timeout；HTTP 401 里的 "Unauthorized" 归 auth）
const rules: [Exclude<UpstreamKind, 'unknown'>, RegExp][] = [
  ['cancelled', /context canceled|operation was aborted/i],
  ['tls', /x509|tls handshake|certificate verified/i],
  ['auth', /HTTP 40[13]\b|unauthorized|invalid[ _-]?api[ _-]?key|authentication/i],
  ['rate_limited', /HTTP 429\b|rate.?limit|too many requests/i],
  ['server', /HTTP 5\d\d\b|bad gateway|service unavailable|internal server error/i],
  ['timeout', /deadline exceeded|timeout exceeded|timed out/i],
  [
    'connect',
    /dial tcp|connection refused|actively refused|no such host|getaddrinfo|network is unreachable|ECONNREFUSED|ENOTFOUND|EAI_AGAIN|failed to fetch/i,
  ],
  ['bad_response', /invalid character|unexpected EOF|unexpected end of JSON/i],
]

export function classifyUpstreamError(text: string): UpstreamKind {
  for (const [kind, pattern] of rules) {
    if (pattern.test(text)) return kind
  }
  return 'unknown'
}

/** 分类摘要（无法连接上游 / 上游响应超时 / 上游鉴权失败（HTTP 401）…）；无法归类返回 null。 */
export function upstreamSummary(text: string): string | null {
  const kind = classifyUpstreamError(text)
  if (kind === 'unknown') return null
  const label = t(`upstream.error.${kind}` as MessageKey)
  const status = /\bHTTP (\d{3})\b/.exec(text)?.[1]
  return status && kind !== 'cancelled' ? tf('upstream.error.withStatus', { summary: label, status }) : label
}

/** 表格单元格等紧凑位置：能归类就显示摘要，否则原文。 */
export function upstreamLabel(text: string): string {
  return upstreamSummary(text) ?? text
}
