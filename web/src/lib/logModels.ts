import type { LogModelFacet } from '../api/types'
// 带 .ts 后缀：node --experimental-strip-types 跑单测时不做扩展名解析
import { fmtInt } from './format.ts'
import { tf } from './i18n.ts'

/**
 * 模型候选下拉的选项（日志页与用量页共用同一口径）：
 * 跳过空模型名（未知令牌等没有模型的日志，否则会和「全部模型」的空值撞车），当前值不在候选里时补一项。
 */
export function modelFacetOptions(facets: LogModelFacet[], current: string) {
  const options = facets
    .filter((facet) => facet.model)
    .map((facet) => ({ value: facet.model, label: tf('logs.filter.modelOption', { model: facet.model, n: fmtInt(facet.requests) }) }))
  if (current && !options.some((option) => option.value === current)) options.unshift({ value: current, label: current })
  return options
}
