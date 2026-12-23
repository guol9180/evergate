import { useId, useState } from 'react'
import { zodResolver } from '@hookform/resolvers/zod'
import { useForm } from 'react-hook-form'
import { z } from 'zod'
import { RefreshCw } from 'lucide-react'
import { useBatchAddKeys, useChannels, useModelAliases, usePreviewChannelModels, useSaveChannel } from '../api/hooks'
import { Alert, Badge, Button, Dialog, Field, Input, Select, Textarea, Tooltip, UpstreamError } from '../components/ui'
import { NumberFormField } from '../components/ui-forms'
import { notify } from '../components/Toaster'
import ModelPicker from '../components/ModelPicker'
import ModelMappingEditor from '../components/ModelMappingEditor'
import type { Channel, ChannelTimeouts } from '../api/types'
import {
  CHANNEL_VENDORS,
  CUSTOM_CHANNEL_PRESET,
  PROTOCOL_LABELS,
  findChannelPreset,
  findChannelVendor,
  legacyDefaultProfile,
  uniquePresetName,
  vendorOfPreset,
  type BindableProtocol,
  type ChannelPresetProfile,
} from '../lib/channelPresets'
import { keyImportMessage } from '../lib/format'
import { applyModelSelection } from '../lib/modelSelection'
import { t, tf } from '../lib/i18n'
import { describeError, errorCode, errorMessage } from '../lib/errors'
import { useUnsavedGuard } from '../lib/useUnsavedGuard'

export function ChannelForm({ channel, onClose }: { channel: Channel | null; onClose: () => void }) {
  const save = useSaveChannel()
  const preview = usePreviewChannelModels()
  const channels = useChannels()
  // 启用别名优先于渠道同名模型 / mapping：表单里标灰提示哪些映射只作兜底（T158 验收 7）
  const aliases = useModelAliases()
  const shadowedAliases = new Set((aliases.data?.items ?? []).filter((item) => item.enabled).map((item) => item.name))
  const addKeys = useBatchAddKeys({ silentError: true })
  const formID = 'channel-form'
  const modelsId = useId()
  const [showModelPicker, setShowModelPicker] = useState(false)
  // 渠道已创建但内联导入 key 失败时记下 id：保持弹窗可重试，避免再次保存变成重名创建。
  const [createdChannelID, setCreatedChannelID] = useState<number | null>(null)
  // 历史多协议渠道：未绑定单一协议，保存前必须选一个协议（T170 验收 6）
  const legacy = channel != null && !channel.protocol

  // schema 即校验规则与表单值类型；数值字段直接是 number（输入框已夹取到范围），可留空的超时为 null，文本域提交时再拆行
  const boundedInt = (min: number, max: number, message: string) => z.number({ message }).int(message).min(min, message).max(max, message)
  const schema = z
    .object({
      vendorId: z.string(),
      profileId: z.string(),
      protocol: z.enum(['chat', 'responses', 'anthropic', 'gemini'], { message: t('channels.form.protocolRequired') }),
      name: z.string(),
      baseUrl: z
        .string()
        .trim()
        .refine((value) => {
          if (!/^https?:\/\//.test(value)) return false
          try {
            new URL(value)
            return true
          } catch {
            return false
          }
        }, t('channels.form.urlInvalid')),
      keysText: z.string(),
      messagesPath: z
        .string()
        .trim()
        .refine((value) => value === '' || (/^\/[^?#]*$/.test(value) && value.length <= 128), t('channels.form.messagesPathInvalid')),
      responsesBaseUrl: z
        .string()
        .trim()
        .refine((value) => value === '' || /^https?:\/\/[^?#]+$/.test(value), t('channels.form.urlInvalid')),
      messagesBaseUrl: z
        .string()
        .trim()
        .refine((value) => value === '' || /^https?:\/\/[^?#]+$/.test(value), t('channels.form.urlInvalid')),
      priority: boundedInt(-1000, 1000, t('channels.form.intInvalid')),
      weight: boundedInt(1, 10000, t('channels.form.intInvalid')),
      connectSec: boundedInt(1, 300, t('channels.form.timeoutInt')).nullable(),
      firstTokenSec: boundedInt(1, 3600, t('channels.form.timeoutInt')).nullable(),
      overallSec: boundedInt(1, 86400, t('channels.form.timeoutInt')).nullable(),
      models: z.string(),
      mapping: z.record(z.string(), z.string()),
    })
    // 名称只在自定义接入时必填：预设模式新建由预设默认名自动生成（重名追加 -2 / -3）
    .superRefine((values, ctx) => {
      if (values.profileId === CUSTOM_CHANNEL_PRESET && !values.name.trim()) {
        ctx.addIssue({ code: 'custom', path: ['name'], message: t('channels.form.nameRequired') })
      }
    })
  type FormValues = z.infer<typeof schema>

  // 初始 profile：编辑时按 preset_id 命中，否则自定义；历史渠道按旧能力推断一个起点
  const initialProfile = channel ? (findChannelPreset(channel.preset_id) ?? null) : null
  const initialVendor = channel
    ? (vendorOfPreset(channel.preset_id)?.id ?? (initialProfile ? initialProfile.vendor : CUSTOM_CHANNEL_PRESET))
    : CHANNEL_VENDORS[0].id
  const initialProtocol: BindableProtocol = channel?.protocol || legacyDefaultProfile(channel ?? {})?.protocol || 'chat'
  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      vendorId: initialVendor,
      // 新建默认落在第一个供应商的首个 profile；自定义接入保留为显式选项
      profileId: channel ? (initialProfile?.id ?? CUSTOM_CHANNEL_PRESET) : CHANNEL_VENDORS[0].profiles[0].id,
      protocol: initialProtocol,
      name: channel?.name ?? '',
      baseUrl: channel?.base_url ?? '',
      keysText: '',
      messagesPath: channel?.messages_path ?? '',
      responsesBaseUrl: channel?.responses_base_url ?? '',
      messagesBaseUrl: channel?.messages_base_url ?? '',
      priority: channel?.priority ?? 0,
      weight: channel?.weight ?? 1,
      connectSec: channel?.timeout_config?.connect_sec ?? null,
      firstTokenSec: channel?.timeout_config?.first_token_sec ?? null,
      overallSec: channel?.timeout_config?.overall_sec ?? null,
      models: (channel?.models || []).join('\n'),
      mapping: channel?.model_mapping ?? {},
    },
  })
  const { register, handleSubmit, formState, watch, setValue, setFocus, control } = form
  const vendorId = watch('vendorId')
  const profileId = watch('profileId')
  const protocol = watch('protocol')
  const messagesPath = watch('messagesPath')
  const messagesPathHint = messagesPath?.trim() || '/v1/messages'
  const baseUrl = watch('baseUrl')
  const responsesBaseUrl = watch('responsesBaseUrl')
  const messagesBaseUrl = watch('messagesBaseUrl')
  const models = watch('models')
  const keysText = watch('keysText')
  const vendor = findChannelVendor(vendorId)
  const profiles = vendor?.profiles ?? []
  const preset = findChannelPreset(profileId)
  const presetMode = preset != null
  // 有未保存更改时关闭需确认（Esc / 遮罩 / 取消按钮都走这里）
  const guard = useUnsavedGuard(formState.isDirty)
  const close = guard.guard(onClose)

  const applyProfile = (next: ChannelPresetProfile) => {
    // profile 隐含其供应商：供应商下拉与 profile 一起回写，否则下拉停在初始值（T202）
    setValue('vendorId', next.vendor, { shouldDirty: true })
    setValue('profileId', next.id, { shouldDirty: true })
    setValue('protocol', next.protocol, { shouldDirty: true })
    setValue('baseUrl', next.baseUrl, { shouldDirty: true })
    setValue('messagesPath', next.messagesPath ?? '', { shouldDirty: true })
    setValue('responsesBaseUrl', next.responsesBaseUrl ?? '', { shouldDirty: true })
    setValue('messagesBaseUrl', next.messagesBaseUrl ?? '', { shouldDirty: true })
    if (!channel) setValue('name', next.defaultName, { shouldDirty: true })
  }
  const selectVendor = (id: string) => {
    if (id === CUSTOM_CHANNEL_PRESET) {
      // 切到自定义：保留当前地址与协议作为起点，解锁名称 / 协议 / 调度字段
      setValue('vendorId', CUSTOM_CHANNEL_PRESET, { shouldDirty: true })
      setValue('profileId', CUSTOM_CHANNEL_PRESET, { shouldDirty: true })
      return
    }
    const next = findChannelVendor(id)
    if (!next) return
    applyProfile(next.profiles[0])
  }
  const selectProfile = (id: string) => {
    if (id === CUSTOM_CHANNEL_PRESET) {
      // 切换为自定义：保留 profile 已填的地址与协议作为起点，解锁名称 / 协议 / 调度字段；保存时清空 preset_id
      setValue('profileId', CUSTOM_CHANNEL_PRESET, { shouldDirty: true })
      return
    }
    const next = findChannelPreset(id)
    if (next) applyProfile(next)
  }

  const derivedType = protocol === 'anthropic' ? 'anthropic' : protocol === 'gemini' ? 'gemini' : 'openai-compatible'
  const type = presetMode ? preset.type : derivedType

  const importKeys = (channelID: number) => {
    const keys = keysText.trim()
    if (!keys) {
      onClose()
      return
    }
    addKeys.mutate(
      { channelId: channelID, keys },
      {
        onSuccess: (resp) => {
          const result = keyImportMessage(resp)
          notify[result.tone](result.text)
          onClose()
        },
      },
    )
  }

  const onSubmit = handleSubmit(
    (values) => {
      const timeouts: ChannelTimeouts = {}
      if (values.connectSec != null) timeouts.connect_sec = values.connectSec
      if (values.firstTokenSec != null) timeouts.first_token_sec = values.firstTokenSec
      if (values.overallSec != null) timeouts.overall_sec = values.overallSec
      const finalName =
        preset && !channel
          ? uniquePresetName(
              preset.defaultName,
              (channels.data?.items ?? []).map((item) => item.name),
            )
          : values.name
      save.mutate(
        {
          id: channel?.id,
          name: finalName,
          type,
          preset_id: preset ? preset.id : '',
          protocol: values.protocol,
          base_url: values.baseUrl.trim(),
          priority: values.priority,
          weight: values.weight,
          models: splitLines(values.models),
          model_mapping: Object.keys(values.mapping).length ? values.mapping : null,
          messages_path: values.messagesPath,
          responses_base_url: values.responsesBaseUrl,
          messages_base_url: values.messagesBaseUrl,
          ...(Object.keys(timeouts).length ? { timeout_config: timeouts } : {}),
        },
        {
          // 名称冲突定位到名称字段（自定义接入才有该字段）；预设模式名称不可改，仍走顶部提示
          onError: (error) => {
            if (errorCode(error) === 'channel_name_taken' && !presetMode) {
              form.setError('name', { type: 'server', message: errorMessage(error) })
              setFocus('name')
            }
          },
          onSuccess: (saved) => {
            notify.success(t('toast.channel.saved'))
            if (!channel && values.keysText.trim()) {
              setCreatedChannelID(saved.id)
              importKeys(saved.id)
              return
            }
            onClose()
          },
        },
      )
    },
    // 校验失败：焦点落到第一个出错字段
    (errors) => setFocus(Object.keys(errors)[0] as keyof FormValues),
  )

  return (
    <Dialog
      open
      onClose={close}
      title={channel ? t('channels.edit.title') : t('page.channels.create')}
      wide
      footer={
        <div className="flex justify-end gap-2">
          <Button type="button" variant="outline" onClick={close}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form={formID} loading={save.isPending} disabled={createdChannelID != null}>
            {t('common.save')}
          </Button>
        </div>
      }
    >
      <form id={formID} onSubmit={onSubmit} className="space-y-[var(--eg-control-gap)]" noValidate>
        {/* 提交错误放弹窗正文顶部：打开即见，不藏在「保存」按钮上方 */}
        {save.isError && !(errorCode(save.error) === 'channel_name_taken' && !presetMode) ? (
          <Alert tone="danger">{errorMessage(save.error)}</Alert>
        ) : addKeys.isError ? (
          <Alert
            tone="danger"
            action={
              createdChannelID != null ? (
                <Button size="sm" variant="outline" loading={addKeys.isPending} onClick={() => importKeys(createdChannelID)}>
                  {t('channels.form.retryImport')}
                </Button>
              ) : undefined
            }
          >
            {tf('channels.form.keyImportFailed', { message: errorMessage(addKeys.error) })}
          </Alert>
        ) : null}
        {legacy && (
          <Alert tone="warning" title={t('channels.legacy.title')}>
            <div>{t('channels.legacy.desc')}</div>
          </Alert>
        )}
        <div className="space-y-2">
          <Field label={t('channels.form.vendor')} hint={t('channels.form.vendorHint')}>
            <Select
              value={vendorId}
              onValueChange={selectVendor}
              options={[
                { value: CUSTOM_CHANNEL_PRESET, label: t('preset.custom.label') },
                ...CHANNEL_VENDORS.map((v) => ({ value: v.id, label: t(v.labelKey) })),
              ]}
            />
          </Field>
          <Field label={t('channels.form.profile')} hint={t('channels.form.profileHint')}>
            <Select
              value={profileId}
              onValueChange={selectProfile}
              options={[
                { value: CUSTOM_CHANNEL_PRESET, label: t('preset.custom.label') },
                ...(vendor ? profiles.map((p) => ({ value: p.id, label: `${t(PROTOCOL_LABELS[p.protocol])} · ${p.defaultName}` })) : []),
              ]}
            />
          </Field>
          {preset && (
            <Alert tone="neutral">
              <div>{t(preset.descKey)}</div>
              <div className="mt-1 font-mono text-[11px] opacity-80">{preset.baseUrl}</div>
            </Alert>
          )}
        </div>
        {presetMode ? (
          <Alert tone="neutral">
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-muted-foreground">{t('channels.form.protocol')}</span>
              <Badge tone={protocolBadgeTone(preset.protocol)}>{t(PROTOCOL_LABELS[preset.protocol])}</Badge>
            </div>
          </Alert>
        ) : (
          <Field label={t('channels.form.protocol')} hint={legacy ? t('channels.legacy.protocol') : undefined}>
            <Select
              value={protocol}
              onValueChange={(next) => setValue('protocol', next as FormValues['protocol'], { shouldDirty: true })}
              options={(Object.keys(PROTOCOL_LABELS) as BindableProtocol[]).map((p) => ({ value: p, label: t(PROTOCOL_LABELS[p]) }))}
            />
          </Field>
        )}
        {!presetMode && (
          <Field label={t('channels.form.name')} error={formState.errors.name?.message}>
            <Input {...register('name')} placeholder="openai-main" />
          </Field>
        )}
        <Field
          label="Base URL"
          hint={tf('channels.form.baseUrlHint', {
            paths: protocolEndpointHint(protocol, { baseUrl, responsesBaseUrl, messagesBaseUrl, messagesPathHint }),
          })}
          error={formState.errors.baseUrl?.message}
        >
          <Input {...register('baseUrl')} placeholder="https://api.openai.com/v1" />
        </Field>
        {!channel && (
          <Field label={t('channels.form.keys')} hint={t('channels.form.keysHint')}>
            <Textarea rows={3} {...register('keysText')} placeholder={'sk-...\nsk-...'} autoComplete="off" className="font-mono text-xs" />
          </Field>
        )}
        {protocol === 'anthropic' && (
          <Field
            label={t('channels.form.messagesPath')}
            hint={t('channels.form.messagesPathHint')}
            error={formState.errors.messagesPath?.message}
          >
            <Input {...register('messagesPath')} placeholder="/v1/messages" className="font-mono text-xs" />
          </Field>
        )}
        {!presetMode && (
          <div className="eg-grid eg-grid-auto-wide">
            <NumberFormField
              control={control}
              name="priority"
              label={t('channels.form.priority')}
              hint={t('channels.form.priorityHint')}
              minValue={-1000}
              maxValue={1000}
              step={1}
            />
            <NumberFormField
              control={control}
              name="weight"
              label={t('channels.form.weight')}
              hint={t('channels.form.weightHint')}
              minValue={1}
              maxValue={10000}
              step={1}
            />
          </div>
        )}
        {!presetMode && (
          <div className="eg-grid eg-grid-auto-wide">
            <NumberFormField
              control={control}
              name="connectSec"
              label={t('channels.form.connectTimeout')}
              hint={t('channels.form.connectTimeoutHint')}
              minValue={1}
              maxValue={300}
              step={1}
              placeholder={t('common.blankPlaceholder')}
            />
            <NumberFormField
              control={control}
              name="firstTokenSec"
              label={t('channels.form.firstTokenTimeout')}
              hint={t('channels.form.firstTokenTimeoutHint')}
              minValue={1}
              maxValue={3600}
              step={1}
              placeholder={t('common.blankPlaceholder')}
            />
            <NumberFormField
              control={control}
              name="overallSec"
              label={t('channels.form.overallTimeout')}
              hint={t('channels.form.overallTimeoutHint')}
              minValue={1}
              maxValue={86400}
              step={1}
              placeholder={t('common.blankPlaceholder')}
            />
          </div>
        )}
        <div className="space-y-2">
          <div className="flex flex-wrap items-end justify-between gap-2">
            <Tooltip side="bottom" content={t('channels.form.modelsAliasHint')}>
              <label htmlFor={modelsId} className="text-sm font-medium text-foreground-soft">
                {t('channels.form.models')}
              </label>
            </Tooltip>
            <ModelPicker
              open={showModelPicker}
              onOpenChange={(next) => {
                if (next) return
                setShowModelPicker(false)
                preview.reset()
              }}
              trigger={
                <Tooltip
                  side="bottom"
                  content={
                    !channel ? t('channels.form.fetchUnavailable') : channel.key_count === 0 ? t('channels.form.fetchNeedKey') : undefined
                  }
                >
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    loading={preview.isPending}
                    disabled={!channel || channel.key_count === 0}
                    onClick={() => {
                      if (!channel) return
                      setShowModelPicker(false)
                      preview.reset()
                      preview.mutate(channel.id, { onSuccess: () => setShowModelPicker(true) })
                    }}
                  >
                    <RefreshCw size={13} />
                    {t('channels.form.fetch')}
                  </Button>
                </Tooltip>
              }
              title={tf('channels.form.pickerTitle', { name: channel?.name ?? '' })}
              options={(preview.data?.items ?? []).map((item) => ({
                publicModel: item.public_model,
                upstreamModel: item.upstream_model,
              }))}
              initialModels={splitLines(models)}
              protocol={preview.data?.protocol}
              truncated={preview.data?.truncated}
              loading={preview.isPending}
              error={preview.isError ? describeError(preview.error, t('channels.form.fetchFailedTitle')).summary : undefined}
              onApply={(selected, mode) => {
                const next = applyModelSelection(
                  splitLines(models),
                  selected,
                  mode,
                  (preview.data?.items ?? []).map((item) => item.public_model),
                )
                setValue('models', next.join('\n'), { shouldDirty: true })
                setShowModelPicker(false)
                preview.reset()
              }}
            />
          </div>
          <Textarea id={modelsId} rows={4} {...register('models')} placeholder={preset?.modelsPlaceholder ?? 'gpt-4o\ngpt-4o-mini'} />
          <div className="text-xs text-subtle">
            {!channel
              ? t('channels.form.modelsHintNew')
              : channel.key_count === 0
                ? t('channels.form.modelsHintNoKey')
                : t('channels.form.modelsHintPicker')}
          </div>
          {preview.isError && !preview.data && (
            <UpstreamError error={preview.error} title={t('channels.form.fetchFailedTitle')} className="mt-2" />
          )}
        </div>
        {!presetMode && (
          <ModelMappingEditor
            value={watch('mapping')}
            onChange={(next) => setValue('mapping', next, { shouldDirty: true })}
            shadowed={shadowedAliases}
          />
        )}
      </form>
      {guard.dialog}
    </Dialog>
  )
}

// 协议徽标色调：与渠道列表类型列保持一致
export function protocolBadgeTone(protocol: BindableProtocol) {
  switch (protocol) {
    case 'responses':
      return 'info' as const
    case 'anthropic':
      return 'brand' as const
    case 'gemini':
      return 'success' as const
    default:
      return 'neutral' as const
  }
}

// Base URL 提示里列出网关实际拼接的协议端点
function protocolEndpointHint(
  protocol: BindableProtocol,
  urls: { baseUrl: string; responsesBaseUrl: string; messagesBaseUrl: string; messagesPathHint: string },
): string {
  const base = urls.baseUrl.trim() || '{base}'
  switch (protocol) {
    case 'responses':
      return `${urls.responsesBaseUrl.trim() || base}/responses`
    case 'anthropic':
      return `${urls.messagesBaseUrl.trim() || base}${urls.messagesPathHint}`
    case 'gemini':
      return `${base}/v1beta/models/{model}`
    default:
      return `${base}/chat/completions`
  }
}

function splitLines(text: string): string[] {
  return text
    .split(/\r?\n/)
    .map((item) => item.trim())
    .filter(Boolean)
}
