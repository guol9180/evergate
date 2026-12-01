import assert from 'node:assert/strict'
import test from 'node:test'
import { CHANNEL_PRESETS, findChannelPreset, uniquePresetName } from '../src/lib/channelPresets.ts'

test('OpenCode Go preset fills the official OpenAI-compatible endpoint', () => {
  const preset = findChannelPreset('opencode-go')
  assert.ok(preset)
  assert.equal(preset.baseUrl, 'https://opencode.ai/inference/go/openai/v1')
  assert.equal(preset.type, 'openai-compatible')
  assert.equal(preset.supportsResponses, true)
  assert.equal(preset.supportsAnthropic, false)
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
  assert.equal(intl.supportsAnthropic, false)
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

// 付月费的套餐预设默认标记订阅（不按 token 计成本）；按量预设不带该标记（T142）
test('only flat-rate plan presets default to subscription billing', () => {
  const subscriptions = CHANNEL_PRESETS.filter((preset) => preset.subscription)
    .map((preset) => preset.id)
    .sort()
  assert.deepEqual(subscriptions, ['bigmodel-coding', 'command-code-goat', 'opencode-go', 'zai-coding'])
})

test('preset channel names avoid the unique index with -2 / -3 suffixes', () => {
  assert.equal(uniquePresetName('bigmodel-main', []), 'bigmodel-main')
  assert.equal(uniquePresetName('bigmodel-main', ['bigmodel-main']), 'bigmodel-main-2')
  assert.equal(uniquePresetName('bigmodel-main', ['bigmodel-main', 'bigmodel-main-2', 'bigmodel-main-3']), 'bigmodel-main-4')
})
