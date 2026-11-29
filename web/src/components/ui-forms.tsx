// 全站 UI 原语 · 表单绑定层：接 react-hook-form 的组合件。
// 单独成文件而不并入 ui-ext.tsx：barrel 会把所有导出的入口集合拉平，
// 放在一起会让只用 DataTable 的页面（概览）也加载 react-hook-form + zod。
import type { ReactNode } from 'react'
import { Controller, type Control, type FieldValues, type Path } from 'react-hook-form'
import { Field } from './ui'
import { NumberField, type NumberFieldProps } from './ui/number-field'

/**
 * react-hook-form 的数字字段：Controller 接表单（值类型 number | null），Field 负责标签 / 说明 / 错误关联，
 * NumberField 负责输入。ref 交给表单，setFocus(name) 才能落到输入框。
 */
export function NumberFormField<T extends FieldValues>({
  control,
  name,
  label,
  hint,
  className,
  ...numberProps
}: Omit<NumberFieldProps, 'value' | 'onChange' | 'ref' | 'aria-invalid' | 'aria-describedby' | 'id'> & {
  control: Control<T>
  name: Path<T>
  label: ReactNode
  hint?: ReactNode
  className?: string
}) {
  return (
    <Controller
      control={control}
      name={name}
      render={({ field, fieldState }) => (
        <Field label={label} hint={hint} error={fieldState.error?.message} className={className}>
          <NumberField
            {...numberProps}
            ref={field.ref}
            value={(field.value as number | null | undefined) ?? null}
            onChange={field.onChange}
            onBlur={field.onBlur}
          />
        </Field>
      )}
    />
  )
}
