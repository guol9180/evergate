import type { CodeHighlighterPlugin } from 'streamdown'
import { createHighlighterCore, type HighlighterCore } from 'shiki/core'
import { createJavaScriptRegexEngine } from 'shiki/engine/javascript'

/**
 * streamdown 的代码高亮插件（精简版）。官方 @streamdown/code 会把 shiki 全部 300+ 语法与所有主题
 * 打进产物（8MB，随 web/dist 入库并进二进制），调试台只需要模型输出里常见的语言：
 * 这里用 shiki/core 按需加载十几种常见语法与 github 两套主题，接口与官方插件一致；
 * 每个语法都是独立 chunk，产物总量直接决定入库的 web/dist 与二进制体积，所以只保留模型输出里常见的语言。
 */
const LANGUAGES = {
  javascript: () => import('shiki/langs/javascript.mjs'),
  typescript: () => import('shiki/langs/typescript.mjs'),
  json: () => import('shiki/langs/json.mjs'),
  python: () => import('shiki/langs/python.mjs'),
  go: () => import('shiki/langs/go.mjs'),
  bash: () => import('shiki/langs/bash.mjs'),
  powershell: () => import('shiki/langs/powershell.mjs'),
  yaml: () => import('shiki/langs/yaml.mjs'),
  xml: () => import('shiki/langs/xml.mjs'),
  css: () => import('shiki/langs/css.mjs'),
  sql: () => import('shiki/langs/sql.mjs'),
  markdown: () => import('shiki/langs/markdown.mjs'),
  diff: () => import('shiki/langs/diff.mjs'),
  docker: () => import('shiki/langs/docker.mjs'),
  toml: () => import('shiki/langs/toml.mjs'),
} as const
type Lang = keyof typeof LANGUAGES

/** 模型输出里常见的别名（含大小写与 ```` ```js ```` 这类围栏写法） */
const ALIASES: Record<string, Lang> = {
  js: 'javascript',
  mjs: 'javascript',
  cjs: 'javascript',
  jsx: 'javascript',
  ts: 'typescript',
  tsx: 'typescript',
  py: 'python',
  python3: 'python',
  sh: 'bash',
  shell: 'bash',
  zsh: 'bash',
  console: 'bash',
  yml: 'yaml',
  html: 'xml',
  svg: 'xml',
  vue: 'xml',
  md: 'markdown',
  dockerfile: 'docker',
  golang: 'go',
  jsonc: 'json',
  json5: 'json',
}

function canonical(language: string): Lang | null {
  const key = language.trim().toLowerCase()
  if (key in LANGUAGES) return key as Lang
  const alias = ALIASES[key]
  if (alias && alias in LANGUAGES) return alias
  return null
}

const THEMES = { light: 'github-light', dark: 'github-dark' } as const
let highlighter: HighlighterCore | null = null
let booting: Promise<HighlighterCore> | null = null
const loaded = new Set<Lang>()

async function ensure(lang: Lang): Promise<HighlighterCore> {
  if (!booting) {
    booting = (async () => {
      const [light, dark] = await Promise.all([import('shiki/themes/github-light.mjs'), import('shiki/themes/github-dark.mjs')])
      return createHighlighterCore({ themes: [light.default, dark.default], engine: createJavaScriptRegexEngine({ forgiving: true }) })
    })()
  }
  const core = await booting
  if (!loaded.has(lang)) {
    // 语法本身自带依赖（如 tsx 依赖 jsx），loadLanguage 会按注册信息补齐
    await core.loadLanguage((await LANGUAGES[lang]()).default)
    loaded.add(lang)
  }
  highlighter = core
  return core
}

export const code: CodeHighlighterPlugin = {
  name: 'shiki',
  type: 'code-highlighter',
  supportsLanguage: (language) => canonical(language) != null,
  getSupportedLanguages: () => Object.keys(LANGUAGES) as never,
  getThemes: () => [THEMES.light, THEMES.dark] as unknown as [never, never],
  highlight({ code, language }, callback) {
    const lang = canonical(language)
    if (!lang) return null
    const core = highlighter
    if (!core || !loaded.has(lang)) {
      // 首次遇到该语言：异步加载语法后再回调（streamdown 先渲染原文，不阻塞流式输出）
      void ensure(lang)
        .then((ready) => callback?.(ready.codeToTokens(code, { lang, themes: THEMES })))
        .catch((error: unknown) => console.error('[codeHighlighter] failed to highlight', error))
      return null
    }
    return core.codeToTokens(code, { lang, themes: THEMES })
  },
}
