import { act, render } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { describe, expect, it, vi } from 'vitest'
import { UpdateDialog } from '../../src/components/UpdateDialog'

const state = vi.hoisted(() => ({ resets: 0 }))

// 模拟 react-query：reset() 会通知订阅者重渲染（真身在 jsdom 里会把旧实现变成同步死循环，测试挂死），
// 连续 5 次以上就抛错终止，让旧实现红在「reset 被反复调用」而不是超时
vi.mock('../../src/api/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/api/hooks')>()
  const { useReducer } = await import('react')
  return {
    ...actual,
    useApplyUpdate: () => {
      const [, bump] = useReducer((n: number) => n + 1, 0)
      return {
        mutate: vi.fn(),
        mutateAsync: vi.fn(),
        isPending: false,
        isError: false,
        error: null,
        data: undefined,
        reset: () => {
          state.resets++
          if (state.resets > 5) throw new Error('render loop: reset called more than 5 times')
          bump()
        },
      }
    },
  }
})

describe('UpdateDialog 关闭态（T139）', () => {
  it('关闭态下 reset 只在 open 变化时调用一次，不随重渲染反复触发', async () => {
    state.resets = 0
    const errors = vi.spyOn(console, 'error').mockImplementation(() => {})
    render(
      <QueryClientProvider client={new QueryClient()}>
        <UpdateDialog open={false} onClose={() => {}} />
      </QueryClientProvider>,
    )
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 30))
    })
    errors.mockRestore()
    expect(state.resets).toBe(1)
  })
})
