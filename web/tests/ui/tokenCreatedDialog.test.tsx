import userEvent from '@testing-library/user-event'
import { render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, describe, expect, it, vi } from 'vitest'
import Tokens from '../../src/pages/Tokens'
import { t } from '../../src/lib/i18n'

vi.mock('../../src/api/hooks', () => ({
  useTokens: () => ({ data: { items: [] }, isPending: false }),
  useModelCatalog: () => ({ data: { items: [] }, isPending: false, isError: false }),
  // 创建成功态：弹窗直接拿到一次性明文 key
  useCreateToken: () => ({ mutate: vi.fn(), isPending: false, isError: false, data: { key: 'eg-created-once' } }),
  useUpdateToken: () => ({ mutate: vi.fn(), isPending: false, isError: false }),
  useDeleteToken: () => ({ mutate: vi.fn(), isPending: false }),
}))

type Planned = { status?: number; body?: unknown } | Error

function stubFetch(planned: Planned[]) {
  const calls: { url: string; headers: Record<string, string> }[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: string | URL | Request, init?: RequestInit) => {
      const headers: Record<string, string> = {}
      new Headers(init?.headers).forEach((value, key) => {
        headers[key] = value
      })
      calls.push({ url: String(input), headers })
      const next = planned.shift()
      if (next instanceof Error) throw next
      return new Response(JSON.stringify(next?.body ?? {}), { status: next?.status ?? 200 })
    }),
  )
  return calls
}

async function openCreatedDialog(user: ReturnType<typeof userEvent.setup>) {
  render(
    <MemoryRouter>
      <Tokens />
    </MemoryRouter>,
  )
  await user.click(screen.getAllByRole('button', { name: '新建令牌' })[0])
  return screen.findByRole('dialog', {}, { timeout: 4000 })
}

afterEach(() => vi.unstubAllGlobals())

describe('token created dialog: per-client config + verify (T189)', () => {
  it('defaults to the OpenAI Python snippet and switches to the Codex config via the client select', async () => {
    const user = userEvent.setup()
    const dialog = await openCreatedDialog(user)
    expect(within(dialog).getByText(/from openai import OpenAI/)).toBeTruthy()
    expect(within(dialog).getByText(/api_key="eg-created-once"/)).toBeTruthy()

    within(dialog)
      .getByRole('combobox', { name: t('tokens.created.client') })
      .focus()
    await user.keyboard('{ArrowDown}')
    ;(await screen.findByRole('option', { name: t('tokens.client.codex') })).focus()
    await user.keyboard('{Enter}')
    expect(within(dialog).getByText(/wire_api = "responses"/)).toBeTruthy()
    expect(within(dialog).getByText(/export EVERGATE_API_KEY="eg-created-once"/)).toBeTruthy()
  })

  it('verifies through the real downstream entry of the selected client protocol', async () => {
    const user = userEvent.setup()
    const calls = stubFetch([
      { body: { data: [{ id: 'gpt-5' }] } },
      { body: { model: 'gpt-5', usage: { input_tokens: 1, output_tokens: 1, total_tokens: 2 } } },
    ])
    const dialog = await openCreatedDialog(user)
    within(dialog)
      .getByRole('combobox', { name: t('tokens.created.client') })
      .focus()
    await user.keyboard('{ArrowDown}')
    ;(await screen.findByRole('option', { name: t('tokens.client.codex') })).focus()
    await user.keyboard('{Enter}')
    await user.click(within(dialog).getByRole('button', { name: t('tokens.verify.button') }))

    expect(await within(dialog).findByText(t('tokens.verify.success'), {}, { timeout: 4000 })).toBeTruthy()
    expect(within(dialog).getByText(/gpt-5/)).toBeTruthy()
    expect(calls.map((call) => call.url)).toEqual([`${window.location.origin}/v1/models`, `${window.location.origin}/v1/responses`])
    expect(calls[1].headers['x-evergate-source']).toBe('token_verify')
    expect(calls[1].headers.authorization).toBe('Bearer eg-created-once')
  })

  it('shows an actionable hint when the gateway rejects the token', async () => {
    const user = userEvent.setup()
    stubFetch([{ status: 401, body: { error: { message: 'unknown token', code: 'invalid_token' } } }])
    const dialog = await openCreatedDialog(user)
    await user.click(within(dialog).getByRole('button', { name: t('tokens.verify.button') }))
    expect(await within(dialog).findByText(t('tokens.verify.failed'), {}, { timeout: 4000 })).toBeTruthy()
    expect(await within(dialog).findByText(t('tokens.verify.hint.invalidToken'), {}, { timeout: 4000 })).toBeTruthy()
    await waitFor(() => expect(within(dialog).getByRole('button', { name: t('tokens.verify.button') })).toHaveProperty('disabled', false))
  })
})
