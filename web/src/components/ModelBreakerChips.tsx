import type { ChannelModelBreaker } from '../api/types'
import { StatusBadge } from './ui'
import { breakerStateLabel, formatRemainingSeconds } from '../lib/format'
import { t, tf } from '../lib/i18n'

/** 渠道详情里的模型熔断状态芯片；全部正常时仍展示，便于确认熔断器已就绪。 */
export default function ModelBreakerChips({ breakers }: { breakers: ChannelModelBreaker[] }) {
  if (breakers.length === 0) return null
  return (
    <div className="mb-4">
      <div className="mb-2 text-xs font-medium text-muted-foreground">{t('channels.breakers.title')}</div>
      <div className="flex flex-wrap gap-2">
        {breakers.map((b) => (
          <div key={b.model} className="flex items-center gap-2 rounded-lg border border-line-soft px-2.5 py-1.5 text-xs">
            <span className="font-medium">{b.model}</span>
            <StatusBadge tone={breakerTone(b.state)}>{breakerStateLabel(b.state)}</StatusBadge>
            {b.state === 'open' && b.remaining_sec > 0 && (
              <span className="text-warning-text">{formatRemainingSeconds(b.remaining_sec)}</span>
            )}
            {b.consecutive_fails > 0 && b.state !== 'open' && (
              <span className="text-subtle">{tf('channels.breakers.fails', { n: b.consecutive_fails })}</span>
            )}
          </div>
        ))}
      </div>
    </div>
  )
}

function breakerTone(state: string): 'success' | 'warning' | 'danger' {
  if (state === 'open') return 'danger'
  if (state === 'half_open') return 'warning'
  return 'success'
}
