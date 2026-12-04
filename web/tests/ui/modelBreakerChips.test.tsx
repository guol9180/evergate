import { render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import ModelBreakerChips from '../../src/components/ModelBreakerChips'
import { setLocale, t } from '../../src/lib/i18n'
import type { ChannelModelBreaker } from '../../src/api/types'

function breaker(overrides: Partial<ChannelModelBreaker>): ChannelModelBreaker {
  return {
    model: 'm',
    upstream_model: 'm',
    state: 'active',
    consecutive_fails: 0,
    level: 0,
    open_until: null,
    remaining_sec: 0,
    ...overrides,
  }
}

describe('ModelBreakerChips', () => {
  beforeEach(() => setLocale('zh-CN'))

  it('展示每个模型的熔断状态、冷却剩余与连续失败数', () => {
    render(
      <ModelBreakerChips
        breakers={[
          breaker({ model: 'gpt-4o' }),
          breaker({ model: 'claude', state: 'open', remaining_sec: 90 }),
          breaker({ model: 'gemini', state: 'half_open', consecutive_fails: 2 }),
        ]}
      />,
    )
    expect(screen.getByText('gpt-4o')).toBeTruthy()
    expect(screen.getByText('claude')).toBeTruthy()
    expect(screen.getByText(t('breakerState.open'))).toBeTruthy()
    expect(screen.getByText('1m30s')).toBeTruthy()
    expect(screen.getByText(t('breakerState.half_open'))).toBeTruthy()
    expect(screen.getByText('连续失败 2')).toBeTruthy()
  })

  it('没有模型时渲染为空', () => {
    const { container } = render(<ModelBreakerChips breakers={[]} />)
    expect(container.innerHTML).toBe('')
  })
})
