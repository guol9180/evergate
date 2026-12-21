import userEvent from '@testing-library/user-event'
import { render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import ModelAliases from '../../src/pages/ModelAliases'
import { ApiError } from '../../src/api/client'
import { t } from '../../src/lib/i18n'

// T210：删除成功后确认框必须关闭；目标已不存在（404 alias_not_found，别处已删 / 重复点击）时同样关闭并刷新列表。
const state = vi.hoisted(() => ({
  mode: 'success' as 'success' | 'not_found' | 'other_error',
  refetch: vi.fn(),
  mutate: null as unknown,
}))

vi.mock('../../src/api/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/api/hooks')>()
  return {
    ...actual,
    useModelAliases: () => ({
      data: {
        items: [
          {
            id: 1,
            name: 'deepseek-flash',
            enabled: true,
            bindings: [
              { channel_id: 6, channel_name: 'command-code-goat', upstream_model: 'deepseek/deepseek-v4.1-flash', priority: 1, weight: 1 },
            ],
          },
        ],
      },
      isPending: false,
      isError: false,
      error: null,
      refetch: state.refetch,
    }),
    useChannels: () => ({
      data: {
        items: [
          {
            id: 6,
            name: 'command-code-goat',
            protocol: 'chat',
            enabled: true,
            models: ['deepseek/deepseek-v4.1-flash'],
            model_mapping: {},
          },
        ],
      },
      isPending: false,
    }),
    useDeleteModelAlias: () => ({
      isPending: false,
      mutate: (id: number, options: { onSuccess?: () => void; onError?: (error: unknown) => void }) => {
        state.mutate = { id, options }
        if (state.mode === 'success') options.onSuccess?.()
        else if (state.mode === 'not_found') options.onError?.(new ApiError('模型别名不存在', 404, 'alias_not_found'))
        else options.onError?.(new ApiError('查询失败', 500, 'query_failed'))
      },
    }),
    useTestModelAlias: () => ({ data: undefined, isPending: false, isError: false, mutate: vi.fn() }),
    useSaveModelAlias: () => ({ mutate: vi.fn(), isPending: false }),
  }
})

async function openDeleteConfirm(user: ReturnType<typeof userEvent.setup>) {
  render(
    <MemoryRouter>
      <ModelAliases />
    </MemoryRouter>,
  )
  // 别名卡片右上角的删除按钮（ConfirmDialog 的确认按钮同名，所以先取列表里的那个）
  await user.click((await screen.findAllByRole('button', { name: t('aliases.delete.title') }))[0])
  return screen.findByRole('alertdialog', {}, { timeout: 4000 })
}

describe('模型别名删除确认框（T210）', () => {
  it('closes the confirm dialog after a successful delete', async () => {
    state.mode = 'success'
    const user = userEvent.setup()
    const dialog = await openDeleteConfirm(user)
    await user.click(within(dialog).getByRole('button', { name: t('aliases.delete.title') }))
    expect(screen.queryByRole('alertdialog')).toBeNull()
  })

  it('closes the confirm dialog and refreshes the list when the alias no longer exists (404 alias_not_found)', async () => {
    state.mode = 'not_found'
    state.refetch.mockClear()
    const user = userEvent.setup()
    const dialog = await openDeleteConfirm(user)
    await user.click(within(dialog).getByRole('button', { name: t('aliases.delete.title') }))
    expect(screen.queryByRole('alertdialog')).toBeNull()
    expect(state.refetch).toHaveBeenCalled()
  })

  it('keeps the confirm dialog open for other failures so the user can retry', async () => {
    state.mode = 'other_error'
    const user = userEvent.setup()
    const dialog = await openDeleteConfirm(user)
    await user.click(within(dialog).getByRole('button', { name: t('aliases.delete.title') }))
    expect(screen.getByRole('alertdialog')).toBeTruthy()
  })
})
