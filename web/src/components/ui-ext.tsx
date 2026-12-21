// 全站 UI 原语 · 重依赖层：DataTable（TanStack Table）、DatePicker / Calendar（react-day-picker）、
// Command（cmdk）、NumberField（React Aria）、依赖 date-fns 格式化的 TimeText、带 vaul 的响应式抽屉 Drawer 与 CodeMirror 编辑器。
// 这些组件会把 react-aria / day-picker / cmdk / table-core / date-fns / vaul 拉进所在 chunk，
// 所以只随页面按需加载；壳层（main / Layout / 根部组件）只能用轻量层 ui.tsx，守卫见 tests/ui/uiBarrel.test.tsx。
// 每个组件仍然只有一个出处：实现文件在 components/ui/<kebab>.tsx，页面从本文件取。
import { useId, type ReactNode } from 'react'
import { fmtDateTimeFull, fmtTime } from '../lib/format'
import { useMediaQuery } from '../lib/useMediaQuery'
import { CloseButton, useRestoreFocus } from './ui/shell'
import { Sheet, SheetContent, SheetDescription, SheetTitle } from './ui/sheet'
import {
  Drawer as VaulDrawer,
  DrawerContent as VaulDrawerContent,
  DrawerDescription as VaulDrawerDescription,
  DrawerTitle as VaulDrawerTitle,
} from './ui/drawer'
import { Calendar } from './ui/calendar'
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
  CommandShortcut,
} from './ui/command'
import { DatePicker, DateRangePicker } from './ui/date-picker'
import { NumberField, type NumberFieldProps } from './ui/number-field'
import { Th, Td } from './ui/table-cells'
import { DataTable, DataTableColumnToggle, type DataTableColumn, type DataTableProps } from './ui/data-table'
import { CodeEditor } from './ui/code-editor'
import { SortableList } from './ui/sortable'

export { Calendar }
export { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList, CommandSeparator, CommandShortcut }
export { DatePicker, DateRangePicker }
export type { DatePickerProps, DateRangePickerProps } from './ui/date-picker'
export { NumberField }
export type { NumberFieldProps }
export { Th, Td }
export { DataTable, DataTableColumnToggle }
export { CodeEditor }
export { SortableList }
export type { DataTableColumn, DataTableProps }

/** 列表里的时间：今天只显时刻、同年显月日、跨年带年份（fmtTime），title 给完整本地时间。各页时间列统一走这里。 */
export function TimeText({ iso, className = '' }: { iso: string | null | undefined; className?: string }) {
  return (
    <span className={className} title={fmtDateTimeFull(iso)}>
      {fmtTime(iso)}
    </span>
  )
}

/**
 * 响应式抽屉：≥1024px 为右侧 Sheet（Radix Dialog 底座，焦点归还走 useRestoreFocus），
 * 更窄为 vaul 底部抽屉（可下拉关闭）。两态共用同一套面板内容（标题行 / 说明 / 滚动区），对外 API 与旧版一致。
 */
export function Drawer({
  open,
  onClose,
  title,
  description,
  children,
  wide,
}: {
  open: boolean
  onClose: () => void
  title: ReactNode
  description?: ReactNode
  children: ReactNode
  wide?: boolean
}) {
  const desktop = useMediaQuery('(min-width: 1024px)')
  const descId = useId()
  const restoreFocus = useRestoreFocus(open)
  const body = 'eg-dialog-body'
  const header = (Title: typeof SheetTitle, Description: typeof SheetDescription) => (
    <>
      <div className={`${body} flex shrink-0 items-center justify-between border-b border-line-soft`}>
        <Title asChild>
          <h3 className="text-sm font-semibold text-foreground">{title}</h3>
        </Title>
        <CloseButton />
      </div>
      {description && (
        <Description asChild>
          <p id={descId} className={`${body} shrink-0 border-b border-line-soft pb-3 text-xs leading-5 text-muted-foreground`}>
            {description}
          </p>
        </Description>
      )}
      <div className={`${body} min-h-0 flex-1 overflow-auto`}>{children}</div>
    </>
  )
  if (desktop) {
    // 桌面态走 Radix Dialog 底座，aria-modal 必须显式声明（vaul 分支自带；jsdom 31.2 起测试才会走到这里）
    return (
      <Sheet
        open={open}
        onOpenChange={(next) => {
          if (!next) onClose()
        }}
      >
        <SheetContent
          side="right"
          aria-modal="true"
          showCloseButton={false}
          aria-describedby={description ? descId : undefined}
          onCloseAutoFocus={restoreFocus}
          className={`eg-drawer-panel w-full gap-0 bg-surface p-0 sm:max-w-none data-open:animate-none data-closed:animate-none ${wide ? 'sm:w-[min(640px,94vw)]' : 'sm:w-[min(420px,92vw)]'}`}
        >
          {header(SheetTitle, SheetDescription)}
        </SheetContent>
      </Sheet>
    )
  }
  return (
    // 打开后把焦点移进抽屉是弹层的无障碍要求（键盘用户直接落在内容里），这里的 autoFocus 不是页面级的
    <VaulDrawer
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose()
      }}
      direction="bottom"
      // eslint-disable-next-line jsx-a11y/no-autofocus
      autoFocus
    >
      <VaulDrawerContent
        aria-modal="true"
        aria-describedby={description ? descId : undefined}
        className="mx-auto w-full gap-0 bg-surface p-0 sm:max-w-none"
      >
        {header(VaulDrawerTitle, VaulDrawerDescription)}
      </VaulDrawerContent>
    </VaulDrawer>
  )
}
