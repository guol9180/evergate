export type ModelSelectionMode = 'append' | 'replace'

/**
 * 把选择器确认的模型合并进当前列表。
 * replace 只替换「目录里有的」模型：手填的、目录没返回的模型保留，不被一次替换清空。
 * available 为目录可选项；缺省时退化为整体替换。
 */
export function applyModelSelection(
  current: string[],
  selected: string[],
  mode: ModelSelectionMode,
  available?: readonly string[],
): string[] {
  if (mode === 'replace') {
    if (!available) return [...new Set(selected)]
    const catalog = new Set(available)
    return [...new Set([...current.filter((model) => !catalog.has(model)), ...selected])]
  }
  return [...new Set([...current, ...selected])]
}

export interface UpstreamModelOption {
  /** 写入别名绑定的真实上游名 */
  value: string
  label: string
}

/**
 * 把渠道已保存的对外模型列表换算为别名绑定可选的上游名：按 model_mapping 反查，
 * 多个对外名映射到同一上游名时只保留一个；有映射的项标签显示「对外名 → 上游名」。
 */
export function upstreamModelOptions(
  models: readonly string[] | null | undefined,
  mapping: Record<string, string> | null | undefined,
): UpstreamModelOption[] {
  const seen = new Set<string>()
  const out: UpstreamModelOption[] = []
  for (const publicModel of models ?? []) {
    const upstream = mapping?.[publicModel]?.trim() || publicModel
    if (!upstream || seen.has(upstream)) continue
    seen.add(upstream)
    out.push({ value: upstream, label: upstream === publicModel ? publicModel : `${publicModel} → ${upstream}` })
  }
  return out
}

/**
 * 当前绑定的上游名不在渠道列表中（手填或渠道模型已变更）时追加为选项：保证已有值仍可见可选、不被静默清空。
 */
export function withCurrentUpstream(
  options: UpstreamModelOption[],
  current: string,
  notInList: (model: string) => string,
): UpstreamModelOption[] {
  const value = current.trim()
  if (!value || options.some((option) => option.value === value)) return options
  return [...options, { value, label: notInList(value) }]
}
