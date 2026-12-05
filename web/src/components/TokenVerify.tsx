import { useState } from 'react'
import { Alert, Button, Spinner } from './ui'
import { ApiError } from '../api/client'
import type { VerifyProtocol } from '../lib/clipboard'
import { errorMessage } from '../lib/errors'
import { t, tf } from '../lib/i18n'
import { verifyHintKey, verifyToken, type VerifyOutcome } from '../lib/tokenVerify'

function fmtTokens(value: number | null): string {
  return value === null ? '—' : String(value)
}

/** 创建成功弹窗里的「验证此令牌」：按所选客户端的协议走真实下游入口，回显状态 / 耗时 / 命中模型 / usage。 */
export function TokenVerify({ apiKey, baseURL, protocol }: { apiKey: string; baseURL: string; protocol: VerifyProtocol }) {
  const [running, setRunning] = useState(false)
  const [outcome, setOutcome] = useState<VerifyOutcome | null>(null)

  const run = async () => {
    setRunning(true)
    try {
      setOutcome(await verifyToken(protocol, apiKey, baseURL))
    } finally {
      setRunning(false)
    }
  }

  return (
    <div className="space-y-2 rounded-lg border border-line bg-surface-soft p-3">
      <div className="flex items-center justify-between gap-2">
        <div>
          <div className="text-xs font-medium text-foreground-soft">{t('tokens.verify.title')}</div>
          <div className="text-xs text-subtle">{t('tokens.verify.desc')}</div>
        </div>
        <Button size="sm" onClick={run} disabled={running}>
          {running ? <Spinner className="size-3.5" /> : null}
          {running ? t('tokens.verify.running') : t('tokens.verify.button')}
        </Button>
      </div>
      {outcome?.ok && (
        <Alert tone="info">
          <div className="font-medium">{t('tokens.verify.success')}</div>
          <div className="mt-1 font-mono text-[11px] leading-5 text-foreground-soft">
            {t('tokens.verify.model')}: {outcome.model}
            <br />
            {t('tokens.verify.status')}: {outcome.status} · {tf('tokens.verify.elapsed', { ms: outcome.elapsedMs })}
            <br />
            {t('tokens.verify.usage')}: {fmtTokens(outcome.usage.prompt)} + {fmtTokens(outcome.usage.completion)} ={' '}
            {fmtTokens(outcome.usage.total)}
          </div>
        </Alert>
      )}
      {outcome && !outcome.ok && (
        <Alert tone="danger">
          <div className="font-medium">{t('tokens.verify.failed')}</div>
          <div className="mt-1 break-words text-xs">
            {outcome.code === 'network' || outcome.code === 'no_models'
              ? t(verifyHintKey(outcome.code, outcome.status) ?? 'tokens.verify.failed')
              : errorMessage(new ApiError(outcome.message || `HTTP ${outcome.status}`, outcome.status ?? 500, outcome.code ?? undefined))}
          </div>
          {outcome.status !== null && (
            <div className="mt-1 font-mono text-[11px] text-foreground-soft">
              {t('tokens.verify.status')}: {outcome.status} · {tf('tokens.verify.elapsed', { ms: outcome.elapsedMs })}
            </div>
          )}
          {outcome.code !== 'network' && outcome.code !== 'no_models' && (
            <div className="mt-1 text-xs text-muted-foreground">
              {t(verifyHintKey(outcome.code, outcome.status) ?? 'tokens.verify.hint.generic')}
            </div>
          )}
        </Alert>
      )}
    </div>
  )
}
