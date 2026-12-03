import type { MessageKey } from './i18n'

export interface ChannelPreset {
  id: string
  labelKey: MessageKey
  baseUrl: string
  type: string
  supportsResponses: boolean
  supportsAnthropic: boolean
  supportsGemini?: boolean
  // 原生 Messages 的上游路径；缺省 /v1/messages（Anthropic 官方）。第三方网关把 Messages 挂在别处时填写。
  messagesPath?: string
  // 协议端点与 Chat 不同根路径时的基础地址；缺省沿用 baseUrl。
  responsesBaseUrl?: string
  messagesBaseUrl?: string
  defaultName: string
  descKey: MessageKey
  modelsPlaceholder: string
}

export const CUSTOM_CHANNEL_PRESET = 'custom'

// 厂商基址的唯一维护点：新增/调整厂商只改这里，表单与提示自动生效；文案键见 i18n.ts 的 preset.* 。
export const CHANNEL_PRESETS: ChannelPreset[] = [
  {
    id: 'openai',
    labelKey: 'preset.openai.label',
    baseUrl: 'https://api.openai.com/v1',
    type: 'openai',
    supportsResponses: true,
    supportsAnthropic: false,
    defaultName: 'openai-main',
    descKey: 'preset.openai.desc',
    modelsPlaceholder: 'gpt-4o\ngpt-4o-mini',
  },
  {
    id: 'deepseek',
    labelKey: 'preset.deepseek.label',
    baseUrl: 'https://api.deepseek.com',
    type: 'deepseek',
    supportsResponses: true,
    supportsAnthropic: true,
    messagesBaseUrl: 'https://api.deepseek.com/anthropic',
    defaultName: 'deepseek-main',
    descKey: 'preset.deepseek.desc',
    modelsPlaceholder: 'deepseek-v4-pro\ndeepseek-flash',
  },
  {
    id: 'kimi',
    labelKey: 'preset.kimi.label',
    baseUrl: 'https://api.moonshot.cn/v1',
    type: 'openai-compatible',
    supportsResponses: true,
    supportsAnthropic: true,
    messagesBaseUrl: 'https://api.moonshot.cn/anthropic',
    defaultName: 'kimi-main',
    descKey: 'preset.kimi.desc',
    modelsPlaceholder: 'kimi-k3.1-pro\nkimi-k3',
  },
  {
    id: 'kimi-intl',
    labelKey: 'preset.kimi-intl.label',
    baseUrl: 'https://api.moonshot.ai/v1',
    type: 'openai-compatible',
    supportsResponses: true,
    supportsAnthropic: true,
    messagesBaseUrl: 'https://api.moonshot.ai/anthropic',
    defaultName: 'kimi-intl',
    descKey: 'preset.kimi-intl.desc',
    modelsPlaceholder: 'kimi-k3.1-pro\nkimi-k3',
  },
  {
    id: 'bigmodel',
    labelKey: 'preset.bigmodel.label',
    baseUrl: 'https://open.bigmodel.cn/api/paas/v4',
    type: 'openai-compatible',
    supportsResponses: true,
    supportsAnthropic: true,
    responsesBaseUrl: 'https://open.bigmodel.cn/api/v1',
    messagesBaseUrl: 'https://open.bigmodel.cn/api/anthropic',
    defaultName: 'bigmodel-main',
    descKey: 'preset.bigmodel.desc',
    modelsPlaceholder: 'glm-5.4\nglm-5.3-flash',
  },
  {
    id: 'bigmodel-coding',
    labelKey: 'preset.bigmodel-coding.label',
    baseUrl: 'https://open.bigmodel.cn/api/coding/paas/v4',
    type: 'openai-compatible',
    supportsResponses: true,
    supportsAnthropic: true,
    responsesBaseUrl: 'https://open.bigmodel.cn/api/v1',
    messagesBaseUrl: 'https://open.bigmodel.cn/api/anthropic',
    defaultName: 'bigmodel-coding',
    descKey: 'preset.bigmodel-coding.desc',
    modelsPlaceholder: 'glm-5.4',
  },
  {
    id: 'opencode-go',
    labelKey: 'preset.opencode-go.label',
    baseUrl: 'https://opencode.ai/inference/go/openai/v1',
    type: 'openai-compatible',
    supportsResponses: true,
    supportsAnthropic: true,
    messagesBaseUrl: 'https://opencode.ai/inference/go/anthropic',
    defaultName: 'opencode-go',
    descKey: 'preset.opencode-go.desc',
    modelsPlaceholder: 'kimi-k3\ngpt-6-luna\nglm-5.3-flash',
  },
  {
    id: 'zai-coding',
    labelKey: 'preset.zai-coding.label',
    baseUrl: 'https://api.z.ai/api/coding/paas/v4',
    type: 'openai-compatible',
    supportsResponses: true,
    supportsAnthropic: true,
    responsesBaseUrl: 'https://api.z.ai/api/v1',
    messagesBaseUrl: 'https://api.z.ai/api/anthropic',
    defaultName: 'zai-coding',
    descKey: 'preset.zai-coding.desc',
    modelsPlaceholder: 'glm-5.4',
  },
  {
    id: 'anthropic',
    labelKey: 'preset.anthropic.label',
    baseUrl: 'https://api.anthropic.com',
    type: 'anthropic',
    supportsResponses: false,
    supportsAnthropic: true,
    defaultName: 'anthropic-main',
    descKey: 'preset.anthropic.desc',
    modelsPlaceholder: 'claude-sonnet-4-5\nclaude-opus-4-1',
  },
  {
    id: 'gemini',
    labelKey: 'preset.gemini.label',
    baseUrl: 'https://generativelanguage.googleapis.com',
    type: 'gemini',
    supportsResponses: false,
    supportsAnthropic: false,
    supportsGemini: true,
    defaultName: 'gemini-main',
    descKey: 'preset.gemini.desc',
    modelsPlaceholder: 'gemini-2.5-pro\ngemini-2.5-flash',
  },
  {
    id: 'command-code-goat',
    labelKey: 'preset.command-code-goat.label',
    baseUrl: 'https://api.commandcode.ai/provider/v1',
    type: 'openai-compatible',
    supportsResponses: true,
    supportsAnthropic: true,
    messagesPath: '/messages',
    defaultName: 'command-code-goat',
    descKey: 'preset.command-code-goat.desc',
    modelsPlaceholder: 'deepseek/deepseek-v4-flash\nmoonshotai/Kimi-K3.1-Pro',
  },
]

export function findChannelPreset(id: string): ChannelPreset | undefined {
  return CHANNEL_PRESETS.find((preset) => preset.id === id)
}

// 预设渠道的名称自动生成：默认名被占用时依次尝试 -2 / -3 …（名称有唯一索引，重复创建同一预设时必须避开）。
export function uniquePresetName(base: string, taken: string[]): string {
  const used = new Set(taken)
  if (!used.has(base)) return base
  for (let i = 2; ; i++) {
    const candidate = `${base}-${i}`
    if (!used.has(candidate)) return candidate
  }
}
