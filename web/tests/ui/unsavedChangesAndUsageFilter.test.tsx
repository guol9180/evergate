import userEvent from '@testing-library/user-event'
import { render, screen, waitFor, within } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { createMemoryRouter, Link, MemoryRouter, Outlet, RouterProvider } from 'react-router-dom'
import { NuqsAdapter } from 'nuqs/adapters/react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import Settings from '../../src/pages/Settings'
import Usage from '../../src/pages/Usage'
import ModelFallbackCard from '../../src/components/ModelFallbackCard'
import AlertCard from '../../src/components/AlertCard'
import { UnsavedChangesProvider } from '../../src/lib/useUnsavedGuard'
import { t, tf } from '../../src/lib/i18n'
import type { SystemSettings } from '../../src/api/types'

const state = vi.hoisted(() => ({
  settings: null as unknown,
  puts: [] as Record<string, unknown>[],
  alerts: null as unknown,
  modelFacets: [] as unknown[],
  usageFilters: null as Record<string, unknown> | null,
}))

vi.mock('../../src/api/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/api/hooks')>()
  return {
    ...actual,
    useAlerts: () => ({ data: state.alerts, isPending: false, isError: false, error: null }),
    useSaveAlerts: () => ({ mutate: vi.fn(), isPending: false, isError: false, error: null }),
    useTestAlert: () => ({ mutate: vi.fn(), isPending: false, isError: false, error: null }),
    useModelFallbacks: () => ({ data: { items: [] }, isPending: false, isError: false, error: null }),
    useSaveModelFallbacks: () => ({ mutate: vi.fn(), isPending: false, isError: false, error: null }),
    useUsageReport: (filters: Record<string, unknown>) => {
      state.usageFilters = filters
      return { data: undefined, isPending: false, isFetching: false, refetch: async () => {} }
    },
    useChannels: () => ({ data: { items: [] }, isPending: false }),
    useTokens: () => ({ data: { items: [] }, isPending: false }),
    useChannel: () => ({ data: undefined, isPending: false }),
    useLogModels: () => ({ data: { items: state.modelFacets }, isPending: false }),
  }
})

// 系统设置走真实 hook + fetch 桩：保存成功后 setQueryData 回写新值，脏态按真实流程清除
function stubSettingsFetch() {
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      if (!url.endsWith('/admin/api/system/settings'))
        return { ok: false, status: 404, json: async () => ({ ok: false, message: 'unmocked ' + url }) } as Response
      if (init?.method === 'PUT') {
        const body = JSON.parse(String(init.body)) as Record<string, unknown>
        state.puts.push(body)
        state.settings = { ...(state.settings as SystemSettings), ...body }
      }
      return {
        ok: true,
        status: 200,
        json: async () => ({
          ok: true,
          data: { settings: state.settings, paths: { config_path: '', data_dir: '', config_source: 'default' } },
        }),
      } as Response
    }),
  )
}
afterEach(() => vi.unstubAllGlobals())

// 设置页下方的其他卡片各有数据依赖，这里只验证系统设置表单与未保存保护
vi.mock('../../src/components/ConfigTransferCard', () => ({ default: () => null }))
vi.mock('../../src/components/BackupCard', () => ({ default: () => null }))
vi.mock('../../src/components/AuditLogCard', () => ({ default: () => null }))

const baseSettings: SystemSettings = {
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
  initialized_at: '2026-11-01T00:00:00Z',
  updated_at: '2026-11-01T00:00:00Z',
} as SystemSettings

const bar = () => screen.queryByRole('region', { name: t('unsaved.bar') })

function renderInRouter(element: React.ReactElement, path = '/') {
  const router = createMemoryRouter(
    [
      {
        element: (
          <UnsavedChangesProvider>
            <Link to="/other">other</Link>
            <Outlet />
          </UnsavedChangesProvider>
        ),
        children: [
          { path, element },
          { path: '/other', element: <div>other page</div> },
        ],
      },
    ],
    { initialEntries: [path] },
  )
  render(
    <QueryClientProvider client={new QueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
}

describe('未保存保护（T126 ① ②）', () => {
  it('设置页：改值出现吸底条，放弃回到原值，保存成功后脏态清除', async () => {
    const user = userEvent.setup()
    state.settings = baseSettings
    state.puts = []
    stubSettingsFetch()
    renderInRouter(<Settings />, '/settings')
    const input = (await screen.findByLabelText(t('channels.form.connectTimeout'))) as HTMLInputElement
    expect(input.value).toBe('5')
    expect(bar()).toBeNull()

    await user.clear(input)
    await user.paste('7')
    await user.tab()
    const first = await screen.findByRole('region', { name: t('unsaved.bar') })
    expect(first.textContent).toContain(t('page.settings.title'))
    await user.click(within(first).getByRole('button', { name: t('unsaved.discard') }))
    await waitFor(() => expect(bar()).toBeNull())
    expect(input.value).toBe('5')

    await user.clear(input)
    await user.paste('7')
    await user.tab()
    const second = await screen.findByRole('region', { name: t('unsaved.bar') })
    await user.click(within(second).getByRole('button', { name: t('common.save') }))
    // handleSubmit 先异步校验再提交；保存成功后 setQueryData 回写新值，表单与服务端一致，脏态清除
    await waitFor(() => expect(state.puts[0]).toMatchObject({ connect_timeout_ms: 7000 }))
    await waitFor(() => expect(bar()).toBeNull())
    expect((screen.getByLabelText(t('channels.form.connectTimeout')) as HTMLInputElement).value).toBe('7')
  })

  it('脏数据时切换路由先确认：留在本页不变，放弃并离开才导航；关闭页签挂 beforeunload', async () => {
    const user = userEvent.setup()
    state.settings = baseSettings
    stubSettingsFetch()
    renderInRouter(<Settings />, '/settings')
    const input = await screen.findByLabelText(t('channels.form.connectTimeout'))
    await user.clear(input)
    await user.paste('9')
    await user.tab()
    await screen.findByRole('region', { name: t('unsaved.bar') })

    const before = new Event('beforeunload', { cancelable: true })
    window.dispatchEvent(before)
    expect(before.defaultPrevented).toBe(true)

    await user.click(screen.getByRole('link', { name: 'other' }))
    const dialog = await screen.findByRole('alertdialog')
    expect(dialog.textContent).toContain(t('unsaved.leaveTitle'))
    await user.click(within(dialog).getByRole('button', { name: t('unsaved.stay') }))
    await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull())
    expect(screen.getByText(t('page.settings.title'))).toBeTruthy()

    await user.click(screen.getByRole('link', { name: 'other' }))
    const again = await screen.findByRole('alertdialog')
    await user.click(within(again).getByRole('button', { name: t('unsaved.leave') }))
    expect(await screen.findByText('other page')).toBeTruthy()
  })

  it('降级链与告警配置也登记：新增一行 / 改地址出现吸底条，放弃即还原', async () => {
    const user = userEvent.setup()
    state.alerts = {
      setting: { id: 1, enabled: false, preset: 'generic', url: '', events: [], updated_at: '2026-11-01T00:00:00Z' },
      events: ['channel_down'],
      records: [],
    }
    renderInRouter(
      <>
        <ModelFallbackCard />
        <AlertCard />
      </>,
    )
    await user.click(screen.getAllByRole('button', { name: t('fallback.add') })[0])
    const fallbackBar = await screen.findByRole('region', { name: t('unsaved.bar') })
    expect(fallbackBar.textContent).toContain(t('fallback.title'))
    await user.clear(screen.getByLabelText(t('alerts.url')))
    await user.paste('https://draft.example/hook')
    const both = await screen.findByRole('region', { name: t('unsaved.bar') })
    expect(both.textContent).toContain(t('alerts.title'))
    await user.click(within(both).getByRole('button', { name: t('unsaved.discard') }))
    await waitFor(() => expect(screen.queryByRole('region', { name: t('unsaved.bar') })).toBeNull())
    expect(screen.getByText(t('fallback.empty'))).toBeTruthy()
    expect((screen.getByLabelText(t('alerts.url')) as HTMLInputElement).value).toBe('')
  })
})

describe('用量页模型筛选（T126 ③）', () => {
  beforeEach(() => window.history.replaceState(null, '', '/'))
  afterEach(() => window.history.replaceState(null, '', '/'))
  it('候选下拉只列当前范围内出现过的模型，选择后进入报表查询', async () => {
    const user = userEvent.setup()
    state.modelFacets = [{ model: 'gpt-4o', requests: 3 }]
    state.usageFilters = null
    render(
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter>
          <NuqsAdapter>
            <Usage />
          </NuqsAdapter>
        </MemoryRouter>
      </QueryClientProvider>,
    )
    const select = screen.getByRole('combobox', { name: t('logs.filter.model') })
    select.focus()
    await user.keyboard('{ArrowDown}')
    ;(await screen.findByRole('option', { name: tf('logs.filter.modelOption', { model: 'gpt-4o', n: 3 }) })).focus()
    await user.keyboard('{Enter}')
    await waitFor(() => expect(state.usageFilters).toMatchObject({ model: 'gpt-4o' }))
    // 筛选同步写进 URL（T175）：刷新 / 分享链接不丢。jsdom 下 nuqs 的 react-router 适配器以 window.location 为准
    await waitFor(() => expect(window.location.search).toContain('model=gpt-4o'))
  })
})
