import { Suspense, useEffect, useRef, useState } from 'react'
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarRail,
  SidebarTrigger,
} from './ui/sidebar'
import {
  ExternalLink,
  GitMerge,
  LayoutDashboard,
  Waypoints,
  KeyRound,
  ScrollText,
  Settings,
  LogOut,
  BarChart3,
  FlaskConical,
  UserRound,
  Sun,
  Moon,
  Monitor,
  Languages,
} from 'lucide-react'
import { useLogout, useMe, useUpdateStatus } from '../api/hooks'
import { ApiError } from '../api/client'
// 壳层不碰 barrel（会把整套 Radix 原语带进入口 chunk）：只从 ui/shell 与具体实现文件取
import { Alert, PageSkeleton } from './ui/shell'
import { Button } from './ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuRadioGroup, DropdownMenuRadioItem, DropdownMenuTrigger } from './ui/dropdown-menu'
import { Spinner } from './ui/spinner'
import { ErrorBoundary } from './ErrorBoundary'
import { withBasePath } from '../lib/runtime'
import { loginUrl } from '../lib/session'
import { getTheme, resolvedTheme, setTheme, type Theme } from '../lib/theme'
import { getLocale, setLocale, t, tf, useLocale, type MessageKey } from '../lib/i18n'
import { errorMessage } from '../lib/errors'
import { UnsavedChangesProvider } from '../lib/useUnsavedGuard'

const nav: { to: string; label: MessageKey; end?: boolean; icon: typeof LayoutDashboard }[] = [
  { to: '/', label: 'nav.dashboard', icon: LayoutDashboard, end: true },
  { to: '/channels', label: 'nav.channels', icon: Waypoints },
  { to: '/aliases', label: 'nav.aliases', icon: GitMerge },
  { to: '/tokens', label: 'nav.tokens', icon: KeyRound },
  { to: '/playground', label: 'nav.playground', icon: FlaskConical },
  { to: '/logs', label: 'nav.logs', icon: ScrollText },
  { to: '/usage', label: 'nav.usage', icon: BarChart3 },
  { to: '/settings', label: 'nav.settings', icon: Settings },
]

const themeIcon = (theme: Theme, dark: boolean) => {
  if (theme === 'system') return Monitor
  return dark ? Moon : Sun
}
const themeLabelKey: Record<Theme, MessageKey> = { light: 'theme.light', dark: 'theme.dark', system: 'theme.system' }
const themeOrder: Theme[] = ['light', 'dark', 'system']
/** 侧栏折叠状态由 shadcn 写 cookie 持久化；首次访问按视口决定：≥1200px 展开（与原响应式规则一致），否则图标条 */
function initialSidebarOpen() {
  const saved = document.cookie.split('; ').find((item) => item.startsWith('sidebar_state='))
  if (saved) return saved.endsWith('true')
  return typeof window.matchMedia === 'function' ? window.matchMedia('(min-width: 1200px)').matches : true
}

export default function Layout() {
  const me = useMe()
  const update = useUpdateStatus(!me.isPending && !me.data?.must_change_password)
  const logout = useLogout()
  const navigate = useNavigate()
  const location = useLocation()
  const [theme, setThemeState] = useState<Theme>(() => getTheme())
  const mainRef = useRef<HTMLElement>(null)
  const [defaultOpen] = useState(initialSidebarOpen)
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
  // 导航项与底部操作行共用：悬停走 surface-soft，当前页 brand-subtle（覆盖 shadcn 默认的 sidebar-accent）
  const menuItemClass =
    'h-9 gap-2.5 px-3 text-sm text-muted-foreground hover:bg-surface-soft hover:text-foreground-soft data-active:bg-brand-subtle data-active:text-brand-text [&_svg]:size-4'
  // 图标态下文字一律隐藏，由 SidebarMenuButton 的 tooltip 代替
  const labelClass = 'group-data-[collapsible=icon]:hidden'
  const themeLabel = tf('theme.title', { current: t(themeLabelKey[theme]) })

  return (
    <SidebarProvider defaultOpen={defaultOpen} className="eg-shell h-full">
      <Sidebar collapsible="icon" className="border-line">
        <SidebarHeader className="p-0">
          <div className="flex items-center gap-3 px-3 py-4 group-data-[collapsible=icon]:flex-col group-data-[collapsible=icon]:gap-2 group-data-[collapsible=icon]:px-0 group-data-[collapsible=icon]:py-3">
            <img src={withBasePath('/logo.svg')} alt="" width={20} height={20} className="shrink-0" />
            <div className={`min-w-0 flex-1 ${labelClass}`}>
              <div className="text-sm font-bold text-foreground">{t('app.name')}</div>
              <div className="text-[10px] text-subtle">{t('app.tagline')}</div>
            </div>
            <SidebarTrigger aria-label={t('sidebar.toggle')} className="ml-auto text-muted-foreground group-data-[collapsible=icon]:ml-0" />
          </div>
        </SidebarHeader>
        <SidebarContent>
          <SidebarGroup className="p-2 group-data-[collapsible=icon]:items-center">
            <SidebarGroupContent>
              <SidebarMenu aria-label={t('nav.main')} className="group-data-[collapsible=icon]:items-center">
                {nav.map((item) => (
                  <SidebarMenuItem key={item.to}>
                    <SidebarMenuButton asChild isActive={location.pathname === item.to} tooltip={t(item.label)} className={menuItemClass}>
                      <NavLink to={item.to} end={item.end}>
                        <item.icon aria-hidden="true" />
                        <span>{t(item.label)}</span>
                      </NavLink>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                ))}
              </SidebarMenu>
            </SidebarGroupContent>
          </SidebarGroup>
        </SidebarContent>
        <SidebarFooter className="gap-3 border-t border-line-soft p-3 group-data-[collapsible=icon]:items-center">
          {/* 版本号只在运行概览页头展示，这里不重复；仅在有新版本时给出升级入口 */}
          <div className={`space-y-1 px-3 text-xs text-muted-foreground ${labelClass}`}>
            <div className="flex min-w-0 items-center gap-2.5">
              <UserRound size={16} aria-hidden="true" className="shrink-0" />
              <span className="truncate">{me.data?.username}</span>
            </div>
            {update.data?.update_available && (
              <a
                href={update.data.release_url}
                target="_blank"
                rel="noreferrer"
                className="flex items-center gap-1 font-medium text-brand-text hover:underline"
              >
                {tf('update.get', { version: String(update.data.latest_version) })} <ExternalLink size={11} aria-hidden="true" />
              </a>
            )}
          </div>
          <SidebarMenu className="group-data-[collapsible=icon]:items-center">
            <SidebarMenuItem>
              <SidebarMenuButton
                tooltip={t('locale.switch')}
                aria-label={tf('locale.aria', { current: t(localeName), next: t(otherLocaleName) })}
                onClick={() => setLocale(getLocale() === 'en' ? 'zh-CN' : 'en')}
                className={menuItemClass}
              >
                <Languages aria-hidden="true" />
                <span>{t('locale.label')}</span>
                <span className={`ml-auto text-subtle ${labelClass}`}>{t(localeName)}</span>
              </SidebarMenuButton>
            </SidebarMenuItem>
            {/* 主题三态用菜单直接选，不再点一次换一个地循环 */}
            <SidebarMenuItem>
              <DropdownMenu>
                <SidebarMenuButton asChild tooltip={themeLabel} className={menuItemClass}>
                  <DropdownMenuTrigger aria-label={themeLabel}>
                    <ThemeIcon aria-hidden="true" />
                    <span>{t('nav.theme')}</span>
                    <span className={`ml-auto text-subtle ${labelClass}`}>{t(themeLabelKey[theme])}</span>
                  </DropdownMenuTrigger>
                </SidebarMenuButton>
                <DropdownMenuContent
                  side="right"
                  align="start"
                  sideOffset={8}
                  className="z-[60] min-w-36 border border-line bg-surface shadow-lg"
                >
                  <DropdownMenuRadioGroup value={theme} onValueChange={(next) => setThemeState(setTheme(next as Theme))}>
                    {themeOrder.map((item) => (
                      <DropdownMenuRadioItem key={item} value={item} className="text-sm">
                        {t(themeLabelKey[item])}
                      </DropdownMenuRadioItem>
                    ))}
                  </DropdownMenuRadioGroup>
                </DropdownMenuContent>
              </DropdownMenu>
            </SidebarMenuItem>
            <SidebarMenuItem>
              <SidebarMenuButton
                tooltip={t('nav.logout')}
                aria-label={t('nav.logout')}
                aria-busy={logout.isPending || undefined}
                disabled={logout.isPending}
                onClick={() => logout.mutate(undefined, { onSuccess: () => navigate('/login') })}
                className={menuItemClass}
              >
                {logout.isPending ? <Spinner size="sm" tone="current" /> : <LogOut aria-hidden="true" />}
                <span>{t('nav.logout')}</span>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarFooter>
        <SidebarRail />
      </Sidebar>
      <SidebarInset ref={mainRef} id="main-content" className="overflow-auto">
        {/* 窄于 640px 时侧栏收进 Sheet，内容区顶部给一个入口；更宽由 SidebarRail / 折叠按钮负责 */}
        <div className="sm:hidden">
          <SidebarTrigger aria-label={t('sidebar.toggle')} className="m-3 text-muted-foreground" />
        </div>
        {/* key 绑定路径：切换页面时重挂内容区以触发入场动画（页面本身在路由切换时就会重挂） */}
        <div key={location.pathname} className="eg-page eg-page-in">
          <ErrorBoundary scope="route">
            {me.isError && !unauthorized && (
              <Alert
                tone="danger"
                className="mb-[var(--eg-section-gap)]"
                action={
                  <Button size="sm" variant="outline" onClick={() => void me.refetch()}>
                    {t('common.retry')}
                  </Button>
                }
              >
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
      </SidebarInset>
    </SidebarProvider>
  )
}
