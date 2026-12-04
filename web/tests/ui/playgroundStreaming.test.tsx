import userEvent from '@testing-library/user-event'
import { render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import Playground from '../../src/pages/Playground'
import type { PlaygroundResult } from '../../src/api/playground'
import { t } from '../../src/lib/i18n'

const state = vi.hoisted(() => ({ runPlayground: vi.fn(), useModelCatalog: vi.fn() }))

vi.mock('../../src/api/playground', () => ({ runPlayground: state.runPlayground }))
vi.mock('../../src/api/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/api/hooks')>()
  return { ...actual, useModelCatalog: state.useModelCatalog }
})

function renderPlayground() {
  state.useModelCatalog.mockReturnValue({
    data: { items: [{ model: 'mock-alpha', protocols: ['chat', 'responses', 'anthropic', 'gemini'], channels: [] }] },
    isPending: false,
    isError: false,
    error: null,
  })
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <Playground />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('调试台流式渲染（T129 ②）', () => {
  it('同一帧内到达的多个 delta 合并成一次对话区更新，页面本身不重渲染', async () => {
    const user = userEvent.setup()
    let emit: ((delta: string) => void) | undefined
    let finish: ((result: PlaygroundResult) => void) | undefined
    state.runPlayground.mockImplementation(
      (_req: unknown, opts: { onDelta: (delta: string) => void }) =>
        new Promise<PlaygroundResult>((resolve) => {
          emit = opts.onDelta
          finish = resolve
        }),
    )
    renderPlayground()
    await user.clear(screen.getByLabelText(t('playground.user')))
    await user.paste('你好')
    await user.click(screen.getByRole('button', { name: t('common.send') }))
    await waitFor(() => expect(state.runPlayground).toHaveBeenCalledTimes(1))
    const rendersAfterSend = state.useModelCatalog.mock.calls.length

    // 同一任务里连续 50 个 delta：帧还没到，对话区尚未更新，页面也没有重渲染
    for (let i = 0; i < 50; i++) emit?.('字')
    expect(screen.queryByText('字'.repeat(50))).toBeNull()
    expect(state.useModelCatalog.mock.calls.length).toBe(rendersAfterSend)

    // 下一帧：对话区一次性拿到全部 50 个字，页面依旧没有重渲染
    await waitFor(() => expect(screen.getByText('字'.repeat(50))).toBeTruthy())
    expect(state.useModelCatalog.mock.calls.length).toBe(rendersAfterSend)

    finish?.({ text: '字'.repeat(50), meta: null, streamError: '' })
    await waitFor(() => expect(screen.getByText('字'.repeat(50))).toBeTruthy())
    expect(state.useModelCatalog.mock.calls.length).toBe(rendersAfterSend + 1)
  })
})
