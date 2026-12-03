import assert from 'node:assert/strict'
import test from 'node:test'
import { CHANNEL_PRESETS, findChannelPreset, uniquePresetName } from '../src/lib/channelPresets.ts'

test('OpenCode Go preset fills the official OpenAI-compatible endpoint', () => {
  const preset = findChannelPreset('opencode-go')
  assert.ok(preset)
  assert.equal(preset.baseUrl, 'https://opencode.ai/inference/go/openai/v1')
  assert.equal(preset.type, 'openai-compatible')
  assert.equal(preset.supportsResponses, true)
  assert.equal(preset.supportsAnthropic, true)
  assert.equal(preset.messagesBaseUrl, 'https://opencode.ai/inference/go/anthropic')
  assert.match(preset.modelsPlaceholder, /glm-5\.3-flash/)
})

test('channel preset ids stay unique', () => {
  const ids = CHANNEL_PRESETS.map((preset) => preset.id)
  assert.equal(new Set(ids).size, ids.length)
})

// 一个供应商只保留一条标准协议预设；Anthropic 兼容重复项已移除（T141）
test('no vendor ships a second Anthropic-compatible preset', () => {
  const removed = CHANNEL_PRESETS.filter((preset) => /-anthropic$/.test(preset.id))
  assert.deepEqual(removed, [])
  assert.equal(findChannelPreset('deepseek-anthropic'), undefined)
  assert.equal(findChannelPreset('kimi-anthropic'), undefined)
})

test('Kimi domestic and international presets use separate domains', () => {
  assert.equal(findChannelPreset('kimi')?.baseUrl, 'https://api.moonshot.cn/v1')
  const intl = findChannelPreset('kimi-intl')
  assert.ok(intl)
  assert.equal(intl.baseUrl, 'https://api.moonshot.ai/v1')
  assert.equal(intl.supportsAnthropic, true)
  assert.equal(intl.messagesBaseUrl, 'https://api.moonshot.ai/anthropic')
})

// GOAT 同一 base 服务三种端点：Messages 挂在非标准路径，必须由预设带 messagesPath
test('Command Code GOAT preset enables three protocols with a custom messages path', () => {
  const goat = findChannelPreset('command-code-goat')
  assert.ok(goat)
  assert.equal(goat.baseUrl, 'https://api.commandcode.ai/provider/v1')
  assert.equal(goat.supportsResponses, true)
  assert.equal(goat.supportsAnthropic, true)
  assert.equal(goat.supportsGemini ?? false, false)
  assert.equal(goat.messagesPath, '/messages')
  assert.match(goat.modelsPlaceholder, /\w+\/[\w.-]+/) // 厂商前缀形态，如 deepseek/deepseek-v4-flash
})

// 除 GOAT 外的预设都走 Anthropic 官方 /v1/messages，不携带自定义路径
test('only GOAT overrides the messages path', () => {
  const overrides = CHANNEL_PRESETS.filter((preset) => preset.messagesPath && preset.messagesPath !== '/v1/messages')
  assert.deepEqual(
    overrides.map((preset) => preset.id),
    ['command-code-goat'],
  )
})

// T168：上游官方文档确认的原生端点必须随预设带出，避免把支持 Messages / Responses 的供应商降级成桥接
test('presets carry official protocol base URLs', () => {
  const endpoints: Array<[string, Partial<{ responses: string; messages: string }>]> = [
    ['deepseek', { messages: 'https://api.deepseek.com/anthropic' }],
    ['kimi', { messages: 'https://api.moonshot.cn/anthropic' }],
    ['kimi-intl', { messages: 'https://api.moonshot.ai/anthropic' }],
    ['bigmodel', { responses: 'https://open.bigmodel.cn/api/v1', messages: 'https://open.bigmodel.cn/api/anthropic' }],
    ['bigmodel-coding', { responses: 'https://open.bigmodel.cn/api/v1', messages: 'https://open.bigmodel.cn/api/anthropic' }],
    ['zai-coding', { responses: 'https://api.z.ai/api/v1', messages: 'https://api.z.ai/api/anthropic' }],
    ['opencode-go', { messages: 'https://opencode.ai/inference/go/anthropic' }],
  ]
  for (const [id, expected] of endpoints) {
    const preset = findChannelPreset(id)
    assert.ok(preset, id)
    assert.equal(preset.responsesBaseUrl ?? '', expected.responses ?? '', `${id} responses base`)
    assert.equal(preset.messagesBaseUrl ?? '', expected.messages ?? '', `${id} messages base`)
  }
})

// 原生协议声明必须与端点同时存在：声明 true 却没有可达的基础地址，会退化成打不中上游的 404
test('native capability flags always have a reachable endpoint', () => {
  for (const preset of CHANNEL_PRESETS) {
    if (preset.supportsResponses) {
      assert.ok(preset.responsesBaseUrl || preset.baseUrl, `${preset.id} responses endpoint`)
    }
    if (preset.supportsAnthropic) {
      assert.ok(preset.messagesBaseUrl || preset.messagesPath || preset.baseUrl, `${preset.id} messages endpoint`)
    }
    if (preset.supportsGemini) {
      assert.ok(preset.baseUrl, `${preset.id} gemini endpoint`)
    }
  }
})

test('preset channel names avoid the unique index with -2 / -3 suffixes', () => {
  assert.equal(uniquePresetName('bigmodel-main', []), 'bigmodel-main')
  assert.equal(uniquePresetName('bigmodel-main', ['bigmodel-main']), 'bigmodel-main-2')
  assert.equal(uniquePresetName('bigmodel-main', ['bigmodel-main', 'bigmodel-main-2', 'bigmodel-main-3']), 'bigmodel-main-4')
})
