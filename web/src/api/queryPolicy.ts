import type { QueryClientConfig } from '@tanstack/react-query'

/**
 * 管理台查询策略：限制后台行为，不改变显式刷新与 mutation 后的 invalidate。
 * 实时数据通过显式 refetchInterval 驱动，避免窗口聚焦 / 网络重连与轮询叠加。
 */
export const queryPolicy = {
  staleTime: {
    session: 60_000,
    settings: 60_000,
    catalog: 30_000,
    stats: 30_000,
    report: 60_000,
    live: 0,
  },
  backgroundRefetch: {
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  },
} as const

export const queryClientDefaults: NonNullable<QueryClientConfig['defaultOptions']>['queries'] = {
  retry: 1,
  ...queryPolicy.backgroundRefetch,
}
