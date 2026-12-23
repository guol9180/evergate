import { createContext, useCallback, useContext, useEffect, useId, useMemo, useRef, useState, type ReactNode } from 'react'
import { useBlocker } from 'react-router-dom'
import { AnimatePresence, m } from 'motion/react'
import { ConfirmDialog } from '../components/ui/shell'
import { Button } from '../components/ui/button'
import { t } from './i18n'

/**
 * 未保存更改保护：把关闭动作（Esc / 点遮罩 / 关闭按钮）包一层——有脏数据时先确认，确认后才真正关闭。
 * 用法：const guard = useUnsavedGuard(formState.isDirty)；<Dialog onClose={guard(close)}>{guard.dialog}</Dialog>
 */
export function useUnsavedGuard(dirty: boolean) {
  const [open, setOpen] = useState(false)
  const pending = useRef<(() => void) | null>(null)
  const returnFocus = useRef<HTMLElement | null>(null)
  const openPrompt = (close: () => void) => {
    returnFocus.current = document.activeElement instanceof HTMLElement ? document.activeElement : null
    pending.current = close
    setOpen(true)
  }
  const cancel = () => {
    setOpen(false)
    pending.current = null
    returnFocus.current?.focus()
  }
  const confirm = () => {
    setOpen(false)
    const close = pending.current
    pending.current = null
    close?.()
  }
  return {
    guard: (close: () => void) => () => {
      if (!dirty) {
        close()
        return
      }
      openPrompt(close)
    },
    dialog: (
      <ConfirmDialog
        open={open}
        title={t('unsaved.title')}
        message={t('unsaved.message')}
        danger
        confirmText={t('unsaved.discard')}
        cancelText={t('common.cancel')}
        onConfirm={confirm}
        onCancel={cancel}
      />
    ) as ReactNode,
  }
}

/** 一份未保存的表单：标签用于吸底条上说明是哪一块，保存 / 放弃由登记方自己实现。 */
export interface UnsavedEntry {
  label: string
  save: () => void
  discard: () => void
  saving?: boolean
}

interface UnsavedRegistry {
  register: (id: string, entry: UnsavedEntry) => () => void
}

const UnsavedContext = createContext<UnsavedRegistry | null>(null)

/**
 * 页面级未保存保护（挂在 Layout 内容区，必须在 data router 内）：
 * 有登记的脏表单时出现吸底「未保存的更改」条（保存 / 放弃），路由切换先确认，关闭页签走 beforeunload。
 */
export function UnsavedChangesProvider({ children }: { children: ReactNode }) {
  const [entries, setEntries] = useState<Map<string, UnsavedEntry>>(() => new Map())
  const register = useCallback((id: string, entry: UnsavedEntry) => {
    setEntries((current) => new Map(current).set(id, entry))
    return () =>
      setEntries((current) => {
        if (!current.has(id)) return current
        const next = new Map(current)
        next.delete(id)
        return next
      })
  }, [])
  const list = [...entries.values()]
  const dirty = list.length > 0
  const saving = list.some((entry) => entry.saving)
  const blocker = useBlocker(dirty)
  // 注册表引用稳定：登记方把它放进 effect 依赖，每次渲染换新对象会陷入「重登记 → 重渲染」循环
  const registry = useMemo(() => ({ register }), [register])

  useEffect(() => {
    if (!dirty) return
    const handler = (event: BeforeUnloadEvent) => {
      event.preventDefault()
      event.returnValue = ''
    }
    window.addEventListener('beforeunload', handler)
    return () => window.removeEventListener('beforeunload', handler)
  }, [dirty])

  return (
    <UnsavedContext.Provider value={registry}>
      {children}
      {/* 吸底条进出場走 motion（CSS 做不到卸载时的退场）；根部的 MotionConfig reducedMotion="user" 会在减少动态偏好下只留不透明度 */}
      <AnimatePresence>
        {dirty && (
          <m.div
            role="region"
            aria-label={t('unsaved.bar')}
            initial={{ opacity: 0, y: 12 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: 12 }}
            transition={{ duration: 0.2, ease: 'easeOut' }}
            className="sticky bottom-3 z-40 mx-auto mt-2 flex w-fit max-w-full items-center gap-2 rounded-full border border-line-strong bg-surface py-1.5 pl-4 pr-1.5 shadow-lg"
          >
            <span className="text-xs text-foreground-soft">
              {t('unsaved.pending')}
              <span className="text-subtle"> · {list.map((entry) => entry.label).join(' / ')}</span>
            </span>
            <Button type="button" size="sm" variant="ghost" disabled={saving} onClick={() => list.forEach((entry) => entry.discard())}>
              {t('unsaved.discard')}
            </Button>
            <Button type="button" size="sm" loading={saving} onClick={() => list.forEach((entry) => entry.save())}>
              {t('common.save')}
            </Button>
          </m.div>
        )}
      </AnimatePresence>
      <ConfirmDialog
        open={blocker.state === 'blocked'}
        title={t('unsaved.leaveTitle')}
        message={t('unsaved.leaveMessage')}
        danger
        confirmText={t('unsaved.leave')}
        cancelText={t('unsaved.stay')}
        onConfirm={() => blocker.proceed?.()}
        onCancel={() => blocker.reset?.()}
      />
    </UnsavedContext.Provider>
  )
}

/**
 * 表单登记：dirty 时出现在吸底条上。没有 Provider（独立渲染 / 测试）时什么都不做。
 * save / discard 走 ref 读最新实现，登记项保持稳定，避免每次渲染都重新登记。
 */
export function useUnsavedChanges({
  dirty,
  label,
  onSave,
  onDiscard,
  saving = false,
}: {
  dirty: boolean
  label: string
  onSave: () => void
  onDiscard: () => void
  saving?: boolean
}) {
  const registry = useContext(UnsavedContext)
  const id = useId()
  const latest = useRef({ onSave, onDiscard })
  latest.current = { onSave, onDiscard }
  const entry = useMemo<UnsavedEntry>(
    () => ({
      label,
      saving,
      save: () => latest.current.onSave(),
      discard: () => latest.current.onDiscard(),
    }),
    [label, saving],
  )
  useEffect(() => {
    if (!dirty || !registry) return
    return registry.register(id, entry)
  }, [dirty, registry, id, entry])
}
