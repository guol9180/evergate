import userEvent from '@testing-library/user-event'
import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import ChangePassword from '../../src/pages/ChangePassword'

const changeMutation = vi.hoisted(() => ({
  mutate: vi.fn(),
  isError: false,
  error: null,
  isPending: false,
}))

vi.mock('../../src/api/hooks', () => ({
  useChangePassword: () => changeMutation,
}))

describe('ChangePassword', () => {
  it('rejects mismatched confirmation locally', async () => {
    const user = userEvent.setup()
    render(
      <MemoryRouter>
        <ChangePassword />
      </MemoryRouter>,
    )

    await user.clear(screen.getByLabelText('旧密码'))
    await user.paste('admin123')
    await user.clear(screen.getByLabelText('新密码（≥8 位）'))
    await user.paste('new-password')
    await user.clear(screen.getByLabelText('确认新密码'))
    await user.paste('different')
    await user.click(screen.getByRole('button', { name: '修改密码' }))

    // zod resolver 异步校验：错误在下一拍渲染
    expect(await screen.findByText('两次输入的新密码不一致')).toBeTruthy()
    expect(changeMutation.mutate).not.toHaveBeenCalled()
  })
})
