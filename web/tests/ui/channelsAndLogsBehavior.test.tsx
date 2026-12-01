import userEvent from '@testing-library/user-event'
import { act, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { NuqsAdapter } from 'nuqs/adapters/react-router'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, describe, expect, it, vi } from 'vitest'
import Channels from '../../src/pages/Channels'
import Logs from '../../src/pages/Logs'
import { t } from '../../src/lib/i18n'

const state = vi.hoisted(() => ({ logsFilters: null as Record<string, unknown> | null }))

vi.mock('../../src/api/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/api/hooks')>()
  return {
    ...actual,
    useChannels: () => ({ data: { items: [] }, isPending: false }),
    useTokens: () => ({ data: { items: [] }, isPending: false }),
    useUsagePrices: () => ({ data: undefined, isPending: false }),
    useChannel: () => ({ data: undefined, isPending: false }),
    useLogs: (filters: Record<string, unknown>) => {
      state.logsFilters = filters
      return { data: { items: [], total: 0 }, isPending: false, isFetching: false, refetch: async () => {} }
    },
    useLogModels: () => ({ data: { items: [] }, isPending: false }),
  }
})

function renderPage(page: React.ReactElement) {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <NuqsAdapter>{page}</NuqsAdapter>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('T122 接口行为收口', () => {
  afterEach(() => vi.unstubAllGlobals())

  // 智谱 Coding / Z.ai Coding 预设的地址警告已随用户决策移除：预设说明框恒为 neutral（status），不再出现 alert
  it.each(['preset.bigmodel-coding.label', 'preset.zai-coding.label'] as const)('Coding 预设说明框不再带警告：%s', async (labelKey) => {
    const user = userEvent.setup()
    renderPage(<Channels />)
    await user.click(screen.getAllByRole('button', { name: t('page.channels.create') })[0])
    const dialog = await screen.findByRole('dialog')
    within(dialog)
      .getByRole('combobox', { name: t('channels.form.preset') })
      .focus()
    await user.keyboard('{ArrowDown}')
    ;(await screen.findByRole('option', { name: t(labelKey) })).focus()
    await user.keyboard('{Enter}')

    const descKey = labelKey.replace('.label', '.desc') as Parameters<typeof t>[0]
    const desc = within(dialog).getByText(t(descKey))
    // 说明框本身仍是 status（neutral），不再升级为 warning 的 alert
    expect(desc.closest('[role="status"]')).toBeTruthy()
    expect(desc.closest('[role="alert"]')).toBeNull()
    expect(within(dialog).queryByRole('alert')).toBeNull()
    expect(within(dialog).queryByText(/\/api\/coding\/paas\/v4；/)).toBeNull()
  })

  it('渠道名称冲突：错误落在名称字段并聚焦，不再在弹窗顶部重复提示', async () => {
    const user = userEvent.setup()
    const posts: string[] = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        posts.push(url)
        return {
          ok: false,
          status: 409,
          json: async () => ({ ok: false, message: '渠道名称已被占用', code: 'channel_name_taken' }),
        } as Response
      }),
    )
    renderPage(<Channels />)
    await user.click(screen.getAllByRole('button', { name: t('page.channels.create') })[0])
    const dialog = await screen.findByRole('dialog')
    // 切到自定义接入才会出现名称字段
    within(dialog)
      .getByRole('combobox', { name: t('channels.form.preset') })
      .focus()
    await user.keyboard('{ArrowDown}')
    ;(await screen.findByRole('option', { name: t('preset.custom.label') })).focus()
    await user.keyboard('{Enter}')
    const name = within(dialog).getByLabelText(t('channels.form.name')) as HTMLInputElement
    await user.clear(name)
    await user.paste('dup')
    await user.clear(within(dialog).getByLabelText('Base URL'))
    await user.paste('https://example.com')
    await user.click(within(dialog).getByRole('button', { name: t('common.save') }))

    expect(await within(dialog).findByText(t('error.channel_name_taken'))).toBeTruthy()
    expect(name.getAttribute('aria-invalid')).toBe('true')
    expect(document.activeElement).toBe(name)
    // 名称冲突已定位到字段：弹窗顶部不再叠一条同样的错误
    expect(within(dialog).queryByRole('alert')).toBeNull()
    await waitFor(() => expect(posts.some((url) => url.endsWith('/admin/api/channels'))).toBe(true))
  })

  it('其他保存失败（非名称冲突）仍在弹窗顶部提示', async () => {
    const user = userEvent.setup()
    vi.stubGlobal(
      'fetch',
      vi.fn(
        async () =>
          ({
            ok: false,
            status: 500,
            json: async () => ({ ok: false, message: '创建失败', code: 'channel_create_failed' }),
          }) as Response,
      ),
    )
    renderPage(<Channels />)
    await user.click(screen.getAllByRole('button', { name: t('page.channels.create') })[0])
    const dialog = await screen.findByRole('dialog')
    await user.clear(within(dialog).getByLabelText('Base URL'))
    await user.paste('https://example.com')
    await user.click(within(dialog).getByRole('button', { name: t('common.save') }))
    expect(await within(dialog).findByRole('alert')).toBeTruthy()
    expect(within(dialog).getByRole('alert').textContent).toContain(t('error.channel_create_failed'))
    expect(within(dialog).getByRole('alert').textContent).not.toContain('名称重复')
  })

  it('日志自定义区间：范围日历一次选定起止，先点晚的日子再点早的日子也只会得到正序区间', async () => {
    const user = userEvent.setup()
    renderPage(<Logs />)
    const range = screen.getByRole('combobox', { name: t('logs.filter.range') })
    range.focus()
    await user.keyboard('{ArrowDown}')
    screen.getByRole('option', { name: t('logs.filter.rangeCustom') }).focus()
    await user.keyboard('{Enter}')
    const trigger = screen.getByLabelText(t('logs.filter.dateRange'))
    expect(state.logsFilters).toMatchObject({ start: undefined, end: undefined })
    const localISO = (day: number, endOfDay = false) =>
      new Date(
        new Date().getFullYear(),
        new Date().getMonth(),
        day,
        endOfDay ? 23 : 0,
        endOfDay ? 59 : 0,
        endOfDay ? 59 : 0,
        endOfDay ? 999 : 0,
      ).toISOString()

    await user.click(trigger)
    // 本月 10 日 / 20 日：日历用 data-day（zh-CN 本地日期）标记每一天。
    // 每次都从当前弹层里取：首次点选后筛选经 URL 状态回流会重挂弹层，提前拿到的节点已经脱离文档
    const day = (n: number) =>
      screen
        .getByRole('dialog')
        .querySelector(
          `[data-day="${new Date(new Date().getFullYear(), new Date().getMonth(), n).toLocaleDateString('zh-CN')}"]`,
        ) as HTMLButtonElement
    // 首次点选就是单日区间，立刻回写；弹层保持展开，方便再点一天扩展
    await user.click(day(20))
    // 筛选经 URL 状态（nuqs → router）异步回流后才触发列表查询
    await waitFor(() => expect(state.logsFilters).toMatchObject({ start: localISO(20), end: localISO(20, true) }))
    // 回流会让日历重渲染一次：等这一轮落定再点第二天，否则第二下可能按在即将被替换的旧节点上
    await act(async () => {})
    await new Promise((resolve) => setTimeout(resolve, 50))
    // 点在起点之前：得到 10–20 的正序区间而不是倒置区间，弹层随即收起
    await user.click(day(10))
    await waitFor(() => expect(state.logsFilters).toMatchObject({ start: localISO(10), end: localISO(20, true) }))
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())

    // 清除回到无区间
    await user.click(trigger)
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: /清除/ }))
    expect(state.logsFilters).toMatchObject({ start: undefined, end: undefined })
  })
})
