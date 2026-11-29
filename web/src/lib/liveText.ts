import { useSyncExternalStore } from 'react'

/**
 * 流式输出的外部缓冲：SSE 每个 delta 只追加进缓冲区，按 requestAnimationFrame 每帧最多通知一次订阅者。
 * 调用方（调试台页面）本身不因 token 到达而重渲染，只有订阅文本的对话区每帧渲染一次。
 */
export interface LiveText {
  append(delta: string): void
  reset(): void
  subscribe(listener: () => void): () => void
  getSnapshot(): string
}

export function createLiveText(): LiveText {
  let text = ''
  let pending = ''
  let frame = 0
  const listeners = new Set<() => void>()
  const flush = () => {
    frame = 0
    text += pending
    pending = ''
    for (const listener of listeners) listener()
  }
  return {
    append(delta) {
      pending += delta
      if (!frame) frame = requestAnimationFrame(flush)
    },
    reset() {
      if (frame) cancelAnimationFrame(frame)
      frame = 0
      text = ''
      pending = ''
      for (const listener of listeners) listener()
    },
    subscribe(listener) {
      listeners.add(listener)
      return () => {
        listeners.delete(listener)
      }
    },
    getSnapshot: () => text,
  }
}

export function useLiveText(live: LiveText): string {
  return useSyncExternalStore(live.subscribe, live.getSnapshot, live.getSnapshot)
}
