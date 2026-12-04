#!/usr/bin/env node
// npm Trusted Publishing 官方要求 npm CLI ≥ 11.5.1（Node ≥ 22.14）；actions/setup-node 的 Node 22 自带 10.x，
// 开启 NPM_TRUSTED_PUBLISHING 时发布前显式升级并校验：npm 10 不做 OIDC 交换，publish 会因无凭据失败。
import { execFileSync } from 'node:child_process'
import process from 'node:process'
import { pathToFileURL } from 'node:url'

export const MINIMUM_NPM_CLI = '11.5.1'

/** 语义版本门槛：按 major.minor.patch 逐段比较；与门槛同号的预发布版视为不满足。 */
export function meetsMinimum(version, minimum = MINIMUM_NPM_CLI) {
  const parse = (value) => value.split('-')[0].split('.').map(Number)
  const actual = parse(version)
  const required = parse(minimum)
  for (let i = 0; i < 3; i += 1) {
    if (actual[i] !== required[i]) return actual[i] > required[i]
  }
  return !version.includes('-')
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  // 装进 runner 的 tool cache（setup-node 目录用户可写，无需 sudo）
  execFileSync('npm', ['install', '-g', 'npm@11'], { stdio: ['ignore', 'ignore', 'inherit'] })
  const version = execFileSync('npm', ['--version'], { encoding: 'utf8' }).trim()
  if (!meetsMinimum(version)) {
    console.error(`npm CLI ${version} is below the Trusted Publishing minimum ${MINIMUM_NPM_CLI}`)
    process.exit(1)
  }
  console.log(`npm CLI ${version}`)
}
