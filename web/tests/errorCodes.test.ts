import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import test from 'node:test'
import { dict } from '../src/lib/i18n.ts'

const root = join(process.cwd(), '..')

/** Go 侧出现的全部稳定 code：admin 的 fail(c, …, "code", …)、FailCode(...) 与 importFailure 字面量。 */
function goCodes(): Set<string> {
  const codes = new Set<string>()
  const files = [
    ...readdirSync(join(root, 'internal/admin'))
      .filter((name) => name.endsWith('.go') && !name.endsWith('_test.go'))
      .map((name) => join(root, 'internal/admin', name)),
    // SPA 兜底 404（未注册的 /admin/api 路径）走 c.JSON 直接写 code，不在 admin 的 fail() 体系内
    ...readdirSync(join(root, 'internal/server'))
      .filter((name) => name.endsWith('.go') && !name.endsWith('_test.go'))
      .map((name) => join(root, 'internal/server', name)),
    join(root, 'internal/relay/playground.go'),
  ]
  const patterns = [/\bfail\(c, [^,]+, "([a-z_]+)", /g, /FailCode\(c, [^,]+, "([a-z_]+)", /g, /code: "([a-z_]+)"/g, /"code": "([a-z_]+)"/g]
  for (const file of files) {
    const src = readFileSync(file, 'utf8')
    for (const pattern of patterns) for (const match of src.matchAll(pattern)) codes.add(match[1])
  }
  return codes
}

/**
 * relay 侧能落到请求日志 / 管理台的稳定码（T174）：writeOpenAIError 的 code、令牌治理与限流的拒绝码、
 * 轨迹字面量、return (status, code) 形态的治理 / 结算码，以及 retry.ErrorKind 常量。
 */
function relayCodes(): Set<string> {
  const codes = new Set<string>()
  const sources = (dir: string) =>
    readdirSync(join(root, dir))
      .filter((name) => name.endsWith('.go') && !name.endsWith('_test.go'))
      .map((name) => readFileSync(join(root, dir, name), 'utf8'))
  const patterns = [
    /\bwriteOpenAIError\(c,\s*[^,]+,\s*[^,]+,\s*"([a-z_]+)"/g,
    /\breject(?:Token|RateLimit)\(c,(?:\s*[^,]+,){2,4}\s*"([a-z_]+)"/g,
    /\bappendTrace\([^,]+,\s*"([a-z_]+)"/g,
    /\b(?:ErrorType|errType|nativeErrType|convertErrType):\s*"([a-z_]+)"/g,
    /\breturn\s+http\.Status\w+,\s*"([a-z_]+)"/g,
    /\breturn\s+"((?:usage_|quota_|client_disconnected)[a-z_]*)",/g,
    /\bKind\w+\s+ErrorKind\s*=\s*"([a-z_]+)"/g,
    // 轨迹过程标记常量（熔断跳过 / 原生优先后移）
    /\btrace[A-Z]\w*\s*=\s*"([a-z_]+)"/g,
  ]
  for (const src of [...sources('internal/relay'), ...sources('internal/retry')]) {
    for (const pattern of patterns) for (const match of src.matchAll(pattern)) codes.add(match[1])
  }
  return codes
}

test('every relay error code has zh and en copy and a kind badge mapping (T174)', () => {
  const formatSrc = readFileSync(join(process.cwd(), 'src/lib/format.ts'), 'utf8')
  const kindBlock = /export const kindKeys[^{]*\{([\s\S]*?)\n\}/.exec(formatSrc)?.[1] ?? ''
  const mapped = new Set([...kindBlock.matchAll(/^ {2}([a-z_]+): 'kind\.[a-z_]+',$/gm)].map((match) => match[1]))
  const zh = dict['zh-CN'] as Record<string, string>
  const en = dict.en as Record<string, string>
  const codes = relayCodes()
  assert.ok(codes.size > 30, `expected the relay code list, got ${codes.size}`)
  for (const code of codes) {
    assert.ok(mapped.has(code), `kindKeys does not map relay code ${code}`)
    assert.ok(zh[`kind.${code}`], `zh-CN missing kind.${code}`)
    assert.ok(en[`kind.${code}`], `en missing kind.${code}`)
  }
})

test('every backend error code has zh and en copy and a frontend mapping (T109 ③)', () => {
  const errorsSrc = readFileSync(join(process.cwd(), 'src/lib/errors.ts'), 'utf8')
  const mapped = new Set([...errorsSrc.matchAll(/^ {2}([a-z_]+): 'error\.[a-z_]+',$/gm)].map((match) => match[1]))
  const zh = dict['zh-CN'] as Record<string, string>
  const en = dict.en as Record<string, string>
  const codes = goCodes()
  assert.ok(codes.size > 50, `expected the full code list, got ${codes.size}`)
  for (const code of codes) {
    assert.ok(zh[`error.${code}`], `zh-CN missing error.${code}`)
    assert.ok(en[`error.${code}`], `en missing error.${code}`)
    assert.ok(mapped.has(code), `errors.ts does not map ${code}`)
  }
  for (const code of mapped) assert.ok(codes.has(code), `errors.ts maps unknown code ${code}`)
})
