import userEvent from '@testing-library/user-event'
import { render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import Setup from '../../src/pages/Setup'

const state = vi.hoisted(() => ({
  required: true,
  mutate: vi.fn((input: { username: string; password: string }) => input),
}))

vi.mock('../../src/api/hooks', async () => {
  const React = await import('react')
  return {
    useSetupStatus: () => ({ data: { setup_required: state.required }, isPending: false, isError: false, error: null }),
    useSetupAdmin: () => {
      const [data, setData] = React.useState<{ username: string } | null>(null)
      const mutate = (input: { username: string; password: string }) => {
        state.mutate(input)
        setData({ username: input.username })
      }
      return { data, mutate, isPending: false, isError: false, error: null }
    },
  }
})

function renderSetup() {
  return render(
    <MemoryRouter initialEntries={['/setup']}>
      <Routes>
        <Route path="/setup" element={<Setup />} />
        <Route path="/login" element={<div>login page</div>} />
      </Routes>
    </MemoryRouter>,
  )
}

describe('Setup', () => {
  it('rejects weak passwords before calling the API', async () => {
    const user = userEvent.setup()
    state.required = true
    state.mutate.mockClear()
    renderSetup()

    await user.clear(screen.getByLabelText('密码'))
    await user.paste('short')
    await user.clear(screen.getByLabelText('确认密码'))
    await user.paste('short')
    await user.click(screen.getByRole('button', { name: '创建并前往登录' }))

    // 字段级错误：落在密码框下方，并标记 aria-invalid；不再是按钮上方的大色块
    expect(await screen.findByText('密码至少 8 位')).toBeTruthy()
    expect(screen.getByLabelText('密码').getAttribute('aria-invalid')).toBe('true')
    expect(screen.queryByRole('alert')).toBeNull()
    expect(state.mutate).not.toHaveBeenCalled()
  })

  it('rejects mismatched confirmation and invalid usernames', async () => {
    const user = userEvent.setup()
    state.required = true
    state.mutate.mockClear()
    renderSetup()

    await user.clear(screen.getByLabelText('用户名'))
    await user.paste('a!')
    await user.clear(screen.getByLabelText('密码'))
    await user.paste('Admin1234!')
    await user.clear(screen.getByLabelText('确认密码'))
    await user.paste('Admin1234!')
    await user.click(screen.getByRole('button', { name: '创建并前往登录' }))
    expect(await screen.findByText(/用户名需为/)).toBeTruthy()

    await user.clear(screen.getByLabelText('用户名'))
    await user.paste('admin')
    await user.clear(screen.getByLabelText('确认密码'))
    await user.paste('Admin1234?')
    await user.click(screen.getByRole('button', { name: '创建并前往登录' }))
    expect(await screen.findByText('两次输入的密码不一致')).toBeTruthy()
    expect(screen.queryByText(/用户名需为/)).toBeNull()
    expect(state.mutate).not.toHaveBeenCalled()
  })

  it('creates the admin then lands on the login page', async () => {
    const user = userEvent.setup()
    state.required = true
    state.mutate.mockClear()
    renderSetup()

    await user.clear(screen.getByLabelText('密码'))
    await user.paste('Admin1234!')
    await user.clear(screen.getByLabelText('确认密码'))
    await user.paste('Admin1234!')
    await user.click(screen.getByRole('button', { name: '创建并前往登录' }))

    await waitFor(() => expect(state.mutate).toHaveBeenCalledWith({ username: 'admin', password: 'Admin1234!' }))
    await waitFor(() => expect(screen.getByText('login page')).toBeTruthy())
  })

  it('leaves for the login page when setup is already done', () => {
    state.required = false
    renderSetup()
    expect(screen.getByText('login page')).toBeTruthy()
  })
})
