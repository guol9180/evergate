import { type ReactNode } from 'react'
import { DndContext, KeyboardSensor, PointerSensor, closestCenter, useSensor, useSensors, type DragEndEvent } from '@dnd-kit/core'
import { SortableContext, sortableKeyboardCoordinates, useSortable, verticalListSortingStrategy } from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'
import { GripVertical } from 'lucide-react'
import { cn } from '../../lib/utils'
import { TooltipWrap as Tooltip } from './tooltip'

/**
 * 竖向可排序列表（dnd-kit）：调用方只管按 id 渲染每一项，拖拽手柄由这里提供并注入给 renderItem。
 * 指针拖拽要移动 6px 才激活（项内的输入框 / 按钮照常可点）；键盘：手柄上空格拿起、上下键移动、空格放下。
 * 只负责手势与位置反馈，数据顺序由调用方在 onReorder 里改。
 */
export function SortableList<T>({
  ids,
  onReorder,
  handleLabel,
  hint,
  renderItem,
  className,
}: {
  /** 当前顺序的 id 列表 */
  ids: readonly T[]
  onReorder: (from: number, to: number) => void
  handleLabel: string
  hint?: string
  renderItem: (id: T, index: number, handle: ReactNode) => ReactNode
  className?: string
}) {
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 6 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  )
  const onDragEnd = (event: DragEndEvent) => {
    const activeId = String(event.active.id)
    const overId = event.over == null ? null : String(event.over.id)
    if (overId == null || activeId === overId) return
    const from = ids.findIndex((id) => String(id) === activeId)
    const to = ids.findIndex((id) => String(id) === overId)
    if (from >= 0 && to >= 0) onReorder(from, to)
  }
  return (
    <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={onDragEnd}>
      <SortableContext items={ids.map(String)} strategy={verticalListSortingStrategy}>
        <div className={cn('space-y-2', className)}>
          {ids.map((id, index) => (
            <SortableItem key={String(id)} id={String(id)} handleLabel={handleLabel} hint={hint}>
              {(handle) => renderItem(id, index, handle)}
            </SortableItem>
          ))}
        </div>
      </SortableContext>
    </DndContext>
  )
}

function SortableItem({
  id,
  handleLabel,
  hint,
  children,
}: {
  id: string
  handleLabel: string
  hint?: string
  children: (handle: ReactNode) => ReactNode
}) {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({ id })
  const handle = (
    <Tooltip content={hint} side="top">
      <button
        type="button"
        {...attributes}
        {...listeners}
        aria-label={handleLabel}
        className={cn(
          'eg-press inline-flex h-7 w-7 shrink-0 cursor-grab items-center justify-center rounded text-subtle hover:bg-surface-strong hover:text-foreground-soft focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand active:cursor-grabbing',
          isDragging && 'text-brand',
        )}
      >
        <GripVertical size={14} aria-hidden="true" />
      </button>
    </Tooltip>
  )
  return (
    <div
      ref={setNodeRef}
      style={{ transform: CSS.Transform.toString(transform), transition, ...(isDragging && { position: 'relative', zIndex: 2 }) }}
      className={cn(isDragging && 'opacity-70')}
    >
      {children(handle)}
    </div>
  )
}
