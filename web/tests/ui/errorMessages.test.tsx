import userEvent from '@testing-library/user-event'
import { render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { ApiError } from '../../src/api/client'
import { UpstreamError } from '../../src/components/ui'
import Playground from '../../src/pages/Playground'
import { describeError, errorMessage } from '../../src/lib/errors'
import { t } from '../../src/lib/i18n'

const state = vi.hoisted(() => ({ runPlayground: vi.fn() }))

vi.mock('../../src/api/playground', () => ({ runPlayground: state.runPlayground }))
vi.mock('../../src/api/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/api/hooks')>()
  return {
    ...actual,
    useChannels: () => ({
      data: { items: [{ id: 1, name: 'mock', models: ['mock-alpha'], enabled: true }] },
      isPending: false,
      isError: false,
      error: null,
    }),
    useModelCatalog: () => ({
      data: { items: [{ model: 'mock-alpha', protocols: ['chat', 'responses', 'anthropic', 'gemini'], channels: [] }] },
      isPending: false,
      isError: false,
      error: null,
    }),
  }
})

const dialError = new ApiError(
  '拉取模型目录失败：请求模型列表: Get "http://127.0.0.1:9/v1/models": dial tcp 127.0.0.1:9: connectex: No connection could be made',
  502,
  'models_fetch_failed',
)
const rejectedError = new ApiError(
  '拉取模型目录失败：全部 2 把可用 key 均被上游拒绝：key #1 鉴权失败（HTTP 401）；key #2 限流（HTTP 429）',
  502,
  'models_fetch_failed',
)

describe('错误表达（T127 ①）', () => {
  it('上游错误：人话摘要一行，原始 Go 错误只在可展开详情里', async () => {
    const user = userEvent.setup()
    render(<UpstreamError error={dialError} title={t('channels.form.fetchFailedTitle')} />)
    expect(screen.getByText(`${t('channels.form.fetchFailedTitle')}：无法连接上游`)).toBeTruthy()
    expect(screen.queryByText(/dial tcp/)).toBeNull()
    await user.click(screen.getByRole('button', { name: t('common.showDetail') }))
    expect(screen.getByText(/dial tcp 127\.0\.0\.1:9/)).toBeTruthy()
    expect(screen.getByRole('button', { name: t('common.hideDetail') })).toBeTruthy()
  })

  it('逐把尝试全部被拒的汇总归为鉴权失败；Toast 文案只带摘要', () => {
    expect(describeError(rejectedError).summary).toBe(`${t('error.models_fetch_failed')}：上游鉴权失败（HTTP 401）`)
    expect(describeError(rejectedError).detail).toContain('key #2 限流（HTTP 429）')
    expect(errorMessage(dialError)).toBe(`${t('error.models_fetch_failed')}：无法连接上游`)
  })

  it('无法归类的错误直接展示原文，没有可折叠区', () => {
    render(<UpstreamError error="自定义错误文本" />)
    expect(screen.getByText('自定义错误文本')).toBeTruthy()
    expect(screen.queryByRole('button', { name: t('common.showDetail') })).toBeNull()
  })
})

describe('调试台中止判定（T127 ②）', () => {
  it('按 signal / AbortError 判定中止，不依赖浏览器的英文报错串', async () => {
    const user = userEvent.setup()
    state.runPlayground.mockImplementation(
      (_req: unknown, opts: { signal?: AbortSignal }) =>
        new Promise((_resolve, reject) => {
          opts.signal?.addEventListener('abort', () => reject(new DOMException('The operation was aborted.', 'AbortError')))
        }),
    )
    render(
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter>
          <Playground />
        </MemoryRouter>
      </QueryClientProvider>,
    )
    await user.clear(screen.getByLabelText(t('playground.user')))
    await user.paste('你好')
    await user.click(screen.getByRole('button', { name: t('common.send') }))
    await waitFor(() => expect(state.runPlayground).toHaveBeenCalledTimes(1))
    await user.click(screen.getByRole('button', { name: t('playground.stopAria') }))
    expect(await screen.findByText(t('playground.aborted'))).toBeTruthy()
    expect(screen.queryByText(/operation was aborted/i)).toBeNull()
  })
})
