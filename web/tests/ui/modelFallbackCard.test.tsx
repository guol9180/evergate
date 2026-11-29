import userEvent from '@testing-library/user-event'
import { render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, describe, expect, it, vi } from 'vitest'
import ModelFallbackCard from '../../src/components/ModelFallbackCard'
import type { ModelFallback } from '../../src/api/types'
import { t, tf } from '../../src/lib/i18n'

const state = vi.hoisted(() => ({ saved: null as ModelFallback[] | null }))

const RULES: ModelFallback[] = [
  { model: 'gpt-4o', budget_threshold: 0, fallbacks: ['gpt-4o-mini', 'gpt-4o-nano'] },
  { model: 'claude', budget_threshold: 100, fallbacks: [] },
]

vi.mock('../../src/api/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/api/hooks')>()
  return {
    ...actual,
    useModelFallbacks: () => ({ data: { items: RULES }, isPending: false, isError: false, error: null }),
    useSaveModelFallbacks: () => ({
      mutate: (items: ModelFallback[], options?: { onSuccess?: () => void }) => {
        state.saved = items
        options?.onSuccess?.()
      },
      isPending: false,
      isError: false,
      error: null,
    }),
  }
})

afterEach(() => vi.restoreAllMocks())

describe('模型降级链：候选列表与拖拽排序', () => {
  it('候选模型是可排序的输入列表：键盘把第二个候选上移后保存，payload 顺序随之变化', async () => {
    const user = userEvent.setup()
    // dnd-kit 的键盘排序靠测量项矩形决定落点；jsdom 没有布局，按候选项顺序给高度
    vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      if (this.parentElement?.parentElement?.querySelector('[aria-label="' + t('fallback.candidateHandleAria') + '"]')) {
        const items = Array.from(this.parentElement?.children ?? [])
        return new DOMRect(0, items.indexOf(this) * 40, 600, 40)
      }
      return new DOMRect(0, 0, 600, 400)
    })
    render(
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter>
          <ModelFallbackCard />
        </MemoryRouter>
      </QueryClientProvider>,
    )
    expect(screen.getAllByText(t('fallback.candidates')).length).toBe(2)
    expect((screen.getByLabelText(tf('fallback.candidateAria', { n: 1 })) as HTMLInputElement).value).toBe('gpt-4o-mini')
    expect((screen.getByLabelText(tf('fallback.candidateAria', { n: 2 })) as HTMLInputElement).value).toBe('gpt-4o-nano')

    // 键盘排序：第二个候选的手柄上空格拿起、上移、空格放下
    const handles = screen.getAllByRole('button', { name: t('fallback.candidateHandleAria') })
    handles[1].focus()
    await user.keyboard(' ')
    await user.keyboard('{ArrowUp}')
    await user.keyboard(' ')
    await waitFor(() =>
      expect((screen.getByLabelText(tf('fallback.candidateAria', { n: 1 })) as HTMLInputElement).value).toBe('gpt-4o-nano'),
    )

    // 新增候选 + 填值
    await user.click(screen.getAllByRole('button', { name: t('fallback.addCandidate') })[0])
    const third = screen.getByLabelText(tf('fallback.candidateAria', { n: 3 })) as HTMLInputElement
    await user.click(screen.getAllByRole('button', { name: t('fallback.addCandidate') })[0])
    expect(screen.getByLabelText(tf('fallback.candidateAria', { n: 4 }))).toBeTruthy()
    await user.click(third)
    await user.paste('gpt-4.1-nano')

    await user.click(screen.getByRole('button', { name: t('fallback.save') }))
    await waitFor(() => expect(state.saved).toBeTruthy())
    expect(state.saved?.[0].fallbacks).toEqual(['gpt-4o-nano', 'gpt-4o-mini', 'gpt-4.1-nano'])
    // 另一条规则原样保留
    expect(state.saved?.[1]).toEqual({ model: 'claude', budget_threshold: 100, fallbacks: [] })
  })
})
