import { render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, describe, expect, it, vi } from 'vitest'
import Dashboard from '../../src/pages/Dashboard'
import { t } from '../../src/lib/i18n'

const state = vi.hoisted(() => ({ channels: [{ id: 1, name: 'mock', models: ['mock-alpha'], enabled: true }] as unknown[] }))

vi.mock('../../src/api/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/api/hooks')>()
  return {
    ...actual,
    useChannels: () => ({
      data: { items: state.channels },
      isPending: false,
      isError: false,
      error: null,
    }),
    useTokens: () => ({ data: { items: [] }, isPending: false, isError: false, error: null }),
    useLogsStats: () => ({ data: { total: 40, success_rate: 0.875 }, isPending: false, isError: false, error: null }),
    useUpdateStatus: () => ({ isPending: false, isError: true, data: undefined }),
  }
})

function renderDashboard() {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <Dashboard />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('概览下钻与首启提示（T175）', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    state.channels = [{ id: 1, name: 'mock', models: ['mock-alpha'], enabled: true }]
  })

  it('今日三张 KPI 卡链接到用量页的「今天」，异常渠道卡不可点', async () => {
    renderDashboard()
    await waitFor(() => expect(state.channels).toHaveLength(1))
    const today = await screen.findByRole('link', { name: new RegExp(t('dashboard.kpi.today')) })
    expect(today.getAttribute('href')).toBe('/usage?range=today')
    expect(screen.getByRole('link', { name: new RegExp(t('dashboard.kpi.todayTokens')) }).getAttribute('href')).toBe('/usage?range=today')
    expect(screen.queryByRole('link', { name: new RegExp(t('dashboard.kpi.abnormal')) })).toBeNull()
  })

  it('首启引导给出数据位置与备份提示', async () => {
    state.channels = []
    renderDashboard()
    expect(await screen.findByText(t('dashboard.onboarding.backupHint'))).toBeTruthy()
  })
})
