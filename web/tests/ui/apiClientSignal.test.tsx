import { afterEach, describe, expect, it, vi } from 'vitest'
import { renderHook, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { api } from '../../src/api/client'
import { useChannels, useLogs, useUsageReport } from '../../src/api/hooks'
import { queryClientDefaults } from '../../src/api/queryPolicy'

const response = (body: unknown, status = 200) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

afterEach(() => vi.unstubAllGlobals())

describe('api request cancellation (T217)', () => {
  it('disables focus and reconnect refetches globally without disabling manual polls', () => {
    expect(queryClientDefaults?.refetchOnWindowFocus).toBe(false)
    expect(queryClientDefaults?.refetchOnReconnect).toBe(false)
    expect(queryClientDefaults?.retry).toBe(1)
  })

  it('passes a query signal through to fetch', async () => {
    const fetchMock = vi.fn((_url: string, init?: RequestInit) => {
      expect(init?.signal).toBeInstanceOf(AbortSignal)
      return response({ ok: true, data: { items: [], total: 0 } })
    })
    vi.stubGlobal('fetch', fetchMock)

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>
    const { result } = renderHook(() => useLogs({ model: 'first', page: 1, page_size: 20 }), { wrapper })
    await waitFor(() => expect(result.current.data).toBeTruthy())

    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(fetchMock.mock.calls[0][0]).toContain('/admin/api/logs?model=first&page=1&page_size=20')
  })

  it('cancels a superseded filter query before its stale response can win', async () => {
    const calls: Array<{ url: string; signal?: AbortSignal; reject: (error: unknown) => void }> = []
    vi.stubGlobal(
      'fetch',
      vi.fn((url: string, init?: RequestInit) => {
        return new Promise<Response>((_resolve, reject) => {
          const rejectAbort = () => reject(new DOMException('aborted', 'AbortError'))
          if (init?.signal?.aborted) rejectAbort()
          init?.signal?.addEventListener('abort', rejectAbort)
          calls.push({ url, signal: init?.signal ?? undefined, reject })
        })
      }),
    )

    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>
    const { result, rerender } = renderHook(({ model }) => useLogs({ model, page: 1, page_size: 20 }), {
      wrapper,
      initialProps: { model: 'first' },
    })
    await waitFor(() => expect(calls).toHaveLength(1))

    rerender({ model: 'second' })
    await waitFor(() => expect(calls).toHaveLength(2))
    expect(calls[0].signal?.aborted).toBe(true)
    expect(calls[1].signal?.aborted).toBe(false)
    expect(result.current.data).toBeUndefined()
  })

  it('does not turn an aborted request into an API error', async () => {
    const controller = new AbortController()
    vi.stubGlobal(
      'fetch',
      vi.fn((_url: string, init?: RequestInit) => {
        return new Promise<Response>((_resolve, reject) => {
          const rejectAbort = () => reject(new DOMException('aborted', 'AbortError'))
          if (init?.signal?.aborted) rejectAbort()
          init?.signal?.addEventListener('abort', rejectAbort)
        })
      }),
    )
    const pending = api('/admin/api/logs', { signal: controller.signal })
    controller.abort()
    await expect(pending).rejects.toMatchObject({ name: 'AbortError' })
  })

  it('uses query-specific stale windows for configuration, reports and live data', async () => {
    const fetchMock = vi.fn((url: string) => {
      if (url.includes('/admin/api/channels')) return response({ ok: true, data: { items: [] } })
      if (url.includes('/admin/api/usage/report')) {
        return response({ ok: true, data: { totals: {}, buckets: [], channels: [], models: [] } })
      }
      return response({ ok: true, data: { items: [], total: 0 } })
    })
    vi.stubGlobal('fetch', fetchMock)
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    let channelsData = false
    let logsData = false
    let usageData = false
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>

    renderHook(
      () => {
        channelsData = useChannels().data !== undefined
        logsData = useLogs({ page: 1, page_size: 20 }).data !== undefined
        usageData = useUsageReport({ start: '2026-01-01', end: '2026-01-02' }).data !== undefined
      },
      { wrapper },
    )
    await waitFor(() => expect(channelsData && logsData && usageData).toBe(true))

    const channels = client.getQueryCache().findAll({ queryKey: ['channels'] })[0]
    const logs = client.getQueryCache().findAll({ queryKey: ['logs'] })[0]
    const usage = client.getQueryCache().findAll({ queryKey: ['usage-report'] })[0]
    expect(channels?.isStale()).toBe(false)
    expect(logs?.isStale()).toBe(true)
    expect(usage?.isStale()).toBe(false)
  })
})
