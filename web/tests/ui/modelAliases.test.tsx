import userEvent from '@testing-library/user-event'
import { render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, describe, expect, it, vi } from 'vitest'
import ModelAliases from '../../src/pages/ModelAliases'
import { t } from '../../src/lib/i18n'

const state = vi.hoisted(() => ({ channels: null as unknown[] | null }))

vi.mock('../../src/api/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/api/hooks')>()
  return {
    ...actual,
    useModelAliases: () => ({ data: { items: [] }, isPending: false }),
    useChannels: () => ({ data: { items: state.channels ?? [] }, isPending: false }),
  }
})

function renderPage() {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <ModelAliases />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

type ChannelFixture = { id: number; name: string; models: string[]; model_mapping?: Record<string, string> | null }

function channel(fixture: ChannelFixture) {
  return {
    enabled: true,
    type: 'openai-compatible',
    protocol: 'chat',
    preset_id: '',
    base_url: 'https://example.com/v1',
    priority: 0,
    weight: 1,
    model_mapping: null,
    ...fixture,
  }
}

async function openCreateDialog(user: ReturnType<typeof userEvent.setup>) {
  renderPage()
  await user.click(screen.getAllByRole('button', { name: t('aliases.add') })[0])
  const dialog = await screen.findByRole('dialog')
  await user.type(within(dialog).getByLabelText(t('aliases.form.name')), 'gpt-4o')
  return dialog
}

async function pick(user: ReturnType<typeof userEvent.setup>, dialog: HTMLElement, label: string, option: string) {
  within(dialog).getByRole('combobox', { name: label }).focus()
  await user.keyboard('{ArrowDown}')
  ;(await screen.findByRole('option', { name: option })).focus()
  await user.keyboard('{Enter}')
}

describe('T171 别名绑定按渠道模型列表挑选上游模型', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    state.channels = null
  })

  it('未选渠道时上游模型不可编辑；选定渠道后从已保存模型挑选并提交映射后的上游名', async () => {
    const user = userEvent.setup()
    const bodies: string[] = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (_url: string, init?: RequestInit) => {
        if (init?.method === 'POST') bodies.push(String(init.body))
        return { ok: true, status: 200, json: async () => ({ ok: true, data: { id: 1 } }) } as Response
      }),
    )
    state.channels = [
      channel({ id: 1, name: 'openai-main', models: ['gpt-4o', 'gpt-4o-mini'], model_mapping: { 'gpt-4o': 'openai/gpt-4o' } }),
    ]
    const dialog = await openCreateDialog(user)

    const blocked = within(dialog).getByLabelText(t('aliases.binding.upstream')) as HTMLInputElement
    expect(blocked.disabled).toBe(true)
    expect(blocked.placeholder).toBe(t('aliases.form.selectChannelFirst'))
    expect(within(dialog).queryByRole('combobox', { name: t('aliases.binding.upstream') })).toBeNull()

    await pick(user, dialog, t('aliases.binding.channel'), 'openai-main')
    expect(within(dialog).getByText(t('aliases.binding.upstreamPickHint'))).toBeTruthy()
    await pick(user, dialog, t('aliases.binding.upstream'), 'gpt-4o → openai/gpt-4o')
    expect(within(dialog).getByRole('combobox', { name: t('aliases.binding.upstream') }).textContent).toContain('gpt-4o → openai/gpt-4o')

    await user.click(within(dialog).getByRole('button', { name: t('common.save') }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    const payload = JSON.parse(bodies[0]) as { name: string; bindings: Array<{ channel_id: number; upstream_model: number | string }> }
    expect(payload.name).toBe('gpt-4o')
    expect(payload.bindings).toHaveLength(1)
    expect(payload.bindings[0].channel_id).toBe(1)
    expect(payload.bindings[0].upstream_model).toBe('openai/gpt-4o')
  })

  it('渠道未保存模型时退化为手填输入', async () => {
    const user = userEvent.setup()
    const bodies: string[] = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (_url: string, init?: RequestInit) => {
        if (init?.method === 'POST') bodies.push(String(init.body))
        return { ok: true, status: 200, json: async () => ({ ok: true, data: { id: 2 } }) } as Response
      }),
    )
    state.channels = [channel({ id: 2, name: 'empty-models', models: [] })]
    const dialog = await openCreateDialog(user)

    await pick(user, dialog, t('aliases.binding.channel'), 'empty-models')
    const manual = within(dialog).getByLabelText(t('aliases.binding.upstream')) as HTMLInputElement
    expect(manual.disabled).toBe(false)
    expect(within(dialog).getByText(t('aliases.binding.upstreamManualHint'))).toBeTruthy()
    await user.type(manual, 'vendor/manual-model')
    await user.click(within(dialog).getByRole('button', { name: t('common.save') }))
    await waitFor(() => expect(bodies).toHaveLength(1))
    const payload = JSON.parse(bodies[0]) as { bindings: Array<{ channel_id: number; upstream_model: string }> }
    expect(payload.bindings[0].channel_id).toBe(2)
    expect(payload.bindings[0].upstream_model).toBe('vendor/manual-model')
  })

  it('有未保存改动时点取消先弹确认，放弃后关闭；无改动直接关闭（T184）', async () => {
    const user = userEvent.setup()
    state.channels = [channel({ id: 1, name: 'openai-main', models: ['gpt-4o'] })]
    renderPage()
    // 无改动：取消直接关闭
    await user.click(screen.getAllByRole('button', { name: t('aliases.add') })[0])
    await screen.findByRole('dialog')
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: t('common.cancel') }))
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())

    // 有改动：选渠道让表单变脏，再点取消 → 必须出现「放弃」确认框（修复前什么都看不到、弹窗关不掉）
    await user.click(screen.getAllByRole('button', { name: t('aliases.add') })[0])
    const dialog = await screen.findByRole('dialog')
    await pick(user, dialog, t('aliases.binding.channel'), 'openai-main')
    await user.click(within(dialog).getByRole('button', { name: t('common.cancel') }))
    const confirm = await screen.findByRole('alertdialog')
    expect(within(confirm).getByText(t('unsaved.message'))).toBeTruthy()
    // 「取消」留在弹窗；「放弃」才关闭
    await user.click(within(confirm).getByRole('button', { name: t('common.cancel') }))
    await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull())
    expect(screen.getByRole('dialog')).toBeTruthy()
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: t('common.cancel') }))
    await user.click(await screen.findByRole('alertdialog', { name: t('unsaved.title') }))
    await user.click(within(screen.getByRole('alertdialog')).getByRole('button', { name: t('unsaved.discard') }))
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  })

  it('切换渠道：原上游模型在新渠道列表中则保留，不在则清空', async () => {
    const user = userEvent.setup()
    state.channels = [
      channel({ id: 1, name: 'openai-main', models: ['gpt-4o'] }),
      channel({ id: 2, name: 'same-list', models: ['gpt-4o'] }),
      channel({ id: 3, name: 'other-list', models: ['other-model'] }),
    ]
    const dialog = await openCreateDialog(user)

    await pick(user, dialog, t('aliases.binding.channel'), 'openai-main')
    await pick(user, dialog, t('aliases.binding.upstream'), 'gpt-4o')
    const upstream = () => within(dialog).getByRole('combobox', { name: t('aliases.binding.upstream') })
    expect(upstream().textContent).toContain('gpt-4o')

    await pick(user, dialog, t('aliases.binding.channel'), 'same-list')
    expect(upstream().textContent).toContain('gpt-4o')

    await pick(user, dialog, t('aliases.binding.channel'), 'other-list')
    expect(upstream().textContent).toContain(t('aliases.form.selectUpstream'))
  })
})
