import userEvent from '@testing-library/user-event'
import { render, screen } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import Playground from '../../src/pages/Playground'
import { t } from '../../src/lib/i18n'

const state = vi.hoisted(() => ({ useModelCatalog: vi.fn() }))

vi.mock('../../src/api/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/api/hooks')>()
  return { ...actual, useModelCatalog: state.useModelCatalog }
})

// 目录接口按协议给出可路由性：只绑 Messages 渠道的别名 protocols 只有 anthropic
const items = [
  { model: 'gpt-4o', protocols: ['chat', 'responses'], channels: [] },
  { model: 'claude-alias', protocols: ['anthropic'], channels: [] },
  { model: 'legacy-plain', protocols: undefined, channels: [] },
]

function renderPlayground() {
  state.useModelCatalog.mockReturnValue({ data: { items }, isPending: false, isError: false, error: null })
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <Playground />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

async function openModelOptions(user: ReturnType<typeof userEvent.setup>) {
  screen.getByRole('combobox', { name: t('playground.model') }).focus()
  await user.keyboard('{ArrowDown}')
}

describe('调试台模型候选（T179）', () => {
  it('候选来自目录接口并按所选协议过滤：Chat 下看不到只绑 Messages 的别名，切到 Messages 后反转', async () => {
    const user = userEvent.setup()
    renderPlayground()
    await openModelOptions(user)
    expect(await screen.findByRole('option', { name: 'gpt-4o' })).toBeTruthy()
    // 目录未给出 protocols 的旧接口数据按「全部协议可选」处理
    expect(screen.getByRole('option', { name: 'legacy-plain' })).toBeTruthy()
    expect(screen.queryByRole('option', { name: 'claude-alias' })).toBeNull()
    await user.keyboard('{Escape}')

    await user.click(screen.getByRole('radio', { name: 'Messages' }))
    await openModelOptions(user)
    expect(await screen.findByRole('option', { name: 'claude-alias' })).toBeTruthy()
    expect(screen.queryByRole('option', { name: 'gpt-4o' })).toBeNull()
  })
})
