import userEvent from '@testing-library/user-event'
import { render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { createMemoryRouter, MemoryRouter, RouterProvider } from 'react-router-dom'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { Drawer } from '../../src/components/ui-ext'
import Layout from '../../src/components/Layout'
import Playground from '../../src/pages/Playground'
import Dashboard from '../../src/pages/Dashboard'
import { t } from '../../src/lib/i18n'

const state = vi.hoisted(() => ({ wide: false, runPlayground: vi.fn() }))

vi.mock('../../src/lib/useMediaQuery', () => ({
  useMediaQuery: (query: string) => state.wide && query.includes('1024px'),
}))
vi.mock('../../src/api/playground', () => ({ runPlayground: state.runPlayground }))
vi.mock('../../src/api/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/api/hooks')>()
  return {
    ...actual,
    useMe: () => ({ isPending: false, isError: false, error: null, data: { username: 'admin', must_change_password: false } }),
    useLogout: () => ({ mutate: vi.fn(), isPending: false }),
    useUpdateStatus: () => ({ isPending: false, isError: true, data: undefined }),
    useChannels: () => ({
      data: { items: [{ id: 1, name: 'mock', models: ['mock-alpha'], enabled: true }] },
      isPending: false,
      isError: false,
      error: null,
    }),
    useModelCatalog: () => ({
      data: { items: [{ model: 'mock-alpha', protocols: ['chat', 'responses', 'anthropic', 'gemini'], channels: [] }] },
      isPending: false,
      isError: false,
      error: null,
    }),
    useTokens: () => ({ data: { items: [] }, isPending: false, isError: false, error: null }),
    useLogsStats: () => ({ data: { total: 40, success_rate: 0.875, p95_ms: 15000 }, isPending: false, isError: false, error: null }),
  }
})

function mockMatchMedia(matches: Record<string, boolean>) {
  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    value: (query: string) => ({
      matches: matches[query] ?? false,
      media: query,
      onchange: null,
      addEventListener: () => {},
      removeEventListener: () => {},
      addListener: () => {},
      removeListener: () => {},
      dispatchEvent: () => false,
    }),
  })
}

function renderAt(path: string) {
  const router = createMemoryRouter(
    [
      {
        element: <Layout />,
        children: [
          { path: '/', element: <div>dashboard</div> },
          { path: '/logs', element: <div>logs</div> },
        ],
      },
    ],
    { initialEntries: [path] },
  )
  return render(<RouterProvider router={router} />)
}

afterEach(() => {
  document.cookie = 'sidebar_state=; max-age=0'
})

describe('响应式抽屉（T134 ①）', () => {
  it('≥1024px：右侧 Sheet（Radix Dialog 底座），Escape 关闭', async () => {
    const user = userEvent.setup()
    state.wide = true
    const onClose = vi.fn()
    render(
      <Drawer open onClose={onClose} title="日志详情">
        <div>内容</div>
      </Drawer>,
    )
    const dialog = screen.getByRole('dialog')
    expect(dialog.getAttribute('data-slot')).toBe('sheet-content')
    expect(dialog.getAttribute('data-side')).toBe('right')
    expect(screen.getByText('日志详情')).toBeTruthy()
    await user.keyboard('{Escape}')
    expect(onClose).toHaveBeenCalledTimes(1)
  })

  it('<1024px：vaul 底部抽屉，可拖拽区域存在，Escape 关闭', async () => {
    const user = userEvent.setup()
    state.wide = false
    const onClose = vi.fn()
    render(
      <Drawer open onClose={onClose} title="日志详情">
        <div>内容</div>
      </Drawer>,
    )
    const dialog = screen.getByRole('dialog')
    expect(dialog.getAttribute('data-vaul-drawer-direction')).toBe('bottom')
    expect(dialog.getAttribute('aria-modal')).toBe('true')
    await waitFor(() => expect(dialog.contains(document.activeElement)).toBe(true))
    await user.keyboard('{Escape}')
    expect(onClose).toHaveBeenCalledTimes(1)
  })
})

describe('侧栏折叠（T134 ③）', () => {
  it('≥1200px 默认展开，点折叠按钮变图标态并写入 cookie，再点展开', async () => {
    const user = userEvent.setup()
    mockMatchMedia({ '(min-width: 1200px)': true })
    renderAt('/logs')
    const sidebar = document.querySelector('[data-slot="sidebar"][data-state]')!
    expect(sidebar.getAttribute('data-state')).toBe('expanded')
    const trigger = () =>
      screen.getAllByRole('button', { name: t('sidebar.toggle') }).find((el) => el.getAttribute('data-sidebar') === 'trigger')!
    await user.click(trigger())
    expect(sidebar.getAttribute('data-state')).toBe('collapsed')
    expect(sidebar.getAttribute('data-collapsible')).toBe('icon')
    expect(document.cookie).toContain('sidebar_state=false')
    await user.click(trigger())
    expect(sidebar.getAttribute('data-state')).toBe('expanded')
    expect(document.cookie).toContain('sidebar_state=true')
  })

  it('<1200px 默认图标态，与原响应式规则一致', () => {
    mockMatchMedia({})
    renderAt('/logs')
    expect(document.querySelector('[data-slot="sidebar"][data-state]')!.getAttribute('data-state')).toBe('collapsed')
  })
})

describe('调试台 Markdown（T134 ②）', () => {
  it('assistant 轮次渲染 Markdown 与代码块（含复制按钮），有消息级复制，上游请求体用只读代码编辑器展示', async () => {
    const user = userEvent.setup()
    state.runPlayground.mockImplementation(async () => ({
      text: '## 标题\n\n正文 **加粗**\n\n```ts\nconst answer = 42\n```\n',
      meta: {
        protocol: 'chat',
        model: 'm',
        status: 200,
        channel_id: 1,
        channel_name: 'c',
        upstream_model: 'm',
        first_token_ms: 20,
        total_ms: 300,
        usage: { prompt_tokens: 1, completion_tokens: 2, total_tokens: 3, cached_tokens: 0, reasoning_tokens: 0, usage_seen: true },
        cost_micros: 0,
        cost: 0,
        cost_status: 'unpriced',
        retry_trace: [],
        error_type: '',
        error_message: '',
        upstream_request: {
          method: 'POST',
          url: 'http://up.test/v1/chat/completions',
          body: '{"model":"m","messages":[{"role":"user","content":"hi"}]}',
          truncated: false,
        },
      },
      streamError: '',
    }))
    const router = createMemoryRouter([{ path: '/', element: <Playground /> }], { initialEntries: ['/'] })
    render(
      <QueryClientProvider client={new QueryClient()}>
        <RouterProvider router={router} />
      </QueryClientProvider>,
    )
    await user.clear(screen.getByLabelText(t('playground.user')))
    await user.paste('你好')
    await user.click(screen.getByRole('button', { name: t('common.send') }))
    expect(await screen.findByRole('heading', { level: 2, name: '标题' })).toBeTruthy()
    expect(await screen.findByText('加粗')).toBeTruthy()
    const code = await screen.findByText('const answer = 42')
    expect(code.closest('code')).not.toBeNull()
    expect(document.querySelector('[data-streamdown="code-block-copy-button"]')).toBeTruthy()
    expect(screen.getByRole('button', { name: t('common.copy') })).toBeTruthy()
    // 上游请求体折叠在「查看发往上游的请求」里：展开后是 CodeMirror 只读视图，带 JSON 高亮
    await user.click(await screen.findByRole('button', { name: /查看发往上游的请求/ }))
    const editor = (await screen.findByRole('textbox', { name: t('playground.upstreamRequest') })) as HTMLElement
    expect(editor.closest('.eg-code-editor')).not.toBeNull()
    expect(editor.getAttribute('contenteditable')).toBe('false')
    expect(editor.textContent).toContain('"messages"')
    expect(editor.querySelector('span[class*="ͼ"]')).not.toBeNull()
  })
})

describe('KPI 数字（T134 ④）', () => {
  it('概览的纯数字指标用 number-flow 渲染', async () => {
    render(
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter>
          <Dashboard />
        </MemoryRouter>
      </QueryClientProvider>,
    )
    await waitFor(() => expect(document.querySelectorAll('number-flow-react').length).toBeGreaterThan(0))
  })
})
