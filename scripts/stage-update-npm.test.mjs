import assert from 'node:assert/strict'
import { mkdtempSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import test from 'node:test'
import { stageUpdatePackage, updateAssetNames } from './stage-update-npm.mjs'

test('stage update npm package requires every platform asset', async () => {
  const root = mkdtempSync(path.join(os.tmpdir(), 'evergate-update-npm-'))
  try {
    const version = '0.4.0'
    const names = updateAssetNames(version)
    const release = path.join(root, 'release')
    mkdirSync(release)
    for (const name of [names.windows, names.linux, names.macOS, names.checksums]) {
      writeFileSync(path.join(release, name), name)
    }
    const output = path.join(root, 'staged')
    const result = await stageUpdatePackage(version, release, output)
    assert.deepEqual(result.artifacts, [names.windows, names.linux, names.macOS, names.checksums])
    for (const alias of [
      `evergate_${version}_windows_amd64_setup.exe`,
      `evergate_${version}_linux_amd64.tar.gz`,
      `evergate_${version}_macos_arm64_setup.dmg`,
      `evergate_${version}_checksums.txt`,
    ]) {
      assert.ok(readFileSync(path.join(output, 'artifacts', alias)))
    }
    const pkg = JSON.parse(readFileSync(path.join(output, 'package.json'), 'utf8'))
    assert.equal(pkg.name, '@heguoliang/evergate-updates')
    assert.equal(pkg.version, version)

    assert.equal(result.artifacts.length, 4)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

test('stage update npm package rejects missing required assets', async () => {
  const root = mkdtempSync(path.join(os.tmpdir(), 'evergate-update-npm-'))
  try {
    await assert.rejects(
      () => stageUpdatePackage('0.4.0', path.join(root, 'missing'), path.join(root, 'out')),
      /ENOENT/,
    )
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})
