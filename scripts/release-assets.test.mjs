import assert from 'node:assert/strict'
import test from 'node:test'
import { assetNames, publicReleaseAssetNames, releaseAssetNames } from './release-gate.mjs'

test('release assets use the short standard name matrix', () => {
  assert.deepEqual(releaseAssetNames('0.19.0'), {
    windows: 'evergate_0.19.0_windows_x64.exe',
    macOS: 'evergate_0.19.0_macos_arm64.zip',
    linux: 'evergate_0.19.0_linux_x64.tar.gz',
    checksums: 'checksums.txt',
  })
  assert.equal(assetNames('0.19.0', 'windows', 'amd64'), 'evergate_0.19.0_windows_x64.exe')
  assert.throws(() => assetNames('0.19.0', 'windows', 'arm64'), /unsupported release asset/)
})

test('public release assets exclude macOS system packages', () => {
  assert.deepEqual(publicReleaseAssetNames('0.19.1'), {
    windows: 'evergate_0.19.1_windows_x64.exe',
    linux: 'evergate_0.19.1_linux_x64.tar.gz',
    checksums: 'checksums.txt',
  })
})

for (const [goos, goarch, expected] of [
  ['windows', 'amd64', 'evergate_0.19.0_windows_x64.exe'],
  ['linux', 'amd64', 'evergate_0.19.0_linux_x64.tar.gz'],
  ['darwin', 'arm64', 'evergate_0.19.0_macos_arm64.zip'],
]) {
  test(`asset matrix accepts ${goos}/${goarch}`, () => {
    assert.equal(assetNames('0.19.0', goos, goarch), expected)
  })
}
