import userEvent from '@testing-library/user-event'
import { render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { describe, expect, it, vi } from 'vitest'
import { useState } from 'react'
import Login from '../../src/pages/Login'
import Setup from '../../src/pages/Setup'
import Playground from '../../src/pages/Playground'
import Tokens from '../../src/pages/Tokens'
import Settings from '../../src/pages/Settings'
import Channels from '../../src/pages/Channels'
import { t } from '../../src/lib/i18n'

const state = vi.hoisted(() => ({
  setupRequired: true,
  setupMutate: vi.fn((input: { username: string; password: string }) => input),
  loginMutate: vi.fn(),
  createToken: vi.fn(),
  runPlayground: vi.fn(),
  settingsPut: vi.fn(),
  channelPost: vi.fn(),
}))

vi.mock('../../src/api/hooks', () => ({
  useSetupStatus: () => ({ data: { setup_required: state.setupRequired }, isPending: false, isError: false, error: null }),
  useSetupAdmin: () => {
    const [data, setData] = useState<{ username: string } | null>(null)
    const mutate = (input: { username: string; password: string }) => {
      state.setupMutate(input)
      setData({ username: input.username })
    }
    return { data, mutate, isPending: false, isError: false, error: null }
  },
  useLogin: () => ({ mutate: state.loginMutate, isPending: false, isError: false, error: null }),
  useTokens: () => ({
    data: {
      items: [
        {
          id: 1,
          name: 'keyboard-token',
          enabled: true,
          status: 'active',
          quota: 0,
          used_quota: 0,
          remaining_quota: -1,
          expired_at: null,
          allowed_models: [],
          allowed_ips: [],
          disable_fallback: false,
          rpm_limit: 0,
          concurrency_limit: 0,
          created_at: '2026-01-01T00:00:00Z',
        },
      ],
    },
    isPending: false,
    isError: false,
    error: null,
    refetch: vi.fn(),
  }),
  useCreateToken: () => ({ mutate: state.createToken, isPending: false, isError: false, data: undefined }),
  useUpdateToken: () => ({ mutate: vi.fn(), isPending: false, isError: false }),
  useDeleteToken: () => ({ mutate: vi.fn(), isPending: false }),
  useModelCatalog: () => ({
    data: { items: [{ model: 'keyboard-model', protocols: ['chat'], channels: [] }] },
    isPending: false,
    isError: false,
    error: null,
  }),
  usePreviewChannelModels: () => ({ mutate: vi.fn(), isPending: false, isError: false, error: null }),
  useProxySettings: () => ({
    data: { enabled: false, scheme: 'http', host: '', port: 0, username: '', has_password: false, bypass: '' },
    isPending: false,
    isError: false,
    error: null,
  }),
  useUpdateProxySettings: () => ({ mutate: vi.fn(), isPending: false }),
  useTestProxy: () => ({ mutate: vi.fn(), isPending: false }),
  useSystemSettings: () => ({
    data: {
      settings: {
        connect_timeout_ms: 5000,
        first_token_timeout_ms: 30000,
        overall_timeout_ms: 300000,
        retry_channels: 3,
        retry_keys_per_channel: 2,
        retry_total_ms: 60000,
        cooldown_fail_threshold: 3,
        cooldown_base_ms: 1000,
        cooldown_max_ms: 300000,
        model_breaker_fail_threshold: 3,
        model_breaker_base_ms: 60000,
        log_retention_days: 14,
        health_probe_interval_ms: 300000,
        health_probe_concurrency: 2,
        health_probe_timeout_ms: 10000,
        log_unknown_tokens: true,
        source: 'database',
        initialized_at: '2026-01-01T00:00:00Z',
        updated_at: '2026-01-01T00:00:00Z',
      },
      paths: { config_path: '', data_dir: '', config_source: 'default' },
    },
    isPending: false,
    isError: false,
    error: null,
  }),
  useUpdateSystemSettings: () => ({ mutate: state.settingsPut, isPending: false }),
  useAlerts: () => ({ data: undefined, isPending: false, isError: false, error: null }),
  useSaveAlerts: () => ({ mutate: vi.fn(), isPending: false, isError: false, error: null }),
  useTestAlert: () => ({ mutate: vi.fn(), isPending: false, isError: false, error: null }),
  useModelFallbacks: () => ({ data: { items: [] }, isPending: false, isError: false, error: null }),
  useSaveModelFallbacks: () => ({ mutate: vi.fn(), isPending: false, isError: false, error: null }),
  useChannels: () => ({
    data: { items: [] },
    isPending: false,
    isError: false,
    error: null,
    refetch: vi.fn(),
  }),
  useChannel: () => ({ data: undefined, isPending: false }),
  useModelAliases: () => ({ data: { items: [] }, isPending: false }),
  useBatchAddKeys: () => ({ mutate: vi.fn(), isPending: false, isError: false, error: null }),
  useSaveChannel: () => ({ mutate: state.channelPost, isPending: false, isError: false, error: null }),
  useDeleteChannel: () => ({ mutate: vi.fn(), isPending: false }),
  useDeleteKey: () => ({ mutate: vi.fn(), isPending: false }),
  useReorderChannels: () => ({ mutate: vi.fn() }),
  useToggleChannel: () => ({ mutate: vi.fn() }),
  useTestChannel: () => ({ mutate: vi.fn() }),
  useSyncChannelCatalog: () => ({ mutate: vi.fn() }),
  useUpdateKey: () => ({ mutate: vi.fn(), isPending: false, variables: undefined }),
}))

vi.mock('../../src/api/playground', () => ({ runPlayground: state.runPlayground }))
vi.mock('../../src/components/ConfigTransferCard', () => ({ default: () => null }))
vi.mock('../../src/components/BackupCard', () => ({ default: () => null }))
vi.mock('../../src/components/AuditLogCard', () => ({ default: () => null }))

function renderWithQuery(element: React.ReactElement, path: string) {
  return render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[path]}>{element}</MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('T217 keyboard flows', () => {
  it('completes first-run setup and submits the created admin with keyboard only', async () => {
    const user = userEvent.setup()
    state.setupRequired = true
    state.setupMutate.mockClear()
    renderWithQuery(
      <Routes>
        <Route path="/setup" element={<Setup />} />
        <Route path="/login" element={<div>login ready</div>} />
      </Routes>,
      '/setup',
    )
    const password = screen.getByLabelText(t('setup.password'))
    password.focus()
    await user.keyboard('Admin1234!')
    await user.tab()
    expect(document.activeElement).toBe(screen.getByLabelText(t('setup.confirm')))
    await user.keyboard('Admin1234!')
    await user.tab()
    expect(document.activeElement).toBe(screen.getByRole('button', { name: t('setup.submit') }))
    await user.keyboard('{Enter}')
    expect(await screen.findByText('login ready')).toBeTruthy()
  })

  it('submits login credentials from the keyboard without a pointer click', async () => {
    const user = userEvent.setup()
    state.setupRequired = false
    state.loginMutate.mockClear()
    renderWithQuery(
      <Routes>
        <Route path="/login" element={<Login />} />
        <Route path="/" element={<div>dashboard ready</div>} />
      </Routes>,
      '/login',
    )
    await user.clear(screen.getByLabelText(t('login.username')))
    await user.keyboard('admin')
    await user.tab()
    await user.keyboard('admin123')
    await user.keyboard('{Enter}')
    await waitFor(() => expect(state.loginMutate).toHaveBeenCalled())
  })

  it('opens the token dialog from the keyboard and keeps focus inside the dialog', async () => {
    const user = userEvent.setup()
    renderWithQuery(<Tokens />, '/tokens')
    const create = screen.getAllByRole('button', { name: t('page.tokens.create') })[0]
    create.focus()
    await user.keyboard('{Enter}')
    const dialog = await screen.findByRole('dialog')
    await waitFor(() => expect(dialog.contains(document.activeElement)).toBe(true))
    await user.keyboard('{Tab}')
    expect(dialog.contains(document.activeElement)).toBe(true)
    await user.keyboard('{Escape}')
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    await waitFor(() => expect(document.activeElement).toBe(create))
  })

  it('sends and stops a Playground request using only keyboard controls', async () => {
    const user = userEvent.setup()
    state.runPlayground.mockClear()
    state.runPlayground.mockImplementation(
      (_request: unknown, opts: { signal: AbortSignal }) =>
        new Promise((_resolve, reject) => {
          opts.signal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))
        }),
    )
    renderWithQuery(<Playground />, '/playground')
    const prompt = screen.getByLabelText(t('playground.user'))
    prompt.focus()
    await user.keyboard('hello')
    await user.keyboard('{Control>}{Enter}{/Control}')
    await waitFor(() => expect(state.runPlayground).toHaveBeenCalledTimes(1))
    const stop = screen.getByRole('button', { name: t('playground.stopAria') })
    stop.focus()
    await user.keyboard('{Enter}')
    await waitFor(() => expect(screen.getByText(t('playground.aborted'))).toBeTruthy())
  })

  it('edits and saves a setting from the keyboard', async () => {
    const user = userEvent.setup()
    state.settingsPut.mockClear()
    renderWithQuery(<Settings />, '/settings')
    const input = screen.getByLabelText(t('channels.form.connectTimeout')) as HTMLInputElement
    input.focus()
    await user.keyboard('{Control>}a{/Control}7')
    await user.tab()
    const save = screen.getByRole('button', { name: t('settings.save') })
    save.focus()
    await user.keyboard('{Enter}')
    await waitFor(() => expect(state.settingsPut).toHaveBeenCalled())
  })

  it('opens, validates, and saves a custom channel from the keyboard', async () => {
    const user = userEvent.setup()
    state.channelPost.mockClear()
    renderWithQuery(<Channels />, '/channels')
    const create = screen.getAllByRole('button', { name: t('page.channels.create') })[0]
    create.focus()
    await user.keyboard('{Enter}')
    const dialog = await screen.findByRole('dialog')
    const profile = within(dialog).getByRole('combobox', { name: t('channels.form.profile') })
    profile.focus()
    await user.keyboard('{ArrowDown}')
    ;(await screen.findByRole('option', { name: t('preset.custom.label') })).focus()
    await user.keyboard('{Enter}')
    const name = within(dialog).getByLabelText(t('channels.form.name'))
    name.focus()
    await user.keyboard('keyboard-channel')
    await user.tab()
    const baseURL = within(dialog).getByLabelText('Base URL')
    baseURL.focus()
    await user.keyboard('https://example.com/v1')
    const save = within(dialog).getByRole('button', { name: t('common.save') })
    save.focus()
    await user.keyboard('{Enter}')
    await waitFor(() => expect(state.channelPost).toHaveBeenCalled())
  })
})
