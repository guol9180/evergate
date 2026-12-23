import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import userEvent from '@testing-library/user-event'
import { cleanup, render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import Layout from '../../src/components/Layout'
import { getLocale, setLocale } from '../../src/lib/i18n'

let updateData: Record<string, unknown> = { development: true }

vi.mock('../../src/api/hooks', () => ({
  useMe: () => ({ isPending: false, isError: false, data: { username: 'admin', must_change_password: false } }),
  useLogout: () => ({ mutate: vi.fn() }),
  useUpdateStatus: () => ({ isPending: false, isError: false, data: updateData }),
}))

const renderLayout = () =>
  render(
    <MemoryRouter initialEntries={['/']}>
      <Routes>
        <Route element={<Layout />}>
          <Route path="/" element={<div>dashboard</div>} />
        </Route>
      </Routes>
    </MemoryRouter>,
  )

beforeEach(() => setLocale('zh-CN'))
afterEach(() => {
  cleanup()
  updateData = { development: true }
  setLocale('zh-CN')
  localStorage.clear()
})

describe('sidebar footer (T101)', () => {
  it('gives every action row an accessible name', () => {
    renderLayout()
    // jsdom 没有 matchMedia，侧栏按收起态渲染：文字标签不可见，名称只能来自 aria-label
    expect(screen.getByRole('button', { name: '退出登录' })).toBeTruthy()
    expect(screen.getByRole('button', { name: '语言：当前中文，点击切换为 English' })).toBeTruthy()
    expect(screen.getByRole('button', { name: '主题：跟随系统，点击切换为浅色' })).toBeTruthy()
  })

  it('shows only the username in the account block and keeps the upgrade link when available', () => {
    renderLayout()
    // 版本号由运行概览页头展示，侧栏账号块不重复
    expect(screen.getByText('admin').parentElement?.textContent).toBe('admin')
    expect(screen.queryByRole('link', { name: /获取/ })).toBeNull()

    cleanup()
    updateData = { update_available: true, latest_version: '9.9.9', release_url: 'https://example.com/release' }
    renderLayout()
    expect(screen.getByRole('link', { name: /获取 9\.9\.9/ })).toBeTruthy()
  })

  it('switches locale from the language row and shows the new current value', async () => {
    const user = userEvent.setup()
    renderLayout()
    await user.click(screen.getByRole('button', { name: '语言：当前中文，点击切换为 English' }))
    expect(getLocale()).toBe('en')
    expect(screen.getByText('Language')).toBeTruthy()
    expect(screen.getByText('English')).toBeTruthy()
  })

  it('cycles the theme on a single click without opening a menu', async () => {
    const user = userEvent.setup()
    renderLayout()
    const row = screen.getByRole('button', { name: '主题：跟随系统，点击切换为浅色' })
    await user.click(row)
    expect(localStorage.getItem('eg-theme')).toBe('light')
    expect(row.getAttribute('aria-label')).toBe('主题：浅色，点击切换为深色')

    await user.click(row)
    expect(localStorage.getItem('eg-theme')).toBe('dark')
    expect(row.getAttribute('aria-label')).toBe('主题：深色，点击切换为跟随系统')

    await user.click(row)
    expect(localStorage.getItem('eg-theme')).toBe('system')
    expect(row.getAttribute('aria-label')).toBe('主题：跟随系统，点击切换为浅色')

    // 单击直接切换：不再出现菜单或单选项
    expect(screen.queryByRole('menu')).toBeNull()
    expect(screen.queryByRole('menuitemradio')).toBeNull()
  })
})
