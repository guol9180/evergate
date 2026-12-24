#ifndef AppVersion
  #define AppVersion "0.0.0-dev"
#endif
#ifndef SourceExe
  #define SourceExe "..\bin\evergate-windows-amd64.exe"
#endif
#ifndef OutputDir
  #define OutputDir "..\release-installer"
#endif
#ifndef ProgramRoot
  #define ProgramRoot "{localappdata}\Programs\EverGate"
#endif
#ifndef AppDataRoot
  #define AppDataRoot "{localappdata}\EverGate"
#endif
#ifndef SetupAppId
  #define SetupAppId "{{67AE737E-F141-45CB-A535-52DA6953F1F4}"
#endif
#ifndef RegistryRoot
  #define RegistryRoot "Software\EverGate"
#endif
#ifndef RunValueName
  #define RunValueName "EverGate"
#endif
#ifndef GroupName
  #define GroupName "EverGate"
#endif

[Setup]
AppId={#SetupAppId}
AppName=EverGate
AppVersion={#AppVersion}
AppVerName=EverGate {#AppVersion}
AppPublisher=EverGate
AppPublisherURL=https://github.com/imhgl/evergate
AppSupportURL=https://github.com/imhgl/evergate/issues
AppUpdatesURL=https://github.com/imhgl/evergate/releases
DefaultDirName={#ProgramRoot}
DefaultGroupName={#GroupName}
DisableDirPage=yes
DisableProgramGroupPage=yes
UsePreviousAppDir=no
UsePreviousTasks=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
OutputDir={#OutputDir}
OutputBaseFilename=evergate_{#AppVersion}_windows_x64
SetupIconFile=..\web\public\favicon.ico
UninstallDisplayIcon={app}\evergate.exe
LicenseFile=..\LICENSE
Compression=lzma2
SolidCompression=yes
WizardStyle=modern dynamic
CloseApplications=yes
RestartApplications=no
VersionInfoProductName=EverGate

[Languages]
#ifdef UseChineseLanguage
Name: "chinesesimp"; MessagesFile: "compiler:Languages\ChineseSimplified.isl"
#else
Name: "english"; MessagesFile: "compiler:Default.isl"
#endif

[Tasks]
Name: "autostart"; Description: "登录 Windows 时自动启动 EverGate"; GroupDescription: "启动选项："; Flags: unchecked

[Files]
Source: "{#SourceExe}"; DestDir: "{app}"; DestName: "evergate.exe"; Flags: ignoreversion

[Icons]
Name: "{group}\{#GroupName}"; Filename: "{app}\evergate.exe"

[Registry]
Root: HKCU; Subkey: "{#RegistryRoot}"; ValueType: string; ValueName: "InstallDir"; ValueData: "{app}"; Flags: uninsdeletevalue
Root: HKCU; Subkey: "{#RegistryRoot}"; ValueType: string; ValueName: "ConfigPath"; ValueData: "{#AppDataRoot}\evergate.yml"; Flags: uninsdeletevalue
Root: HKCU; Subkey: "{#RegistryRoot}"; ValueType: string; ValueName: "DataDir"; ValueData: "{#AppDataRoot}\data"; Flags: uninsdeletevalue
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "{#RunValueName}"; ValueData: """{app}\evergate.exe"" --autostart"; Tasks: autostart; Flags: uninsdeletevalue

[Run]
Filename: "{app}\evergate.exe"; Description: "立即启动 EverGate"; Flags: nowait postinstall; Check: IsFreshInstall
Filename: "{app}\evergate.exe"; Parameters: "--autostart"; Description: "立即启动 EverGate"; Flags: nowait postinstall skipifsilent; Check: IsUpgrade

[Code]
var
  InstallStatePage: TOutputMsgWizardPage;
  UpgradeInstall: Boolean;

function InitializeSetup(): Boolean;
begin
  UpgradeInstall := FileExists(ExpandConstant('{#ProgramRoot}\evergate.exe'));
  Result := True;
end;

function ConfigPath: String;
begin
  Result := ExpandConstant('{#AppDataRoot}\evergate.yml');
end;

function DataDir: String;
begin
  Result := ExpandConstant('{#AppDataRoot}\data');
end;

function IsUpgrade: Boolean;
begin
  Result := UpgradeInstall;
end;

function IsFreshInstall: Boolean;
begin
  Result := not UpgradeInstall;
end;

procedure InitializeWizard;
begin
  if IsUpgrade then
    InstallStatePage := CreateOutputMsgPage(wpLicense,
      '安装状态', '检测到现有 EverGate',
      '将升级 ' + ExpandConstant('{#ProgramRoot}') + ' 中的程序。' + #13#10#13#10 +
      '配置与数据库固定在 ' + ExpandConstant('{#AppDataRoot}') + '，升级不会覆盖或删除已有数据。')
  else
    InstallStatePage := CreateOutputMsgPage(wpLicense,
      '安装状态', '准备首次安装',
      'EverGate 将安装到 ' + ExpandConstant('{#ProgramRoot}') + '。' + #13#10#13#10 +
      '配置与数据库会创建在 ' + ExpandConstant('{#AppDataRoot}') + '。');
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep = ssPostInstall then
  begin
    ForceDirectories(ExpandConstant('{#AppDataRoot}'));
    ForceDirectories(DataDir);
  end;
end;

// 文件存在才复制；返回主库是否复制成功（不存在的 WAL / SHM 不算失败）
function CopyIfExists(Src, DstDir: String): Boolean;
begin
  Result := True;
  if FileExists(Src) then
    Result := FileCopy(Src, AddBackslash(DstDir) + ExtractFileName(Src), False);
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  DeleteUserData, BackupFirst, BackupFailed: Boolean;
  BackupDir, Stamp: String;
begin
  if CurUninstallStep = usPostUninstall then
  begin
    // 此时 CloseApplications 已关闭托盘进程，数据库处于静止状态；要备份也只在这里复制才是可靠快照
    DeleteUserData := False;
    if not UninstallSilent then
      DeleteUserData := MsgBox(
        '是否同时删除 EverGate 配置和数据库？' + #13#10#13#10 +
        '配置文件：' + ConfigPath + #13#10 +
        '数据目录：' + DataDir + #13#10#13#10 +
        '选择“否”将保留这些数据。',
        mbConfirmation, MB_YESNO) = IDYES;
    if DeleteUserData then
    begin
      // 升级前的自动备份也在数据目录里，会一并删除：删除前给一次备份到数据目录之外的机会
      BackupFirst := False;
      if not UninstallSilent then
        BackupFirst := MsgBox(
          '删除前是否先把数据库和配置备份到桌面？' + #13#10#13#10 +
          '备份将保存到：' + ExpandConstant('{userdesktop}') + '\EverGate-backup\<时间>\' + #13#10#13#10 +
          '备份里的上游 key 仍是 master_key 加密的密文，恢复到其他机器需要同一份配置文件（evergate.yml）。',
          mbConfirmation, MB_YESNO) = IDYES;
      BackupFailed := False;
      if BackupFirst then
      begin
        Stamp := GetDateTimeString('yyyy-mm-dd_hh-nn', '-', ':');
        BackupDir := ExpandConstant('{userdesktop}') + '\EverGate-backup\' + Stamp;
        if ForceDirectories(BackupDir) then
        begin
          // WAL / SHM 在非正常退出时会残留，连同主库一起复制才是一致快照
          if not CopyIfExists(DataDir + '\evergate.db', BackupDir) then
          begin
            MsgBox('数据库备份失败，数据未删除：' + #13#10 + BackupDir, mbError, MB_OK);
            BackupFailed := True;
          end
          else
          begin
            CopyIfExists(DataDir + '\evergate.db-wal', BackupDir);
            CopyIfExists(DataDir + '\evergate.db-shm', BackupDir);
            CopyIfExists(ConfigPath, BackupDir);
            MsgBox('已备份到：' + #13#10 + BackupDir, mbInformation, MB_OK);
          end;
        end
        else
        begin
          MsgBox('无法创建备份目录，数据未删除：' + #13#10 + BackupDir, mbError, MB_OK);
          BackupFailed := True;
        end;
      end;
      // 备份失败就不删：宁可留下数据目录，也不能让用户以为有备份
      if not BackupFailed then
      begin
        DeleteFile(ConfigPath);
        DelTree(DataDir, True, True, True);
      end;
    end;
  end;
end;
