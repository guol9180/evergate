import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

// 开发代理只指向本机开发实例（18787）；要连别的实例必须显式给 EG_DEV_PROXY，绝不默认指向已安装的真实环境
const proxyTarget = process.env.EG_DEV_PROXY || 'http://127.0.0.1:18787'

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
  build: { outDir: 'dist' },
})
