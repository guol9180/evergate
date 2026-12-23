#!/usr/bin/env node
// CI 用真实浏览器门禁：构建二进制、启动隔离实例、执行慢接口/CLS 审计并清理临时目录。
import { spawn, spawnSync } from 'node:child_process'
import { mkdtemp, mkdir, rm, writeFile } from 'node:fs/promises'
import { existsSync } from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import process from 'node:process'
import { fileURLToPath } from 'node:url'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..')
const web = path.join(root, 'web')
const temp = await mkdtemp(path.join(os.tmpdir(), 'evergate-layout-ci-'))
const port = 18797
const baseURL = `http://127.0.0.1:${port}`
const binary = path.join(temp, process.platform === 'win32' ? 'evergate.exe' : 'evergate')
const configDir = path.join(temp, 'config', 'evergate')
const dataDir = path.join(temp, 'data')
const configPath = path.join(configDir, 'evergate.yml')
let service

function run(cmd, args, env = process.env, cwd = root) {
  const result = spawnSync(cmd, args, { cwd, env, stdio: 'inherit', shell: process.platform === 'win32' })
  if (result.status !== 0) throw new Error(`${cmd} ${args.join(' ')} failed with ${result.status}`)
}

async function ready() {
  for (let attempt = 0; attempt < 75; attempt++) {
    try {
      const response = await fetch(`${baseURL}/admin/api/auth/setup-status`)
      if (response.ok) return true
    } catch {}
    await new Promise((resolve) => setTimeout(resolve, 200))
  }
  return false
}

try {
  await mkdir(configDir, { recursive: true })
  await mkdir(dataDir, { recursive: true })
  await writeFile(
    configPath,
    `server:\n  port: ${port}\n  host: 127.0.0.1\n  open_browser: false\nstorage:\n  sqlite_path: ${dataDir.replaceAll('\\', '/')}/evergate.db\n`,
  )
  run('go', ['build', '-o', binary, './cmd/evergate'])
  const env = {
    ...process.env,
    EVERGATE_INITIAL_ADMIN_PASSWORD: 'LayoutAudit123!',
    XDG_CONFIG_HOME: path.join(temp, 'config'),
    XDG_DATA_HOME: path.join(temp, 'data'),
  }
  service = spawn(binary, ['-config', configPath], { cwd: temp, env, stdio: ['ignore', 'pipe', 'pipe'], windowsHide: true })
  service.stdout.on('data', () => {})
  service.stderr.on('data', () => {})
  if (!(await ready())) throw new Error('layout-ci service did not start')

  const auditEnv = { ...process.env, EG_AUDIT_PASSWORD: 'LayoutAudit123!', EG_AUDIT_NEW_PASSWORD: 'LayoutAudit456!' }
  const login = await fetch(`${baseURL}/admin/api/auth/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ username: 'admin', password: 'LayoutAudit123!' }),
  })
  if (!login.ok) throw new Error(`layout-ci login failed: ${login.status}`)
  const payload = await login.json()
  if (payload?.data?.must_change_password) {
    const rawCookie = login.headers.getSetCookie?.()[0] || login.headers.get('set-cookie') || ''
    const cookie = rawCookie.split(';', 1)[0]
    const changed = await fetch(`${baseURL}/admin/api/auth/password`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json', Cookie: cookie },
      body: JSON.stringify({ old_password: 'LayoutAudit123!', new_password: 'LayoutAudit456!' }),
    })
    if (!changed.ok) throw new Error(`layout-ci password change failed: ${changed.status}`)
  }
  const secondAuditEnv = { ...auditEnv, EG_AUDIT_PASSWORD: 'LayoutAudit456!', EG_AUDIT_NEW_PASSWORD: '' }
  run(
    process.execPath,
    [
      path.join(web, 'scripts', 'layout-audit.mjs'),
      '--url',
      baseURL,
      '--widths',
      '390,768,1440',
      '--locale',
      'zh',
      '--routes',
      '/',
      '--slow-api-ms',
      '800',
    ],
    secondAuditEnv,
  )
  run(
    process.execPath,
    [
      path.join(web, 'scripts', 'layout-audit.mjs'),
      '--url',
      baseURL,
      '--widths',
      '390,768,1440',
      '--locale',
      'zh',
      '--routes',
      '/logs,/channels',
      '--slow-api-ms',
      '800',
    ],
    secondAuditEnv,
  )
  console.log('layout-ci: passed')
} finally {
  service?.kill()
  if (existsSync(temp)) await rm(temp, { recursive: true, force: true, maxRetries: 5, retryDelay: 200 })
}
