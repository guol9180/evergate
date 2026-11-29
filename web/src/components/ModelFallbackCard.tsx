import { useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { arrayMove } from '@dnd-kit/sortable'
import { FormProvider, useFieldArray, useForm, useFormContext } from 'react-hook-form'
import { z } from 'zod'
import { GitBranch, Plus, Save, Trash2 } from 'lucide-react'
import { useModelFallbacks, useSaveModelFallbacks } from '../api/hooks'
import type { ModelFallback } from '../api/types'
import { Button, Card, Empty, ErrorText, Field, IconButton, Input, Spinner } from './ui'
import { NumberFormField } from './ui-forms'
import { SortableList } from './ui-ext'
import { notify } from './Toaster'
import { errorMessage } from '../lib/errors'
import { t, tf } from '../lib/i18n'
import { useUnsavedChanges } from '../lib/useUnsavedGuard'

// 降级链是行数组编辑：规则与候选都用 useFieldArray（增删 + key），dnd-kit 只负责把拖拽换算成 move；
// schema 校验每行预算阈值为非负整数（输入框按整数步长夹取）
const schema = z.object({
  rows: z.array(
    z.object({
      model: z.string(),
      budgetThreshold: z
        .number({ message: t('fallback.budgetInvalid') })
        .int(t('fallback.budgetInvalid'))
        .min(0, t('fallback.budgetInvalid')),
      fallbacks: z.array(z.string()),
    }),
  ),
})
type FormValues = z.infer<typeof schema>

export default function ModelFallbackCard() {
  const fallbacks = useModelFallbacks()
  const save = useSaveModelFallbacks()
  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    values: fallbacks.data?.items ? { rows: fallbacks.data.items.map(toForm) } : undefined,
  })
  const { handleSubmit, setFocus, control, formState } = form
  const { fields, append, remove, move } = useFieldArray({ control, name: 'rows' })
  // 空行（源模型与候选都没填）直接丢弃，不发给服务端
  const submit = handleSubmit(
    (values) =>
      save.mutate(
        values.rows.map(toPayload).filter((item) => item.model || item.fallbacks.length),
        { onSuccess: () => notify.success(t('fallback.saved')) },
      ),
    (errors) => {
      const index = Array.isArray(errors.rows) ? errors.rows.findIndex((row) => row != null && 'budgetThreshold' in row) : -1
      if (index >= 0) setFocus(`rows.${index}.budgetThreshold`)
    },
  )
  useUnsavedChanges({
    dirty: formState.isDirty,
    label: t('fallback.title'),
    onSave: submit,
    onDiscard: () => form.reset(),
    saving: save.isPending,
  })

  if (fallbacks.isPending) {
    return (
      <Card className="flex justify-center">
        <Spinner className="h-5 w-5" />
      </Card>
    )
  }
  if (fallbacks.isError) {
    return (
      <Card>
        <h2 className="mb-2 text-sm font-semibold">{t('fallback.title')}</h2>
        <ErrorText>{errorMessage(fallbacks.error) || t('fallback.unavailable')}</ErrorText>
      </Card>
    )
  }

  return (
    <FormProvider {...form}>
      <Card>
        <div className="eg-control-row mb-4 flex flex-wrap items-start justify-between">
          <div>
            <h2 className="flex items-center gap-2 text-sm font-semibold">
              <GitBranch size={15} className="text-brand-text" /> {t('fallback.title')}
            </h2>
            <p className="mt-1 text-xs text-muted-foreground">{t('fallback.desc')}</p>
          </div>
          <Button type="button" size="sm" variant="outline" onClick={() => append({ model: '', budgetThreshold: 0, fallbacks: [] })}>
            <Plus size={14} /> {t('fallback.add')}
          </Button>
        </div>

        {fields.length === 0 ? (
          // 卡片右上角已有「新增链」，空态不再重复放一个同名按钮
          <Empty icon={<GitBranch size={20} />} title={t('fallback.empty')} />
        ) : (
          <SortableList
            ids={fields.map((field) => field.id)}
            onReorder={move}
            handleLabel={t('fallback.ruleHandleAria')}
            hint={t('fallback.reorderHint')}
            renderItem={(_id, index, handle) => (
              <RuleCard key={fields[index]?.id} index={index} handle={handle} onRemove={() => remove(index)} />
            )}
          />
        )}

        <div className="mt-4 border-t border-line-soft pt-4">
          <div className="flex justify-end">
            <Button type="button" onClick={submit} loading={save.isPending}>
              <Save size={15} /> {t('fallback.save')}
            </Button>
          </div>
        </div>
      </Card>
    </FormProvider>
  )
}

/** 一条降级链：拖拽手柄 + 源模型 / 预算 / 删除，下方是可拖拽的候选列表 */
function RuleCard({ index, handle, onRemove }: { index: number; handle: React.ReactNode; onRemove: () => void }) {
  const { register, control, watch, setValue } = useFormContext()
  // 候选是规则行里的嵌套数组：不用嵌套 useFieldArray（它对父级字段数组内的子数组追加不稳定），
  // 直接按路径读写；key 用本地 id 数组保持稳定，拖拽 / 删除只改顺序与数量
  const sourceModel = watch(`rows.${index}.model`)
  const candidates: string[] = watch(`rows.${index}.fallbacks`) ?? []
  const [ids, setIds] = useState<string[]>(() => candidates.map(() => crypto.randomUUID()))
  const candidateIds = candidates.map((_, i) => ids[i] ?? (ids[i] = crypto.randomUUID()))
  const commit = (next: string[], nextIds: string[]) => {
    setIds(nextIds)
    setValue(`rows.${index}.fallbacks`, next, { shouldDirty: true, shouldValidate: true })
  }
  return (
    <div className="rounded-lg border border-line p-3">
      <div className="eg-grid eg-grid-auto-wide items-start">
        <div className="flex items-start gap-1.5">
          {handle}
          <Field label={t('fallback.sourceModel')} className="min-w-0 flex-1">
            <Input {...register(`rows.${index}.model`)} placeholder="gpt-4o" />
          </Field>
        </div>
        <NumberFormField
          control={control}
          name={`rows.${index}.budgetThreshold`}
          label={t('fallback.budget')}
          hint={t('fallback.budgetHint')}
          minValue={0}
          maxValue={Number.MAX_SAFE_INTEGER}
          step={1}
        />
        <div className="flex justify-end md:pt-7">
          <IconButton label={tf('fallback.deleteAria', { name: sourceModel || index + 1 })} danger onClick={onRemove}>
            <Trash2 size={14} />
          </IconButton>
        </div>
      </div>
      <Field label={t('fallback.candidates')} className="mt-3">
        {candidates.length > 0 && (
          <SortableList
            ids={candidateIds}
            onReorder={(from, to) => commit(arrayMove(candidates, from, to), arrayMove(candidateIds, from, to))}
            handleLabel={t('fallback.candidateHandleAria')}
            hint={t('fallback.reorderHint')}
            className="mb-2"
            renderItem={(_id, candidateIndex, candidateHandle) => (
              <div className="flex items-center gap-1.5">
                {candidateHandle}
                <Input
                  {...register(`rows.${index}.fallbacks.${candidateIndex}`)}
                  placeholder="gpt-4o-mini"
                  aria-label={tf('fallback.candidateAria', { n: candidateIndex + 1 })}
                  className="h-8"
                />
                <IconButton
                  danger
                  label={tf('fallback.removeCandidateAria', { n: candidateIndex + 1 })}
                  onClick={() =>
                    commit(
                      candidates.filter((_, i) => i !== candidateIndex),
                      candidateIds.filter((_, i) => i !== candidateIndex),
                    )
                  }
                >
                  <Trash2 size={13} />
                </IconButton>
              </div>
            )}
          />
        )}
        <Button
          type="button"
          size="sm"
          variant="ghost"
          className="h-7 px-2 text-xs text-muted-foreground"
          onClick={() => commit([...candidates, ''], [...candidateIds, crypto.randomUUID()])}
        >
          <Plus size={13} /> {t('fallback.addCandidate')}
        </Button>
      </Field>
    </div>
  )
}

function toForm(item: ModelFallback): FormValues['rows'][number] {
  return {
    model: item.model,
    budgetThreshold: item.budget_threshold,
    fallbacks: item.fallbacks ?? [],
  }
}

function toPayload(item: FormValues['rows'][number]): ModelFallback {
  return {
    model: item.model.trim(),
    budget_threshold: item.budgetThreshold,
    fallbacks: item.fallbacks.map((value) => value.trim()).filter(Boolean),
  }
}
