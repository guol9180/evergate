import userEvent from '@testing-library/user-event'
import { render, screen, waitFor } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import ModelMappingEditor from '../../src/components/ModelMappingEditor'

describe('ModelMappingEditor', () => {
  it('adds a row when both fields are filled and drops empty rows', async () => {
    const user = userEvent.setup()
    const onChange = vi.fn()
    const view = render(<ModelMappingEditor value={{ gpt4: 'gpt-4o' }} onChange={onChange} />)
    await user.clear(screen.getByLabelText('新增对外模型'))
    await user.paste('claude')
    // 只填一个字段时不提交半成品，但输入不能丢：该行变成"第 2 行"，末尾再追加空行
    expect(onChange).toHaveBeenLastCalledWith({ gpt4: 'gpt-4o' })
    expect((screen.getByLabelText('对外模型 2') as HTMLInputElement).value).toBe('claude')
    await user.clear(screen.getByLabelText('上游模型 2'))
    await user.paste('claude-3')
    expect(onChange).toHaveBeenLastCalledWith({ gpt4: 'gpt-4o', claude: 'claude-3' })
    view.unmount()
  })

  it('removes an existing mapping and toggles to JSON mode with validation', async () => {
    const user = userEvent.setup()
    const onChange = vi.fn()
    render(<ModelMappingEditor value={{ gpt4: 'gpt-4o' }} onChange={onChange} />)
    await user.click(screen.getByRole('button', { name: '删除第 1 行映射' }))
    expect(onChange).toHaveBeenLastCalledWith({})

    await user.click(screen.getByRole('button', { name: '切换 JSON' }))
    // JSON 模式是 CodeMirror（contenteditable）：jsdom 里编辑器的全选快捷键不可靠，直接用 Selection API 选中全文，
    // CodeMirror 会跟随 DOM 选区，再按真实键盘输入替换掉它
    const editor = screen.getByRole('textbox', { name: '模型映射 JSON 编辑器' })
    const selectAll = async () => {
      editor.focus()
      document.getSelection()!.selectAllChildren(editor)
      await waitFor(() => expect(document.getSelection()!.toString()).toBe(editor.textContent))
    }
    await selectAll()
    await user.keyboard('{[}1,2{]}')
    expect(editor.getAttribute('aria-invalid')).toBe('true')
    expect(screen.getByText(/对象/)).toBeTruthy()
    await selectAll()
    await user.keyboard('{{"a":"b"}}')
    expect(screen.queryByText(/对象/)).toBeNull()
    expect(onChange).toHaveBeenLastCalledWith({ a: 'b' })
  })
})
