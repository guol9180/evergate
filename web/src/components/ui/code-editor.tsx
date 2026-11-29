import { useMemo } from 'react'
import CodeMirror from '@uiw/react-codemirror'
import { json } from '@codemirror/lang-json'
import { HighlightStyle, syntaxHighlighting } from '@codemirror/language'
import { EditorView } from '@codemirror/view'
import { tags } from '@lezer/highlight'
import { useResolvedTheme } from '../../lib/theme'
import { cn } from '../../lib/utils'

// JSON 配色走项目令牌：键名品牌色、字符串成功色、数字 / 布尔信息色，注释弱化；两种主题都靠 CSS 变量自动切换
const jsonHighlight = HighlightStyle.define([
  { tag: tags.propertyName, color: 'var(--eg-brand-text)' },
  { tag: [tags.string, tags.special(tags.string)], color: 'var(--eg-success-text)' },
  { tag: [tags.number, tags.bool, tags.null], color: 'var(--eg-info-text)' },
  { tag: tags.comment, color: 'var(--eg-subtle)' },
  { tag: tags.punctuation, color: 'var(--eg-muted)' },
  { tag: tags.bracket, color: 'var(--eg-foreground-soft)' },
])

/**
 * 代码 / JSON 编辑器（CodeMirror 6，经 @uiw/react-codemirror）：JSON 语法 + 自动换行，
 * 配色全部映射到项目令牌（见 index.css 的 .eg-code-editor），随明暗主题切换。
 * 只读态用于查看上游请求体这类「要看不要改」的内容。
 */
export function CodeEditor({
  value,
  onChange,
  readOnly = false,
  minHeight = 120,
  maxHeight = 320,
  ariaLabel,
  invalid = false,
  className,
}: {
  value: string
  onChange?: (value: string) => void
  readOnly?: boolean
  minHeight?: number
  maxHeight?: number
  ariaLabel: string
  invalid?: boolean
  className?: string
}) {
  const dark = useResolvedTheme() === 'dark'
  const extensions = useMemo(
    () => [
      json(),
      syntaxHighlighting(jsonHighlight),
      EditorView.lineWrapping,
      EditorView.contentAttributes.of({ 'aria-label': ariaLabel, 'aria-invalid': invalid ? 'true' : 'false' }),
    ],
    [ariaLabel, invalid],
  )
  return (
    <div
      className={cn(
        'eg-code-editor overflow-hidden rounded-lg border border-line-strong bg-surface',
        invalid && 'border-danger-solid',
        className,
      )}
    >
      <CodeMirror
        value={value}
        onChange={onChange}
        theme={dark ? 'dark' : 'light'}
        extensions={extensions}
        editable={!readOnly}
        readOnly={readOnly}
        minHeight={`${minHeight}px`}
        maxHeight={`${maxHeight}px`}
        basicSetup={{
          lineNumbers: true,
          foldGutter: false,
          highlightActiveLine: !readOnly,
          highlightSelectionMatches: !readOnly,
          autocompletion: false,
        }}
      />
    </div>
  )
}
