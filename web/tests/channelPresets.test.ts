import assert from 'node:assert/strict'
import test from 'node:test'
import {
  CHANNEL_PRESETS,
  CHANNEL_VENDORS,
  PROTOCOL_LABELS,
  findChannelPreset,
  findChannelVendor,
  legacyDefaultProfile,
  uniquePresetName,
  vendorOfPreset,
} from '../src/lib/channelPresets.ts'
import { dict } from '../src/lib/i18n.ts'

// T170：预设按「供应商 + 协议」拆 profile，每个 profile 只声明一个已核验的原生协议
test('every preset profile declares exactly one protocol and a reachable endpoint', () => {
  for (const preset of CHANNEL_PRESETS) {
    assert.ok(['chat', 'responses', 'anthropic', 'gemini'].includes(preset.protocol), `${preset.id} protocol`)
    assert.match(preset.baseUrl, /^https:\/\//, `${preset.id} baseUrl`)
    assert.ok(preset.defaultName.length > 0, `${preset.id} defaultName`)
    assert.ok(preset.descKey.startsWith(`preset.${preset.vendor}.${preset.protocol}.desc`), `${preset.id} descKey`)
    if (preset.protocol === 'anthropic') {
      assert.ok(preset.messagesBaseUrl || preset.messagesPath || preset.baseUrl, `${preset.id} messages endpoint`)
    }
  }
})

test('preset profile ids stay unique and the chat profile keeps the vendor id', () => {
  const ids = CHANNEL_PRESETS.map((preset) => preset.id)
  assert.equal(new Set(ids).size, ids.length)
  // 历史渠道的 preset_id（如 deepseek / bigmodel-coding）必须仍能命中该供应商的 Chat profile
  for (const vendor of CHANNEL_VENDORS) {
    const chat = vendor.profiles.find((p) => p.protocol === 'chat')
    if (chat) assert.equal(chat.id, vendor.id)
  }
})

test('one vendor ships one profile per official protocol, never a multi-protocol preset', () => {
  for (const vendor of CHANNEL_VENDORS) {
    const protocols = vendor.profiles.map((p) => p.protocol)
    assert.equal(new Set(protocols).size, protocols.length, `${vendor.id} duplicate protocol`)
    assert.equal(findChannelVendor(vendor.id), vendor)
  }
  // T168 核验的端点随 profile 带出
  const expected: Array<[string, Partial<{ responses: string; messages: string }>]> = [
    ['deepseek-anthropic', { messages: 'https://api.deepseek.com/anthropic' }],
    ['kimi-anthropic', { messages: 'https://api.moonshot.cn/anthropic' }],
    ['kimi-intl-anthropic', { messages: 'https://api.moonshot.ai/anthropic' }],
    ['bigmodel-responses', { responses: 'https://open.bigmodel.cn/api/v1' }],
    ['bigmodel-anthropic', { messages: 'https://open.bigmodel.cn/api/anthropic' }],
    ['bigmodel-coding-responses', { responses: 'https://open.bigmodel.cn/api/v1' }],
    ['bigmodel-coding-anthropic', { messages: 'https://open.bigmodel.cn/api/anthropic' }],
    ['zai-coding-responses', { responses: 'https://api.z.ai/api/v1' }],
    ['zai-coding-anthropic', { messages: 'https://api.z.ai/api/anthropic' }],
    ['opencode-go-anthropic', { messages: 'https://opencode.ai/inference/go/anthropic' }],
  ]
  for (const [id, want] of expected) {
    const preset = findChannelPreset(id)
    assert.ok(preset, id)
    assert.equal(preset.responsesBaseUrl ?? '', want.responses ?? '', `${id} responses base`)
    assert.equal(preset.messagesBaseUrl ?? '', want.messages ?? '', `${id} messages base`)
  }
})

test('OpenCode Go and Command Code GOAT expose only verified protocols', () => {
  const opencode = findChannelVendor('opencode-go')
  assert.ok(opencode)
  assert.deepEqual(opencode.profiles.map((p) => p.protocol).sort(), ['anthropic', 'chat'])
  assert.equal(findChannelPreset('opencode-go')?.baseUrl, 'https://opencode.ai/inference/go/openai/v1')
  assert.match(findChannelPreset('opencode-go')?.modelsPlaceholder ?? '', /glm-5\.3-flash/)

  const goat = findChannelVendor('command-code-goat')
  assert.ok(goat)
  assert.deepEqual(goat.profiles.map((p) => p.protocol).sort(), ['anthropic', 'chat', 'responses'])
  assert.equal(findChannelPreset('command-code-goat')?.baseUrl, 'https://api.commandcode.ai/provider/v1')
  assert.equal(findChannelPreset('command-code-goat-anthropic')?.messagesPath, '/messages')
  assert.match(findChannelPreset('command-code-goat')?.modelsPlaceholder ?? '', /\w+\/[\w.-]+/)
})

// 除 GOAT 外的 Anthropic profile 都走官方 /v1/messages，不携带自定义路径
test('only GOAT overrides the messages path', () => {
  const overrides = CHANNEL_PRESETS.filter((preset) => preset.messagesPath && preset.messagesPath !== '/v1/messages')
  assert.deepEqual(
    overrides.map((preset) => preset.id),
    ['command-code-goat-anthropic'],
  )
})

test('Kimi domestic and international vendors keep separate domains', () => {
  assert.equal(findChannelPreset('kimi')?.baseUrl, 'https://api.moonshot.cn/v1')
  assert.equal(findChannelPreset('kimi-anthropic')?.messagesBaseUrl, 'https://api.moonshot.cn/anthropic')
  assert.equal(findChannelPreset('kimi-intl')?.baseUrl, 'https://api.moonshot.ai/v1')
  assert.equal(findChannelPreset('kimi-intl-anthropic')?.messagesBaseUrl, 'https://api.moonshot.ai/anthropic')
})

test('every protocol label key exists for the four bindable protocols', () => {
  assert.deepEqual(Object.keys(PROTOCOL_LABELS).sort(), ['anthropic', 'chat', 'gemini', 'responses'])
})

// 历史多协议渠道（protocol 为空）编辑时的起点：按 preset_id 命中供应商的 Chat profile，否则按旧能力推断
test('legacy channels resolve an initial profile from preset_id or legacy capability', () => {
  assert.equal(vendorOfPreset('deepseek')?.id, 'deepseek')
  assert.equal(vendorOfPreset('unknown-vendor'), undefined)
  assert.equal(legacyDefaultProfile({ preset_id: 'deepseek' })?.protocol, 'chat')
  assert.equal(legacyDefaultProfile({ type: 'anthropic', supports_anthropic: true })?.protocol, 'anthropic')
  assert.equal(legacyDefaultProfile({ supports_gemini: true })?.protocol, 'gemini')
  assert.equal(legacyDefaultProfile({})?.protocol, 'chat')
})

test('preset channel names avoid the unique index with -2 / -3 suffixes', () => {
  assert.equal(uniquePresetName('bigmodel-main', []), 'bigmodel-main')
  assert.equal(uniquePresetName('bigmodel-main', ['bigmodel-main']), 'bigmodel-main-2')
  assert.equal(uniquePresetName('bigmodel-main', ['bigmodel-main', 'bigmodel-main-2', 'bigmodel-main-3']), 'bigmodel-main-4')
})
// T200：MiniMax 预设按「国内 / 国际 × 按量付费 / M Plan 订阅」拆供应商，端点以官方文档（2026-12-07）为据，
// 每个供应商三个单协议 profile；M Plan 与按量付费端点相同、只是 key 不同，文案必须提醒 key 不通用。
test('MiniMax presets (T200): CN/intl x pay-as-you-go/M Plan, three single-protocol profiles on official endpoints', () => {
  const hosts = {
    minimax: 'https://api.minimax.cn',
    'minimax-m-plan': 'https://api.minimax.cn',
    'minimax-intl': 'https://api.minimax.io',
    'minimax-intl-m-plan': 'https://api.minimax.io',
  }
  for (const [vendor, host] of Object.entries(hosts)) {
    const found = findChannelVendor(vendor)
    assert.ok(found, vendor)
    const byProtocol = Object.fromEntries(found.profiles.map((p) => [p.protocol, p]))
    assert.deepEqual(Object.keys(byProtocol).sort(), ['anthropic', 'chat', 'responses'], vendor)
    assert.equal(byProtocol.chat.id, vendor, `${vendor}: chat profile id keeps the vendor id`)
    assert.equal(byProtocol.chat.baseUrl, `${host}/v1`, `${vendor}: chat base`)
    assert.equal(byProtocol.responses.baseUrl, `${host}/v1`, `${vendor}: responses base`)
    assert.equal(byProtocol.responses.responsesBaseUrl, undefined, `${vendor}: responses stays on the chat root`)
    assert.equal(byProtocol.anthropic.messagesBaseUrl, `${host}/anthropic`, `${vendor}: anthropic base`)
    for (const preset of found.profiles) {
      assert.ok(preset.modelsPlaceholder.includes('MiniMax-M4'), `${preset.id}: M4 placeholder`)
      assert.ok(preset.modelsPlaceholder.includes('MiniMax-M3.1-Flash'), `${preset.id}: M3.1 Flash placeholder`)
      assert.ok((dict['zh-CN'] as Record<string, string>)[preset.descKey], `${preset.id}: zh desc`)
      assert.ok((dict.en as Record<string, string>)[preset.descKey], `${preset.id}: en desc`)
    }
    const mPlan = (dict['zh-CN'] as Record<string, string>)[found.profiles[0].descKey]
    if (vendor.endsWith('m-plan')) assert.match(mPlan, /不通用/, `${vendor}: must warn keys are not interchangeable`)
  }
  assert.equal(findChannelPreset('minimax'), findChannelVendor('minimax')?.profiles[0])
})
