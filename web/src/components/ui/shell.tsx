// 壳层原语：main / Layout / 根部组件（未保存保护、错误边界）只从这里取。
// 这个文件的依赖就是首屏 JS 的依赖——Button、Skeleton、Tooltip、AlertDialog、lucide 图标；
// 不要在这里碰轻量层 barrel（ui.tsx 会把 Select / Tabs / Popover 等整套 Radix 原语带进入口 chunk）。
// 页面仍然从 ui.tsx 取同名组件（barrel 再导出本文件），每个组件只有一个出处。
import { useRef, type ReactNode } from 'react'
import { CircleAlert, CircleCheck, Info, TriangleAlert, X, type LucideIcon } from 'lucide-react'
import { Dialog as DialogPrimitive } from 'radix-ui'
import { t } from '../../lib/i18n'
import { cn } from '../../lib/utils'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from './alert-dialog'
import { Skeleton as SkeletonPrimitive } from './skeleton'
import { TooltipProvider, TooltipWrap } from './tooltip'

/** 对话框 / 抽屉右上角关闭按钮：Radix Close 会关掉所在 Dialog（Sheet / vaul 同底座）。 */
export function CloseButton() {
  // 不包 Tooltip：Radix Tooltip 在获得焦点时也会弹出，而对话框打开时焦点正好落在关闭按钮上，
  // 会每次打开都先冒出一个"关闭"气泡；X 图标 + aria-label 已足够
  return (
    <DialogPrimitive.Close asChild>
      <button
        type="button"
        aria-label={t('common.close')}
        className="rounded p-1 text-subtle transition-colors hover:bg-surface-strong hover:text-foreground-soft focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand"
      >
        <X size={16} aria-hidden="true" />
      </button>
    </DialogPrimitive.Close>
  )
}

/** 应用根部的 Tooltip Provider（main.tsx 挂一次），统一延迟与跳过重叠交互的设置。 */
export { TooltipProvider, TooltipWrap as Tooltip }

/** 骨架块（shadcn Skeleton）：首次加载时替代 Spinner，保持布局稳定；外观由 eg-skeleton 令牌类负责。 */
export function Skeleton({ className, ...props }: React.ComponentProps<'div'>) {
  return <SkeletonPrimitive aria-hidden="true" className={cn('eg-skeleton', className)} {...props} />
}

export function SkeletonRows({ rows = 5, className = '' }: { rows?: number; className?: string }) {
  return (
    <div className={`space-y-3 ${className}`} role="status" aria-label={t('common.loading')}>
      <Skeleton className="h-8 w-full" />
      {Array.from({ length: rows }).map((_, i) => (
        <Skeleton key={i} className="h-7 w-full" style={{ opacity: 1 - i * 0.08 }} />
      ))}
    </div>
  )
}

export function PageSkeleton() {
  return (
    <div className="eg-page-stack" role="status" aria-label={t('common.loading')}>
      <Skeleton className="h-10 w-64" />
      <div className="eg-grid eg-grid-auto">
        {Array.from({ length: 4 }).map((_, i) => (
          <Skeleton key={i} className="h-20" />
        ))}
      </div>
      <Skeleton className="h-64" />
    </div>
  )
}

type AlertTone = 'info' | 'success' | 'warning' | 'danger' | 'neutral'

const alertIcons: Record<AlertTone, LucideIcon> = {
  info: Info,
  success: CircleCheck,
  warning: TriangleAlert,
  danger: CircleAlert,
  neutral: Info,
}

const alertStyles: Record<AlertTone, string> = {
  info: 'border-brand-border bg-brand-subtle text-brand-text',
  success: 'border-success-border bg-success-subtle text-success-text',
  warning: 'border-warning-border bg-warning-subtle text-warning-text',
  danger: 'border-danger-border bg-danger-subtle text-danger-text',
  neutral: 'border-line bg-surface-soft text-foreground-soft',
}

/**
 * 行内提示框，只用于需要持续阅读的内容：页头下方的页面级横幅、表单 / 弹窗顶部的提交错误、详情里的上游错误。
 * 瞬时操作结果走 Toaster；可归因到字段的校验走 Field error。危险与警告用 role=alert，其余用 status。
 */
export function Alert({
  tone = 'info',
  title,
  action,
  children,
  className = '',
  ...props
}: React.HTMLAttributes<HTMLDivElement> & {
  tone?: AlertTone
  title?: ReactNode
  action?: ReactNode
}) {
  const Icon = alertIcons[tone]
  return (
    <div
      role={tone === 'danger' || tone === 'warning' ? 'alert' : 'status'}
      className={`eg-alert-in flex items-start gap-2.5 rounded-lg border px-3 py-2.5 text-xs leading-5 ${alertStyles[tone]} ${className}`}
      {...props}
    >
      <Icon size={15} className="mt-0.5 shrink-0" aria-hidden="true" />
      <div className="min-w-0 flex-1">
        {title && <div className="font-semibold">{title}</div>}
        {children && <div className={title ? 'mt-0.5' : ''}>{children}</div>}
      </div>
      {action && <div className="shrink-0 self-center">{action}</div>}
    </div>
  )
}

/**
 * 记录打开对话框前的焦点元素：Radix 默认把焦点还给 DialogTrigger，而这里的触发器是页面里的任意按钮
 * （没有 Trigger 组件），所以要自己捕获。必须在 open 翻转为 true 的那次渲染里取，
 * 等 effect 阶段焦点已经被移进对话框了。
 */
export function useRestoreFocus(open: boolean) {
  const wasOpen = useRef(false)
  const target = useRef<HTMLElement | null>(null)
  if (open && !wasOpen.current) target.current = document.activeElement instanceof HTMLElement ? document.activeElement : null
  wasOpen.current = open
  return (event: Event) => {
    event.preventDefault()
    target.current?.focus()
  }
}

export function ConfirmDialog({
  open,
  title,
  message,
  confirmText,
  cancelText,
  danger = false,
  loading = false,
  onConfirm,
  onCancel,
}: {
  open: boolean
  title: ReactNode
  message: ReactNode
  confirmText?: string
  cancelText?: string
  danger?: boolean
  loading?: boolean
  onConfirm: () => void
  onCancel: () => void
}) {
  const restoreFocus = useRestoreFocus(open)
  return (
    <AlertDialog
      open={open}
      onOpenChange={(next) => {
        if (!next) onCancel()
      }}
    >
      <AlertDialogContent onCloseAutoFocus={restoreFocus}>
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
        </AlertDialogHeader>
        <AlertDialogDescription asChild>
          <div className="space-y-3 text-sm text-foreground-soft">{typeof message === 'string' ? <p>{message}</p> : message}</div>
        </AlertDialogDescription>
        <AlertDialogFooter>
          {/* 按钮不自动关闭：确认后是否关闭由调用方按请求结果决定，取消只走 onCancel 一个出口（Esc 同样落到 onCancel） */}
          <AlertDialogCancel variant="outline" disabled={loading} onClick={onCancel}>
            {cancelText ?? t('common.cancel')}
          </AlertDialogCancel>
          {/* 不抢焦点：Radix 打开时把焦点放在第一个可聚焦元素（取消），危险操作更稳 */}
          <AlertDialogAction variant={danger ? 'destructive' : 'default'} loading={loading} onClick={onConfirm}>
            {confirmText ?? t('common.confirm')}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
