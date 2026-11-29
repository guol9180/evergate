import { Suspense, useEffect, useRef, useState } from 'react'
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import { ExternalLink, LayoutDashboard, Waypoints, KeyRound, ScrollText, Settings, LogOut, BarChart3, FlaskConical, UserRound, Sun, Moon, Monitor, Languages } from 'lucide-react'
import { useLogout, useMe, useUpdateStatus } from '../api/hooks'
import { ApiError } from '../api/client'
// 壳层不碰 barrel（会把整套 Radix 原语带进入口 chunk）：只从 ui/shell 与具体实现文件取
import { Alert, PageSkeleton, Tooltip } from './ui/shell'
import { Button } from './ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuRadioGroup, DropdownMenuRadioItem, DropdownMenuTrigger } from './ui/dropdown-menu'
import { Spinner } from './ui/spinner'
import { ErrorBoundary } from './ErrorBoundary'
import { withBasePath } from '../lib/runtime'
import { loginUrl } from '../lib/session'
import { getTheme, resolvedTheme, setTheme, type Theme } from '../lib/theme'
import { getLocale, setLocale, t, tf, useLocale, type MessageKey } from '../lib/i18n'
import { useMediaQuery } from '../lib/useMediaQuery'
import { errorMessage } from '../lib/errors'
import { UnsavedChangesProvider } from '../lib/useUnsavedGuard'

const nav: { to: string; label: MessageKey; end?: boolean; icon: typeof LayoutDashboard }[] = [
  { to: '/', label: 'nav.dashboard', icon: LayoutDashboard, end: true },
  { to: '/channels', label: 'nav.channels', icon: Waypoints },
  { to: '/tokens', label: 'nav.tokens', icon: KeyRound },
  { to: '/logs', label: 'nav.logs', icon: ScrollText },
  { to: '/playground', label: 'nav.playground', icon: FlaskConical },
  { to: '/usage', label: 'nav.usage', icon: BarChart3 },
  { to: '/settings', label: 'nav.settings', icon: Settings },
]

const themeIcon = (theme: Theme, dark: boolean) => {
  if (theme === 'system') return Monitor
  return dark ? Moon : Sun
}
const themeLabelKey: Record<Theme, MessageKey> = { light: 'theme.light', dark: 'theme.dark', system: 'theme.system' }
const themeOrder: Theme[] = ['light', 'dark', 'system']

export default function Layout() {
  const me = useMe()
  const update = useUpdateStatus(!me.isPending && !me.data?.must_change_password)
  const logout = useLogout()
  const navigate = useNavigate()
  const location = useLocation()
  const [theme, setThemeState] = useState<Theme>(() => getTheme())
  const mainRef = useRef<HTMLElement>(null)
  // 与 index.css 的侧栏断点一致：≥1200px 显示文字标签，此时底部操作行自带文字，不需要 tooltip
  const sidebarExpanded = useMediaQuery('(min-width: 1200px)')
  // 订阅语言：setLocale 后本组件与所有调用 useLocale 的页面一起重渲染
  useLocale()

  // 只有 401（会话失效）才离开页面并带回跳地址；网络抖动 / 5xx 留在原页，顶部横幅提示重试
  const unauthorized = me.error instanceof ApiError && me.error.status === 401
  useEffect(() => {
    if (unauthorized) navigate(loginUrl(`${location.pathname}${location.search}`), { replace: true })
  }, [unauthorized, location.pathname, location.search, navigate])

  useEffect(() => {
    if (me.data?.must_change_password && location.pathname !== '/change-password') {
      navigate('/change-password', { replace: true })
    }
  }, [me.data, location.pathname, navigate])

  // 路由切换时归零 main 滚动位置，避免新页面沿用上一页的偏移（标题被顶出视口）
  useEffect(() => {
    if (mainRef.current) mainRef.current.scrollTop = 0
  }, [location.pathname])

  if (me.isPending) {
    return (
      <div className="eg-page" role="status" aria-label={t('common.loading')}>
        <PageSkeleton />
      </div>
    )
  }

  const dark = resolvedTheme(theme) === 'dark'
  const ThemeIcon = themeIcon(theme, dark)
  const localeEn = getLocale() === 'en'
  const localeName = localeEn ? 'locale.en' : 'locale.zh'
  const otherLocaleName = localeEn ? 'locale.zh' : 'locale.en'
  // 底部操作行两态共用：收起态是 32px 图标按钮，展开态是整行「图标 + 文字 + 当前值」
  const actionRowClass =
    'eg-press eg-nav-link eg-icon-btn eg-sidebar-action-row gap-2.5 text-sm text-muted-foreground hover:bg-surface-soft focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand'

  return (
    <div className="eg-shell flex h-full min-w-0">
      <aside className="eg-sidebar flex shrink-0 flex-col border-r border-line bg-surface/95 backdrop-blur">
        <div className="eg-sidebar-brand flex items-center gap-3 px-3 py-5">
          <div className="eg-sidebar-brand-logo flex shrink-0 items-center">
            <img src={withBasePath('/logo.svg')} alt="" width={20} height={20} className="shrink-0" />
          </div>
          <div className="eg-sidebar-meta min-w-0">
            <div className="text-sm font-bold text-foreground">{t('app.name')}</div>
            <div className="text-[10px] text-subtle">{t('app.tagline')}</div>
          </div>
        </div>
        <nav className="min-h-0 flex-1 space-y-1 overflow-y-auto px-3" aria-label={t('nav.main')}>
          {nav.map((item) => (
            <Tooltip key={item.to} content={sidebarExpanded ? undefined : t(item.label)} side="right">
              <NavLink
                to={item.to}
                end={item.end}
                className={({ isActive }) =>
                  `eg-nav-link flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand ${isActive ? 'bg-brand-subtle font-medium text-brand-text' : 'text-muted-foreground hover:bg-surface-soft'}`
                }
              >
                <item.icon size={16} aria-hidden="true" />
                <span className="eg-sidebar-label">{t(item.label)}</span>
              </NavLink>
            </Tooltip>
          ))}
        </nav>
        <div className="space-y-3 border-t border-line-soft p-3">
          {/* 与导航项同缩进：px-3 + 16px 图标，保证图标中心与文字左缘都和菜单对齐 */}
          <div className="eg-sidebar-meta px-3 text-[11px] leading-4 text-subtle">
            {/* 版本号只在运行概览页头展示，这里不重复；仅在有新版本时给出升级入口 */}
            <div className="flex min-w-0 items-center gap-2.5 text-xs text-muted-foreground">
              <UserRound size={16} aria-hidden="true" className="shrink-0" />
              <span className="truncate">{me.data?.username}</span>
            </div>
            {update.data?.update_available && (
              <a href={update.data.release_url} target="_blank" rel="noreferrer" className="mt-1 flex items-center gap-1 font-medium text-brand-text hover:underline">
                {tf('update.get', { version: String(update.data.latest_version) })} <ExternalLink size={11} aria-hidden="true" />
              </a>
            )}
          </div>
          <div className="eg-sidebar-actions">
            <Tooltip content={sidebarExpanded ? undefined : t('locale.switch')} side="right">
              <button
                type="button"
                onClick={() => setLocale(getLocale() === 'en' ? 'zh-CN' : 'en')}
                aria-label={tf('locale.aria', { current: t(localeName), next: t(otherLocaleName) })}
                className={actionRowClass}
              >
                <Languages size={16} className="shrink-0" aria-hidden="true" />
                <span className="eg-sidebar-label">{t('locale.label')}</span>
                <span className="eg-sidebar-label ml-auto text-subtle">{t(localeName)}</span>
              </button>
            </Tooltip>
            {/* 主题三态用菜单直接选，不再点一次换一个地循环 */}
            <DropdownMenu>
              <Tooltip content={sidebarExpanded ? undefined : tf('theme.title', { current: t(themeLabelKey[theme]) })} side="right">
                <DropdownMenuTrigger asChild>
                  <button type="button" aria-label={tf('theme.title', { current: t(themeLabelKey[theme]) })} className={actionRowClass}>
                    <ThemeIcon size={16} className="shrink-0" aria-hidden="true" />
                    <span className="eg-sidebar-label">{t('nav.theme')}</span>
                    <span className="eg-sidebar-label ml-auto text-subtle">{t(themeLabelKey[theme])}</span>
                  </button>
                </DropdownMenuTrigger>
              </Tooltip>
              <DropdownMenuContent side="right" align="start" sideOffset={8} className="z-[60] min-w-36 border border-line bg-surface shadow-lg">
                <DropdownMenuRadioGroup value={theme} onValueChange={(next) => setThemeState(setTheme(next as Theme))}>
                  {themeOrder.map((item) => (
                    <DropdownMenuRadioItem key={item} value={item} className="text-sm">
                      {t(themeLabelKey[item])}
                    </DropdownMenuRadioItem>
                  ))}
                </DropdownMenuRadioGroup>
              </DropdownMenuContent>
            </DropdownMenu>
            <Tooltip content={sidebarExpanded ? undefined : t('nav.logout')} side="right">
              <button
                type="button"
                onClick={() => logout.mutate(undefined, { onSuccess: () => navigate('/login') })}
                aria-label={t('nav.logout')}
                aria-busy={logout.isPending || undefined}
                disabled={logout.isPending}
                className={actionRowClass}
              >
                {logout.isPending ? <Spinner size="sm" tone="current" className="shrink-0" /> : <LogOut size={16} className="shrink-0" aria-hidden="true" />}
                <span className="eg-sidebar-label">{t('nav.logout')}</span>
              </button>
            </Tooltip>
          </div>
        </div>
      </aside>
      <main ref={mainRef} className="min-w-0 flex-1 overflow-auto" id="main-content">
        {/* key 绑定路径：切换页面时重挂内容区以触发入场动画（页面本身在路由切换时就会重挂） */}
        <div key={location.pathname} className="eg-page eg-page-in">
          <ErrorBoundary scope="route">
            {me.isError && !unauthorized && (
              <Alert tone="danger" className="mb-[var(--eg-section-gap)]" action={<Button size="sm" variant="outline" onClick={() => void me.refetch()}>{t('common.retry')}</Button>}>
                {t('session.loadFailed')} {errorMessage(me.error)}
              </Alert>
            )}
            {/* 未保存保护包住页面：脏表单登记后在内容区底部出现保存 / 放弃条，并拦截路由切换 */}
            <UnsavedChangesProvider>
              {/* 页面按路由懒加载：挂起时只有内容区显示骨架屏，侧栏与页头保持不动 */}
              <Suspense fallback={<PageSkeleton />}>
                <Outlet />
              </Suspense>
            </UnsavedChangesProvider>
          </ErrorBoundary>
        </div>
      </main>
    </div>
  )
}
