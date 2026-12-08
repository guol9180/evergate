import userEvent from '@testing-library/user-event'
import { render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { NuqsAdapter } from 'nuqs/adapters/react-router'
import { describe, expect, it, vi } from 'vitest'
import Logs from '../../src/pages/Logs'
import { t, tf } from '../../src/lib/i18n'
import type { RequestLog, RetryAttempt } from '../../src/api/types'
import { kindText } from '../../src/lib/format'

// 复刻本机实例 #17740：400 失败、顶层 error_type / error_message 均为空，失败原因只在重试轨迹里；
// 第一次尝试是熔断跳过标记（没有 key），第二次是网络层长错误，第三次是上游 400 JSON（含 request_id）。
const longNetworkError =
  'Post "https://api.commandcode.ai/provider/v1/responses": stream error: stream ID 9; PROTOCOL_ERROR; received from peer; ' +
  'this is a deliberately long upstream error text so that the detail view has to fold it instead of truncating it silently, ' +
  'and the full text must still be present in the DOM for operators to read and copy.'
const upstream400 =
  '{"error":{"message":"The `reasoning_text` in the thinking mode must be passed back to the API. (request_id: 602da47e-acb9-4342-9113-bd6cf38423af)","type":"invalid_request_error","param":null,"code":"invalid_request_error"}}'
const trace: RetryAttempt[] = [
  { channel_id: 6, channel_name: 'command-code-goat', key_id: 0, attempt: 1, error_type: 'model_breaker_open', elapsed_ms: 0 },
  {
    channel_id: 6,
    channel_name: 'command-code-goat',
    key_id: 9,
    attempt: 2,
    error_type: 'transient',
    error_message: longNetworkError,
    elapsed_ms: 15873,
  },
  {
    channel_id: 2,
    channel_name: 'deepseek-main',
    key_id: 2,
    attempt: 3,
    status_code: 400,
    error_type: 'non_retryable',
    error_message: upstream400,
    elapsed_ms: 522,
  },
]
const failedLog: RequestLog = {
  id: 17740,
  created_at: '2026-12-07T07:52:13Z',
  token_id: 5,
  token_name: 'my-dev-token',
  source: 'api',
  channel_id: 0,
  channel_name: '',
  key_id: 0,
  model: 'deepseek-flash',
  upstream_model: '',
  original_model: 'deepseek-flash',
  stream: true,
  status_code: 400,
  error_type: '',
  error_message: '',
  retry_trace: trace,
  first_token_ms: 0,
  total_ms: 16470,
  prompt_tokens: 0,
  completion_tokens: 0,
  total_tokens: 0,
  ip: '127.0.0.1',
  user_agent: 'Codex Desktop/0.174.0-alpha.17 (Windows 10.0.26100; x86_64) unknown (Codex Desktop; 26.1201.41126)',
}

// 复制走 lib/clipboard.copyText：这里只捕获组件传入的诊断文本（copyText 自身由 clipboard.test 覆盖）
const copied: string[] = []
// 每个用例自行设置日志列表（失败请求 / 成功但无 usage 的结算标记）

const state = vi.hoisted(() => ({ logs: [] as unknown[] }))

// 成功请求 + 结算标记：2xx 上的 error_type 只是「未扣额度」的备注，不是失败

const settlementLog: RequestLog = {
  ...failedLog,

  id: 18175,

  status_code: 200,

  error_type: 'usage_missing',

  error_message: 'upstream success response did not include usage; quota not charged',

  retry_trace: [
    {
      channel_id: 6,
      channel_name: 'command-code-goat',
      key_id: 9,
      attempt: 1,
      status_code: 200,
      error_type: '',
      error_message: '',
      elapsed_ms: 4728,
    },
  ],

  total_ms: 4728,

  first_token_ms: 2112,
}

vi.mock('../../src/lib/clipboard', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/lib/clipboard')>()
  return {
    ...actual,
    copyText: async (text: string) => {
      copied.push(text)
      return true
    },
  }
})

vi.mock('../../src/api/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/api/hooks')>()
  return {
    ...actual,
    useChannels: () => ({ data: { items: [] }, isPending: false }),
    useTokens: () => ({ data: { items: [] }, isPending: false }),
    useLogs: () => ({ data: { items: state.logs, total: state.logs.length }, isPending: false, isFetching: false, refetch: vi.fn() }),
    useLogModels: () => ({ data: { items: [] }, isPending: false }),
  }
})

describe('请求日志详情按运维排障顺序重做（T204）', () => {
  it('puts the error first with the full upstream text and request_id, even when top-level error fields are empty', async () => {
    state.logs = [failedLog]

    const user = userEvent.setup()
    render(
      <MemoryRouter>
        <NuqsAdapter>
          <Logs />
        </NuqsAdapter>
      </MemoryRouter>,
    )
    await user.click((await screen.findAllByRole('row'))[1])
    const dialog = await screen.findByRole('dialog', {}, { timeout: 4000 })

    // 分区顺序：错误 → 重试轨迹 → 用量 → 请求上下文（错误在用量之前）
    const titles = ['logs.section.error', 'logs.trace.title', 'logs.section.usage', 'logs.section.context'].map((k) =>
      within(dialog).getByText(t(k as Parameters<typeof t>[0])),
    )
    for (let i = 1; i < titles.length; i++) {
      expect(titles[i].compareDocumentPosition(titles[i - 1]) & Node.DOCUMENT_POSITION_PRECEDING).toBeTruthy()
    }

    // 顶层错误为空也展示错误节：分类来自最后一次尝试，全文与 request_id 都可见
    expect(within(dialog).getAllByText(kindText('non_retryable')).length).toBeGreaterThanOrEqual(1)
    expect(within(dialog).getAllByText(/must be passed back to the API/).length).toBeGreaterThanOrEqual(2)
    expect(within(dialog).getByText('602da47e-acb9-4342-9113-bd6cf38423af')).toBeTruthy()

    // 每次尝试的错误全文在 DOM 中（不是 2 行 clamp 后的 title），长文可展开，每处都有复制按钮
    expect(within(dialog).getByText(longNetworkError)).toBeTruthy()
    expect(within(dialog).getAllByText(/must be passed back to the API/).length).toBeGreaterThanOrEqual(2)
    const expandButtons = within(dialog).getAllByRole('button', { name: t('logs.error.expand') })
    // 只有超过 240 字的尝试级长文需要展开（本例是网络层那条），上游 400 短文直接全文显示
    expect(expandButtons.length).toBeGreaterThanOrEqual(1)
    await user.click(expandButtons[0])
    expect(within(dialog).getByRole('button', { name: t('logs.error.collapse') })).toBeTruthy()
    expect(within(dialog).getAllByRole('button', { name: t('logs.error.copy') }).length).toBeGreaterThanOrEqual(3)

    // 熔断跳过这类过程标记只有分类没有原文：不显示复制按钮（T206 修复前复制出来是空串）

    const breakerItem = within(dialog).getByText(kindText('model_breaker_open')).closest('li')

    expect(breakerItem).not.toBeNull()

    expect(within(breakerItem as HTMLElement).queryByRole('button', { name: t('logs.error.copy') })).toBeNull()

    // 有原文的尝试：复制按钮传入的就是完整 error_message

    copied.length = 0

    const attempt2 = within(dialog)
      .getByText(tf('retry.attempt', { n: 2 }))
      .closest('li')

    const attempt3 = within(dialog)
      .getByText(tf('retry.attempt', { n: 3 }))
      .closest('li')

    await user.click(within(attempt2 as HTMLElement).getByRole('button', { name: t('logs.error.copy') }))

    await user.click(within(attempt3 as HTMLElement).getByRole('button', { name: t('logs.error.copy') }))

    expect(copied).toEqual([longNetworkError, upstream400])

    // 熔断跳过标记没有 key：不显示误导性的 key #0
    expect(within(dialog).queryByText(/key #0/)).toBeNull()

    // 失败请求 Token 一律「—」并提示不计 usage；摘要带的合计 tokens 也是「—」
    expect(within(dialog).getByText(t('logs.detail.failedNoUsage'))).toBeTruthy()
    const usage = within(dialog).getByText(t('logs.section.usage')).closest('div')
    expect(usage).not.toBeNull()
    expect(within(usage as HTMLElement).getAllByText('—').length).toBeGreaterThanOrEqual(3)

    // 客户端短名进摘要带；UTC 与发生时间进请求上下文
    expect(within(dialog).getByText('Codex Desktop/0.174.0-alpha.17')).toBeTruthy()
  })

  it('copy diagnostics produces a plain-text summary with id, models, channels and error text', async () => {
    state.logs = [failedLog]

    const user = userEvent.setup()
    render(
      <MemoryRouter>
        <NuqsAdapter>
          <Logs />
        </NuqsAdapter>
      </MemoryRouter>,
    )
    await user.click((await screen.findAllByRole('row'))[1])
    const dialog = await screen.findByRole('dialog', {}, { timeout: 4000 })
    copied.length = 0
    await user.click(within(dialog).getByRole('button', { name: t('logs.detail.copyDiagnostics') }))
    expect(copied).toHaveLength(1)
    const text = copied[0]
    for (const needle of [
      '#17740',
      '2026-12-07T07:52:13Z',
      'deepseek-flash',
      'deepseek-main（最后尝试）',
      'command-code-goat',
      'must be passed back to the API',
      '602da47e-acb9-4342-9113-bd6cf38423af',
      tf('retry.attempt', { n: 3 }),
    ]) {
      expect(text).toContain(needle)
    }
  })
  it('shows a 2xx settlement marker as a neutral billing note instead of a red error block (T206)', async () => {
    state.logs = [settlementLog]
    const user = userEvent.setup()
    render(
      <MemoryRouter>
        <NuqsAdapter>
          <Logs />
        </NuqsAdapter>
      </MemoryRouter>,
    )
    await user.click((await screen.findAllByRole('row'))[1])
    const dialog = await screen.findByRole('dialog', {}, { timeout: 4000 })
    // 标题是「结算说明」而不是「错误」，Alert 是 status 不是 alert
    expect(within(dialog).getByText(t('logs.section.settlement'))).toBeTruthy()
    expect(within(dialog).queryByText(t('logs.section.error'))).toBeNull()
    expect(within(dialog).queryByRole('alert')).toBeNull()
    // 用量节的「上游未返回 usage」提示也是 status，按内容找到结算说明那一块
    const note = within(dialog)
      .getAllByRole('status')
      .find((el) => within(el).queryByText(kindText('usage_missing')))
    expect(note).toBeDefined()
    expect(within(note as HTMLElement).getByText(kindText('usage_missing'))).toBeTruthy()
    expect(within(note as HTMLElement).getByText(/quota not charged/)).toBeTruthy()
    // 成功请求照常显示 Token（这里是 0 → 用量节按既有口径提示上游未返回 usage），不再出现「失败」字样
    expect(within(dialog).queryByText(t('logs.detail.failedNoUsage'))).toBeNull()
    expect(within(dialog).getByText(t('logs.detail.noUsage'))).toBeTruthy()
  })
})
