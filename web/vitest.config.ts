import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  test: {
    environment: 'jsdom',
    include: ['tests/ui/**/*.test.tsx'],
    exclude: ['tests/ui/pageListScale.test.tsx'],
    setupFiles: ['./tests/ui/setup.ts'],
    // 12 核机器上默认满核并行，每个 worker 都是完整 Node + jsdom，CPU 争用会把重交互用例推过预算；
    // 对齐 CI runner 的 4 核，让本地与 CI 的时序表现一致（6 核时仍有约 1/5 概率偶发超时）。
    maxWorkers: 4,
    // Radix 弹层 + nuqs 经 URL 回流重挂的用例在 jsdom 下单跑就要 4s+，统一给 15s 预算；断言强度不变。
    testTimeout: 15_000,
  },
})
