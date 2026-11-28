import { lazy, StrictMode, Suspense } from 'react'
import { createRoot } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { createBrowserRouter, Navigate, RouterProvider } from 'react-router-dom'
import './index.css'
import { currentBasePath } from './lib/runtime'
import { currentRoute, loginHref } from './lib/session'
import { createMutationCache } from './lib/mutationCache'
import { initTheme } from './lib/theme'
import { t } from './lib/i18n'
import { setUnauthorizedHandler } from './api/client'
import Layout from './components/Layout'
import { PageSkeleton, TooltipProvider } from './components/ui'
import { Toaster } from './components/Toaster'
import { ErrorBoundary } from './components/ErrorBoundary'
import Login from './pages/Login'
import Setup from './pages/Setup'
import ChangePassword from './pages/ChangePassword'
import Dashboard from './pages/Dashboard'
import Channels from './pages/Channels'
import Tokens from './pages/Tokens'
import Logs from './pages/Logs'
import Settings from './pages/Settings'
import Playground from './pages/Playground'

// Usage 页面依赖图表库，按路由懒加载，避免给首屏 bundle 增加体积。
const Usage = lazy(() => import('./pages/Usage'))

// 首帧前应用主题，避免暗色用户看到白闪。
initTheme()

// 会话过期（任何接口 401）：整页跳到登录并带回跳地址，登录后回到原页
setUnauthorizedHandler(() => window.location.assign(loginHref(currentRoute())))

const queryClient = new QueryClient({
  mutationCache: createMutationCache(),
  defaultOptions: {
    queries: { retry: 1, refetchOnWindowFocus: false },
  },
})

// data router（而不是 BrowserRouter + Routes）：useBlocker 只在 data router 内可用，未保存保护要拦路由切换
const router = createBrowserRouter(
  [
    { path: '/login', element: <Login /> },
    { path: '/setup', element: <Setup /> },
    {
      element: <Layout />,
      children: [
        { path: '/', element: <Dashboard /> },
        { path: '/change-password', element: <ChangePassword /> },
        { path: '/channels', element: <Channels /> },
        { path: '/tokens', element: <Tokens /> },
        { path: '/logs', element: <Logs /> },
        { path: '/playground', element: <Playground /> },
        { path: '/usage', element: <Usage /> },
        { path: '/settings', element: <Settings /> },
      ],
    },
    { path: '*', element: <Navigate to="/" replace /> },
  ],
  { basename: currentBasePath() || undefined },
)

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <ErrorBoundary scope="app">
      <QueryClientProvider client={queryClient}>
        <TooltipProvider>
          {/* 懒加载的 Usage 在 RouterProvider 内部挂起，Suspense 要包在它外面 */}
          <Suspense fallback={<div className="eg-page" role="status" aria-label={t('common.loading')}><PageSkeleton /></div>}>
            <RouterProvider router={router} />
          </Suspense>
          <Toaster />
        </TooltipProvider>
      </QueryClientProvider>
    </ErrorBoundary>
  </StrictMode>,
)
