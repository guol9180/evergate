import { lazy, StrictMode, Suspense } from 'react'
import { createRoot } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { LazyMotion, MotionConfig } from 'motion/react'
import { Outlet } from 'react-router-dom'
import { NuqsAdapter } from 'nuqs/adapters/react-router'
import { createBrowserRouter, Navigate, RouterProvider } from 'react-router-dom'
import './index.css'
import { currentBasePath } from './lib/runtime'
import { currentRoute, loginHref } from './lib/session'
import { createMutationCache } from './lib/mutationCache'
import { initTheme } from './lib/theme'
import { t } from './lib/i18n'
import { setUnauthorizedHandler } from './api/client'
import { queryClientDefaults } from './api/queryPolicy'
import Layout from './components/Layout'
import { PageSkeleton, TooltipProvider } from './components/ui/shell'
import { Toaster } from './components/Toaster'
import { ErrorBoundary } from './components/ErrorBoundary'

// 页面全部按路由懒加载：首屏只带壳层（Layout + 轻量原语），页面与其重依赖
//（表格 / 日期 / 表单 / 图表库）随导航加载；Suspense 在 Layout 内容区内，壳层不闪。
const Login = lazy(() => import('./pages/Login'))
const Setup = lazy(() => import('./pages/Setup'))
const ChangePassword = lazy(() => import('./pages/ChangePassword'))
const Dashboard = lazy(() => import('./pages/Dashboard'))
const Channels = lazy(() => import('./pages/Channels'))
const ModelAliases = lazy(() => import('./pages/ModelAliases'))
const Tokens = lazy(() => import('./pages/Tokens'))
const Logs = lazy(() => import('./pages/Logs'))
const Playground = lazy(() => import('./pages/Playground'))
const Usage = lazy(() => import('./pages/Usage'))
const Settings = lazy(() => import('./pages/Settings'))

// 首帧前应用主题，避免暗色用户看到白闪。
initTheme()

// 会话过期（任何接口 401）：整页跳到登录并带回跳地址，登录后回到原页
setUnauthorizedHandler(() => window.location.assign(loginHref(currentRoute())))

const queryClient = new QueryClient({
  mutationCache: createMutationCache(),
  defaultOptions: { queries: queryClientDefaults },
})

// data router（而不是 BrowserRouter + Routes）：useBlocker 只在 data router 内可用，未保存保护要拦路由切换
const router = createBrowserRouter(
  [
    // nuqs 适配器要在 router 上下文里：日志页的筛选状态写进 URL 查询串
    {
      element: (
        <NuqsAdapter>
          <Outlet />
        </NuqsAdapter>
      ),
      children: [
        { path: '/login', element: <Login /> },
        { path: '/setup', element: <Setup /> },
        {
          element: <Layout />,
          children: [
            { path: '/', element: <Dashboard /> },
            { path: '/change-password', element: <ChangePassword /> },
            { path: '/channels', element: <Channels /> },
            { path: '/aliases', element: <ModelAliases /> },
            { path: '/tokens', element: <Tokens /> },
            { path: '/logs', element: <Logs /> },
            { path: '/playground', element: <Playground /> },
            { path: '/usage', element: <Usage /> },
            { path: '/settings', element: <Settings /> },
          ],
        },
        { path: '*', element: <Navigate to="/" replace /> },
      ],
    },
  ],
  { basename: currentBasePath() || undefined },
)

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <ErrorBoundary scope="app">
      <QueryClientProvider client={queryClient}>
        {/* motion 动画统一尊重系统「减少动态」偏好：位移 / 缩放退化为不透明度 */}
        <MotionConfig reducedMotion="user">
          {/* strict：全站只用 m 组件，动效特性按需打包（motion 全量约 45KB gzip 会整个进入口） */}
          <LazyMotion features={() => import('./lib/motionFeatures').then((module) => module.domAnimation)} strict>
            <TooltipProvider>
              {/* 顶层路由（登录 / 初始化 / 改密）的懒加载在 RouterProvider 内部挂起，Suspense 要包在它外面；
              Layout 内的路由由 Layout 内容区自己的 Suspense 接住，侧栏与页头保持不动 */}
              <Suspense
                fallback={
                  <div className="eg-page" role="status" aria-label={t('common.loading')}>
                    <PageSkeleton />
                  </div>
                }
              >
                <RouterProvider router={router} />
              </Suspense>
              <Toaster />
            </TooltipProvider>
          </LazyMotion>
        </MotionConfig>
      </QueryClientProvider>
    </ErrorBoundary>
  </StrictMode>,
)
