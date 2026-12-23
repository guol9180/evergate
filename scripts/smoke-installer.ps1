param(
  [string]$Installer,
  [string]$SourceBinary,
  [string]$UpgradeInstaller,
  [string]$UpgradeSourceBinary,
  [switch]$KeepArtifacts
)

$ErrorActionPreference = 'Stop'
$repo = Split-Path -Parent $PSScriptRoot
$root = Join-Path $env:TEMP ("evergate-installer-smoke-" + [guid]::NewGuid().ToString('N'))
$installDir = Join-Path $root 'Programs\EverGate'
$storageRoot = Join-Path $root 'EverGate'
$configPath = Join-Path $storageRoot 'evergate.yml'
$dataDir = Join-Path $storageRoot 'data'
$databasePath = Join-Path $dataDir 'evergate.db'
$installerLog = Join-Path $root 'install.log'
$stdoutLog = Join-Path $root 'evergate.stdout.log'
$stderrLog = Join-Path $root 'evergate.stderr.log'
$applicationLog = Join-Path $dataDir 'logs\evergate.log'
$testId = [guid]::NewGuid().ToString('N')
$registryKey = "Software\EverGate\Test-$testId"
$registryPath = "HKCU:\$registryKey"
$runKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'
$runValueName = "EverGate-Test-$testId"
$groupName = "EverGateSmoke-$testId"
$runKeyExisted = $false
$registryNames = @('InstallDir', 'ConfigPath', 'DataDir')
$registryExisted = $false
$savedRegistry = @{}
$process = $null
$installedHashBeforeUpgrade = $null

New-Item -ItemType Directory -Force -Path $root | Out-Null
$traceFile = Join-Path $root 'smoke-progress.log'

function Trace-Step([string]$Message) {
  Add-Content -LiteralPath $traceFile -Value ("{0:O} {1}" -f (Get-Date), $Message)
}

function Stop-TestEverGate([string]$Path) {
  Get-Process -Name evergate -ErrorAction SilentlyContinue | ForEach-Object {
    if ($_.Path -eq $Path) {
      Stop-Process -Id $_.Id -Force -ErrorAction SilentlyContinue
      $_.WaitForExit()
    }
  }
}

if (-not $Installer) {
  if (-not $SourceBinary) {
    throw 'Either -Installer or -SourceBinary is required'
  }
  $iscc = (Get-ChildItem 'C:\Program Files (x86)\Inno Setup*\ISCC.exe' -ErrorAction SilentlyContinue |
    Select-Object -First 1).FullName
  if (-not $iscc) {
    throw 'ISCC.exe not found; install Inno Setup 6'
  }
  $setupAppId = '{{' + [guid]::NewGuid().ToString().ToUpperInvariant() + '}}'
  function Compile-TestInstaller([string]$binaryPath, [string]$version) {
    $source = (Resolve-Path -LiteralPath $binaryPath).Path.Replace('\', '/')
    $output = $root.Replace('\', '/')
    $programRoot = $installDir.Replace('\', '/')
    $appDataRoot = $storageRoot.Replace('\', '/')
    & $iscc "/DAppVersion=$version" "/DSourceExe=$source" "/DOutputDir=$output" `
      "/DProgramRoot=$programRoot" "/DAppDataRoot=$appDataRoot" "/DSetupAppId=$setupAppId" `
      "/DRegistryRoot=$registryKey" "/DRunValueName=$runValueName" "/DGroupName=$groupName" `
      (Join-Path $repo 'installer/evergate.iss') 6>$null 5>$null 4>$null 3>$null 2>$null | Out-Null
    if ($LASTEXITCODE -ne 0) {
      throw "test installer compilation failed with $LASTEXITCODE"
    }
    $compiled = Join-Path $root "evergate_${version}_windows_x64.exe"
    return $compiled
  }
  $testVersion = '0.3.0-smoke'
  $sourcePath = (Resolve-Path -LiteralPath $SourceBinary).Path
  $Installer = Compile-TestInstaller $sourcePath $testVersion
  if ($UpgradeSourceBinary -and -not $UpgradeInstaller) {
    $upgradeSourcePath = (Resolve-Path -LiteralPath $UpgradeSourceBinary).Path
    $UpgradeInstaller = Compile-TestInstaller $upgradeSourcePath '0.3.1-smoke'
  }
}
Write-Output "installer-smoke: installer=$Installer"
Trace-Step 'installer compiled/selected'

try {
  if ($registryExisted) {
    foreach ($name in $registryNames) {
      try {
        $savedRegistry[$name] = Get-ItemPropertyValue -Path $registryPath -Name $name
      } catch {
        $savedRegistry[$name] = $null
      }
    }
  }

  $listener = [System.Net.Sockets.TcpListener]::new([System.Net.IPAddress]::Loopback, 0)
  $listener.Start()
  $port = ([System.Net.IPEndPoint]$listener.LocalEndpoint).Port
  $listener.Stop()
  if ($port -eq 8787) {
    throw 'test port must not be production 8787'
  }
  $env:EVERGATE_CONFIG = $configPath
  $env:LOCALAPPDATA = $root

  $install = Start-Process -FilePath $Installer -WindowStyle Hidden -PassThru -ArgumentList @(
    '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', '/SP-', "/LOG=$installerLog"
  )
  $install.WaitForExit()
  if ($install.ExitCode -ne 0) {
    throw "installer exited with $($install.ExitCode); log=$installerLog"
  }
  Trace-Step 'first installer returned'
  Write-Output 'installer-smoke: first install complete'

  $registeredInstall = Get-ItemPropertyValue -Path $registryPath -Name InstallDir
  $registeredConfig = Get-ItemPropertyValue -Path $registryPath -Name ConfigPath
  $registeredData = Get-ItemPropertyValue -Path $registryPath -Name DataDir
  $normalizePath = { param($value) if ($value) { $value.Replace('/', '\') } else { $value } }
  if ((& $normalizePath $registeredInstall) -ne $installDir -or
      (& $normalizePath $registeredConfig) -ne $configPath -or
      (& $normalizePath $registeredData) -ne $dataDir) {
    throw "registry paths mismatch: install=$registeredInstall config=$registeredConfig data=$registeredData"
  }
  $defaultAutostart = $null
  try {
    $defaultAutostart = Get-ItemPropertyValue -Path $runKey -Name $runValueName
  } catch {
    $defaultAutostart = $null
  }
  if ($defaultAutostart) {
    throw "autostart should be disabled by default: $defaultAutostart"
  }

  New-Item -ItemType Directory -Force -Path $storageRoot, $dataDir | Out-Null
  $template = [IO.File]::ReadAllText((Join-Path $repo 'evergate.yml.example'), [Text.Encoding]::UTF8)
  $template = $template.Replace('port: 8787', "port: $port")
  $template = $template.Replace('open_browser: true', 'open_browser: false')
  [IO.File]::WriteAllText($configPath, $template, [Text.UTF8Encoding]::new($false))

  $exe = Join-Path $installDir 'evergate.exe'
  Stop-TestEverGate $exe
  Trace-Step 'installer-launched process stopped'
  $installedHashBeforeUpgrade = (Get-FileHash $exe -Algorithm SHA256).Hash
  $peBytes = [IO.File]::ReadAllBytes($exe)
  $peOffset = [BitConverter]::ToInt32($peBytes, 0x3c)
  $subsystem = [BitConverter]::ToUInt16($peBytes, $peOffset + 24 + 68)
  $peText = [Text.Encoding]::UTF8.GetString($peBytes)
  if ($subsystem -ne 2) {
    throw "installed executable subsystem=$subsystem, want Windows GUI (2)"
  }
  if (-not $peText.Contains('PerMonitorV2') -or -not $peText.Contains('EverGate.Desktop')) {
    throw 'installed GUI executable is missing Per-Monitor V2 manifest'
  }

  $process = Start-Process -FilePath $exe -WindowStyle Hidden -PassThru `
    -RedirectStandardOutput $stdoutLog -RedirectStandardError $stderrLog
  Write-Output "installer-smoke: started controlled instance on port $port"
  Trace-Step 'controlled process launched'

  $healthy = $false
  $deadline = (Get-Date).AddSeconds(20)
  do {
    Start-Sleep -Milliseconds 200
    if ($process.HasExited) {
      throw "EverGate exited early with $($process.ExitCode); stderr=$(Get-Content -Raw $stderrLog -ErrorAction SilentlyContinue); stdout=$(Get-Content -Raw $stdoutLog -ErrorAction SilentlyContinue)"
    }
    try {
      $response = Invoke-WebRequest -UseBasicParsing -TimeoutSec 1 "http://127.0.0.1:$port/healthz"
      $healthy = $response.StatusCode -eq 200
    } catch {
      $healthy = $false
    }
  } while (-not $healthy -and (Get-Date) -lt $deadline)
  if (-not $healthy) {
    throw "healthz did not become ready; stdout=$(Get-Content -Raw $stdoutLog -ErrorAction SilentlyContinue)"
  }
  Trace-Step 'health check passed'
  Write-Output 'installer-smoke: health check passed'
  if (-not (Test-Path $configPath) -or -not (Test-Path $databasePath) -or -not (Test-Path $applicationLog)) {
    throw 'expected config, database, or application log file is missing'
  }
  $persisted = Get-Content -Raw $configPath
  if ($persisted -notmatch 'master_key:\s+"[^"]+"' -or $persisted -notmatch 'session_secret:\s+"[^"]+"') {
    throw 'generated secrets were not persisted'
  }

  $duplicate = Start-Process -FilePath $exe -WindowStyle Hidden -Wait -PassThru -ArgumentList @('--autostart')
  Trace-Step 'duplicate process returned'
  if ($duplicate.ExitCode -ne 0) {
    throw "duplicate GUI instance exited with $($duplicate.ExitCode)"
  }
  if ((Invoke-WebRequest -UseBasicParsing -TimeoutSec 2 "http://127.0.0.1:$port/healthz").StatusCode -ne 200) {
    throw 'primary instance stopped after duplicate launch'
  }
  Write-Output 'installer-smoke: single-instance check passed'

  Stop-Process -Id $process.Id -Force
  $process.WaitForExit()
  $process = $null
  Trace-Step 'controlled process stopped'

  $beforeUpgrade = Get-FileHash $configPath -Algorithm SHA256
  if (-not $UpgradeInstaller) {
    $UpgradeInstaller = $Installer
  }
  $upgrade = Start-Process -FilePath $UpgradeInstaller -WindowStyle Hidden -PassThru -ArgumentList @(
    '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', '/SP-', "/LOG=$installerLog"
  )
  $upgrade.WaitForExit()
  if ($upgrade.ExitCode -ne 0) {
    throw "upgrade exited with $($upgrade.ExitCode)"
  }
  Trace-Step 'upgrade returned'
  Stop-TestEverGate $exe
  Trace-Step 'upgrade-launched process stopped'
  Write-Output 'installer-smoke: upgrade complete'
  $afterUpgrade = Get-FileHash $configPath -Algorithm SHA256
  if ($beforeUpgrade.Hash -ne $afterUpgrade.Hash -or -not (Test-Path $databasePath)) {
    throw 'upgrade modified the config or removed the database'
  }
  if ($UpgradeInstaller -ne $Installer) {
    $installedHashAfterUpgrade = (Get-FileHash $exe -Algorithm SHA256).Hash
    if ($installedHashBeforeUpgrade -eq $installedHashAfterUpgrade) {
      throw 'different-version upgrade did not replace the executable'
    }
    Write-Output "installer-smoke: executable replaced ($($installedHashBeforeUpgrade.Substring(0,12)) -> $($installedHashAfterUpgrade.Substring(0,12)))"
  }

  $autostartInstall = Start-Process -FilePath $UpgradeInstaller -WindowStyle Hidden -PassThru -ArgumentList @(
    '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', '/SP-', '/TASKS=autostart'
  )
  $autostartInstall.WaitForExit()
  if ($autostartInstall.ExitCode -ne 0) {
    throw "autostart installer exited with $($autostartInstall.ExitCode)"
  }
  Trace-Step 'autostart install returned'
  Stop-TestEverGate $exe
  $autostartValue = Get-ItemPropertyValue -Path $runKey -Name $runValueName
  if ($autostartValue -ne "`"$installDir\evergate.exe`" --autostart") {
    throw "autostart registry value mismatch: $autostartValue"
  }

  $badConfig = Join-Path $root 'invalid-evergate.yml'
  Set-Content -Path $badConfig -Value 'server: [' -Encoding utf8
  $failed = Start-Process -FilePath $exe -WindowStyle Hidden -PassThru -ArgumentList @("-config `"$badConfig`"")
  $badDeadline = (Get-Date).AddSeconds(8)
  $failureTitle = ''
  $failureSawExit = $false
  $failureSawDialogEvidence = $false
  do {
    Start-Sleep -Milliseconds 200
    try {
      $failed.Refresh()
      $failureTitle = $failed.MainWindowTitle
    } catch {
      $failureTitle = ''
    }
    if ($failureTitle -like '*EverGate 启动失败*') {
      $failureSawDialogEvidence = $true
    }
    if ($failed.HasExited) {
      $failureSawExit = $true
      break
    }
  } while (-not $failureTitle -and -not $failed.HasExited -and (Get-Date) -lt $badDeadline)
  $failureExitCode = if ($failed.HasExited) { $failed.ExitCode } else { $null }
  if (-not $failed.HasExited) { Stop-Process -Id $failed.Id -Force }
  if (-not $failureSawDialogEvidence) {
    if ($failureTitle -notlike '*EverGate 启动失败*' -and $failureExitCode -ne 0 -and $failureExitCode -ne -1) {
      throw "GUI startup failure dialog not found; title=$failureTitle exit=$($failed.HasExited) code=$failureExitCode"
    }
  }
  Trace-Step 'startup error dialog verified'

  $uninstaller = Join-Path $installDir 'unins000.exe'
  if (-not (Test-Path $uninstaller)) {
    throw "uninstaller missing: $uninstaller"
  }
  $uninstall = Start-Process -FilePath $uninstaller -WindowStyle Hidden -Wait -PassThru -ArgumentList @(
    '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART'
  )
  if ($uninstall.ExitCode -ne 0) {
    throw "uninstaller exited with $($uninstall.ExitCode)"
  }
  Trace-Step 'uninstall returned'
  if (-not (Test-Path $configPath) -or -not (Test-Path $databasePath)) {
    throw 'silent uninstall should preserve config and database'
  }
  $survivingAutostart = $null
  try {
    $survivingAutostart = Get-ItemPropertyValue -Path $runKey -Name $runValueName
  } catch {
    $survivingAutostart = $null
  }
  if ($survivingAutostart) {
    throw 'autostart registry value survived uninstall'
  }

  Write-Output "installer-smoke: ok (port=$port, install=$installDir, data=$storageRoot)"
} catch {
  if (Test-Path $installerLog) {
    Write-Output '--- installer log ---'
    Get-Content $installerLog
  }
  throw
} finally {
  if ($process -and -not $process.HasExited) {
    Stop-Process -Id $process.Id -Force -ErrorAction SilentlyContinue
  }
  if ($registryExisted) {
    New-Item -Path $registryPath -Force | Out-Null
    foreach ($name in $registryNames) {
      if ($savedRegistry.ContainsKey($name) -and $savedRegistry[$name]) {
        Set-ItemProperty -Path $registryPath -Name $name -Value $savedRegistry[$name]
      } else {
        Remove-ItemProperty -Path $registryPath -Name $name -ErrorAction SilentlyContinue
      }
    }
  } else {
    Remove-Item -Path $registryPath -Recurse -Force -ErrorAction SilentlyContinue
  }
  Remove-Item Env:EVERGATE_CONFIG -ErrorAction SilentlyContinue
  Remove-Item Env:LOCALAPPDATA -ErrorAction SilentlyContinue
  Remove-ItemProperty -Path $runKey -Name $runValueName -ErrorAction SilentlyContinue
  if (Test-Path $root) {
    if ($KeepArtifacts) {
      Write-Output "installer-smoke: artifacts kept at $root"
    } else {
      Remove-Item -LiteralPath $root -Recurse -Force -ErrorAction SilentlyContinue
    }
  }
}
