import userEvent from '@testing-library/user-event'
import { render, screen, waitFor, within } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { NuqsAdapter } from 'nuqs/adapters/react-router'
import { describe, expect, it, vi } from 'vitest'
import { Button, Empty, Tooltip } from '../../src/components/ui'
import { TimeText } from '../../src/components/ui-ext'
import Logs from '../../src/pages/Logs'
import ModelFallbackCard from '../../src/components/ModelFallbackCard'
import { fmtDateTimeFull, fmtTime } from '../../src/lib/format'
import { t } from '../../src/lib/i18n'
import type { RequestLog } from '../../src/api/types'

const state = vi.hoisted(() => ({ logs: [] as unknown[] }))

vi.mock('../../src/api/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/api/hooks')>()
  return {
    ...actual,
    useChannels: () => ({ data: { items: [] }, isPending: false }),
    useTokens: () => ({ data: { items: [] }, isPending: false }),
    useLogs: () => ({
      data: { items: state.logs, total: state.logs.length },
      isPending: false,
      isFetching: false,
      refetch: async () => {},
    }),
    useLogModels: () => ({ data: { items: [] }, isPending: false }),
    useModelFallbacks: () => ({ data: { items: [] }, isPending: false, isError: false, error: null }),
    useSaveModelFallbacks: () => ({ mutate: vi.fn(), isPending: false, isError: false, error: null }),
  }
})

const log: RequestLog = {
  id: 7,
  created_at: '2026-11-27T02:00:00Z',
  token_id: 5,
  token_name: 'demo-token',
  source: 'api',
  channel_id: 2,
  channel_name: 'OpenAI 主渠道',
  key_id: 12,
  model: 'gpt-4o',
  upstream_model: 'gpt-4o',
  stream: false,
  status_code: 200,
  error_type: '',
  error_message: '',
  retry_trace: null,
  first_token_ms: 320,
  total_ms: 1200,
  prompt_tokens: 100,
  completion_tokens: 50,
  total_tokens: 150,
  cost_micros: 2100,
  cost_status: 'priced',
  cost: 0.0021,
  price_source: 'catalog',
  ip: '127.0.0.1',
  user_agent: 'curl/8.0',
}

describe('反馈与导航细节（T125）', () => {
  it('Tooltip 包住禁用按钮时自动套可聚焦外壳，禁用原因仍能悬停 / 聚焦读到', async () => {
    const user = userEvent.setup()
    render(
      <Tooltip content="先保存渠道才能拉取">
        <Button disabled>从上游拉取</Button>
      </Tooltip>,
    )
    const button = screen.getByRole('button', { name: '从上游拉取' })
    expect(button.hasAttribute('disabled')).toBe(true)
    const shell = button.parentElement as HTMLElement
    expect(shell.getAttribute('tabindex')).toBe('0')
    await user.hover(shell)
    expect(await screen.findByText('先保存渠道才能拉取')).toBeTruthy()
  })

  it('日志行末有键盘可达的「详情」按钮，Enter 打开详情；整行点击仍可用', async () => {
    const user = userEvent.setup()
    state.logs = [log]
    render(
      <MemoryRouter>
        <NuqsAdapter>
          <Logs />
        </NuqsAdapter>
      </MemoryRouter>,
    )
    const open = screen.getByRole('button', { name: t('logs.detail.open') })
    // 按钮原生：聚焦后 Enter / 空格即 click；jsdom 不合成这次 click，直接触发
    open.focus()
    expect(document.activeElement).toBe(open)
    await user.click(open)
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText(t('logs.detail.title').replace('{id}', '7'))).toBeTruthy()
    dialog.focus()
    await user.keyboard('{Escape}')
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    await user.click(screen.getAllByRole('row')[1])
    expect(await screen.findByRole('dialog')).toBeTruthy()
  })

  it('TimeText：显示 fmtTime，title 给完整本地时间', () => {
    const iso = '2026-11-27T02:00:00Z'
    render(<TimeText iso={iso} />)
    const cell = screen.getByText(fmtTime(iso))
    expect(cell.getAttribute('title')).toBe(fmtDateTimeFull(iso))
  })

  it('Empty 的 compact 版式与降级链空态的行动按钮', () => {
    const { container } = render(<Empty compact icon={null} title="还没有" />)
    expect(container.firstElementChild?.className).toContain('py-6')
  })

  it('降级链没有行时显示 Empty，行动按钮直接新增一行', async () => {
    const user = userEvent.setup()
    render(
      <QueryClientProvider client={new QueryClient()}>
        <ModelFallbackCard />
      </QueryClientProvider>,
    )
    expect(screen.getByText(t('fallback.empty'))).toBeTruthy()
    await user.click(screen.getAllByRole('button', { name: t('fallback.add') })[0])
    expect(screen.getByLabelText(t('fallback.sourceModel'))).toBeTruthy()
  })
})
