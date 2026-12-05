import { render, screen, waitFor, within } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import Dashboard from '../../src/pages/Dashboard'
import { kindText } from '../../src/lib/format'
import { t } from '../../src/lib/i18n'
import type { LogStats } from '../../src/api/types'

const state = vi.hoisted(() => ({ stats: null as unknown }))

vi.mock('../../src/api/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/api/hooks')>()
  return {
    ...actual,
    useChannels: () => ({ data: { items: [] }, isPending: false, isError: false, error: null }),
    useTokens: () => ({ data: { items: [] }, isPending: false, isError: false, error: null }),
    useLogsStats: () => ({ data: { stats: state.stats }, isPending: false, isError: false, error: null }),
    useUpdateStatus: () => ({ isPending: false, isError: true, data: undefined }),
  }
})

const baseStats: LogStats = {
  total: 6,
  success: 4,
  tokens_in: 0,
  tokens_out: 0,
  success_rate: 66.7,
  p50_ms: null,
  p95_ms: null,
  avg_total_ms: null,
  switched: 5,
  switched_success: 4,
  switch_success_rate: 80,
  model_fallbacks: 2,
  error_types: [
    { error_type: 'transient', count: 4 },
    { error_type: 'budget_threshold', count: 1 },
  ],
}

function renderDashboard() {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <Dashboard />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('概览故障切换事实条（T190）', () => {
  it('shows switches, success rate, fallbacks and the top error types, all drilling into switched logs of today', async () => {
    state.stats = baseStats
    renderDashboard()
    expect(await screen.findByText(t('dashboard.failover.title'))).toBeTruthy()
    const href = '/logs?range=today&switched=1'
    const links = await screen.findAllByRole('link', { name: new RegExp(t('dashboard.failover.viewLogs')) })
    expect(links[0].getAttribute('href')).toBe(href)
    for (const label of [t('dashboard.failover.switched'), t('dashboard.failover.successRate'), t('dashboard.failover.fallbacks')]) {
      const card = screen.getByRole('link', { name: new RegExp(label) })
      expect(card.getAttribute('href')).toBe(href)
    }
    expect(screen.getByText('80.0%')).toBeTruthy()
    const transientRow = screen.getByText(kindText('transient')).closest('li')
    expect(transientRow).not.toBeNull()
    expect(within(transientRow as HTMLElement).getByText('4')).toBeTruthy()
    const budgetRow = screen.getByText(kindText('budget_threshold')).closest('li')
    expect(budgetRow).not.toBeNull()
    expect(within(budgetRow as HTMLElement).getByText('1')).toBeTruthy()
  })

  it('renders the rate as a dash when nothing switched today', async () => {
    state.stats = { ...baseStats, switched: 0, switched_success: 0, switch_success_rate: null, model_fallbacks: 0, error_types: [] }
    renderDashboard()
    await waitFor(() => expect(screen.getByText(t('dashboard.failover.empty'))).toBeTruthy())
    expect(screen.getByText('—')).toBeTruthy()
  })
})
