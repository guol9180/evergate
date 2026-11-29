import userEvent from '@testing-library/user-event'
import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { useUnsavedGuard } from '../../src/lib/useUnsavedGuard'

function Harness({ dirty }: { dirty: boolean }) {
  const guard = useUnsavedGuard(dirty)
  return (
    <>
      <button type="button" onClick={guard.guard(() => screen.getByTestId('closed').setAttribute('data-closed', 'yes'))}>
        关闭
      </button>
      <div data-testid="closed" />
      {guard.dialog}
    </>
  )
}

describe('useUnsavedGuard (T110 ②)', () => {
  it('closes immediately when the form is clean', async () => {
    const user = userEvent.setup()
    render(<Harness dirty={false} />)
    await user.click(screen.getByRole('button', { name: '关闭' }))
    expect(screen.getByTestId('closed').getAttribute('data-closed')).toBe('yes')
    expect(screen.queryByText('放弃未保存的更改？')).toBeNull()
  })

  it('asks before discarding and only closes after confirmation', async () => {
    const user = userEvent.setup()
    const onConfirmSpy = vi.fn()
    render(<Harness dirty />)
    await user.click(screen.getByRole('button', { name: '关闭' }))
    expect(screen.getByText('放弃未保存的更改？')).toBeTruthy()
    expect(screen.getByTestId('closed').getAttribute('data-closed')).toBeNull()
    await user.click(screen.getByRole('button', { name: '取消' }))
    expect(screen.getByTestId('closed').getAttribute('data-closed')).toBeNull()
    await user.click(screen.getByRole('button', { name: '关闭' }))
    await user.click(screen.getByRole('button', { name: '放弃更改' }))
    expect(screen.getByTestId('closed').getAttribute('data-closed')).toBe('yes')
    expect(onConfirmSpy).not.toHaveBeenCalled()
  })
})
