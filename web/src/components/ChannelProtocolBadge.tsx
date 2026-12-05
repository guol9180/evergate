import type { ChannelProtocol } from '../api/types'
import { PROTOCOL_LABELS } from '../lib/channelPresets'
import { t } from '../lib/i18n'
import { Badge } from './ui'

/**
 * 渠道协议徽标：别名绑定行用它说明「这条绑定对哪种协议的客户端可达」——
 * Codex / Responses 客户端优先走 Responses 渠道的绑定，Chat 渠道的绑定只作回退。
 * 历史多协议渠道（protocol 为空）标 legacy；渠道已删除时由调用方显示悬空徽标。
 */
export function ChannelProtocolBadge({
  protocol,
  legacy,
  className,
}: {
  protocol: ChannelProtocol | undefined
  legacy?: boolean
  className?: string
}) {
  if (!protocol) {
    return legacy ? (
      <Badge tone="neutral" compact className={className}>
        {t('channels.legacy.badge')}
      </Badge>
    ) : null
  }
  return (
    <Badge tone="neutral" compact className={className}>
      {t(PROTOCOL_LABELS[protocol])}
    </Badge>
  )
}
