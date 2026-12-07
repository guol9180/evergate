import type { MessageKey } from './i18n'
import type { ChannelProtocol } from '../api/types'

/** 可绑定的单一原生协议（历史渠道的空串不在此列） */
export type BindableProtocol = Exclude<ChannelProtocol, ''>

/** 一个「供应商 + 协议」profile：用户选它创建一个单协议渠道 */
export interface ChannelPresetProfile {
  id: string
  vendor: string
  protocol: BindableProtocol
  baseUrl: string
  type: string
  // 原生 Messages 的上游路径；缺省 /v1/messages（Anthropic 官方）。第三方网关把 Messages 挂在别处时填写。
  messagesPath?: string
  // 协议端点与 Chat 不同根路径时的基础地址；缺省沿用 baseUrl。
  responsesBaseUrl?: string
  messagesBaseUrl?: string
  defaultName: string
  descKey: MessageKey
  modelsPlaceholder: string
}

/** 供应商：按官方原生协议拆成多个 profile */
export interface ChannelVendor {
  id: string
  labelKey: MessageKey
  profiles: ChannelPresetProfile[]
}

export const CUSTOM_CHANNEL_PRESET = 'custom'

export const PROTOCOL_LABELS: Record<BindableProtocol, MessageKey> = {
  chat: 'channels.protocol.chat',
  responses: 'channels.protocol.responses',
  anthropic: 'channels.protocol.anthropic',
  gemini: 'channels.protocol.gemini',
}

// 厂商基址与协议 profile 的唯一维护点：新增/调整厂商只改这里，表单与提示自动生效；文案键见 i18n.ts 的 preset.* 。
// 每个 profile 只声明一个已核验（T168）的原生协议；同一供应商多协议 = 多个 profile = 用户创建多个渠道。
const OPENAI_COMPATIBLE = 'openai-compatible'

// profile id：Chat profile 直接用供应商 id（历史渠道的 preset_id 形态）；其余协议加 -<protocol> 后缀。
// 只提供单一协议的供应商（Anthropic / Gemini 官方）通过 sole 标记省略后缀，保持 id 与历史 preset_id 一致。
function profile(
  vendor: string,
  protocol: BindableProtocol,
  baseUrl: string,
  extra: Partial<Omit<ChannelPresetProfile, 'id' | 'vendor' | 'protocol' | 'baseUrl' | 'type'>> & { type?: string; sole?: boolean } = {},
): ChannelPresetProfile {
  const suffix = protocol === 'chat' || extra.sole ? '' : `-${protocol}`
  return {
    id: `${vendor}${suffix}`,
    vendor,
    protocol,
    baseUrl,
    type: extra.type ?? OPENAI_COMPATIBLE,
    messagesPath: extra.messagesPath,
    responsesBaseUrl: extra.responsesBaseUrl,
    messagesBaseUrl: extra.messagesBaseUrl,
    defaultName: extra.defaultName ?? `${vendor}${suffix}`,
    descKey: extra.descKey ?? (`preset.${vendor}.${protocol}.desc` as MessageKey),
    modelsPlaceholder: extra.modelsPlaceholder ?? '',
  }
}

/** MiniMax 当前在售 LLM（M Plan 可用亦为这两款；MiniMax-M3 为旧款不入占位）。 */
const MINIMAX_MODELS = 'MiniMax-M4\nMiniMax-M3.1-Flash'

export const CHANNEL_VENDORS: ChannelVendor[] = [
  {
    id: 'openai',
    labelKey: 'preset.openai.label',
    profiles: [
      profile('openai', 'chat', 'https://api.openai.com/v1', {
        type: 'openai',
        defaultName: 'openai-main',
        modelsPlaceholder: 'gpt-4o\ngpt-4o-mini',
      }),
      profile('openai', 'responses', 'https://api.openai.com/v1', {
        type: 'openai',
        defaultName: 'openai-responses',
        modelsPlaceholder: 'gpt-4o\ngpt-4o-mini',
      }),
    ],
  },
  {
    id: 'deepseek',
    labelKey: 'preset.deepseek.label',
    profiles: [
      profile('deepseek', 'chat', 'https://api.deepseek.com', {
        type: 'deepseek',
        defaultName: 'deepseek-main',
        modelsPlaceholder: 'deepseek-v4-pro\ndeepseek-flash',
      }),
      profile('deepseek', 'responses', 'https://api.deepseek.com', {
        type: 'deepseek',
        modelsPlaceholder: 'deepseek-v4-pro\ndeepseek-flash',
      }),
      profile('deepseek', 'anthropic', 'https://api.deepseek.com', {
        type: 'deepseek',
        messagesBaseUrl: 'https://api.deepseek.com/anthropic',
        modelsPlaceholder: 'deepseek-v4-pro\ndeepseek-flash',
      }),
    ],
  },
  {
    id: 'kimi',
    labelKey: 'preset.kimi.label',
    profiles: [
      profile('kimi', 'chat', 'https://api.moonshot.cn/v1', { defaultName: 'kimi-main', modelsPlaceholder: 'kimi-k3.1-pro\nkimi-k3' }),
      profile('kimi', 'responses', 'https://api.moonshot.cn/v1', { modelsPlaceholder: 'kimi-k3.1-pro\nkimi-k3' }),
      profile('kimi', 'anthropic', 'https://api.moonshot.cn/v1', {
        messagesBaseUrl: 'https://api.moonshot.cn/anthropic',
        modelsPlaceholder: 'kimi-k3.1-pro\nkimi-k3',
      }),
    ],
  },
  {
    id: 'kimi-intl',
    labelKey: 'preset.kimi-intl.label',
    profiles: [
      profile('kimi-intl', 'chat', 'https://api.moonshot.ai/v1', { defaultName: 'kimi-intl', modelsPlaceholder: 'kimi-k3.1-pro\nkimi-k3' }),
      profile('kimi-intl', 'responses', 'https://api.moonshot.ai/v1', { modelsPlaceholder: 'kimi-k3.1-pro\nkimi-k3' }),
      profile('kimi-intl', 'anthropic', 'https://api.moonshot.ai/v1', {
        messagesBaseUrl: 'https://api.moonshot.ai/anthropic',
        modelsPlaceholder: 'kimi-k3.1-pro\nkimi-k3',
      }),
    ],
  },
  {
    id: 'bigmodel',
    labelKey: 'preset.bigmodel.label',
    profiles: [
      profile('bigmodel', 'chat', 'https://open.bigmodel.cn/api/paas/v4', {
        defaultName: 'bigmodel-main',
        modelsPlaceholder: 'glm-5.4\nglm-5.3-flash',
      }),
      profile('bigmodel', 'responses', 'https://open.bigmodel.cn/api/paas/v4', {
        responsesBaseUrl: 'https://open.bigmodel.cn/api/v1',
        modelsPlaceholder: 'glm-5.4\nglm-5.3-flash',
      }),
      profile('bigmodel', 'anthropic', 'https://open.bigmodel.cn/api/paas/v4', {
        messagesBaseUrl: 'https://open.bigmodel.cn/api/anthropic',
        modelsPlaceholder: 'glm-5.4\nglm-5.3-flash',
      }),
    ],
  },
  {
    id: 'bigmodel-coding',
    labelKey: 'preset.bigmodel-coding.label',
    profiles: [
      profile('bigmodel-coding', 'chat', 'https://open.bigmodel.cn/api/coding/paas/v4', {
        defaultName: 'bigmodel-coding',
        modelsPlaceholder: 'glm-5.4',
      }),
      profile('bigmodel-coding', 'responses', 'https://open.bigmodel.cn/api/coding/paas/v4', {
        responsesBaseUrl: 'https://open.bigmodel.cn/api/v1',
        modelsPlaceholder: 'glm-5.4',
      }),
      profile('bigmodel-coding', 'anthropic', 'https://open.bigmodel.cn/api/coding/paas/v4', {
        messagesBaseUrl: 'https://open.bigmodel.cn/api/anthropic',
        modelsPlaceholder: 'glm-5.4',
      }),
    ],
  },
  {
    id: 'zai-coding',
    labelKey: 'preset.zai-coding.label',
    profiles: [
      profile('zai-coding', 'chat', 'https://api.z.ai/api/coding/paas/v4', { defaultName: 'zai-coding', modelsPlaceholder: 'glm-5.4' }),
      profile('zai-coding', 'responses', 'https://api.z.ai/api/coding/paas/v4', {
        responsesBaseUrl: 'https://api.z.ai/api/v1',
        modelsPlaceholder: 'glm-5.4',
      }),
      profile('zai-coding', 'anthropic', 'https://api.z.ai/api/coding/paas/v4', {
        messagesBaseUrl: 'https://api.z.ai/api/anthropic',
        modelsPlaceholder: 'glm-5.4',
      }),
    ],
  },
  // MiniMax（T200，官方文档 2026-12-07 核验）：国内 host 为 api.minimax.cn（不是旧文档的 api.minimax.chat）。
  // 按量付费与 M Plan 订阅端点相同、只是 key 不同（M Plan key 走套餐额度，与按量付费 key 不通用），按用户选套餐的方式拆成两个供应商。
  // 三个协议均为官方兼容端点：Chat / Responses 在 {host}/v1，Anthropic 在 {host}/anthropic；每个 profile 只绑定一个协议。
  {
    id: 'minimax',
    labelKey: 'preset.minimax.label',
    profiles: [
      profile('minimax', 'chat', 'https://api.minimax.cn/v1', { defaultName: 'minimax-main', modelsPlaceholder: MINIMAX_MODELS }),
      profile('minimax', 'responses', 'https://api.minimax.cn/v1', { modelsPlaceholder: MINIMAX_MODELS }),
      profile('minimax', 'anthropic', 'https://api.minimax.cn/v1', {
        messagesBaseUrl: 'https://api.minimax.cn/anthropic',
        modelsPlaceholder: MINIMAX_MODELS,
      }),
    ],
  },
  {
    id: 'minimax-m-plan',
    labelKey: 'preset.minimax-m-plan.label',
    profiles: [
      profile('minimax-m-plan', 'chat', 'https://api.minimax.cn/v1', { defaultName: 'minimax-m-plan', modelsPlaceholder: MINIMAX_MODELS }),
      profile('minimax-m-plan', 'responses', 'https://api.minimax.cn/v1', { modelsPlaceholder: MINIMAX_MODELS }),
      profile('minimax-m-plan', 'anthropic', 'https://api.minimax.cn/v1', {
        messagesBaseUrl: 'https://api.minimax.cn/anthropic',
        modelsPlaceholder: MINIMAX_MODELS,
      }),
    ],
  },
  {
    id: 'minimax-intl',
    labelKey: 'preset.minimax-intl.label',
    profiles: [
      profile('minimax-intl', 'chat', 'https://api.minimax.io/v1', { defaultName: 'minimax-intl', modelsPlaceholder: MINIMAX_MODELS }),
      profile('minimax-intl', 'responses', 'https://api.minimax.io/v1', { modelsPlaceholder: MINIMAX_MODELS }),
      profile('minimax-intl', 'anthropic', 'https://api.minimax.io/v1', {
        messagesBaseUrl: 'https://api.minimax.io/anthropic',
        modelsPlaceholder: MINIMAX_MODELS,
      }),
    ],
  },
  {
    id: 'minimax-intl-m-plan',
    labelKey: 'preset.minimax-intl-m-plan.label',
    profiles: [
      profile('minimax-intl-m-plan', 'chat', 'https://api.minimax.io/v1', {
        defaultName: 'minimax-intl-m-plan',
        modelsPlaceholder: MINIMAX_MODELS,
      }),
      profile('minimax-intl-m-plan', 'responses', 'https://api.minimax.io/v1', { modelsPlaceholder: MINIMAX_MODELS }),
      profile('minimax-intl-m-plan', 'anthropic', 'https://api.minimax.io/v1', {
        messagesBaseUrl: 'https://api.minimax.io/anthropic',
        modelsPlaceholder: MINIMAX_MODELS,
      }),
    ],
  },
  {
    id: 'opencode-go',
    labelKey: 'preset.opencode-go.label',
    profiles: [
      profile('opencode-go', 'chat', 'https://opencode.ai/inference/go/openai/v1', {
        defaultName: 'opencode-go',
        modelsPlaceholder: 'kimi-k3\ngpt-6-luna\nglm-5.3-flash',
      }),
      profile('opencode-go', 'anthropic', 'https://opencode.ai/inference/go/openai/v1', {
        messagesBaseUrl: 'https://opencode.ai/inference/go/anthropic',
        modelsPlaceholder: 'kimi-k3\ngpt-6-luna\nglm-5.3-flash',
      }),
    ],
  },
  {
    id: 'anthropic',
    labelKey: 'preset.anthropic.label',
    profiles: [
      profile('anthropic', 'anthropic', 'https://api.anthropic.com', {
        type: 'anthropic',
        sole: true,
        defaultName: 'anthropic-main',
        modelsPlaceholder: 'claude-sonnet-4-5\nclaude-opus-4-1',
      }),
    ],
  },
  {
    id: 'gemini',
    labelKey: 'preset.gemini.label',
    profiles: [
      profile('gemini', 'gemini', 'https://generativelanguage.googleapis.com', {
        type: 'gemini',
        sole: true,
        defaultName: 'gemini-main',
        modelsPlaceholder: 'gemini-2.5-pro\ngemini-2.5-flash',
      }),
    ],
  },
  {
    id: 'command-code-goat',
    labelKey: 'preset.command-code-goat.label',
    profiles: [
      profile('command-code-goat', 'chat', 'https://api.commandcode.ai/provider/v1', {
        defaultName: 'command-code-goat',
        modelsPlaceholder: 'deepseek/deepseek-v4-flash\nmoonshotai/Kimi-K3.1-Pro',
      }),
      profile('command-code-goat', 'responses', 'https://api.commandcode.ai/provider/v1', {
        modelsPlaceholder: 'deepseek/deepseek-v4-flash\nmoonshotai/Kimi-K3.1-Pro',
      }),
      profile('command-code-goat', 'anthropic', 'https://api.commandcode.ai/provider/v1', {
        messagesPath: '/messages',
        modelsPlaceholder: 'deepseek/deepseek-v4-flash\nmoonshotai/Kimi-K3.1-Pro',
      }),
    ],
  },
]

/** 全部 profile 的扁平列表（Select 与测试用） */
export const CHANNEL_PRESETS: ChannelPresetProfile[] = CHANNEL_VENDORS.flatMap((vendor) => vendor.profiles)

export function findChannelPreset(id: string): ChannelPresetProfile | undefined {
  return CHANNEL_PRESETS.find((preset) => preset.id === id)
}

export function findChannelVendor(id: string): ChannelVendor | undefined {
  return CHANNEL_VENDORS.find((vendor) => vendor.id === id)
}

/** 渠道所属供应商：按 preset_id 前缀匹配（历史渠道的 preset_id 形如 deepseek / bigmodel-coding） */
export function vendorOfPreset(presetId: string): ChannelVendor | undefined {
  if (!presetId) return undefined
  return CHANNEL_VENDORS.find((vendor) => vendor.profiles.some((p) => p.id === presetId))
}

/** 历史渠道（protocol 为空）的默认 profile：优先按 preset_id 命中 chat profile，否则按 type 推断协议 */
export function legacyDefaultProfile(channel: {
  preset_id?: string
  type?: string
  supports_anthropic?: boolean
  supports_gemini?: boolean
  supports_responses?: boolean
}): ChannelPresetProfile | undefined {
  const vendor = vendorOfPreset(channel.preset_id ?? '')
  if (vendor) return vendor.profiles.find((p) => p.protocol === 'chat') ?? vendor.profiles[0]
  if (channel.supports_gemini || channel.type === 'gemini') return findChannelPreset('gemini')
  if (channel.supports_anthropic || channel.type === 'anthropic') return findChannelPreset('anthropic')
  return CHANNEL_PRESETS[0]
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
