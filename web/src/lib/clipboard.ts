import type { MessageKey } from './i18n'

/** 复制文本到剪贴板；Clipboard API 不可用或失败时回退 execCommand，返回是否成功。 */
export async function copyText(text: string): Promise<boolean> {
  if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text)
      return true
    } catch {
      // 非安全上下文（http://局域网 IP）或权限被拒时走回退
    }
  }
  try {
    const area = document.createElement('textarea')
    area.value = text
    area.setAttribute('readonly', '')
    area.style.position = 'fixed'
    area.style.opacity = '0'
    document.body.appendChild(area)
    area.select()
    const ok = document.execCommand('copy')
    area.remove()
    return ok
  } catch {
    return false
  }
}

/** 生成常见客户端的环境变量片段；baseURL 为空时用当前页面 origin 推断。 */
export function clientEnvSnippet(key: string, baseURL: string): string {
  const root = protocolRoot(baseURL)
  return [
    `OPENAI_BASE_URL=${baseURL}`,
    `OPENAI_API_KEY=${key}`,
    '',
    `ANTHROPIC_BASE_URL=${root}`,
    `ANTHROPIC_AUTH_TOKEN=${key}`,
    '',
    `export EVERGATE_BASE_URL="${baseURL}" EVERGATE_API_KEY="${key}"`,
  ].join('\n')
}

/** 三协议「一键获取模型列表」的 curl 示例；复用上面的 EVERGATE_* 变量，避免重复暴露明文 key。 */
export function modelListSnippets(baseURL: string): string {
  const root = protocolRoot(baseURL)
  return [
    '# OpenAI / OpenAI-compatible',
    'curl "$EVERGATE_BASE_URL/models" -H "Authorization: Bearer $EVERGATE_API_KEY"',
    '',
    '# Anthropic Messages',
    'curl "$EVERGATE_BASE_URL/models" -H "x-api-key: $EVERGATE_API_KEY" -H "anthropic-version: 2023-06-01"',
    '',
    '# Gemini API',
    `curl "${root}/v1beta/models" -H "x-goog-api-key: $EVERGATE_API_KEY"`,
  ].join('\n')
}

/** 令牌创建弹窗可选的客户端；片段字段与 README「接入客户端」同义，仓库内不出现第二份文案副本。 */
export type ClientPreset = 'env' | 'openai-python' | 'openai-node' | 'codex' | 'claude-code' | 'cursor' | 'cline' | 'opencode' | 'curl'

export const CLIENT_PRESETS: readonly { id: ClientPreset; labelKey: MessageKey }[] = [
  { id: 'openai-python', labelKey: 'tokens.client.openai-python' },
  { id: 'openai-node', labelKey: 'tokens.client.openai-node' },
  { id: 'codex', labelKey: 'tokens.client.codex' },
  { id: 'claude-code', labelKey: 'tokens.client.claude-code' },
  { id: 'cursor', labelKey: 'tokens.client.cursor' },
  { id: 'cline', labelKey: 'tokens.client.cline' },
  { id: 'opencode', labelKey: 'tokens.client.opencode' },
  { id: 'curl', labelKey: 'tokens.client.curl' },
  { id: 'env', labelKey: 'tokens.client.env' },
]

export const DEFAULT_CLIENT_PRESET: ClientPreset = 'openai-python'

/** 模型名占位：片段里的 <model> 由用户替换为渠道中的对外模型名。 */
export const MODEL_PLACEHOLDER = '<model>'

/** 「验证此令牌」按客户端接入协议走真实下游入口；env / curl 按最通用的 Chat Completions 验证。 */
export type VerifyProtocol = 'chat' | 'responses' | 'anthropic'

export function verifyProtocolOf(client: ClientPreset): VerifyProtocol {
  if (client === 'codex') return 'responses'
  if (client === 'claude-code') return 'anthropic'
  return 'chat'
}

/** 去掉结尾的 /v1，得到 Anthropic / Gemini 等客户端使用的协议根地址。 */
export function protocolRoot(baseURL: string): string {
  return baseURL.replace(/\/v1\/?$/, '')
}

/** 按客户端生成可直接粘贴的完整配置；key 与 <model> 已代入。 */
export function clientConfigSnippet(client: ClientPreset, key: string, baseURL: string): string {
  const root = protocolRoot(baseURL)
  const model = MODEL_PLACEHOLDER
  switch (client) {
    case 'env':
      return clientEnvSnippet(key, baseURL)
    case 'openai-python':
      return [
        'from openai import OpenAI',
        '',
        `client = OpenAI(base_url="${baseURL}", api_key="${key}")`,
        `resp = client.chat.completions.create(model="${model}", messages=[{"role": "user", "content": "hi"}])`,
      ].join('\n')
    case 'openai-node':
      return [
        "import OpenAI from 'openai'",
        '',
        `const client = new OpenAI({ baseURL: '${baseURL}', apiKey: '${key}' })`,
        `const resp = await client.chat.completions.create({ model: '${model}', messages: [{ role: 'user', content: 'hi' }] })`,
      ].join('\n')
    case 'codex':
      return [
        '# ~/.codex/config.toml',
        'model_provider = "evergate"',
        `model = "${model}"`,
        '',
        '[model_providers.evergate]',
        'name = "EverGate"',
        `base_url = "${baseURL}"`,
        'wire_api = "responses"',
        'env_key = "EVERGATE_API_KEY"',
        '',
        '# shell',
        `export EVERGATE_API_KEY="${key}"`,
      ].join('\n')
    case 'claude-code':
      return [`export ANTHROPIC_BASE_URL="${root}"`, `export ANTHROPIC_AUTH_TOKEN="${key}"`, `export ANTHROPIC_MODEL="${model}"`].join('\n')
    case 'cursor':
      return [
        '// ~/.cursor/config.json',
        '{',
        `  "openaiBaseUrl": "${baseURL}"`,
        '}',
        '',
        '// Settings → Models → OpenAI API Key:',
        key,
        `// Model: ${model}`,
      ].join('\n')
    case 'cline':
      return ['API Provider : OpenAI Compatible', `Base URL     : ${baseURL}`, `API Key      : ${key}`, `Model ID     : ${model}`].join(
        '\n',
      )
    case 'opencode':
      return [
        '// opencode.json',
        '{',
        '  "provider": {',
        '    "evergate": {',
        '      "type": "openai",',
        `      "baseURL": "${baseURL}",`,
        `      "apiKey": "${key}"`,
        '    }',
        '  }',
        '}',
        '',
        `// model id: evergate/${model}`,
      ].join('\n')
    case 'curl':
      return [
        `curl ${baseURL}/chat/completions \\`,
        `  -H "Authorization: Bearer ${key}" -H "Content-Type: application/json" \\`,
        `  -d '{"model":"${model}","messages":[{"role":"user","content":"hi"}]}'`,
      ].join('\n')
  }
}
