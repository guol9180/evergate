import userEvent from '@testing-library/user-event'
import { render, screen, waitFor, within } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { NuqsAdapter } from 'nuqs/adapters/react-router'
import { describe, expect, it, vi } from 'vitest'
import Usage from '../../src/pages/Usage'
import { t, tf } from '../../src/lib/i18n'
import type { UsageReport } from '../../src/api/types'

const state = vi.hoisted(() => ({ report: null as unknown, filters: null as Record<string, unknown> | null }))

vi.mock('../../src/api/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/api/hooks')>()
  return {
    ...actual,
    useChannels: () => ({ data: { items: [] }, isPending: false }),
    useTokens: () => ({ data: { items: [] }, isPending: false }),
    useLogModels: () => ({ data: { items: [] }, isPending: false }),
    useUsageReport: (filters: Record<string, unknown>) => {
      state.filters = filters
      return { data: state.report, isPending: false, isFetching: false, isError: false, refetch: async () => {} }
    },
  }
})

type Hourly = UsageReport['hourly'][number]
const hourly = (hour: string, overrides: Partial<Hourly> = {}): Hourly => ({
  hour,
  requests: 10,
  success: 9,
  tokens_in: 1000,
  tokens_out: 500,
  cache_read_tokens: 0,
  no_usage_requests: 0,
  ...overrides,
})

function report(overrides: Partial<UsageReport> = {}): UsageReport {
  return {
    start: '2026-11-20',
    end: '2026-11-26',
    totals: { requests: 20, success: 18, tokens_in: 2000, tokens_out: 1000, cache_read_tokens: 400, no_usage_requests: 0 },
    hourly: [
      hourly('2026-11-20T02:00:00Z', { first_token_avg_ms: 100, first_token_samples: 4 }),
      hourly('2026-11-20T05:00:00Z', { first_token_avg_ms: 300, first_token_samples: 4 }),
    ],
    top_channels: [
      {
        id: 1,
        name: 'openai-main',
        requests: 12,
        success: 12,
        tokens_in: 1200,
        tokens_out: 600,
        cache_read_tokens: 400,
        no_usage_requests: 0,
        first_token_avg_ms: 250,
        first_token_p50_ms: 200,
      },
      { id: 2, name: 'deepseek', requests: 8, success: 6, tokens_in: 800, tokens_out: 400, no_usage_requests: 0 },
    ],
    top_models: [{ id: 0, name: 'gpt-4o', requests: 12, success: 12, tokens_in: 1200, tokens_out: 600, no_usage_requests: 0 }],
    top_tokens: [
      { id: 0, name_kind: 'playground', name: '', requests: 20, success: 18, tokens_in: 2000, tokens_out: 1000, no_usage_requests: 0 },
    ],
    ...overrides,
  }
}

// jsdom 下 nuqs 的 react-router 适配器以 window.location 为准：带参打开 = 先改地址栏再挂载
function renderUsage() {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <NuqsAdapter>
          <Usage />
        </NuqsAdapter>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('用量统计页（T150 用量账本）', () => {
  it('四个指标 + 趋势 + 分布表，不再出现任何金额或价格入口', async () => {
    state.report = report()
    renderUsage()
    expect((await screen.findAllByText(t('usage.requests'))).length).toBeGreaterThan(0)
    expect(screen.getAllByText(t('dashboard.kpi.successRate')).length).toBeGreaterThan(0)
    expect(screen.getByText(t('usage.tokens'))).toBeTruthy()
    expect(screen.getByText(t('usage.firstToken'))).toBeTruthy()
    // 请求数 20、成功 18；Token 总量 3000；首 token 按样本加权 (100×4 + 300×4) / 8 = 200ms
    expect(screen.getByText('20')).toBeTruthy()
    expect(screen.getByText(tf('usage.successCount', { n: '18' }))).toBeTruthy()
    expect(screen.getByText('3,000')).toBeTruthy()
    expect(
      screen.getByText(
        tf('usage.tokensHint', { input: '2,000', output: '1,000' }) +
          tf('usage.tokensHintCached', { cached: '400' }) +
          tf('usage.tokensHintAvg', { n: '150' }),
      ),
    ).toBeTruthy()
    expect(screen.getByText(tf('usage.firstTokenHintKpi', { p50: '200ms', n: '8' }))).toBeTruthy()
    expect(screen.getByText(t('usage.distribution'))).toBeTruthy()
    // 费用功能已退役：页面不得出现成本 / 价格 / 订阅套餐字样与 $ 金额
    const text = document.body.textContent ?? ''
    expect(text).not.toMatch(/成本|价格|未计价|订阅套餐|\$/)
  })

  it('分布表按渠道 / 模型 / 令牌切换，列为请求 / 成功率 / Token / 延迟', async () => {
    const user = userEvent.setup()
    state.report = report()
    renderUsage()
    await screen.findByText('openai-main')
    // 渠道维度：openai-main 12 请求 100% 成功，平均 / 请求 = 1800 / 12 = 150
    const row = screen.getByText('openai-main').closest('tr') as HTMLElement
    expect(within(row).getByText('12')).toBeTruthy()
    expect(within(row).getByText('100.0%')).toBeTruthy()
    expect(within(row).getByText('1,200')).toBeTruthy()
    expect(within(row).getByText('600')).toBeTruthy()
    expect(within(row).getByText('150')).toBeTruthy()
    expect(within(row).getByText('250ms / 200ms')).toBeTruthy()
    // deepseek 无首 token 样本 → 「—」
    const deepseek = screen.getByText('deepseek').closest('tr') as HTMLElement
    expect(within(deepseek).getAllByText('—').length).toBeGreaterThan(0)
    expect(within(deepseek).getByText('75.0%')).toBeTruthy()
    // 切到模型维度
    await user.click(screen.getByRole('radio', { name: t('usage.dim.models') }))
    expect(await screen.findByText('gpt-4o')).toBeTruthy()
    expect(screen.queryByText('openai-main')).toBeNull()
    // 切到令牌维度：合成行按当前语言翻译
    await user.click(screen.getByRole('radio', { name: t('usage.dim.tokens') }))
    expect(await screen.findByText(t('usage.row.playground'))).toBeTruthy()
  })

  it('有成功请求未返回 usage 时给出警告；Token 全部缺失时显示「—」而不是 0', async () => {
    state.report = report({ totals: { ...report().totals, no_usage_requests: 2 } })
    const first = renderUsage()
    expect(await screen.findByText(tf('usage.noUsage.title', { n: '2' }))).toBeTruthy()
    expect(screen.getByText(t('usage.noUsage.body'))).toBeTruthy()
    first.unmount()

    state.report = report({ totals: { ...report().totals, tokens_in: 0, tokens_out: 0, cache_read_tokens: 0, no_usage_requests: 18 } })
    renderUsage()
    await screen.findByText(tf('usage.noUsage.title', { n: '18' }))
    const tokenCard = screen.getByText(t('usage.tokens')).closest('div')?.parentElement as HTMLElement
    expect(within(tokenCard).getAllByText('—').length).toBeGreaterThan(0)
    expect(within(tokenCard).queryByText(/^0$/)).toBeNull()
  })

  it('筛选写在 URL 里：带参打开按参数查询且查询串保留，分布行可下钻日志（T175）', async () => {
    state.report = report()
    state.filters = null
    window.history.replaceState(null, '', '/usage?range=today&channel=1')
    const first = renderUsage()
    await screen.findByText('openai-main')
    // today = 本地今天 0 点到今天末；与概览「今日」同一口径（首帧用默认值，URL 参数在路由就绪后生效）
    const today = new Date()
    const key = `${today.getFullYear()}-${String(today.getMonth() + 1).padStart(2, '0')}-${String(today.getDate()).padStart(2, '0')}`
    await waitFor(() => expect(state.filters).toMatchObject({ start: key, end: key, channel_id: '1' }))
    const links = screen.getAllByRole('link', { name: t('usage.viewLogs') })
    // 渠道行的下钻链接：时间范围 + 当前渠道；另一行指向自己的渠道 id
    expect(links[0].getAttribute('href')).toBe('/logs?range=today&channel=1')
    expect(links[1].getAttribute('href')).toBe('/logs?range=today&channel=2')
    first.unmount()
    // 另一组带参链接：快捷范围与模型筛选都从 URL 读，查询串原样保留
    window.history.replaceState(null, '', '/usage?range=30d&model=gpt-4o')
    renderUsage()
    await screen.findByText('openai-main')
    await waitFor(() => expect(state.filters).toMatchObject({ model: 'gpt-4o' }))
    expect(window.location.search).toContain('range=30d')
    expect(window.location.search).toContain('model=gpt-4o')
    window.history.replaceState(null, '', '/')
  })

  it('空状态：当前筛选范围内没有调用记录', async () => {
    state.report = report({
      totals: { requests: 0, success: 0, tokens_in: 0, tokens_out: 0, no_usage_requests: 0 },
      hourly: [],
      top_channels: [],
      top_models: [],
      top_tokens: [],
    })
    renderUsage()
    expect(await screen.findByText(t('usage.empty'))).toBeTruthy()
    expect(screen.queryByText(t('usage.requests'))).toBeNull()
  })
})
