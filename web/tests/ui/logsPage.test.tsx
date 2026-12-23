import userEvent from '@testing-library/user-event'
import { render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { MemoryRouter } from 'react-router-dom'
import { NuqsAdapter } from 'nuqs/adapters/react-router'
import Logs from '../../src/pages/Logs'
import RetryTimeline, { lastAttempt } from '../../src/components/RetryTimeline'
import { fmtTime } from '../../src/lib/format'
import { t } from '../../src/lib/i18n'
import type { RequestLog, RetryAttempt } from '../../src/api/types'

const state = vi.hoisted(() => ({
  logs: [] as unknown[],
  lastFilters: null as Record<string, unknown> | null,
  lastInterval: undefined as unknown,
  refetch: vi.fn(async () => {}),
}))

vi.mock('../../src/api/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/api/hooks')>()
  return {
    ...actual,
    useChannels: () => ({ data: { items: [] }, isPending: false }),
    useTokens: () => ({ data: { items: [] }, isPending: false }),
    useLogs: (filters: Record<string, unknown>, interval: number | false) => {
      state.lastFilters = filters
      state.lastInterval = interval
      return { data: { items: state.logs, total: state.logs.length }, isPending: false, isFetching: false, refetch: state.refetch }
    },
    useLogModels: () => ({
      data: {
        items: [
          { model: 'gpt-4o', requests: 2 },
          { model: 'custom-model', requests: 1 },
        ],
      },
      isPending: false,
    }),
  }
})

const successLog: RequestLog = {
  id: 1,
  created_at: '2026-11-27T02:00:00Z',
  token_id: 5,
  token_name: 'demo-token',
  source: 'api',
  channel_id: 2,
  channel_name: 'OpenAI 主渠道',
  key_id: 12,
  model: 'gpt-4o',
  upstream_model: 'gpt-4o-2024-08-06',
  stream: true,
  status_code: 200,
  error_type: '',
  error_message: '',
  retry_trace: null,
  first_token_ms: 320,
  total_ms: 1200,
  prompt_tokens: 100,
  completion_tokens: 50,
  total_tokens: 150,
  ip: '127.0.0.1',
  user_agent: 'curl/8.0',
}

// 全部尝试失败：没有命中渠道，只有轨迹能说明"最后死在哪个渠道"
const failedTrace: RetryAttempt[] = [
  {
    channel_id: 2,
    channel_name: 'OpenAI 主渠道',
    key_id: 12,
    attempt: 1,
    status_code: 429,
    error_type: 'rate_limited',
    error_message: '{"error":{"code":"1305","message":"Rate limit reached"}}',
    elapsed_ms: 320,
  },
  {
    channel_id: 3,
    channel_name: 'DeepSeek 备用',
    key_id: 7,
    attempt: 2,
    status_code: 503,
    error_type: 'transient',
    error_message: 'upstream connect error',
    elapsed_ms: 900,
  },
  {
    channel_id: 0,
    channel_name: '模型降级',
    key_id: 0,
    attempt: 3,
    error_type: 'budget_threshold',
    error_message: '令牌剩余额度低于阈值，按降级链切换模型',
    elapsed_ms: 0,
    reason: 'budget_threshold',
    from_model: 'gpt-4o',
    to_model: 'gpt-4o-mini',
  },
]
const failedLog: RequestLog = {
  ...successLog,
  id: 2,
  channel_id: 0,
  channel_name: '',
  key_id: 0,
  upstream_model: 'gpt-4o',
  status_code: 503,
  error_type: 'channel_exhausted',
  error_message: 'all upstream channels exhausted: {"error":{"code":"1305","message":"Rate limit reached"}}',
  retry_trace: failedTrace,
  first_token_ms: 0,
  total_ms: 1300,
  prompt_tokens: 0,
  completion_tokens: 0,
  total_tokens: 0,
}
// 成功但输入 / 输出 token 均为 0：上游没有返回 usage，详情里给中性提示
const noUsageLog: RequestLog = {
  ...successLog,
  id: 3,
  model: 'custom-model',
  upstream_model: 'custom-model',
  prompt_tokens: 0,
  completion_tokens: 0,
  total_tokens: 0,
}

function renderLogs() {
  return render(
    <MemoryRouter>
      <NuqsAdapter>
        <Logs />
      </NuqsAdapter>
    </MemoryRouter>,
  )
}

const dataRows = () => screen.getAllByRole('row').slice(1)

describe('Logs list and detail (T108)', () => {
  beforeEach(() => {
    state.logs = [successLog, failedLog, noUsageLog]
    state.lastFilters = null
    state.lastInterval = undefined
    state.refetch.mockClear()
  })
  afterEach(() => vi.unstubAllGlobals())

  it('shows the last attempted channel in the list for a failed request', () => {
    renderLogs()
    const [, failed] = dataRows()
    expect(within(failed).getByText('DeepSeek 备用')).toBeTruthy()
    expect(within(failed).getByText('503')).toBeTruthy()
    // 成功请求仍显示命中渠道
    expect(within(dataRows()[0]).getByText('OpenAI 主渠道')).toBeTruthy()
  })

  it('groups the detail without repeating summary facts and highlights the fallback boundary', async () => {
    const user = userEvent.setup()
    renderLogs()
    await user.click(screen.getByText('DeepSeek 备用'))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText('503 失败')).toBeTruthy()
    for (const section of ['用量', '错误', '重试轨迹', '请求上下文']) {
      expect(within(dialog).getByText(section)).toBeTruthy()
    }
    // 摘要带已经回答的事实不再在下方分组里重复：时间 / 模型 / 渠道 / 耗时只出现一次
    expect(within(dialog).queryByText('请求')).toBeNull()
    expect(within(dialog).queryByText('路由与性能')).toBeNull()
    expect(within(dialog).getAllByText(fmtTime(failedLog.created_at)).length).toBe(1)
    expect(within(dialog).getAllByText('1.30s').length).toBe(1)
    // 对外模型只在摘要带出现一次（降级边界里的 from / to 是轨迹事实，不算重复）
    expect(within(dialog).getByText('gpt-4o', { selector: '[title="模型"]' })).toBeTruthy()
    // 请求上下文默认折叠
    expect(within(dialog).getByText('请求上下文').closest('[data-slot="collapsible"]')?.getAttribute('data-state')).toBe('closed')
    // 摘要带给出最后尝试的渠道并标注
    expect(within(dialog).getByText(/DeepSeek 备用（最后尝试）/)).toBeTruthy()
    // 降级边界：标题 + 本地化原因，不回显后端写入的中文展示文案
    expect(within(dialog).getByText('模型降级')).toBeTruthy()
    expect(within(dialog).getByText('预算降级')).toBeTruthy()
    expect(within(dialog).queryByText(/令牌剩余额度低于阈值/)).toBeNull()
  })

  it('filters by channel from the detail and closes the drawer', async () => {
    const user = userEvent.setup()
    renderLogs()
    await user.click(dataRows()[0])
    const dialog = await screen.findByRole('dialog')
    await user.click(within(dialog).getByRole('button', { name: '按此渠道筛选' }))
    expect(state.lastFilters).toMatchObject({ channel_id: '2', page: 1 })
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  })

  it('opens a row with the keyboard', async () => {
    const user = userEvent.setup()
    renderLogs()
    const row = dataRows()[0]
    row.focus()
    row.focus()
    await user.keyboard('{Enter}')
    expect(await screen.findByRole('dialog')).toBeTruthy()
  })

  it('polls only after auto refresh is switched on and keeps manual refresh explicit', async () => {
    const user = userEvent.setup()
    renderLogs()
    expect(state.lastInterval).toBe(false)
    await user.click(screen.getByRole('switch', { name: '自动刷新' }))
    await waitFor(() => expect(state.lastInterval).toBe(5000))
    await user.click(screen.getByRole('button', { name: '刷新' }))
    await waitFor(() => expect(state.refetch).toHaveBeenCalledTimes(1))
  })

  it('localizes governance error codes and colors the badge by layer (T174)', async () => {
    const user = userEvent.setup()
    state.logs = [
      {
        ...failedLog,
        id: 9,
        model: 'gpt-gov',
        upstream_model: 'gpt-gov',
        error_type: 'token_disabled',
        error_message: 'token disabled',
        retry_trace: null,
      },
    ]
    renderLogs()
    await user.click(screen.getByText('gpt-gov'))
    const dialog = await screen.findByRole('dialog')
    // 治理码不再是原始 snake_case，徽标按「令牌 / 客户端」层给 warning 色
    const badge = within(dialog).getByText(t('kind.token_disabled'))
    expect(badge.className).toContain('warning')
    expect(within(dialog).queryByText('token_disabled')).toBeNull()
  })

  it('flags a successful request without usage and carries no cost semantics', async () => {
    const user = userEvent.setup()
    renderLogs()
    await user.click(screen.getByText('custom-model'))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText(/上游未返回 usage/)).toBeTruthy()
    // 费用功能已退役：详情里不再出现价格 / 成本 / 未计价
    expect(within(dialog).queryByText(/没有生效价格|去设置价格|未计价|成本/)).toBeNull()
    expect(within(dialog).queryByRole('link', { name: '去设置价格' })).toBeNull()
  })

  it('offers logged models as options instead of a free-text input', async () => {
    const user = userEvent.setup()
    renderLogs()
    const trigger = screen.getByRole('combobox', { name: '模型' })
    expect(screen.queryByPlaceholderText('精确匹配，如 gpt-4o')).toBeNull()
    trigger.focus()
    await user.keyboard('{ArrowDown}')
    expect(screen.getByRole('option', { name: '全部模型' })).toBeTruthy()
    expect(screen.getByRole('option', { name: 'gpt-4o（2 次）' })).toBeTruthy()
  })

  it('filters by status group and quick time range, and resets everything', async () => {
    const user = userEvent.setup()
    renderLogs()
    const status = screen.getByRole('combobox', { name: '状态码' })
    status.focus()
    await user.keyboard('{ArrowDown}')
    ;(await screen.findByRole('option', { name: '失败（4xx / 5xx）' })).focus()
    await user.keyboard('{Enter}')
    await waitFor(() => expect(state.lastFilters).toMatchObject({ status: 'error' }))

    const range = screen.getByRole('combobox', { name: '时间范围' })
    expect(screen.queryByLabelText('日期范围')).toBeNull()
    range.focus()
    await user.keyboard('{ArrowDown}')
    ;(await screen.findByRole('option', { name: '今天' })).focus()
    await user.keyboard('{Enter}')
    const localMidnight = new Date()
    localMidnight.setHours(0, 0, 0, 0)
    await waitFor(() => expect(state.lastFilters).toMatchObject({ status: 'error', end: undefined, start: localMidnight.toISOString() }))

    // 自定义才显示日期范围选择器
    range.focus()
    await user.keyboard('{ArrowDown}')
    ;(await screen.findByRole('option', { name: '自定义…' })).focus()
    await user.keyboard('{Enter}')
    expect(screen.getByLabelText('日期范围')).toBeTruthy()

    await user.click(screen.getByRole('button', { name: '重置' }))
    await waitFor(() => expect(state.lastFilters).toMatchObject({ status: undefined, start: undefined, end: undefined, page: 1 }))
    await waitFor(() => expect(screen.getByRole('button', { name: '重置' }).hasAttribute('disabled')).toBe(true))
  })

  it('copies key fields through the shared CopyButton', async () => {
    const user = userEvent.setup()
    const writeText = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('navigator', { clipboard: { writeText } })
    renderLogs()
    await user.click(dataRows()[0])
    const dialog = await screen.findByRole('dialog')
    await user.click(within(dialog).getAllByRole('button', { name: '复制' })[0])
    await waitFor(() => expect(writeText).toHaveBeenCalledWith('gpt-4o-2024-08-06'))
    // 图标形态把结果放在可访问名称上，读屏同样能听到
    expect(await within(dialog).findByRole('button', { name: '已复制' })).toBeTruthy()
  })
})

describe('RetryTimeline', () => {
  it('resolves the last upstream attempt and skips fallback boundaries', () => {
    expect(lastAttempt(failedTrace)?.channel_name).toBe('DeepSeek 备用')
    expect(lastAttempt([failedTrace[2]])).toBeNull()
    expect(lastAttempt([])).toBeNull()
    expect(lastAttempt(null)).toBeNull()
  })

  it('renders attempts with channel, key, HTTP code, elapsed and readable reason', () => {
    render(<RetryTimeline attempts={failedTrace} />)
    expect(screen.getByText('OpenAI 主渠道')).toBeTruthy()
    expect(screen.getByText('key #12')).toBeTruthy()
    expect(screen.getByText('HTTP 429')).toBeTruthy()
    expect(screen.getByText('320ms')).toBeTruthy()
    expect(screen.getByText('限流/配额')).toBeTruthy()
    expect(screen.getByText('上游 1305')).toBeTruthy()
    expect(screen.getByText('gpt-4o-mini')).toBeTruthy()
    expect(screen.getByText('预算降级')).toBeTruthy()
  })

  it('maps gateway-internal and upstream kinds to localized labels with layer tones (T174)', () => {
    render(
      <RetryTimeline
        attempts={[
          {
            channel_id: 1,
            channel_name: 'OpenAI 主渠道',
            key_id: 3,
            attempt: 1,
            status_code: 0,
            error_type: 'decrypt',
            error_message: 'cipher: authentication failed',
            elapsed_ms: 5,
          },
          {
            channel_id: 2,
            channel_name: 'DeepSeek 备用',
            key_id: 7,
            attempt: 2,
            status_code: 429,
            error_type: 'rate_limited',
            error_message: 'HTTP 429',
            elapsed_ms: 50,
          },
        ]}
      />,
    )
    // 网关内部错误（master_key 不匹配）用 danger；上游限流不是调用方的错，用 neutral
    expect(screen.getByText(t('kind.decrypt')).className).toContain('danger')
    expect(screen.getByText(t('kind.rate_limited')).className).toContain('neutral')
  })
})

describe('日志筛选写入 URL', () => {
  // nuqs 的 react-router 适配器以 window.location 为准（再用 navigate 同步给 router），jsdom 下直接看地址栏
  beforeEach(() => window.history.replaceState(null, '', '/'))
  afterEach(() => window.history.replaceState(null, '', '/'))

  it('筛选变化写进查询串，可直接打开带筛选的链接，后退恢复上一组筛选', async () => {
    const user = userEvent.setup()
    // 每段独立挂载 / 卸载：多个 Logs 实例同时订阅 popstate 会互相改写 window.location，并行时必然 flaky
    const first = renderLogs()
    await waitFor(() => expect(screen.getByRole('combobox', { name: '状态码' })).toBeTruthy())
    expect(window.location.search).toBe('')

    const status = screen.getByRole('combobox', { name: '状态码' })
    status.focus()
    await user.keyboard('{ArrowDown}')
    ;(await screen.findByRole('option', { name: '失败（4xx / 5xx）' })).focus()
    await user.keyboard('{Enter}')
    await waitFor(() => expect(window.location.search).toContain('status=error'))
    await waitFor(() => expect(state.lastFilters).toMatchObject({ status: 'error' }))

    const range = screen.getByRole('combobox', { name: '时间范围' })
    range.focus()
    await user.keyboard('{ArrowDown}')
    ;(await screen.findByRole('option', { name: '今天' })).focus()
    await user.keyboard('{Enter}')
    await waitFor(() => expect(window.location.search).toContain('range=today'))
    // 选时间范围不能丢掉已有的状态筛选
    await waitFor(() => expect(window.location.search).toContain('status=error'))
    await user.click(screen.getByRole('button', { name: t('logs.filter.reset') }))
    await waitFor(() => expect(window.location.search).toBe(''))
    await waitFor(() => expect(state.lastFilters).toMatchObject({ status: undefined, start: undefined }))
    first.unmount()

    // 直接打开带筛选的链接：筛选从查询串恢复
    window.history.replaceState(null, '', '/logs?status=error&range=today&size=50')
    const rerendered = renderLogs()
    await waitFor(() => expect(state.lastFilters).toMatchObject({ status: 'error', page_size: 50 }))
    expect((await screen.findByRole('combobox', { name: '状态码' })).textContent).toContain('失败（4xx / 5xx）')
    rerendered.unmount()

    // 后退：popstate 回到上一组筛选
    window.history.replaceState(null, '', '/logs?status=error')
    window.history.pushState(null, '', '/logs?status=error&range=today')
    const third = renderLogs()
    await waitFor(() => expect(state.lastFilters).toMatchObject({ status: 'error', start: expect.any(String) }))
    window.history.back()
    await waitFor(() => expect(window.location.search).toBe('?status=error'))
    await waitFor(() => expect(state.lastFilters).toMatchObject({ status: 'error', start: undefined }))
    third.unmount()
  })
})

describe('日志分页边界', () => {
  it('normalizes invalid size values before requesting and computing pages', async () => {
    window.history.replaceState(null, '', '/logs?size=1000')
    state.logs = []
    renderLogs()
    await waitFor(() => expect(state.lastFilters).toMatchObject({ page_size: 20 }))
    expect(screen.getByRole('combobox', { name: '每页条数' }).textContent).toContain('20')
    window.history.replaceState(null, '', '/')
  })
})
