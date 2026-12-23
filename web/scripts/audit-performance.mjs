#!/usr/bin/env node
// 前端性能预算：只读 dist 产物，避免把构建体积或分包策略悄悄退化。
// 阈值是回归上限，不是性能目标；真实浏览器体验仍由 layout-audit 与手工验证覆盖。
import { readdir, readFile } from 'node:fs/promises'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { gzipSync } from 'node:zlib'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const assets = path.join(root, 'dist', 'assets')
const limits = {
  entryJS: 140 * 1024,
  entryCSS: 30 * 1024,
  largestPageJS: 120 * 1024,
  totalJS: 2_200 * 1024,
}
const sourceLimits = {
  pageLines: 800,
  largestPageLines: 760,
}

const files = (await readdir(assets)).filter((name) => name.endsWith('.js') || name.endsWith('.css'))
const sizes = new Map()
for (const name of files) {
  const raw = await readFile(path.join(assets, name))
  sizes.set(name, { raw: raw.length, gzip: gzipSync(raw).length })
}

const failures = []
const entry = [...sizes.entries()].find(([name]) => /^index-.*\.js$/.test(name))
if (!entry) failures.push('dist 缺少入口 index-*.js')
else if (entry[1].gzip > limits.entryJS) failures.push(`入口 JS gzip ${entry[1].gzip} > ${limits.entryJS}`)

const css = [...sizes.entries()].find(([name]) => /^index-.*\.css$/.test(name))
if (css && css[1].gzip > limits.entryCSS) failures.push(`入口 CSS gzip ${css[1].gzip} > ${limits.entryCSS}`)

const pageChunks = [...sizes.entries()].filter(([name]) =>
  /^(Channels|Logs|Playground|Usage|Settings|Dashboard|Tokens|ModelAliases)-.*\.js$/.test(name),
)
for (const [name, size] of pageChunks) {
  if (size.gzip > limits.largestPageJS) failures.push(`${name} gzip ${size.gzip} > ${limits.largestPageJS}`)
}

const totalJS = [...sizes.values()].reduce((sum, size) => sum + size.gzip, 0)
if (totalJS > limits.totalJS) failures.push(`全部 JS/CSS gzip 合计 ${totalJS} > ${limits.totalJS}`)

const pagesDir = path.join(root, 'src', 'pages')
const pageFiles = (await readdir(pagesDir)).filter((name) => name.endsWith('.tsx'))
const pageLines = []
for (const name of pageFiles) {
  const text = await readFile(path.join(pagesDir, name), 'utf8')
  const lines = text.split(/\r?\n/).length - (text.endsWith('\n') ? 1 : 0)
  pageLines.push([name, lines])
  if (lines > sourceLimits.pageLines) failures.push(`${name} ${lines} 行 > ${sourceLimits.pageLines}`)
}
const largestPage = pageLines.sort((a, b) => b[1] - a[1])[0]
if (largestPage && largestPage[1] > sourceLimits.largestPageLines)
  failures.push(`最大页面 ${largestPage[0]} ${largestPage[1]} 行 > ${sourceLimits.largestPageLines}`)

const slowPage = [...pageChunks].sort((a, b) => b[1].gzip - a[1].gzip).slice(0, 5)
if (failures.length) {
  console.error(failures.join('\n'))
  process.exitCode = 1
} else {
  const sizesKB = (value) => `${(value / 1024).toFixed(1)}KB`
  console.log(
    `audit-performance: passed (entry JS ${sizesKB(entry[1].gzip)}, CSS ${sizesKB(css?.[1].gzip ?? 0)}, total ${sizesKB(totalJS)})`,
  )
  console.log(`top page chunks: ${slowPage.map(([name, size]) => `${name} ${sizesKB(size.gzip)}`).join(', ')}`)
  console.log(`page source: ${largestPage?.[0]} ${largestPage?.[1]} lines`)
}
