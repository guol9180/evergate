import { act, render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { getLocale, setLocale, t, useLocale } from '../../src/lib/i18n'

function Probe() {
  const locale = useLocale()
  return (
    <p data-testid="locale">
      {locale}:{t('nav.channels')}
    </p>
  )
}

describe('界面语言（T136）', () => {
  it('<html lang> 与订阅 useLocale 的组件在切换时同步更新', async () => {
    setLocale('zh-CN')
    render(<Probe />)
    expect(screen.getByTestId('locale').textContent).toBe('zh-CN:渠道管理')
    expect(document.documentElement.lang).toBe('zh-CN')
    await act(async () => {
      setLocale('en')
    })
    expect(screen.getByTestId('locale').textContent).toBe('en:Channels')
    expect(document.documentElement.lang).toBe('en')
    expect(getLocale()).toBe('en')
    setLocale('zh-CN')
  })
})
