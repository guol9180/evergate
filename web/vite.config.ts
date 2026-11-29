import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

// 开发代理只指向本机开发实例（18787）；要连别的实例必须显式给 EG_DEV_PROXY，绝不默认指向已安装的真实环境
const proxyTarget = process.env.EG_DEV_PROXY || 'http://127.0.0.1:18787'

// 第三方按依赖族拆 chunk：壳层只带 react-vendor / query / vendor，
// aria（React Aria）、forms（zod + react-hook-form）、charts（Recharts）随用到它们的页面加载。
// Radix / floating-ui 不强行成组：壳层只用 Tooltip / DropdownMenu / AlertDialog 这几个，
// 整组成一个 chunk 会让入口把 Select / Tabs 等页面才需要的原语一起提前加载，交给 Rollup 按引用关系归并。
const vendorChunks: [RegExp, string][] = [
  [/node_modules[\\/](react|react-dom|scheduler|react-router|react-router-dom|@remix-run[\\/]router)[\\/]/, 'react-vendor'],
  [/node_modules[\\/]@tanstack[\\/](react-query|query-core)[\\/]/, 'query'],
  [
    /node_modules[\\/](react-aria|react-aria-components|react-stately|@internationalized|@react-aria|@react-stately|@react-types)[\\/]/,
    'aria',
  ],
  [/node_modules[\\/](zod|react-hook-form|@hookform)[\\/]/, 'forms'],
  [
    /node_modules[\\/](recharts|@reduxjs|redux|redux-thunk|reselect|react-redux|immer|es-toolkit|decimal\.js-light|eventemitter3|victory-vendor|react-smooth|d3-[a-z-]+)[\\/]/,
    'charts',
  ],
  // 调试台 Markdown：streamdown 的 HTML 解析（parse5）与 shiki 高亮内核各自成块；
  // 语法文件（@shikijs/langs/*）不归组，每种语言保持独立 chunk，用到才加载
  [/node_modules[\\/](parse5|entities)[\\/]/, 'markdown-html'],
  [
    /node_modules[\\/](shiki[\\/]dist[\\/](core|engine-javascript)|@shikijs[\\/](core|engine-javascript|vscode-textmate|themes|primitive)|oniguruma-to-es|oniguruma-parser)/,
    'shiki',
  ],
  // use-sync-external-store 同时被 react-redux（charts）与 @tanstack/react-store（表格）使用，
  // 不归 vendor 会被 Rollup 并进 charts，任何用 DataTable 的页面都会被迫加载 Recharts
  [/node_modules[\\/](sonner|lucide-react|cn|clsx|use-sync-external-store)[\\/]/, 'vendor'],
  // CodeMirror 内核与编辑器层各自成块（都是懒加载，单个块不超过 500KB）
  [/node_modules[\\/](@codemirror[\\/](view|state)|@lezer)[\\/]/, 'codemirror-core'],
  [/node_modules[\\/](@codemirror|@uiw|codemirror)[\\/]/, 'codemirror'],
]

export default defineConfig({
  base: './',
  plugins: [react(), tailwindcss()],
  // @/ 别名与 tsconfig paths、components.json 保持一致（shadcn 生成的组件用 @/lib/utils）
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  server: {
    port: 5173,
    proxy: {
      '/admin/api': proxyTarget,
      '/v1': proxyTarget,
    },
  },
  build: {
    outDir: 'dist',
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (!id.includes('node_modules')) return undefined
          return vendorChunks.find(([pattern]) => pattern.test(id))?.[1]
        },
      },
    },
  },
})
