import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [react()],
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  test: {
    environment: 'jsdom',
    include: ['tests/ui/pageListScale.test.tsx'],
    setupFiles: ['./tests/ui/setup.ts'],
    maxWorkers: 1,
    testTimeout: 180_000,
  },
})
