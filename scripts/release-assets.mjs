const PLATFORM_EXTENSIONS = {
  'windows-x64': 'exe',
  'linux-x64': 'tar.gz',
  'macos-arm64': 'zip',
}
const OS_ALIASES = {
  windows: 'windows',
  linux: 'linux',
  darwin: 'macos',
  macos: 'macos',
}

export const CHECKSUM_FILE = 'checksums.txt'

export function assetNames(version, goos, goarch) {
  version = String(version).replace(/^v/, '')
  const os = OS_ALIASES[String(goos).toLowerCase()]
  const arch = goarch === 'amd64' ? 'x64' : goarch === 'arm64' ? 'arm64' : ''
  if (!version || !os || !arch) throw new Error(`unsupported release asset ${goos}/${goarch}`)
  const key = `${os}-${arch}`
  const extension = PLATFORM_EXTENSIONS[key]
  if (!extension) throw new Error(`unsupported release asset ${goos}/${goarch}`)
  return `evergate_${version}_${os}_${arch}.${extension}`
}

export function releaseAssetNames(version) {
  return {
    windows: assetNames(version, 'windows', 'amd64'),
    macOS: assetNames(version, 'darwin', 'arm64'),
    linux: assetNames(version, 'linux', 'amd64'),
    checksums: CHECKSUM_FILE,
  }
}

export function publicReleaseAssetNames(version) {
  const names = releaseAssetNames(version)
  return {
    windows: names.windows,
    linux: names.linux,
    checksums: names.checksums,
  }
}
