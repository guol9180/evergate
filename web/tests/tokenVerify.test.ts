import assert from 'node:assert/strict'
import test from 'node:test'
import { extractModelIds, usageOf, verifyHintKey, verifyToken } from '../src/lib/tokenVerify.ts'

type Planned = { status?: number; body?: unknown } | Error

/** 按调用顺序回放的 fetch 桩：记录 URL / 请求头 / 请求体，供断言协议路径与鉴权形态。 */
function stubFetch(planned: Planned[]) {
  const calls: { url: string; headers: Record<string, string>; body: unknown }[] = []
  globalThis.fetch = (async (input: string | URL | Request, init?: RequestInit) => {
    const headers: Record<string, string> = {}
    new Headers(init?.headers).forEach((value, key) => {
      headers[key] = value
    })
    calls.push({ url: String(input), headers, body: init?.body ? JSON.parse(String(init.body)) : null })
    const next = planned.shift()
    if (next instanceof Error) throw next
    return new Response(JSON.stringify(next?.body ?? {}), { status: next?.status ?? 200 })
  }) as typeof fetch
  return calls
}

test('verifyToken walks the real downstream entry per protocol: models first, then one minimal request', async () => {
  const cases = [
    {
      protocol: 'chat' as const,
      path: '/v1/chat/completions',
      auth: 'authorization',
      reply: { model: 'gpt-5', usage: { prompt_tokens: 3, completion_tokens: 1, total_tokens: 4 } },
    },
    {
      protocol: 'responses' as const,
      path: '/v1/responses',
      auth: 'authorization',
      reply: { model: 'gpt-5', usage: { input_tokens: 1, output_tokens: 1, total_tokens: 2 } },
    },
    {
      protocol: 'anthropic' as const,
      path: '/v1/messages',
      auth: 'x-api-key',
      reply: { model: 'claude', usage: { input_tokens: 2, output_tokens: 1 } },
    },
  ]
  for (const tc of cases) {
    const calls = stubFetch([{ body: { data: [{ id: 'first-model' }] } }, { body: tc.reply }])
    const outcome = await verifyToken(tc.protocol, 'eg-secret', 'http://gw.test/v1')
    assert.equal(outcome.ok, true)
    if (!outcome.ok) continue
    assert.equal(outcome.model, tc.reply.model)
    assert.equal(outcome.status, 200)
    assert.equal(calls.length, 2)
    assert.equal(calls[0].url, 'http://gw.test/v1/models')
    assert.equal(calls[1].url, 'http://gw.test' + tc.path)
    assert.ok(calls[1].headers[tc.auth].includes('eg-secret'), `${tc.protocol}: auth header ${tc.auth}`)
    assert.equal(calls[1].headers['x-evergate-source'], 'token_verify')
    const body = calls[1].body as Record<string, unknown>
    assert.equal(body.model, 'first-model')
    if (tc.protocol === 'anthropic') {
      assert.equal(calls[0].headers['anthropic-version'], '2023-06-01')
      assert.equal(calls[1].headers['anthropic-version'], '2023-06-01')
      assert.equal(calls[1].headers.authorization, undefined)
      assert.equal(body.max_tokens, 16)
    } else {
      assert.equal(body.max_tokens, undefined, 'Chat / Responses verification must not send max_tokens (reasoning models reject it)')
    }
    if (tc.protocol === 'responses') assert.equal(body.store, false)
  }
})

test('verifyToken reports stable error codes without a second call and maps them to hints', async () => {
  const calls = stubFetch([{ status: 401, body: { error: { message: 'unknown token', code: 'invalid_token' } } }])
  const outcome = await verifyToken('chat', 'eg-bad', 'http://gw.test/v1')
  assert.equal(outcome.ok, false)
  if (outcome.ok) return
  assert.equal(outcome.status, 401)
  assert.equal(outcome.code, 'invalid_token')
  assert.equal(outcome.message, 'unknown token')
  assert.equal(calls.length, 1)
  assert.equal(verifyHintKey(outcome.code, outcome.status), 'tokens.verify.hint.invalidToken')

  stubFetch([{ body: { data: [{ id: 'm' }] } }, { status: 503, body: { error: { message: 'exhausted', code: 'all_channels_exhausted' } } }])
  const exhausted = await verifyToken('responses', 'eg-ok', 'http://gw.test/v1')
  assert.equal(exhausted.ok, false)
  assert.equal(verifyHintKey(exhausted.ok ? null : exhausted.code, exhausted.ok ? null : exhausted.status), 'tokens.verify.hint.exhausted')
})

test('verifyToken surfaces empty model lists and network failures with their own codes', async () => {
  stubFetch([{ body: { data: [] } }])
  const empty = await verifyToken('chat', 'eg-ok', 'http://gw.test/v1')
  assert.equal(empty.ok, false)
  if (!empty.ok) {
    assert.equal(empty.code, 'no_models')
    assert.equal(verifyHintKey(empty.code, empty.status), 'tokens.verify.hint.noModels')
  }

  stubFetch([new TypeError('Failed to fetch')])
  const offline = await verifyToken('anthropic', 'eg-ok', 'http://gw.test/v1')
  assert.equal(offline.ok, false)
  if (!offline.ok) {
    assert.equal(offline.status, null)
    assert.equal(offline.code, 'network')
    assert.equal(verifyHintKey(offline.code, offline.status), 'tokens.verify.hint.network')
  }
})

test('extractModelIds and usageOf accept the OpenAI and Anthropic wire shapes', () => {
  assert.deepEqual(extractModelIds({ data: [{ id: 'gpt-5' }, { id: 'claude' }, { object: 'model' }] }), ['gpt-5', 'claude'])
  assert.deepEqual(extractModelIds({ models: [{ name: 'gemini' }] }), [])
  assert.deepEqual(usageOf({ usage: { input_tokens: 5, output_tokens: 2 } }), { prompt: 5, completion: 2, total: null })
  assert.deepEqual(usageOf({ usage: { prompt_tokens: 5, completion_tokens: 2, total_tokens: 7 } }), { prompt: 5, completion: 2, total: 7 })
  assert.deepEqual(usageOf({}), { prompt: null, completion: null, total: null })
})

test('verifyHintKey falls back to status classes and leaves unknown codes to the generic hint', () => {
  assert.equal(verifyHintKey('messages_native_required', 400), 'tokens.verify.hint.nativeRequired')
  assert.equal(verifyHintKey(null, 429), 'tokens.verify.hint.rateLimited')
  assert.equal(verifyHintKey(null, 503), 'tokens.verify.hint.exhausted')
  assert.equal(verifyHintKey('some_new_upstream_code', 500), null)
})
