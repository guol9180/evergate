import { afterEach } from 'vitest'
import { cleanup } from '@testing-library/react'

// 用例按中文字典断言；jsdom 的 navigator.language 是 en-US，先固定界面语言，避免首访检测把字典切成英文
window.localStorage.setItem('eg-locale', 'zh-CN')

// jsdom 缺失的浏览器 API：Radix Select / Popper 打开弹层时会调用，没有桩会直接抛错
if (!Element.prototype.scrollIntoView) {
  Element.prototype.scrollIntoView = () => {}
}
if (!Element.prototype.hasPointerCapture) {
  Element.prototype.hasPointerCapture = () => false
  Element.prototype.releasePointerCapture = () => {}
  // vaul 抽屉按下时抓住指针；jsdom 没有这套 API
  Element.prototype.setPointerCapture = () => {}
}
// vaul 松手时读 getComputedStyle 的 transform 位移；jsdom 算不出 transform，补一个空串。
// jsdom ≥ 29 的新 CSSOM 能算出 [data-state='closed'] 的 animationName（弹窗 / 抽屉退场关键帧），
// Radix Presence 会等 animationend 再卸载，而 jsdom 没有动画引擎永远不会触发——钉成 none 让退场立即卸载。
const nativeGetComputedStyle = window.getComputedStyle.bind(window)
window.getComputedStyle = ((element: Element) => {
  const style = nativeGetComputedStyle(element)
  // vaul 取 transform || webkitTransform || mozTransform，空串是假值，三个都要给
  for (const key of ['transform', 'webkitTransform', 'mozTransform']) {
    if ((style as unknown as Record<string, string | undefined>)[key] === undefined) {
      Object.defineProperty(style, key, { value: '', configurable: true })
    }
  }
  Object.defineProperty(style, 'animationName', { value: 'none', configurable: true })
  return style
}) as typeof window.getComputedStyle
// jsdom 没有 Range 的几何信息：user-event 在 contenteditable（CodeMirror）里定位光标要用
if (typeof Range !== 'undefined' && !Range.prototype.getClientRects) {
  Range.prototype.getClientRects = () => [] as unknown as DOMRectList
  Range.prototype.getBoundingClientRect = () => new DOMRect()
}
if (typeof globalThis.ResizeObserver === 'undefined') {
  globalThis.ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
  } as unknown as typeof ResizeObserver
}

afterEach(() => cleanup())
