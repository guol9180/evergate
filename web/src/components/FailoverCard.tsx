import { Link } from 'react-router-dom'
import { Badge, Card } from './ui'
import type { LogStats } from '../api/types'
import { kindText, kindTone } from '../lib/format'
import { t, tf } from '../lib/i18n'

const LOGS_HREF = '/logs?range=today&switched=1'

/**
 * 概览「故障切换（今天）」卡：切换次数 / 切换成功率 / 模型降级 + 上游错误类型 Top 5，
 * 全部下钻到请求日志的「今天 + 仅看发生过切换」（与 stats 同一 SQL 口径）。无切换请求时成功率显示「—」。
 */
export function FailoverCard({ stats }: { stats: LogStats | undefined }) {
  const items = [
    { key: 'switched', label: t('dashboard.failover.switched'), value: stats ? String(stats.switched) : '—' },
    {
      key: 'rate',
      label: t('dashboard.failover.successRate'),
      value:
        stats && stats.switch_success_rate !== null
          ? tf('dashboard.failover.percent', { value: stats.switch_success_rate.toFixed(1) })
          : '—',
    },
    { key: 'fallbacks', label: t('dashboard.failover.fallbacks'), value: stats ? String(stats.model_fallbacks) : '—' },
  ]
  return (
    <Card flush>
      <div className="eg-card-fluid flex items-center justify-between border-b border-line-soft">
        <div>
          <h3 className="text-sm font-semibold text-foreground">{t('dashboard.failover.title')}</h3>
          <p className="text-xs text-muted-foreground">{t('dashboard.failover.desc')}</p>
        </div>
        <Link to={LOGS_HREF} className="text-xs text-brand-text hover:underline">
          {t('dashboard.failover.viewLogs')}
        </Link>
      </div>
      <div className="grid grid-cols-3 gap-px bg-line">
        {items.map((item) => (
          <Link
            key={item.key}
            to={LOGS_HREF}
            className="block bg-surface-soft px-4 py-3 outline-none focus-visible:ring-2 focus-visible:ring-brand"
          >
            <div className="text-xs text-muted-foreground">{item.label}</div>
            <div className="mt-1 text-xl font-bold tabular-nums text-foreground">{item.value}</div>
          </Link>
        ))}
      </div>
      <div className="eg-card-fluid">
        <div className="mb-2 text-xs font-medium text-foreground-soft">{t('dashboard.failover.errorTypes')}</div>
        {stats && stats.error_types.length > 0 ? (
          <ul className="space-y-1.5">
            {stats.error_types.map((row) => (
              <li key={row.error_type} className="flex items-center justify-between gap-2 text-sm">
                <Badge tone={kindTone(row.error_type)} compact>
                  {kindText(row.error_type)}
                </Badge>
                <span className="tabular-nums text-muted-foreground">{row.count}</span>
              </li>
            ))}
          </ul>
        ) : (
          <p className="text-xs text-subtle">{t('dashboard.failover.empty')}</p>
        )}
      </div>
    </Card>
  )
}
