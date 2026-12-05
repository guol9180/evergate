import userEvent from '@testing-library/user-event'
import { render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { NuqsAdapter } from 'nuqs/adapters/react-router'
import { describe, expect, it, vi } from 'vitest'
import Logs from '../../src/pages/Logs'
import { t } from '../../src/lib/i18n'

const state = vi.hoisted(() => ({ lastFilters: null as Record<string, unknown> | null }))

vi.mock('../../src/api/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/api/hooks')>()
  return {
    ...actual,
    useChannels: () => ({ data: { items: [] }, isPending: false }),
    useTokens: () => ({ data: { items: [] }, isPending: false }),
    useLogs: (filters: Record<string, unknown>) => {
      state.lastFilters = filters
      return { data: { items: [], total: 0 }, isPending: false, isFetching: false, refetch: vi.fn() }
    },
    useLogModels: () => ({ data: { items: [] }, isPending: false }),
  }
})

describe('日志「仅看发生过切换」筛选（T190）', () => {
  it('reads switched=1 from the URL, sends it to the API and clears it on uncheck', async () => {
    const user = userEvent.setup()
    // 与 logsPage 用例同一套 URL 恢复方式：先写 window.location，再挂载
    window.history.replaceState(null, '', '/logs?range=today&switched=1')
    render(
      <MemoryRouter>
        <NuqsAdapter>
          <Logs />
        </NuqsAdapter>
      </MemoryRouter>,
    )
    const box = await screen.findByRole('checkbox', { name: t('logs.filter.switched') })
    // nuqs 首帧用默认值，随后才从 URL 同步：等复选框反映 switched=1
    await waitFor(() => expect(box.getAttribute('aria-checked')).toBe('true'))
    await waitFor(() => expect(state.lastFilters).toMatchObject({ switched: '1', start: expect.any(String) }))

    await user.click(box)
    const cleared = await screen.findByRole('checkbox', { name: t('logs.filter.switched') })
    await waitFor(() => expect(cleared.getAttribute('aria-checked')).toBe('false'))
    await waitFor(() => expect(state.lastFilters?.switched).toBeUndefined())
  })
})
