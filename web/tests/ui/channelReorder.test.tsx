import userEvent from '@testing-library/user-event'
import { render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, describe, expect, it, vi } from 'vitest'
import Channels from '../../src/pages/Channels'
import { t } from '../../src/lib/i18n'

const state = vi.hoisted(() => ({ reordered: null as number[] | null }))

vi.mock('../../src/api/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/api/hooks')>()
  return {
    ...actual,
    useChannels: () => ({
      data: {
        items: [
          {
            id: 3,
            name: 'low',
            type: 'openai',
            priority: 10,
            weight: 1,
            models: ['m'],
            enabled: true,
            status: 'active',
            available_key_count: 1,
            key_count: 1,
          },
          {
            id: 2,
            name: 'mid',
            type: 'openai',
            priority: 50,
            weight: 1,
            models: ['m'],
            enabled: true,
            status: 'active',
            available_key_count: 1,
            key_count: 1,
          },
          {
            id: 1,
            name: 'high',
            type: 'openai',
            priority: 100,
            weight: 1,
            models: ['m'],
            enabled: true,
            status: 'active',
            available_key_count: 1,
            key_count: 1,
          },
        ],
      },
      isPending: false,
    }),
    useTokens: () => ({ data: { items: [] }, isPending: false }),
    useUsagePrices: () => ({ data: undefined, isPending: false }),
    useChannel: () => ({ data: undefined, isPending: false }),
  }
})

afterEach(() => vi.unstubAllGlobals())

describe('渠道优先级拖拽排序', () => {
  it('列表按优先级排列，键盘排序把行下移后按新顺序提交全部渠道 id', async () => {
    const user = userEvent.setup()
    // dnd-kit 的键盘排序靠测量行矩形决定落点；jsdom 没有布局，按行在表体里的顺序给高度
    vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      if (this.tagName === 'TR') {
        const rows = Array.from(this.parentElement?.children ?? [])
        return new DOMRect(0, rows.indexOf(this) * 40, 800, 40)
      }
      return new DOMRect(0, 0, 800, 600)
    })
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        if (url.endsWith('/admin/api/channels/reorder') && init?.method === 'POST') {
          state.reordered = (JSON.parse(String(init.body)) as { ids: number[] }).ids
          return { ok: true, status: 200, json: async () => ({ ok: true, data: { reordered: 3 } }) } as Response
        }
        return { ok: false, status: 404, json: async () => ({ ok: false, message: 'unmocked ' + url }) } as Response
      }),
    )
    render(
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter>
          <Channels />
        </MemoryRouter>
      </QueryClientProvider>,
    )
    await waitFor(() => expect(screen.getByText('low')).toBeTruthy())
    // 列表顺序 = 调度顺序（越小越优先）
    const names = screen.getAllByRole('row').map((row) => row.textContent ?? '')
    expect(names.findIndex((n) => n.includes('low'))).toBeLessThan(names.findIndex((n) => n.includes('mid')))
    expect(names.findIndex((n) => n.includes('mid'))).toBeLessThan(names.findIndex((n) => n.includes('high')))

    // 键盘排序：手柄上空格拿起、方向键移动、空格放下
    const handles = screen.getAllByRole('button', { name: t('channels.reorder.handleAria') })
    handles[0].focus()
    await user.keyboard(' ')
    await user.keyboard('{ArrowDown}')
    await user.keyboard(' ')
    await waitFor(() => expect(state.reordered).toEqual([2, 3, 1]))
  })
})
