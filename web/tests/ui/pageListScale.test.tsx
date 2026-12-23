import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { NuqsAdapter } from 'nuqs/adapters/react-router'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, describe, expect, it, vi } from 'vitest'
import Logs from '../../src/pages/Logs'
import Channels from '../../src/pages/Channels'
import Tokens from '../../src/pages/Tokens'
import ModelAliases from '../../src/pages/ModelAliases'
import { t } from '../../src/lib/i18n'

const state = vi.hoisted(() => ({
  rows: [] as unknown[],
  kind: 'logs',
  logTotal: 0,
}))

const channel = (id: number) => ({
  id,
  name: `channel-${id}`,
  type: 'openai-compatible',
  protocol: 'chat',
  preset_id: '',
  base_url: 'https://example.com/v1',
  priority: 0,
  weight: 1,
  models: ['model'],
  model_mapping: null,
  enabled: true,
  status: 'active',
  available_key_count: 0,
  key_count: 0,
  supports_responses: false,
  supports_anthropic: false,
  supports_gemini: false,
})

const token = (id: number) => ({
  id,
  name: `token-${id}`,
  enabled: true,
  status: 'active',
  quota: 0,
  used_quota: 0,
  remaining_quota: -1,
  expired_at: null,
  allowed_models: [],
  allowed_ips: [],
  disable_fallback: false,
  rpm_limit: 0,
  concurrency_limit: 0,
  created_at: '2026-01-01T00:00:00Z',
})

const alias = (id: number) => ({
  id,
  name: `alias-${id}`,
  enabled: true,
  bindings: [],
})

const log = (id: number) => ({
  id,
  created_at: '2026-01-01T00:00:00Z',
  token_id: 1,
  token_name: 'token',
  source: 'api',
  channel_id: 1,
  channel_name: 'channel',
  key_id: 1,
  model: 'model',
  upstream_model: 'model',
  stream: false,
  status_code: 200,
  error_type: '',
  error_message: '',
  retry_trace: null,
  first_token_ms: 1,
  total_ms: 1,
  prompt_tokens: 1,
  completion_tokens: 1,
  total_tokens: 2,
  ip: '127.0.0.1',
  user_agent: 'scale-audit',
})

vi.mock('../../src/api/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/api/hooks')>()
  return {
    ...actual,
    useLogs: () => ({
      data: { items: state.kind === 'logs' ? state.rows.slice(0, 20) : [], total: state.kind === 'logs' ? state.logTotal : 0 },
      isPending: false,
      isFetching: false,
      refetch: vi.fn(),
    }),
    useLogModels: () => ({ data: { items: [] }, isPending: false }),
    useChannels: () => ({
      data: { items: state.kind === 'channels' ? state.rows : [] },
      isPending: false,
      isError: false,
      error: null,
      refetch: vi.fn(),
    }),
    useTokens: () => ({
      data: { items: state.kind === 'tokens' ? state.rows : [] },
      isPending: false,
      isError: false,
      error: null,
      refetch: vi.fn(),
    }),
    useModelAliases: () => ({ data: { items: state.kind === 'aliases' ? state.rows : [] }, isPending: false, isError: false, error: null }),
    useChannel: () => ({ data: undefined, isPending: false }),
    useModelCatalog: () => ({ data: { items: [] }, isPending: false, isError: false, error: null }),
    useCreateToken: () => ({ mutate: vi.fn(), isPending: false, isError: false, data: undefined }),
    useUpdateToken: () => ({ mutate: vi.fn(), isPending: false, isError: false }),
    useDeleteToken: () => ({ mutate: vi.fn(), isPending: false }),
    useDeleteChannel: () => ({ mutate: vi.fn(), isPending: false }),
    useDeleteKey: () => ({ mutate: vi.fn(), isPending: false }),
    useReorderChannels: () => ({ mutate: vi.fn() }),
    useToggleChannel: () => ({ mutate: vi.fn() }),
    useTestChannel: () => ({ mutate: vi.fn() }),
    useSyncChannelCatalog: () => ({ mutate: vi.fn() }),
    useBatchAddKeys: () => ({ mutate: vi.fn(), isPending: false, isError: false, error: null }),
    usePreviewChannelModels: () => ({ mutate: vi.fn(), isPending: false, isError: false, error: null }),
    useSaveChannel: () => ({ mutate: vi.fn(), isPending: false, isError: false, error: null }),
    useSaveModelAlias: () => ({ mutate: vi.fn(), isPending: false, isError: false, error: null }),
    useDeleteModelAlias: () => ({ mutate: vi.fn(), isPending: false }),
    useTestModelAlias: () => ({ mutate: vi.fn(), isPending: false }),
  }
})

function renderPage(page: React.ReactElement) {
  return render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter>
        <NuqsAdapter>{page}</NuqsAdapter>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

afterEach(() => {
  state.rows = []
  state.kind = 'logs'
  state.logTotal = 0
})

describe('T217 page list scale', () => {
  it.each([100, 1000])('renders %i channels without dropping rows', (count) => {
    state.kind = 'channels'
    state.rows = Array.from({ length: count }, (_, i) => channel(i + 1))
    const { unmount } = renderPage(<Channels />)
    expect(screen.getAllByRole('row')).toHaveLength(count + 1)
    unmount()
  })

  it.each([100, 1000])('renders %i tokens without dropping rows', (count) => {
    state.kind = 'tokens'
    state.rows = Array.from({ length: count }, (_, i) => token(i + 1))
    const { unmount } = renderPage(<Tokens />)
    expect(screen.getAllByRole('row')).toHaveLength(count + 1)
    unmount()
  })

  it.each([100, 1000, 10000])('renders %i aliases without dropping list entries', (count) => {
    state.kind = 'aliases'
    state.rows = Array.from({ length: count }, (_, i) => alias(i + 1))
    const { unmount } = renderPage(<ModelAliases />)
    expect(screen.getAllByText(/^alias-\d+$/)).toHaveLength(count + 1)
    unmount()
  })

  it.each([100, 1000, 10000])('keeps server-paginated Logs to one page when the server reports %i rows', (total) => {
    state.kind = 'logs'
    state.logTotal = total
    state.rows = Array.from({ length: total }, (_, i) => log(i + 1))
    const { unmount } = renderPage(<Logs />)
    expect(screen.getAllByRole('row')).toHaveLength(21)
    expect(screen.getByRole('navigation', { name: t('pagination.label') }).textContent).toContain(total.toLocaleString('zh-CN'))
    unmount()
  })
})
