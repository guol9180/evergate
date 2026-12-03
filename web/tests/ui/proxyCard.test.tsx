import userEvent from '@testing-library/user-event'
import { render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { describe, expect, it, vi } from 'vitest'
import ProxyCard from '../../src/components/ProxyCard'
import type { ProxySettings } from '../../src/api/types'
import { t } from '../../src/lib/i18n'

const state = vi.hoisted(() => ({
  data: null as unknown,
  save: vi.fn(),
  test: vi.fn(),
}))

vi.mock('../../src/api/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/api/hooks')>()
  return {
    ...actual,
    useProxySettings: () => ({ data: state.data, isPending: false, isError: false, error: null }),
    useUpdateProxySettings: () => ({ mutate: state.save, isPending: false }),
    useTestProxy: () => ({ mutate: state.test, isPending: false }),
  }
})

const saved: ProxySettings = {
  enabled: true,
  scheme: 'http',
  host: 'proxy.internal',
  port: '8080',
  username: 'alice',
  has_password: true,
  bypass: 'localhost',
}

function renderCard() {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <ProxyCard />
    </QueryClientProvider>,
  )
}

describe('网络代理卡片（T156）', () => {
  it('展示已保存配置但不回显密码，密码留空即沿用', async () => {
    const user = userEvent.setup()
    state.data = saved
    state.save = vi.fn()
    renderCard()

    expect(screen.getByText(t('proxy.on'))).toBeTruthy()
    const host = screen.getByDisplayValue('proxy.internal') as HTMLInputElement
    expect(host.value).toBe('proxy.internal')
    const password = screen.getByPlaceholderText(t('proxy.passwordSaved')) as HTMLInputElement
    expect(password.value).toBe('')

    await user.click(screen.getByRole('button', { name: t('common.save') }))
    await waitFor(() => expect(state.save).toHaveBeenCalledTimes(1))
    const payload = state.save.mock.calls[0][0]
    expect(payload).toMatchObject({ enabled: true, host: 'proxy.internal', password: '', keep_password: true })
  })

  it('测试连接展示成功结果；关闭开关后测试按钮禁用', async () => {
    const user = userEvent.setup()
    state.data = saved
    state.test = vi.fn((_payload, options: { onSuccess: (r: unknown) => void }) =>
      options.onSuccess({ ok: true, status: 200, elapsed_ms: 42, target: 'https://example.com' }),
    )
    renderCard()

    await user.click(screen.getByRole('button', { name: t('proxy.test') }))
    expect(await screen.findByText(/HTTP 200/)).toBeTruthy()

    await user.click(screen.getByRole('switch', { name: t('proxy.enable') }))
    expect((screen.getByRole('button', { name: t('proxy.test') }) as HTMLButtonElement).disabled).toBe(true)
  })
})
