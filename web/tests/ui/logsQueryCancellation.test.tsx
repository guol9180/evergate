import userEvent from '@testing-library/user-event'
import { render, screen, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { NuqsAdapter } from 'nuqs/adapters/react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import Logs from '../../src/pages/Logs'

type Pending = { url: string; signal?: AbortSignal; resolve: (response: Response) => void }

const response = (model: string) =>
  new Response(
    JSON.stringify({
      ok: true,
      data: {
        items: [
          { id: model.length, model },
          { id: 99, model },
        ],
        total: 2,
      },
    }),
    {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    },
  )

function renderLogs(client: QueryClient) {
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={['/logs']}>
        <NuqsAdapter>
          <Logs />
        </NuqsAdapter>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

afterEach(() => {
  vi.unstubAllGlobals()
  window.history.replaceState(null, '', '/')
})

describe('Logs page query cancellation (T217)', () => {
  it('keeps the new filter result when the cancelled old request resolves later', async () => {
    const user = userEvent.setup()
    const pending: Pending[] = []
    vi.stubGlobal(
      'fetch',
      vi.fn((url: string, init?: RequestInit) => {
        if (!url.includes('/admin/api/logs?')) {
          return Promise.resolve(
            new Response(JSON.stringify({ ok: true, data: { items: [] } }), {
              status: 200,
              headers: { 'Content-Type': 'application/json' },
            }),
          )
        }
        return new Promise<Response>((resolve) => {
          const entry = { url, signal: init?.signal ?? undefined, resolve }
          pending.push(entry)
        })
      }),
    )
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    renderLogs(client)
    await waitFor(() => expect(pending.length).toBeGreaterThan(0))

    const status = screen.getByRole('combobox', { name: '状态码' })
    status.focus()
    await user.keyboard('{ArrowDown}')
    ;(await screen.findByRole('option', { name: '失败（4xx / 5xx）' })).focus()
    await user.keyboard('{Enter}')
    await waitFor(() => expect(pending.some((entry) => entry.url.includes('status=error'))).toBe(true))
    const cancelled = pending.find((entry) => !entry.url.includes('status=error'))
    expect(cancelled?.signal?.aborted).toBe(true)

    const current = pending.find((entry) => entry.url.includes('status=error'))
    current?.resolve(response('fresh-response'))
    await waitFor(() => expect(screen.getAllByText('fresh-response').length).toBeGreaterThan(0))
    // The cancellation signal already fired; a late transport/polyfill result must not overwrite the new query.
    cancelled?.resolve(response('stale-response'))
    await waitFor(() => expect(screen.getAllByText('fresh-response').length).toBeGreaterThan(0))
    expect(screen.queryByText('stale-response')).toBeNull()
  })
})
