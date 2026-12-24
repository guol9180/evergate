export function shouldReloadAfterUpdate(started: boolean, current: string, target: string): boolean {
  if (!started) return false
  const normalize = (value: string) => value.trim().replace(/^v/, '')
  const normalizedTarget = normalize(target)
  return normalizedTarget !== '' && normalize(current) === normalizedTarget
}
