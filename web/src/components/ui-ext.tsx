// 全站 UI 原语 · 重依赖层：DataTable（TanStack Table）、DatePicker / Calendar（react-day-picker）、
// Command（cmdk）、NumberField（React Aria）与依赖 date-fns 格式化的 TimeText。
// 这些组件会把 react-aria / day-picker / cmdk / table-core / date-fns 拉进所在 chunk，
// 所以只随页面按需加载；壳层（main / Layout / 根部组件）只能用轻量层 ui.tsx，守卫见 tests/ui/uiBarrel.test.tsx。
// 每个组件仍然只有一个出处：实现文件在 components/ui/<kebab>.tsx，页面从本文件取。
import { fmtDateTimeFull, fmtTime } from '../lib/format'
import { Calendar } from './ui/calendar'
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList, CommandSeparator, CommandShortcut } from './ui/command'
import { DatePicker, DateRangePicker } from './ui/date-picker'
import { NumberField, type NumberFieldProps } from './ui/number-field'
import { Th, Td } from './ui/table-cells'
import { DataTable, DataTableColumnToggle, type DataTableColumn, type DataTableProps } from './ui/data-table'

export { Calendar }
export { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList, CommandSeparator, CommandShortcut }
export { DatePicker, DateRangePicker }
export type { DatePickerProps, DateRangePickerProps } from './ui/date-picker'
export { NumberField }
export type { NumberFieldProps }
export { Th, Td }
export { DataTable, DataTableColumnToggle }
export type { DataTableColumn, DataTableProps }

/** 列表里的时间：今天只显时刻、同年显月日、跨年带年份（fmtTime），title 给完整本地时间。各页时间列统一走这里。 */
export function TimeText({ iso, className = '' }: { iso: string | null | undefined; className?: string }) {
  return <span className={className} title={fmtDateTimeFull(iso)}>{fmtTime(iso)}</span>
}
