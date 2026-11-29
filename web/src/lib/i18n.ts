// i18next 适配层（T136）：页面仍然只从这里取 t / tf / useLocale / setLocale / colon，签名与零依赖版一致。
// 字典在 locales/zh-CN.ts（事实源）与 locales/en.ts（Record<MessageKey, string>，缺键 / 多键由 tsc 报错）。
import { useSyncExternalStore } from 'react'
import i18next from 'i18next'
import { initReactI18next } from 'react-i18next'
import zhCN, { type MessageKey } from './locales/zh-CN.ts'
import en from './locales/en.ts'

export type { MessageKey }
export type Locale = 'zh-CN' | 'en'

const STORAGE_KEY = 'eg-locale'

/** 两份资源的原始对象：错误码映射与单测按键查文案用；运行时查文案走 t()。 */
export const dict = { 'zh-CN': zhCN, en }

type Nested = { [key: string]: string | Nested }

/**
 * 扁平点号键 → 嵌套对象：i18next 对「keySeparator: false 的扁平键」每次查找要线性扫整张表（实测 ~85µs/次，
 * 一页几百条文案就是几十毫秒），嵌套后是普通的属性访问（~7µs）；键里没有既是叶子又是前缀的情况。
 */
function nest(flat: Record<string, string>): Nested {
  const root: Nested = {}
  for (const [key, value] of Object.entries(flat)) {
    const parts = key.split('.')
    let node = root
    for (const part of parts.slice(0, -1)) {
      const next = node[part]
      if (next === undefined) {
        const created: Nested = {}
        node[part] = created
        node = created
      } else if (typeof next === 'object') {
        node = next
      } else {
        throw new Error(`i18n key conflict at ${key}`)
      }
    }
    node[parts[parts.length - 1]] = value
  }
  return root
}

const resources = { 'zh-CN': { translation: nest(zhCN) }, en: { translation: nest(en) } }

declare module 'i18next' {
  interface CustomTypeOptions {
    resources: typeof resources
    defaultNS: 'translation'
    returnNull: false
    returnObjects: false
  }
}

void i18next.use(initReactI18next).init({
  resources,
  lng: 'zh-CN',
  fallbackLng: 'zh-CN',
  supportedLngs: ['zh-CN', 'en'],
  returnNull: false,
  returnEmptyString: false,
  returnObjects: false,
  // 沿用 {name} 单花括号占位；缺失参数原样保留占位符；值里的 HTML 不转义（React 自己处理）
  interpolation: { prefix: '{', suffix: '}', escapeValue: false },
  initAsync: false,
  react: { useSuspense: false },
})

/** 浏览器语言 → 界面语言：中文系进中文，其余进英文。 */
export function localeFor(language: string | null | undefined): Locale {
  return language?.toLowerCase().startsWith('zh') ? 'zh-CN' : 'en'
}

function detect(): Locale {
  if (typeof window === 'undefined') return 'zh-CN'
  const stored = window.localStorage.getItem(STORAGE_KEY)
  if (stored === 'en' || stored === 'zh-CN') return stored
  // 首次访问跟随浏览器语言
  return localeFor(navigator.language)
}

let current: Locale = detect()
const listeners = new Set<() => void>()

// 首屏就写 <html lang>（切换时 setLocale 再更新），读屏器与浏览器翻译都以它为准
if (typeof document !== 'undefined') document.documentElement.lang = current

export function getLocale(): Locale {
  return current
}

/** 跟随语言的标点：中文用全角冒号，英文用半角加空格。 */
export function colon(): string {
  return current === 'en' ? ': ' : '：'
}

export function setLocale(locale: Locale) {
  current = locale
  if (typeof window !== 'undefined') window.localStorage.setItem(STORAGE_KEY, locale)
  if (typeof document !== 'undefined') document.documentElement.lang = locale
  listeners.forEach((fn) => fn())
  // react-i18next 侧（useTranslation / Trans）跟着切；本层的 t() 用 getFixedT，不依赖这个回调的时序
  void i18next.changeLanguage(locale)
}

function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

export function useLocale(): Locale {
  return useSyncExternalStore(subscribe, getLocale, getLocale)
}

// 按当前语言绑定的 t：查找与插值都由 i18next 负责，缺失参数保留占位符。
// 键的类型安全由本层的 MessageKey（keyof typeof zhCN，与嵌套资源的键集一致）保证；
// i18next 对带索引签名的嵌套资源会把返回值推成 string | 对象，所以在边界上按字符串函数调用。
type Translate = (key: string, params?: Record<string, unknown>) => string
const fixedT: Partial<Record<Locale, Translate>> = {}
const translate = (): Translate => (fixedT[current] ??= i18next.getFixedT(current) as unknown as Translate)

export function t(key: MessageKey): string {
  return translate()(key)
}

/** 带插值的翻译：`tf('update.get', { version })` 替换 `{version}` 占位符；缺失参数原样保留占位符。 */
export function tf(key: MessageKey, params: Record<string, string | number>): string {
  return translate()(key, params)
}

/** 字典单测用：返回两种语言的键集合差异。 */
export function dictionaryDiff(): { missingInEn: string[]; missingInZh: string[] } {
  const zh = Object.keys(dict['zh-CN'])
  const enKeys = Object.keys(dict.en)
  return {
    missingInEn: zh.filter((k) => !enKeys.includes(k)),
    missingInZh: enKeys.filter((k) => !zh.includes(k)),
  }
}
