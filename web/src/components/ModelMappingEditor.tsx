import { useEffect, useState } from 'react'
import { Trash2 } from 'lucide-react'
import { Button, FieldError, IconButton, Input, Tooltip } from './ui'
import { CodeEditor, DataTable } from './ui-ext'
import { t, tf } from '../lib/i18n'
import { errorMessage } from '../lib/errors'

type Mapping = Record<string, string>
type Row = { from: string; to: string }

const EMPTY_ROW: Row = { from: '', to: '' }

function toRows(value: Mapping): Row[] {
  return Object.entries(value).map(([from, to]) => ({ from, to }))
}

function mappingFrom(rows: Row[]): Mapping {
  const next: Mapping = {}
  for (const { from, to } of rows) {
    if (from.trim() && to.trim()) next[from.trim()] = to.trim()
  }
  return next
}

/**
 * 模型映射编辑器：默认「对外模型 → 上游模型」两列表格，可切换到 JSON 高级模式。
 * 行状态保存在本地（末行恒为空供新增），否则只填一个字段时受控重建会把输入吞掉；
 * 仅当外部 value 与本地提交结果不一致（预设/重置）时才重新同步。
 */
// shadowed：已被启用别名取代的对外模型名——这些映射只作别名未命中时的兜底，行内标灰提示（T158 验收 7）
export default function ModelMappingEditor({
  value,
  onChange,
  shadowed,
}: {
  value: Mapping
  onChange: (next: Mapping) => void
  shadowed?: ReadonlySet<string>
}) {
  const [mode, setMode] = useState<'table' | 'json'>('table')
  const [rows, setRows] = useState<Row[]>(() => [...toRows(value), EMPTY_ROW])
  const [jsonText, setJsonText] = useState(() => (Object.keys(value).length ? JSON.stringify(value, null, 2) : ''))
  const [jsonError, setJsonError] = useState('')

  useEffect(() => {
    if (JSON.stringify(mappingFrom(rows)) !== JSON.stringify(value)) {
      setRows([...toRows(value), EMPTY_ROW])
    }
  }, [rows, value])

  const commit = (next: Row[]) => {
    const withTail = next.length === 0 || next[next.length - 1].from.trim() || next[next.length - 1].to.trim() ? [...next, EMPTY_ROW] : next
    setRows(withTail)
    onChange(mappingFrom(withTail))
  }

  const updateRow = (index: number, field: keyof Row, text: string) => {
    commit(rows.map((row, i) => (i === index ? { ...row, [field]: text } : row)))
  }

  const removeRow = (index: number) => commit(rows.filter((_, i) => i !== index))

  const switchToJson = () => {
    setJsonText(Object.keys(value).length ? JSON.stringify(value, null, 2) : '')
    setJsonError('')
    setMode('json')
  }

  const applyJson = (text: string) => {
    setJsonText(text)
    if (!text.trim()) {
      setJsonError('')
      onChange({})
      return
    }
    try {
      const parsed: unknown = JSON.parse(text)
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error(t('mapping.jsonInvalid'))
      const next: Mapping = {}
      for (const [k, v] of Object.entries(parsed as Record<string, unknown>)) {
        if (typeof v !== 'string') throw new Error(tf('mapping.valueInvalid', { key: k }))
        next[k] = v
      }
      setJsonError('')
      onChange(next)
    } catch (err) {
      setJsonError(errorMessage(err))
    }
  }

  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between gap-2">
        <span className="text-sm font-medium text-foreground-soft">{t('mapping.title')}</span>
        <Button type="button" size="sm" variant="ghost" onClick={() => (mode === 'table' ? switchToJson() : setMode('table'))}>
          {mode === 'table' ? t('mapping.toJson') : t('mapping.toTable')}
        </Button>
      </div>
      {mode === 'table' ? (
        <>
          <div className="rounded-lg border border-line">
            <DataTable
              columns={[
                {
                  id: 'from',
                  header: t('mapping.publicHeader'),
                  cell: (row, i) => {
                    const isNew = i === rows.length - 1 && !row.from && !row.to
                    const taken = !isNew && shadowed?.has(row.from.trim())
                    return (
                      <div className="space-y-1">
                        <Input
                          aria-label={isNew ? t('mapping.newPublicAria') : tf('mapping.publicAria', { n: i + 1 })}
                          value={row.from}
                          placeholder={isNew ? t('mapping.publicPlaceholder') : ''}
                          onChange={(e) => updateRow(i, 'from', e.target.value)}
                          className={taken ? 'h-8 px-2 opacity-60' : 'h-8 px-2'}
                        />
                        {taken && <p className="px-1 text-[11px] text-subtle">{t('mapping.shadowedByAlias')}</p>}
                      </div>
                    )
                  },
                },
                {
                  id: 'to',
                  header: t('mapping.upstreamHeader'),
                  cell: (row, i) => {
                    const isNew = i === rows.length - 1 && !row.from && !row.to
                    return (
                      <Input
                        aria-label={isNew ? t('mapping.newUpstreamAria') : tf('mapping.upstreamAria', { n: i + 1 })}
                        value={row.to}
                        placeholder={isNew ? t('mapping.upstreamPlaceholder') : ''}
                        onChange={(e) => updateRow(i, 'to', e.target.value)}
                        className="h-8 px-2"
                      />
                    )
                  },
                },
                {
                  id: 'actions',
                  header: '',
                  headerClassName: 'w-12',
                  className: 'text-right',
                  cell: (row, i) =>
                    i === rows.length - 1 && !row.from && !row.to ? (
                      <Tooltip side="top" content={t('mapping.addRowTitle')}>
                        <span className="inline-block whitespace-nowrap text-xs text-subtle">{t('mapping.addRow')}</span>
                      </Tooltip>
                    ) : (
                      <IconButton danger onClick={() => removeRow(i)} label={tf('mapping.deleteRowAria', { n: i + 1 })}>
                        <Trash2 size={13} aria-hidden="true" />
                      </IconButton>
                    ),
                },
              ]}
              rows={rows}
              rowKey={(_row, i) => i}
              minWidth={420}
              className="text-sm"
            />
          </div>
          <p className="text-xs text-subtle">{t('mapping.hint')}</p>
        </>
      ) : (
        <>
          <CodeEditor
            value={jsonText}
            onChange={applyJson}
            minHeight={140}
            maxHeight={280}
            ariaLabel={t('mapping.jsonEditorAria')}
            invalid={!!jsonError}
          />
          {jsonError && <FieldError>{jsonError}</FieldError>}
        </>
      )}
    </div>
  )
}
