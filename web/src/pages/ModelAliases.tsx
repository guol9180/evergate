import { useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { Controller, useForm } from 'react-hook-form'
import { z } from 'zod'
import { GitMerge, Pencil, Play, Plus, Trash2 } from 'lucide-react'
import {
  useChannels,
  useDeleteModelAlias,
  useModelAliases,
  useSaveModelAlias,
  useTestModelAlias,
} from '../api/hooks'
import type { ModelAlias, ModelAliasBinding } from '../api/types'
import {
  Alert,
  Button,
  Card,
  ConfirmDialog,
  Dialog,
  Empty,
  Field,
  IconButton,
  Input,
  LoadError,
  PageHeader,
  Select,
  SettingRow,
  StatusBadge,
} from '../components/ui'
import { DataTable, type DataTableColumn } from '../components/ui-ext'
import { notify } from '../components/Toaster'
import { usePageTitle } from '../lib/usePageTitle'
import { t, tf } from '../lib/i18n'
import { errorMessage } from '../lib/errors'
import { useUnsavedGuard } from '../lib/useUnsavedGuard'

/** 模型别名页（T158）：左栏别名列表，右栏选中别名的绑定表格与逐绑定连通性测试。 */
export default function ModelAliases() {
  usePageTitle(t('page.aliases.title'))
  const aliases = useModelAliases()
  const del = useDeleteModelAlias()
  const [selected, setSelected] = useState<string | null>(null)
  const [editing, setEditing] = useState<ModelAlias | 'new' | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<ModelAlias | null>(null)

  const items = aliases.data?.items ?? []
  const current = items.find((item) => item.name === selected) ?? items[0]

  const remove = (alias: ModelAlias) =>
    del.mutate(alias.id, {
      onSuccess: () => {
        notify.success(tf('aliases.deleted', { name: alias.name }))
        if (selected === alias.name) setSelected(null)
      },
    })

  return (
    <div className="space-y-4">
      <PageHeader
        title={t('page.aliases.title')}
        description={t('page.aliases.desc')}
        actions={
          <Button size="sm" onClick={() => setEditing('new')}>
            <Plus size={14} /> {t('aliases.add')}
          </Button>
        }
      />
      {aliases.isPending ? (
        <Card className="flex justify-center">
          <span className="text-xs text-subtle">{t('common.loading')}</span>
        </Card>
      ) : aliases.isError ? (
        <LoadError error={aliases.error} onRetry={() => aliases.refetch()} />
      ) : items.length === 0 ? (
        <Card>
          <Empty
            icon={<GitMerge size={20} />}
            title={t('aliases.emptyTitle')}
            hint={t('aliases.emptyHint')}
          />
        </Card>
      ) : (
        <div className="eg-grid eg-grid-auto-wide">
          <Card flush className="overflow-hidden">
            <ul className="max-h-[32rem] overflow-auto">
              {items.map((alias) => (
                <li key={alias.id}>
                  <button
                    type="button"
                    onClick={() => setSelected(alias.name)}
                    className={`flex w-full items-center justify-between gap-2 px-3 py-2 text-left text-sm hover:bg-surface-soft ${
                      current?.id === alias.id ? 'bg-surface-soft font-medium' : ''
                    }`}
                  >
                    <span className="truncate font-mono text-xs">{alias.name}</span>
                    {!alias.enabled && <StatusBadge tone="neutral">{t('aliases.disabled')}</StatusBadge>}
                  </button>
                </li>
              ))}
            </ul>
          </Card>
          {current && (
            <AliasDetail
              key={current.id}
              alias={current}
              onEdit={() => setEditing(current)}
              onDelete={() => setDeleteTarget(current)}
            />
          )}
        </div>
      )}
      {editing && <AliasDialog alias={editing === 'new' ? null : editing} onClose={() => setEditing(null)} />}
      <ConfirmDialog
        open={deleteTarget != null}
        title={t('aliases.delete.title')}
        danger
        confirmText={t('aliases.delete.title')}
        loading={del.isPending}
        message={tf('aliases.delete.message', { name: deleteTarget?.name ?? '' })}
        onConfirm={() => deleteTarget && remove(deleteTarget)}
        onCancel={() => setDeleteTarget(null)}
      />
    </div>
  )
}

function AliasDetail({
  alias,
  onEdit,
  onDelete,
}: {
  alias: ModelAlias
  onEdit: () => void
  onDelete: () => void
}) {
  const test = useTestModelAlias()
  const results = test.data?.items ?? []
  const resultFor = (binding: ModelAliasBinding) =>
    results.find((item) => item.channel_id === binding.channel_id && item.upstream_model === binding.upstream_model)
  const columns: DataTableColumn<ModelAliasBinding>[] = [
    {
      id: 'channel',
      header: t('aliases.binding.channel'),
      cell: (row) =>
        row.channel_name ? (
          <span>{row.channel_name}</span>
        ) : (
          <StatusBadge tone="danger">{t('aliases.binding.dangling')}</StatusBadge>
        ),
    },
    {
      id: 'upstream',
      header: t('aliases.binding.upstream'),
      cell: (row) => <code className="font-mono text-xs">{row.upstream_model}</code>,
    },
    { id: 'priority', header: t('aliases.binding.priority'), cell: (row) => row.priority, className: 'text-right' },
    { id: 'weight', header: t('aliases.binding.weight'), cell: (row) => row.weight, className: 'text-right' },
    {
      id: 'status',
      header: t('aliases.binding.status'),
      cell: (row) => {
        const result = resultFor(row)
        if (!result) return <span className="text-subtle">—</span>
        if (result.ok) return <StatusBadge tone="success">{tf('aliases.binding.ok', { ms: result.latency_ms })}</StatusBadge>
        return (
          <span className="flex flex-wrap items-center gap-1">
            <StatusBadge tone="danger">{t('aliases.binding.failed')}</StatusBadge>
            {result.error && <span className="text-xs text-subtle">{result.error}</span>}
          </span>
        )
      },
    },
  ]
  return (
    <Card>
      <div className="eg-control-row mb-4 flex flex-wrap items-start justify-between">
        <div className="min-w-0">
          <h2 className="truncate font-mono text-sm font-semibold">{alias.name}</h2>
          <p className="mt-1 text-xs text-muted-foreground">
            {alias.enabled ? t('aliases.enabled') : t('aliases.disabled')}
            {' · '}
            {tf('aliases.bindingCount', { n: alias.bindings.length })}
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Button size="sm" variant="outline" loading={test.isPending} onClick={() => test.mutate(alias.id)}>
            <Play size={13} /> {t('aliases.test')}
          </Button>
          <IconButton onClick={onEdit} label={t('common.edit')}>
            <Pencil size={14} aria-hidden="true" />
          </IconButton>
          <IconButton danger onClick={onDelete} label={t('aliases.delete.title')}>
            <Trash2 size={14} aria-hidden="true" />
          </IconButton>
        </div>
      </div>
      {test.isError && (
        <Alert tone="danger" className="mb-3">
          {errorMessage(test.error)}
        </Alert>
      )}
      <DataTable columns={columns} rows={alias.bindings} rowKey={(row) => `${row.channel_id}:${row.upstream_model}`} minWidth={560} />
      <p className="mt-3 text-xs text-subtle">{t('aliases.binding.testHint')}</p>
    </Card>
  )
}

const bindingSchema = z.object({
  channel_id: z.number({ message: t('aliases.form.bindingRequired') }),
  upstream_model: z.string().trim().min(1, t('aliases.form.upstreamRequired')),
  priority: z.number(),
  weight: z.number(),
})
const schema = z.object({
  name: z
    .string()
    .trim()
    .min(1, t('aliases.form.nameRequired'))
    .max(100, t('aliases.form.nameInvalid'))
    .refine((value) => !/[\s:]/.test(value), t('aliases.form.nameInvalid')),
  enabled: z.boolean(),
  bindings: z.array(bindingSchema).min(1, t('aliases.form.atLeastOne')),
})
type FormValues = z.infer<typeof schema>

function AliasDialog({ alias, onClose }: { alias: ModelAlias | null; onClose: () => void }) {
  const save = useSaveModelAlias()
  const channels = useChannels()
  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      name: alias?.name ?? '',
      enabled: alias?.enabled ?? true,
      bindings: alias?.bindings.map((b) => ({
        channel_id: b.channel_id,
        upstream_model: b.upstream_model,
        priority: b.priority,
        weight: b.weight,
      })) ?? [{ channel_id: 0, upstream_model: '', priority: 0, weight: 1 }],
    },
  })
  const { register, handleSubmit, formState, control, watch, setValue } = form
  const bindings = watch('bindings')
  const guard = useUnsavedGuard(formState.isDirty)
  const close = guard.guard(onClose)
  const channelItems = channels.data?.items ?? []

  const submit = handleSubmit(
    (values) =>
      save.mutate(
        { id: alias?.id, ...values },
        {
          onSuccess: () => {
            notify.success(t('aliases.saved'))
            onClose()
          },
        },
      ),
    () => undefined,
  )
  const updateBinding = (index: number, patch: Partial<FormValues['bindings'][number]>) =>
    setValue(`bindings.${index}` as const, { ...bindings[index], ...patch }, { shouldDirty: true })

  return (
    <Dialog
      open
      onClose={close}
      title={alias ? t('aliases.edit.title') : t('aliases.add')}
      wide
      footer={
        <div className="flex justify-end gap-2">
          <Button type="button" variant="outline" onClick={close}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form="alias-form" loading={save.isPending}>
            {t('common.save')}
          </Button>
        </div>
      }
    >
      {save.isError && (
        <Alert tone="danger" className="mb-3">
          {errorMessage(save.error)}
        </Alert>
      )}
      <form id="alias-form" onSubmit={submit} className="space-y-[var(--eg-control-gap)]" noValidate>
        <Field label={t('aliases.form.name')} error={formState.errors.name?.message}>
          <Input {...register('name')} placeholder="gpt-4o" className="font-mono" />
        </Field>
        <SettingRow
          title={t('aliases.form.enabled')}
          description={t('aliases.form.enabledHint')}
          checked={watch('enabled')}
          onChange={(enabled) => setValue('enabled', enabled, { shouldDirty: true })}
          label={t('aliases.form.enabled')}
        />
        <div className="space-y-2">
          <div className="text-sm font-medium text-foreground-soft">{t('aliases.form.bindings')}</div>
          <div className="space-y-2">
            {bindings.map((binding, index) => (
              <div key={index} className="eg-grid eg-grid-auto-wide items-start">
                <Controller
                  control={control}
                  name={`bindings.${index}.channel_id`}
                  render={({ field }) => (
                    <Field label={t('aliases.binding.channel')}>
                      <Select
                        value={binding.channel_id ? String(binding.channel_id) : ''}
                        onValueChange={(value) => field.onChange(Number(value))}
                        placeholder={t('aliases.form.selectChannel')}
                        options={channelItems.filter((ch) => ch.enabled).map((ch) => ({ value: String(ch.id), label: ch.name }))}
                        className="w-full"
                      />
                    </Field>
                  )}
                />
                <Field label={t('aliases.binding.upstream')}>
                  <Input
                    value={binding.upstream_model}
                    onChange={(e) => updateBinding(index, { upstream_model: e.target.value })}
                    placeholder="vendor-a/gpt-4o"
                    className="font-mono text-xs"
                  />
                </Field>
                <Field label={t('aliases.binding.priority')}>
                  <Input
                    type="number"
                    value={binding.priority}
                    onChange={(e) => updateBinding(index, { priority: Number(e.target.value) })}
                    className="w-24"
                  />
                </Field>
                <Field label={t('aliases.binding.weight')}>
                  <Input
                    type="number"
                    value={binding.weight}
                    onChange={(e) => updateBinding(index, { weight: Number(e.target.value) })}
                    className="w-24"
                  />
                </Field>
                <IconButton
                  danger
                  disabled={bindings.length <= 1}
                  onClick={() => setValue('bindings', bindings.filter((_, i) => i !== index), { shouldDirty: true })}
                  label={t('aliases.form.removeBinding')}
                >
                  <Trash2 size={14} aria-hidden="true" />
                </IconButton>
              </div>
            ))}
          </div>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            onClick={() =>
              setValue('bindings', [...bindings, { channel_id: 0, upstream_model: '', priority: 0, weight: 1 }], {
                shouldDirty: true,
              })
            }
          >
            <Plus size={13} /> {t('aliases.form.addBinding')}
          </Button>
        </div>
      </form>
    </Dialog>
  )
}
