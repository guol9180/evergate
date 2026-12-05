import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  CLIENT_PRESETS,
  clientConfigSnippet,
  clientEnvSnippet,
  copyText,
  modelListSnippets,
  protocolRoot,
  verifyProtocolOf,
  type ClientPreset,
} from '../../src/lib/clipboard'

describe('modelListSnippets', () => {
  it('covers the OpenAI, Anthropic and Gemini model-list endpoints', () => {
    const snippet = modelListSnippets('http://gw.test/v1')
    expect(snippet).toContain('curl "$EVERGATE_BASE_URL/models" -H "Authorization: Bearer $EVERGATE_API_KEY"')
    expect(snippet).toContain('curl "$EVERGATE_BASE_URL/models" -H "x-api-key: $EVERGATE_API_KEY" -H "anthropic-version: 2023-06-01"')
    expect(snippet).toContain('curl "http://gw.test/v1beta/models" -H "x-goog-api-key: $EVERGATE_API_KEY"')
  })
})

describe('clipboard fallback', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('uses navigator.clipboard when available', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('navigator', { clipboard: { writeText } })
    expect(await copyText('x')).toBe(true)
    expect(writeText).toHaveBeenCalledWith('x')
  })

  it('falls back to execCommand when clipboard API is missing', async () => {
    vi.stubGlobal('navigator', {})
    const exec = vi.fn().mockReturnValue(true)
    document.execCommand = exec
    expect(await copyText('y')).toBe(true)
    expect(exec).toHaveBeenCalledWith('copy')
  })

  it('reports failure when both paths fail', async () => {
    vi.stubGlobal('navigator', {})
    document.execCommand = vi.fn().mockReturnValue(false)
    expect(await copyText('z')).toBe(false)
  })
})

describe('clientEnvSnippet', () => {
  it('derives Anthropic root from the OpenAI base URL and includes the key once per client', () => {
    const s = clientEnvSnippet('eg-abc', 'http://localhost:8787/v1')
    expect(s).toContain('OPENAI_BASE_URL=http://localhost:8787/v1')
    expect(s).toContain('OPENAI_API_KEY=eg-abc')
    expect(s).toContain('ANTHROPIC_BASE_URL=http://localhost:8787')
    expect(s).toContain('ANTHROPIC_AUTH_TOKEN=eg-abc')
    expect(s).not.toContain('ANTHROPIC_BASE_URL=http://localhost:8787/v1')
  })
})

describe('clientConfigSnippet (T189)', () => {
  const key = 'eg-abc'
  const baseURL = 'http://localhost:8787/v1'

  it('covers every selectable client with the key and the base URL or protocol root', () => {
    expect(CLIENT_PRESETS.map((preset) => preset.id)).toEqual([
      'openai-python',
      'openai-node',
      'codex',
      'claude-code',
      'cursor',
      'cline',
      'opencode',
      'curl',
      'env',
    ])
    for (const preset of CLIENT_PRESETS) {
      const snippet = clientConfigSnippet(preset.id, key, baseURL)
      expect(snippet, preset.id).toContain(key)
      // env 片段只有地址与令牌，模型由客户端自己指定
      if (preset.id !== 'env') expect(snippet, preset.id).toContain('<model>')
      expect(snippet, preset.id).toMatch(
        preset.id === 'claude-code' ? /ANTHROPIC_BASE_URL="http:\/\/localhost:8787"/ : /http:\/\/localhost:8787\/v1/,
      )
    }
  })

  it('mirrors the README wiring per client', () => {
    expect(clientConfigSnippet('openai-python', key, baseURL)).toContain('client.chat.completions.create(')
    expect(clientConfigSnippet('openai-node', key, baseURL)).toContain("new OpenAI({ baseURL: 'http://localhost:8787/v1'")
    expect(clientConfigSnippet('codex', key, baseURL)).toContain('wire_api = "responses"')
    expect(clientConfigSnippet('codex', key, baseURL)).toContain('export EVERGATE_API_KEY="eg-abc"')
    expect(clientConfigSnippet('claude-code', key, baseURL)).toContain('export ANTHROPIC_AUTH_TOKEN="eg-abc"')
    expect(clientConfigSnippet('claude-code', key, baseURL)).not.toContain('/v1"')
    expect(clientConfigSnippet('cursor', key, baseURL)).toContain('"openaiBaseUrl": "http://localhost:8787/v1"')
    expect(clientConfigSnippet('cline', key, baseURL)).toContain('Base URL     : http://localhost:8787/v1')
    expect(clientConfigSnippet('opencode', key, baseURL)).toContain('"apiKey": "eg-abc"')
    expect(clientConfigSnippet('curl', key, baseURL)).toContain('curl http://localhost:8787/v1/chat/completions')
    expect(clientConfigSnippet('env', key, baseURL)).toBe(clientEnvSnippet(key, baseURL))
  })

  it('keeps the base_path prefix in every URL form', () => {
    const prefixed = 'http://localhost:8787/eg/v1'
    expect(protocolRoot(prefixed)).toBe('http://localhost:8787/eg')
    expect(clientConfigSnippet('claude-code', key, prefixed)).toContain('ANTHROPIC_BASE_URL="http://localhost:8787/eg"')
    expect(clientConfigSnippet('curl', key, prefixed)).toContain('curl http://localhost:8787/eg/v1/chat/completions')
  })

  it('maps each client to the protocol used by "verify this token"', () => {
    const expected: Record<ClientPreset, string> = {
      'openai-python': 'chat',
      'openai-node': 'chat',
      codex: 'responses',
      'claude-code': 'anthropic',
      cursor: 'chat',
      cline: 'chat',
      opencode: 'chat',
      curl: 'chat',
      env: 'chat',
    }
    for (const preset of CLIENT_PRESETS) {
      expect(verifyProtocolOf(preset.id), preset.id).toBe(expected[preset.id])
    }
  })
})
