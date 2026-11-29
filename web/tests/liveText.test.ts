import test from 'node:test'
import assert from 'node:assert/strict'
import { createLiveText } from '../src/lib/liveText.ts'

/** 手动控制的帧队列：requestAnimationFrame 只登记回调，由测试决定何时刷新 */
function manualFrames() {
  const frames = new Map<number, FrameRequestCallback>()
  let seq = 0
  globalThis.requestAnimationFrame = (cb: FrameRequestCallback) => {
    frames.set(++seq, cb)
    return seq
  }
  globalThis.cancelAnimationFrame = (id: number) => {
    frames.delete(id)
  }
  return frames
}

test('liveText：同一帧内的多个 delta 合并成一次通知，快照在刷新前不变', () => {
  const frames = manualFrames()
  const live = createLiveText()
  let notified = 0
  const unsubscribe = live.subscribe(() => notified++)

  live.append('a')
  live.append('b')
  live.append('c')
  assert.equal(live.getSnapshot(), '')
  assert.equal(notified, 0)
  assert.equal(frames.size, 1, '多个 delta 只排一帧')

  const flush = [...frames.values()][0]
  frames.clear()
  flush(0)
  assert.equal(live.getSnapshot(), 'abc')
  assert.equal(notified, 1)

  unsubscribe()
  live.append('d')
  flush(0)
  assert.equal(notified, 1, '退订后不再通知')
})

test('liveText：reset 取消待刷的帧并丢弃缓冲，之后到达的旧帧回调不再写入', () => {
  const frames = manualFrames()
  const live = createLiveText()
  live.append('stale')
  const stale = [...frames.values()][0]
  live.reset()
  assert.equal(frames.size, 0, '待刷帧被取消')
  assert.equal(live.getSnapshot(), '')
  stale(0)
  assert.equal(live.getSnapshot(), '', '被取消的帧回调不应再追加文本')
})
