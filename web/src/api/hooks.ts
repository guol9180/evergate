import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError, jsonBody } from './client'
import { withBasePath } from '../lib/runtime'
import { queryPolicy } from './queryPolicy'
import type {
  AdminInfo,
  AlertRecord,
  AlertsPayload,
  AlertSetting,
  AuditLog,
  BackupsPayload,
  ChannelCatalogDiff,
  Channel,
  ChannelDetail,
  ChannelProtocol,
  ChannelTimeouts,
  ConfigImportResult,
  LogModelFacet,
  LogStats,
  LogsPage,
  ModelCatalogItem,
  ModelFallback,
  ModelAlias,
  ModelAliasBinding,
  ModelAliasBindingTest,
  ModelPreview,
  ProxySettings,
  ProxyTestResult,
  SetupStatus,
  SystemSettings,
  SystemSettingsResponse,
  SystemSettingsValues,
  TestAllItem,
  TestResult,
  Token,
  UpdateJob,
  UpdateProgress,
  UpdateStatus,
  UsageReport,
} from './types'

// ---------- 会话 ----------
export function useMe() {
  return useQuery({
    queryKey: ['me'],
    queryFn: ({ signal }) => api<AdminInfo>('/admin/api/auth/me', { signal }),
    retry: false,
    staleTime: queryPolicy.staleTime.session,
  })
}

export function useLogin() {
  return useMutation({
    mutationFn: (data: { username: string; password: string }) => api<AdminInfo>('/admin/api/auth/login', jsonBody(data)),
    // 登录页在表单顶部内联展示错误，不走全局 Toast
    meta: { silentError: true },
  })
}

/** 首启设置状态：登录页与 /setup 用它决定跳转方向。 */
export function useSetupStatus(enabled = true) {
  return useQuery({
    queryKey: ['setup-status'],
    queryFn: ({ signal }) => api<SetupStatus>('/admin/api/auth/setup-status', { signal }),
    retry: false,
    staleTime: 0,
    enabled,
  })
}

export function useSetupAdmin() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (data: { username: string; password: string }) =>
      api<{ username: string; setup: boolean }>('/admin/api/auth/setup', jsonBody(data)),
    // 首启页在表单顶部内联展示错误
    meta: { silentError: true },
    // 设置成功后立刻更新状态缓存，否则登录页会读到旧的 setup_required=true 再跳回 /setup
    onSuccess: () => qc.setQueryData<SetupStatus>(['setup-status'], { setup_required: false }),
  })
}

export function useLogout() {
  return useMutation({ mutationFn: () => api<{ logout: boolean }>('/admin/api/auth/logout', { method: 'POST' }) })
}

export function useUpdateStatus(enabled = true) {
  return useQuery({
    queryKey: ['system-update'],
    queryFn: ({ signal }) => api<UpdateStatus>('/admin/api/system/update', { signal }),
    enabled,
    retry: false,
    staleTime: 5 * 60_000,
    refetchInterval: 30 * 60_000,
  })
}

export function useUpdateProgress(enabled: boolean) {
  return useQuery({
    queryKey: ['system-update-progress'],
    queryFn: ({ signal }) => api<UpdateProgress>('/admin/api/system/update/progress', { signal }),
    enabled,
    retry: false,
    staleTime: 0,
    refetchInterval: enabled ? 900 : false,
  })
}

export function useApplyUpdate() {
  return useMutation({
    mutationFn: (data: { version?: string; source?: string }) =>
      api<UpdateJob>('/admin/api/system/update/apply', {
        method: 'POST',
        body: JSON.stringify(data),
      }),
    // UpdateDialog 在弹窗内用 Alert 展示失败阶段与原因
    meta: { silentError: true },
  })
}

export function useCancelUpdate() {
  return useMutation({
    mutationFn: () => api<{ cancelled: boolean }>('/admin/api/system/update/cancel', { method: 'POST' }),
  })
}

// ---------- 系统设置 ----------
export function useAlerts() {
  return useQuery({
    queryKey: ['alerts'],
    queryFn: ({ signal }) => api<AlertsPayload>('/admin/api/alerts', { signal }),
    staleTime: queryPolicy.staleTime.settings,
  })
}

// ---------- 整库备份 ----------
export function useBackups() {
  return useQuery({
    queryKey: ['backups'],
    queryFn: ({ signal }) => api<BackupsPayload>('/admin/api/backups', { signal }),
  })
}

export function useCreateBackup() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api<{ name: string }>('/admin/api/backups', { method: 'POST' }),
    // BackupCard 用卡片内 Alert 展示失败
    meta: { silentError: true },
    onSuccess: () => qc.invalidateQueries({ queryKey: ['backups'] }),
  })
}

export function useDeleteBackup() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (name: string) => api<{ deleted: boolean }>(`/admin/api/backups/${encodeURIComponent(name)}`, { method: 'DELETE' }),
    meta: { silentError: true },
    onSuccess: () => qc.invalidateQueries({ queryKey: ['backups'] }),
  })
}

export function useRestoreBackup() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (file: File) => {
      const form = new FormData()
      form.append('file', file)
      return api<{ restart_required: boolean; safety_backup: string }>('/admin/api/backups/restore', { method: 'POST', body: form })
    },
    meta: { silentError: true },
    onSuccess: () => qc.invalidateQueries({ queryKey: ['backups'] }),
  })
}

export function useSaveAlerts() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (data: { enabled: boolean; preset: string; url: string; events: string[] }) =>
      api<{ setting: AlertSetting }>('/admin/api/alerts', { method: 'PUT', body: JSON.stringify(data) }),
    // AlertCard 在操作按钮上方内联展示保存与测试失败
    meta: { silentError: true },
    onSuccess: () => qc.invalidateQueries({ queryKey: ['alerts'] }),
  })
}

/** 测试发送：带当前草稿配置时按草稿发（不保存，记录标注 draft）；不带则用已保存配置。 */
export function useTestAlert() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (draft?: { enabled: boolean; preset: string; url: string; events: string[] }) =>
      api<{ record: AlertRecord }>('/admin/api/alerts/test', {
        method: 'POST',
        body: draft ? JSON.stringify(draft) : undefined,
      }),
    meta: { silentError: true },
    // 只刷新记录：草稿由 AlertCard 自己持有，回填只发生在首次加载与保存成功
    onSuccess: () => qc.invalidateQueries({ queryKey: ['alerts'] }),
  })
}

export function useSystemSettings() {
  return useQuery({
    queryKey: ['system-settings'],
    queryFn: ({ signal }) => api<SystemSettingsResponse>('/admin/api/system/settings', { signal }),
    staleTime: queryPolicy.staleTime.settings,
  })
}

export function useUpdateSystemSettings() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (data: SystemSettingsValues) =>
      api<{ settings: SystemSettings }>('/admin/api/system/settings', { method: 'PUT', body: JSON.stringify(data) }),
    onSuccess: (data) => {
      qc.setQueryData<SystemSettingsResponse>(['system-settings'], (current) =>
        current ? { ...current, settings: data.settings } : current,
      )
      // 设置页底部的审计日志与保存结果同页，必须一起刷新，否则要 reload 才能看到"修改系统设置"
      void qc.invalidateQueries({ queryKey: ['audit-logs'] })
    },
  })
}

export function useModelFallbacks() {
  return useQuery({
    queryKey: ['model-fallbacks'],
    queryFn: ({ signal }) => api<{ items: ModelFallback[] }>('/admin/api/model-fallbacks', { signal }),
  })
}

/** 出站代理（T156）：写入后后端立即热生效，无需重启。 */
export interface ProxySettingsInput extends ProxySettings {
  /** 为空表示沿用已保存的密码；新建代理时为空即无密码。 */
  password: string
  keep_password: boolean
  test_url?: string
}

export function useProxySettings() {
  return useQuery({
    queryKey: ['proxy-settings'],
    queryFn: ({ signal }) => api<ProxySettings>('/admin/api/system/proxy', { signal }),
  })
}

export function useUpdateProxySettings() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (data: ProxySettingsInput) => api<ProxySettings>('/admin/api/system/proxy', { method: 'PUT', body: JSON.stringify(data) }),
    onSuccess: (data) => {
      qc.setQueryData(['proxy-settings'], data)
      void qc.invalidateQueries({ queryKey: ['audit-logs'] })
    },
  })
}

export function useTestProxy() {
  return useMutation({
    mutationFn: (data: ProxySettingsInput) =>
      api<ProxyTestResult>('/admin/api/system/proxy/test', { method: 'POST', body: JSON.stringify(data) }),
  })
}

export function useSaveModelFallbacks() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (items: ModelFallback[]) =>
      api<{ items: ModelFallback[] }>('/admin/api/model-fallbacks', {
        method: 'PUT',
        body: JSON.stringify({ items }),
      }),
    onSuccess: (data) => qc.setQueryData<{ items: ModelFallback[] }>(['model-fallbacks'], data),
  })
}

/** 模型别名（T158）：别名增删改后转发层配置快照由后端 invalidateOnWrite 自动失效。 */
export interface ModelAliasInput {
  name: string
  enabled: boolean
  bindings: Array<Pick<ModelAliasBinding, 'channel_id' | 'upstream_model' | 'priority' | 'weight'>>
}

export function useModelAliases() {
  return useQuery({
    queryKey: ['model-aliases'],
    queryFn: ({ signal }) => api<{ items: ModelAlias[] }>('/admin/api/model-aliases', { signal }),
  })
}

export function useSaveModelAlias() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, ...input }: ModelAliasInput & { id?: number }) =>
      api<{ id: number }>(id ? `/admin/api/model-aliases/${id}` : '/admin/api/model-aliases', {
        method: id ? 'PUT' : 'POST',
        body: JSON.stringify(input),
      }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['model-aliases'] }),
  })
}

export function useDeleteModelAlias() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => api<{ deleted: boolean }>(`/admin/api/model-aliases/${id}`, { method: 'DELETE' }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['model-aliases'] }),
  })
}

export function useTestModelAlias() {
  return useMutation({
    mutationFn: (id: number) =>
      api<{ items: ModelAliasBindingTest[] }>(`/admin/api/model-aliases/${id}/test`, { method: 'POST', body: '{}' }),
  })
}

export function useChangePassword() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (data: { old_password: string; new_password: string }) =>
      api<{ changed: boolean }>('/admin/api/auth/password', { method: 'PUT', body: JSON.stringify(data) }),
    meta: { silentError: true },
    onSuccess: () => {
      // 路由守卫读取 ['me'] 缓存；必须同步清除强制改密标记，否则成功后会被旧缓存弹回改密页。
      qc.setQueryData<AdminInfo>(['me'], (current) => (current ? { ...current, must_change_password: false } : current))
    },
  })
}

// ---------- 渠道 ----------
export function useChannels() {
  return useQuery({
    queryKey: ['channels'],
    queryFn: ({ signal }) => api<{ items: Channel[] }>('/admin/api/channels', { signal }),
    staleTime: queryPolicy.staleTime.catalog,
  })
}

export function useChannel(id: number | null) {
  return useQuery({
    queryKey: ['channel', id],
    queryFn: ({ signal }) => api<ChannelDetail>(`/admin/api/channels/${id}`, { signal }),
    enabled: id != null,
  })
}

/** 渠道创建 / 更新载荷：字段与后端 channelReq 对齐，必填项遗漏或字段拼错在编译期报错。 */
export interface ChannelSaveInput {
  id?: number
  name: string
  type: string
  preset_id?: string
  /** 单一原生协议（T170）：必填；supports_* 由服务端据此派生 */
  protocol?: ChannelProtocol
  base_url: string
  priority?: number
  weight?: number
  models?: string[]
  model_mapping?: Record<string, string> | null
  messages_path?: string
  responses_base_url?: string
  messages_base_url?: string
  billing_mode?: 'pay_as_you_go' | 'subscription'
  timeout_config?: ChannelTimeouts
}

/** 渠道拖拽排序：服务端按给定顺序以 10 为步长重写 priority（越小越优先），其他列不动 */
export function useReorderChannels() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: number[]) => api<{ reordered: number }>('/admin/api/channels/reorder', jsonBody({ ids })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['channels'] }),
  })
}

export function useSaveChannel() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (data: ChannelSaveInput) => {
      const { id, ...body } = data
      return id
        ? api<Channel>(`/admin/api/channels/${id}`, { method: 'PUT', body: JSON.stringify(body) })
        : api<Channel>('/admin/api/channels', jsonBody(body))
    },
    // ChannelForm 在弹窗正文顶部内联展示错误
    meta: { silentError: true },
    onSuccess: () => qc.invalidateQueries({ queryKey: ['channels'] }),
  })
}

export function useDeleteChannel() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => api<{ deleted: boolean }>(`/admin/api/channels/${id}`, { method: 'DELETE' }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['channels'] }),
  })
}

export function useToggleChannel() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (data: { id: number; enabled: boolean }) =>
      api<{ enabled: boolean }>(`/admin/api/channels/${data.id}/toggle`, jsonBody({ enabled: data.enabled })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['channels'] }),
  })
}

export function useTestChannel() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => api<TestResult>(`/admin/api/channels/${id}/test`, { method: 'POST' }),
    // 手动探测会写入 last_probe_*，渠道状态由它派生；不刷新列表就会出现"状态正常但测试 ✗"的矛盾
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['channels'] }),
  })
}

/** 立即拉取一次上游模型目录并返回差异；服务端只更新提示，不改写渠道模型列表。 */
export function useSyncChannelCatalog() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => api<{ catalog_diff: ChannelCatalogDiff }>(`/admin/api/channels/${id}/catalog/sync`, { method: 'POST' }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['channels'] }),
  })
}

export function usePreviewChannelModels() {
  return useMutation({
    mutationFn: (id: number) => api<ModelPreview>(`/admin/api/channels/${id}/models/preview`, { method: 'POST' }),
    // ChannelForm 在「获取上游模型」按钮下方内联展示失败
    meta: { silentError: true },
  })
}

export function useModelCatalog() {
  return useQuery({
    queryKey: ['model-catalog'],
    queryFn: ({ signal }) => api<{ items: ModelCatalogItem[] }>('/admin/api/model-catalog', { signal }),
    staleTime: queryPolicy.staleTime.catalog,
  })
}

// ---------- 凭据 ----------
/** silentError：ChannelForm 内联展示导入失败时为 true；KeysPanel 只靠全局 Toast。 */
export function useBatchAddKeys({ silentError = false }: { silentError?: boolean } = {}) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (data: { channelId: number; keys: string }) =>
      api<{ added: number; duplicates?: number; invalid?: number }>(
        `/admin/api/channels/${data.channelId}/keys`,
        jsonBody({ keys: data.keys }),
      ),
    meta: silentError ? { silentError: true } : undefined,
    onSuccess: (_d, vars) => {
      qc.invalidateQueries({ queryKey: ['channels'] })
      qc.invalidateQueries({ queryKey: ['channel', vars.channelId] })
    },
  })
}

export interface KeyUpdateInput {
  id: number
  enabled?: boolean
  weight?: number
  rpm_limit?: number
}

export function useUpdateKey() {
  const qc = useQueryClient()
  return useMutation({
    // 整个 patch 原样发送：逐字段挑着发会漏掉后来新增的字段（rpm_limit 曾因此静默无效）
    mutationFn: (data: KeyUpdateInput) => {
      const { id, ...patch } = data
      return api<{ updated: boolean }>(`/admin/api/keys/${id}`, { method: 'PUT', body: JSON.stringify(patch) })
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ['channel'] }),
  })
}

export function useDeleteKey() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (data: { id: number; channelId: number }) => api<{ deleted: boolean }>(`/admin/api/keys/${data.id}`, { method: 'DELETE' }),
    onSuccess: (_d, vars) => {
      qc.invalidateQueries({ queryKey: ['channel', vars.channelId] })
      qc.invalidateQueries({ queryKey: ['channels'] })
    },
  })
}

// ---------- 令牌 ----------
export function useTokens() {
  return useQuery({
    queryKey: ['tokens'],
    queryFn: ({ signal }) => api<{ items: Token[] }>('/admin/api/tokens', { signal }),
  })
}

export function useCreateToken() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (data: TokenGovernanceInput) => api<{ token: Token; key: string }>('/admin/api/tokens', jsonBody(data)),
    // TokenDialog 在表单顶部内联展示错误
    meta: { silentError: true },
    onSuccess: () => qc.invalidateQueries({ queryKey: ['tokens'] }),
  })
}

export interface TokenGovernanceInput {
  name: string
  quota?: number
  expired_at?: string | null
  allowed_models?: string[]
  allowed_ips?: string[]
  disable_fallback?: boolean
  rpm_limit?: number
  concurrency_limit?: number
}

/** 令牌更新载荷：只发出现的字段；enabled 仅更新接口支持，clear_expired_at 为 true 时清空过期时间。 */
export interface TokenUpdateInput extends Partial<Omit<TokenGovernanceInput, 'expired_at'>> {
  id: number
  enabled?: boolean
  expired_at?: string | null
  clear_expired_at?: boolean
}

/** silentError：TokenDialog 内联展示错误时为 true；列表里的启停开关只靠全局 Toast。 */
export function useUpdateToken({ silentError = false }: { silentError?: boolean } = {}) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (data: TokenUpdateInput) => {
      const { id, ...body } = data
      return api<{ updated: boolean }>(`/admin/api/tokens/${id}`, { method: 'PUT', body: JSON.stringify(body) })
    },
    meta: silentError ? { silentError: true } : undefined,
    onSuccess: () => qc.invalidateQueries({ queryKey: ['tokens'] }),
  })
}

export function useDeleteToken() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => api<{ deleted: boolean }>(`/admin/api/tokens/${id}`, { method: 'DELETE' }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['tokens'] }),
  })
}

// ---------- 日志 ----------
export interface LogFilters {
  model?: string
  status?: string
  channel_id?: string
  token_id?: string
  /** '1' = 只看过发生切换（渠道 / key / 模型切换）的请求 */
  switched?: string
  start?: string
  end?: string
  page?: number
  page_size?: number
}

/** 把筛选条件编成 query string；导出与列表共用，保证"导出即所见"。 */
export function buildLogQuery(filters: LogFilters): string {
  const params = new URLSearchParams()
  Object.entries(filters).forEach(([k, v]) => {
    if (v !== undefined && v !== '' && v !== null) params.set(k, String(v))
  })
  return params.toString()
}

/** refetchInterval 只影响轮询，不进 queryKey：开关自动刷新不会让缓存失效。 */
export function useLogs(filters: LogFilters, refetchInterval: number | false = false) {
  return useQuery({
    queryKey: ['logs', filters],
    queryFn: ({ signal }) => api<LogsPage>(`/admin/api/logs?${buildLogQuery(filters)}`, { signal }),
    placeholderData: (prev) => prev,
    staleTime: queryPolicy.staleTime.live,
    refetchInterval,
  })
}

/** 模型候选跟随其他筛选（调用方不传 model），让下拉只列当前范围内真实出现过的模型。 */
export function useLogModels(filters: Omit<LogFilters, 'model' | 'page' | 'page_size'>) {
  return useQuery({
    queryKey: ['log-models', filters],
    queryFn: ({ signal }) => api<{ items: LogModelFacet[] }>(`/admin/api/logs/models?${buildLogQuery(filters)}`, { signal }),
    staleTime: queryPolicy.staleTime.catalog,
    placeholderData: (prev) => prev,
  })
}

/** 全量匹配行聚合（不受分页限制），修复 Dashboard 只看最新 100 条的口径偏差。 */
export function useLogsStats(filters: Omit<LogFilters, 'page' | 'page_size'>) {
  return useQuery({
    queryKey: ['logs-stats', filters],
    queryFn: ({ signal }) => api<{ stats: LogStats }>(`/admin/api/logs/stats?${buildLogQuery(filters)}`, { signal }),
    staleTime: queryPolicy.staleTime.stats,
    placeholderData: (prev) => prev,
  })
}

// ---------- 渠道批量探测 ----------
export function useChannelsTestAll() {
  return useMutation({
    mutationFn: () => api<{ items: TestAllItem[]; timeout_sec: number }>('/admin/api/channels/test-all', { method: 'POST' }),
    // TestAllPanel 用 Alert 内联展示失败
    meta: { silentError: true },
  })
}

// ---------- 审计 ----------
export function useAuditLogs(page: number, pageSize: number, action?: string) {
  const params = new URLSearchParams({ page: String(page), page_size: String(pageSize) })
  if (action) params.set('action', action)
  return useQuery({
    queryKey: ['audit-logs', page, pageSize, action],
    queryFn: ({ signal }) => api<{ items: AuditLog[]; total: number }>(`/admin/api/audit-logs?${params.toString()}`, { signal }),
    staleTime: queryPolicy.staleTime.report,
    placeholderData: (prev) => prev,
  })
}

// ---------- 配置导出 / 导入 ----------
export function useImportConfig() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (payload: unknown) => api<{ result: ConfigImportResult }>('/admin/api/config/import', jsonBody(payload)),
    // ConfigTransferCard 把导入结果（含错误）内联渲染在卡片里
    meta: { silentError: true },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['channels'] })
      qc.invalidateQueries({ queryKey: ['tokens'] })
      qc.invalidateQueries({ queryKey: ['model-fallbacks'] })
      qc.invalidateQueries({ queryKey: ['system-settings'] })
    },
  })
}

/** 带 Cookie 下载管理台生成的文件（CSV / JSON），失败时抛 ApiError 而不是下载一个错误页。 */
export async function downloadAdminFile(path: string, fallbackName: string) {
  const resp = await fetch(withBasePath(path), { credentials: 'same-origin' })
  if (!resp.ok) {
    let message = `HTTP ${resp.status}`
    try {
      const json = await resp.json()
      if (json?.message) message = json.message
    } catch {
      // 非 JSON 错误体，保留 HTTP 状态文案
    }
    throw new ApiError(message, resp.status)
  }
  const blob = await resp.blob()
  const disposition = resp.headers.get('Content-Disposition') || ''
  const match = disposition.match(/filename="?([^";]+)"?/i)
  const name = match?.[1] ?? fallbackName
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}

// ---------- 用量与价格 ----------
export interface UsageFilters {
  start: string
  end: string
  channel_id?: string
  model?: string
  token_id?: string
}

export function useUsageReport(filters: UsageFilters) {
  const params = new URLSearchParams()
  Object.entries(filters).forEach(([key, value]) => {
    if (value !== undefined && value !== '') params.set(key, String(value))
  })
  // 「今天」按用户本地日：服务端用 tz_offset（分钟，东八区 480）换算日期区间
  params.set('tz_offset', String(-new Date().getTimezoneOffset()))
  return useQuery({
    queryKey: ['usage-report', filters],
    queryFn: ({ signal }) => api<UsageReport>(`/admin/api/usage/report?${params.toString()}`, { signal }),
    staleTime: queryPolicy.staleTime.report,
  })
}
