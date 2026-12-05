import userEvent from '@testing-library/user-event'
import { render, screen, within } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import ModelAliases from '../../src/pages/ModelAliases'
import { t } from '../../src/lib/i18n'

vi.mock('../../src/api/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../src/api/hooks')>()
  return {
    ...actual,
    useModelAliases: () => ({
      data: {
        items: [
          {
            id: 1,
            name: 'flash',
            enabled: true,
            bindings: [
              { channel_id: 6, channel_name: 'goat-chat', upstream_model: 'deepseek-flash', priority: 1, weight: 1 },
              { channel_id: 2, channel_name: 'deepseek-main', upstream_model: 'deepseek-flash', priority: 2, weight: 2 },
            ],
          },
        ],
      },
      isPending: false,
      isError: false,
      error: null,
      refetch: vi.fn(),
    }),
    useChannels: () => ({
      data: {
        items: [
          { id: 6, name: 'goat-chat', protocol: 'chat', enabled: true, models: ['deepseek-flash'], model_mapping: {} },
          { id: 2, name: 'deepseek-main', protocol: 'responses', enabled: true, models: ['deepseek-flash'], model_mapping: {} },
        ],
      },
      isPending: false,
    }),
    useTestModelAlias: () => ({ data: undefined, isPending: false, isError: false, mutate: vi.fn() }),
    useDeleteModelAlias: () => ({ mutate: vi.fn(), isPending: false }),
    useSaveModelAlias: () => ({ mutate: vi.fn(), isPending: false }),
  }
})

describe('别名绑定协议徽标与原生优先提示（T195）', () => {
  it('explains protocol filtering on the page and shows each binding channel protocol', async () => {
    const user = userEvent.setup()
    render(
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter>
          <ModelAliases />
        </MemoryRouter>
      </QueryClientProvider>,
    )
    expect(screen.getByText(t('aliases.protocolHint'))).toBeTruthy()
    const chatRow = screen.getByText('goat-chat').closest('tr')
    expect(chatRow).not.toBeNull()
    expect(within(chatRow as HTMLElement).getByText(t('channels.protocol.chat'))).toBeTruthy()
    const responsesRow = screen.getByText('deepseek-main').closest('tr')
    expect(responsesRow).not.toBeNull()
    expect(within(responsesRow as HTMLElement).getByText(t('channels.protocol.responses'))).toBeTruthy()

    // 弹窗里选了渠道的绑定行也显示协议徽标
    await user.click(screen.getAllByRole('button', { name: t('common.edit') })[0])
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getAllByText(t('channels.protocol.responses')).length).toBeGreaterThan(0)
  })
})
