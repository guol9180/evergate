import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

// UI 分四层：壳层只碰 ui/shell.tsx 与具体实现文件（入口 chunk 不带整套 Radix）；
// 轻量层 ui.tsx 给页面取常用原语；重依赖层 ui-ext.tsx 放会拉入 react-aria / day-picker / cmdk / table-core / date-fns 的组件；
// 表单绑定层 ui-forms.tsx 放接 react-hook-form 的组合件——barrel 会拉平入口集合，所以不并入 ui-ext（只用 DataTable 的页面不该加载表单库）。
// vitest 在 web/ 下运行，按 cwd 解析而不是 import.meta.url（jsdom 环境下它不是文件 URL）
const read = (path: string) => readFileSync(resolve('src', path), 'utf8')
const importSpecifiers = (source: string) => [...source.matchAll(/from '([^']+)'/g)].map((match) => match[1])
const heavySpecifier =
  /^react-aria|react-day-picker|^date-fns|cmdk|react-hook-form|@hookform|zod|@tanstack\/react-table|\.\/ui\/(calendar|command|date-picker|number-field|data-table|table-cells)$/
const shellModules = [
  'main.tsx',
  'components/Layout.tsx',
  'components/ErrorBoundary.tsx',
  'components/Toaster.tsx',
  'lib/useUnsavedGuard.tsx',
  'components/ui/shell.tsx',
]

describe('UI 分层守卫', () => {
  it('轻量层 ui.tsx 不引入重依赖，也不反向依赖重依赖层', () => {
    for (const specifier of importSpecifiers(read('components/ui.tsx'))) {
      expect(specifier, `ui.tsx 不应依赖 ${specifier}`).not.toMatch(heavySpecifier)
      expect(specifier).not.toMatch(/ui-(ext|forms)$/)
    }
  })

  it('重依赖层 ui-ext.tsx 不碰表单库；表单绑定层只被页面取', () => {
    for (const specifier of importSpecifiers(read('components/ui-ext.tsx'))) {
      expect(specifier, `ui-ext.tsx 不应依赖 ${specifier}`).not.toMatch(/react-hook-form|@hookform|zod|ui-forms$/)
    }
  })

  it('壳层模块不碰 barrel：只从 ui/shell 与具体 ui/<file> 取', () => {
    for (const file of shellModules) {
      expect(read(file), `${file} 不应从 barrel 取组件`).not.toMatch(
        /from '(\.\/ui|\.\.\/components\/ui|\.\.\/\.\.\/components\/ui|\.\/ui-(ext|forms))'/,
      )
    }
  })

  it('ui/shell.tsx 的依赖就是首屏依赖', () => {
    const shell = read('components/ui/shell.tsx')
    const imports = [...shell.matchAll(/from '([^']+)'/g)].map((match) => match[1])
    const allowed = new Set([
      'react',
      'radix-ui',
      'lucide-react',
      '../../lib/i18n',
      '../../lib/utils',
      './alert-dialog',
      './skeleton',
      './tooltip',
    ])
    for (const specifier of imports) expect(allowed.has(specifier), `ui/shell.tsx 不应依赖 ${specifier}`).toBe(true)
  })

  it('全部页面路由级懒加载，没有静态 import 页面', () => {
    const main = read('main.tsx')
    expect(main).not.toMatch(/^import \w+ from '\.\/pages\//m)
    for (const page of ['Login', 'Setup', 'ChangePassword', 'Dashboard', 'Channels', 'Tokens', 'Logs', 'Playground', 'Usage', 'Settings']) {
      expect(main, `${page} 应懒加载`).toContain(`import('./pages/${page}')`)
    }
  })
})
