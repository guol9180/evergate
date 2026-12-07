import userEvent from '@testing-library/user-event'
import { render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { NuqsAdapter } from 'nuqs/adapters/react-router'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { describe, expect, it, vi } from 'vitest'
import Channels from '../../src/pages/Channels'
import { t, tf } from '../../src/lib/i18n'
import { findChannelPreset } from '../../src/lib/channelPresets'

// 用户以 OpenAI 兼容方式建的自定义渠道：preset_id 为空、协议 responses、地址指向 MiniMax
const customChannel = {
  id: 7,
  name: 'minimax',
  preset_id: '',
  type: 'openai-compatible',
  protocol: 'responses',
  base_url: 'https://api.minimax.cn/v1',
  responses_base_url: '',
  messages_base_url: '',
  messages_path: '',
  supports_responses: true,
  supports_anthropic: false,
  supports_gemini: false,
  enabled: true,
  status: 'active',
  priority: 0,
  weight: 1,
  models: ['MiniMax-M4'],
  model_mapping: {},
  key_count: 1,
  active_key_count: 1,
  last_probe_at: null,
  last_probe_error: '',
  last_probe_status: '',
  created_at: '2026-12-07T00:00:00Z',
  updated_at: '2026-12-07T00:00:00Z',
}

vi.mock('../../src/api/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/api/hooks')>()
  return {
    ...actual,
    useChannels: () => ({ data: { items: [customChannel] }, isPending: false, isError: false, error: null }),
    useTokens: () => ({ data: { items: [] }, isPending: false }),
    useModelAliases: () => ({ data: { items: [] }, isPending: false }),
  }
})

function renderPage() {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <NuqsAdapter>
          <Channels />
        </NuqsAdapter>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

async function choose(user: ReturnType<typeof userEvent.setup>, trigger: HTMLElement, optionName: string) {
  trigger.focus()
  await user.keyboard('{ArrowDown}')
  ;(await screen.findByRole('option', { name: optionName })).focus()
  await user.keyboard('{Enter}')
}

describe('渠道表单供应商下拉（T202）', () => {
  it('new channel: picking a vendor updates the vendor select itself, not only the profile list', async () => {
    const user = userEvent.setup()
    renderPage()
    await user.click(screen.getAllByRole('button', { name: t('page.channels.create') })[0])
    const dialog = await screen.findByRole('dialog', {}, { timeout: 4000 })
    const vendor = within(dialog).getByRole('combobox', { name: t('channels.form.vendor') })
    expect(vendor.textContent).toContain(t('preset.openai.label'))

    await choose(user, vendor, t('preset.deepseek.label'))
    expect(vendor.textContent).toContain(t('preset.deepseek.label'))
    const profile = within(dialog).getByRole('combobox', { name: t('channels.form.profile') })
    expect(profile.textContent).toContain(findChannelPreset('deepseek')?.defaultName ?? 'deepseek-main')
  })

  it('editing a custom channel shows 自定义 instead of a blank vendor, and switching vendor applies its profile', async () => {
    const user = userEvent.setup()
    renderPage()
    await user.click(await screen.findByRole('button', { name: tf('channels.editAria', { name: 'minimax' }) }))
    const dialog = await screen.findByRole('dialog', {}, { timeout: 4000 })
    const vendor = within(dialog).getByRole('combobox', { name: t('channels.form.vendor') })
    expect(vendor.textContent).toContain(t('preset.custom.label'))
    const profile = within(dialog).getByRole('combobox', { name: t('channels.form.profile') })
    expect(profile.textContent).toContain(t('preset.custom.label'))
    expect((within(dialog).getByLabelText('Base URL') as HTMLInputElement).value).toBe('https://api.minimax.cn/v1')

    await choose(user, vendor, t('preset.deepseek.label'))
    expect(vendor.textContent).toContain(t('preset.deepseek.label'))
    expect((within(dialog).getByLabelText('Base URL') as HTMLInputElement).value).toBe('https://api.deepseek.com')
  })

  it('picking 自定义 as the vendor switches the profile to 自定义 and unlocks scheduling fields', async () => {
    const user = userEvent.setup()
    renderPage()
    await user.click(screen.getAllByRole('button', { name: t('page.channels.create') })[0])
    const dialog = await screen.findByRole('dialog', {}, { timeout: 4000 })
    const vendor = within(dialog).getByRole('combobox', { name: t('channels.form.vendor') })
    expect(within(dialog).queryByText(t('channels.form.priority'))).toBeNull()

    await choose(user, vendor, t('preset.custom.label'))
    const profile = within(dialog).getByRole('combobox', { name: t('channels.form.profile') })
    expect(profile.textContent).toContain(t('preset.custom.label'))
    expect(within(dialog).getByText(t('channels.form.priority'))).toBeTruthy()
  })
})
