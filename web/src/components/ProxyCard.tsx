import { useEffect, useState } from 'react'
import { Globe2 } from 'lucide-react'
import { useProxySettings, useTestProxy, useUpdateProxySettings, type ProxySettingsInput } from '../api/hooks'
import type { ProxySettings, ProxyTestResult } from '../api/types'
import { Alert, Badge, Button, Card, Field, Input, Select, SettingRow, Spinner } from './ui'
import { notify } from './Toaster'
import { t, tf } from '../lib/i18n'
import { errorMessage } from '../lib/errors'

type FormState = {
  enabled: boolean
  scheme: '' | 'http' | 'https' | 'socks5'
  host: string
  port: string
  username: string
  password: string
  keepPassword: boolean
  bypass: string
}

function toForm(saved: ProxySettings): FormState {
  return {
    enabled: saved.enabled,
    scheme: saved.scheme,
    host: saved.host,
    port: saved.port,
    username: saved.username,
    password: '',
    keepPassword: saved.has_password,
    bypass: saved.bypass,
  }
}

/** 出站代理：所有出站请求（上游、健康探测、模型拉取、更新、告警、遥测）统一经此代理；关闭即直连。 */
export default function ProxyCard() {
  const settings = useProxySettings()
  const save = useUpdateProxySettings()
  const test = useTestProxy()
  const [form, setForm] = useState<FormState | null>(null)
  const [result, setResult] = useState<ProxyTestResult | null>(null)

  useEffect(() => {
    if (settings.data) setForm((current) => current ?? toForm(settings.data))
  }, [settings.data])

  if (settings.isPending) {
    return (
      <Card>
        <Spinner />
      </Card>
    )
  }
  if (settings.isError || !form) {
    return (
      <Card>
        <Alert tone="danger">{errorMessage(settings.error)}</Alert>
      </Card>
    )
  }

  const set = <K extends keyof FormState>(key: K, value: FormState[K]) =>
    setForm((current) => (current ? { ...current, [key]: value } : current))
  const payload = (): ProxySettingsInput => ({
    enabled: form.enabled,
    scheme: form.scheme,
    host: form.host,
    port: form.port,
    username: form.username,
    has_password: form.keepPassword,
    bypass: form.bypass,
    password: form.password,
    keep_password: form.keepPassword,
  })
  const updatedHint = form.keepPassword && form.password === '' ? t('proxy.passwordSaved') : t('proxy.passwordHint')

  return (
    <Card>
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <h2 className="flex items-center gap-2 text-sm font-semibold">
          <Globe2 size={15} className="text-brand-text" /> {t('proxy.title')}
        </h2>
        <Badge tone={form.enabled ? 'success' : 'neutral'}>{form.enabled ? t('proxy.on') : t('proxy.off')}</Badge>
      </div>
      <p className="mb-3 text-xs text-subtle">{t('proxy.desc')}</p>

      <SettingRow
        title={t('proxy.enable')}
        description={t('proxy.enableHint')}
        label={t('proxy.enable')}
        checked={form.enabled}
        onChange={(next) => set('enabled', next)}
      />

      <div className={`mt-3 eg-grid eg-grid-auto-wide ${form.enabled ? '' : 'opacity-50'}`}>
        <Field label={t('proxy.scheme')}>
          <Select
            value={form.scheme}
            disabled={!form.enabled}
            onValueChange={(next) => set('scheme', next as FormState['scheme'])}
            options={[
              { value: 'http', label: 'HTTP' },
              { value: 'https', label: 'HTTPS' },
              { value: 'socks5', label: 'SOCKS5' },
            ]}
          />
        </Field>
        <Field label={t('proxy.host')}>
          <Input value={form.host} disabled={!form.enabled} placeholder="127.0.0.1" onChange={(e) => set('host', e.target.value)} />
        </Field>
        <Field label={t('proxy.port')}>
          <Input value={form.port} disabled={!form.enabled} placeholder="7890" onChange={(e) => set('port', e.target.value)} />
        </Field>
        <Field label={t('proxy.username')} hint={t('proxy.usernameOptional')}>
          <Input value={form.username} disabled={!form.enabled} onChange={(e) => set('username', e.target.value)} />
        </Field>
        <Field label={t('proxy.password')} hint={updatedHint}>
          <Input
            type="password"
            value={form.password}
            disabled={!form.enabled}
            placeholder={form.keepPassword ? t('proxy.passwordSaved') : ''}
            onChange={(e) => set('password', e.target.value)}
          />
        </Field>
        <Field label={t('proxy.bypass')} hint={t('proxy.bypassHint')}>
          <Input
            value={form.bypass}
            disabled={!form.enabled}
            placeholder="localhost, .internal"
            onChange={(e) => set('bypass', e.target.value)}
          />
        </Field>
      </div>

      <div className="mt-3 flex flex-wrap items-center gap-2">
        <Button
          type="button"
          size="sm"
          variant="outline"
          loading={test.isPending}
          disabled={!form.enabled}
          onClick={() => {
            setResult(null)
            test.mutate(payload(), {
              onSuccess: (data) => setResult(data),
            })
          }}
        >
          {t('proxy.test')}
        </Button>
        <Button
          type="button"
          size="sm"
          loading={save.isPending}
          onClick={() => {
            save.mutate(payload(), {
              onSuccess: (data) => {
                setForm(toForm(data))
                notify.success(t('proxy.saved'))
              },
            })
          }}
        >
          {t('common.save')}
        </Button>
      </div>

      {result && (
        <Alert tone={result.ok ? 'success' : 'danger'} className="mt-3">
          {result.ok
            ? tf('proxy.testOk', {
                status: String(result.status ?? ''),
                ms: String(result.elapsed_ms),
                target: result.target,
              })
            : tf('proxy.testFail', { target: result.target, error: result.error ?? '' })}
        </Alert>
      )}
    </Card>
  )
}
