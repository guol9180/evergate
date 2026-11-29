import { afterEach, describe, expect, it, vi } from 'vitest'
import { clientEnvSnippet, copyText, modelListSnippets } from '../../src/lib/clipboard'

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
