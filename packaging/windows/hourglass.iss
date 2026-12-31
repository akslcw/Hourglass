#ifndef MyAppVersion
  #define MyAppVersion "0.9.4"
#endif

#define MyAppName "沙漏 Hourglass"
#define MyAppExeName "hourglass.exe"
#define MyAppPublisher "akslcw"
#define MyAppURL "https://github.com/akslcw/Hourglass"

[Setup]
AppId={{B4E8C5F0-9D2A-4A7E-8F1B-3C6E9A2D4F10}}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppVerName={#MyAppName} v{#MyAppVersion}
AppPublisher={#MyAppPublisher}
AppPublisherURL={#MyAppURL}
AppSupportURL={#MyAppURL}/issues
AppUpdatesURL={#MyAppURL}/releases
; Default to %LOCALAPPDATA%\Programs\Hourglass (no UAC needed), user can freely pick any drive/folder
DefaultDirName={autopf}\Hourglass
DisableDirPage=no
DefaultGroupName={#MyAppName}
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
OutputDir=..\..\bin
OutputBaseFilename=Hourglass-Setup-{#MyAppVersion}
SetupIconFile=hourglass.ico
UninstallDisplayIcon={app}\{#MyAppExeName}
UninstallDisplayName={#MyAppName}
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
CloseApplications=yes
AppMutex=Local\HourglassSingleInstanceV2

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "autostart"; Description: "开机静默自启（驻留任务栏右下角托盘，不打扰桌面）"; GroupDescription: "附加选项:"
Name: "desktopicon"; Description: "创建桌面快捷方式"; GroupDescription: "附加选项:"; Flags: unchecked

[Files]
Source: "..\..\bin\hourglass-windows-amd64.exe"; DestDir: "{app}"; DestName: "{#MyAppExeName}"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"; Comment: "沙漏 Hourglass — 跨端个人时间账本"
Name: "{autodesktop}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"; Tasks: desktopicon; Comment: "沙漏 Hourglass — 跨端个人时间账本"

[Registry]
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "Hourglass"; ValueData: """{app}\{#MyAppExeName}"" run --addr 127.0.0.1:7468 --background"; Tasks: autostart; Flags: uninsdeletevalue

[Run]
Filename: "{app}\{#MyAppExeName}"; Parameters: "run --addr 127.0.0.1:7468"; Description: "立即启动 沙漏 Hourglass（右下角托盘浮窗）"; Flags: nowait postinstall skipifsilent

[Code]
procedure StopRunningHourglass();
var
  ResultCode: Integer;
begin
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/F /IM hourglass.exe', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  Sleep(350);
end;

procedure MigrateLegacyInstall();
var
  LegacyDir, DataDir, LegacyDB, TargetDB: String;
begin
  LegacyDir := ExpandConstant('{localappdata}\Hourglass');
  DataDir := ExpandConstant('{userappdata}\Hourglass');

  // 1. Safety-first: if a legacy DB exists in %LOCALAPPDATA%\Hourglass and not in %APPDATA%\Hourglass, copy it first.
  LegacyDB := LegacyDir + '\hourglass.db';
  TargetDB := DataDir + '\hourglass.db';
  if FileExists(LegacyDB) and (not FileExists(TargetDB)) then
  begin
    ForceDirectories(DataDir);
    FileCopy(LegacyDB, TargetDB, False);
    if FileExists(LegacyDB + '-wal') then FileCopy(LegacyDB + '-wal', TargetDB + '-wal', False);
    if FileExists(LegacyDB + '-shm') then FileCopy(LegacyDB + '-shm', TargetDB + '-shm', False);
  end;

  // 2. Clean up old v0.x files & bloated Edge widget-profile from %LOCALAPPDATA%\Hourglass
  if FileExists(LegacyDir + '\hourglass.exe') then DeleteFile(LegacyDir + '\hourglass.exe');
  if FileExists(LegacyDir + '\hourglass.ico') then DeleteFile(LegacyDir + '\hourglass.ico');
  if FileExists(LegacyDir + '\uninstall.exe') then DeleteFile(LegacyDir + '\uninstall.exe');
  if DirExists(LegacyDir + '\widget-profile') then DelTree(LegacyDir + '\widget-profile', True, True, True);

  // 3. Remove legacy Uninstall registry key so "Apps & Features" never shows duplicates
  if RegKeyExists(HKEY_CURRENT_USER, 'Software\Microsoft\Windows\CurrentVersion\Uninstall\Hourglass') then
    RegDeleteKeyIncludingSubkeys(HKEY_CURRENT_USER, 'Software\Microsoft\Windows\CurrentVersion\Uninstall\Hourglass');

  // 4. Remove old autostart value (will be cleanly rewritten by [Registry] if autostart task is checked)
  RegDeleteValue(HKEY_CURRENT_USER, 'Software\Microsoft\Windows\CurrentVersion\Run', 'Hourglass');

  // 5. Remove legacy shortcuts named "Hourglass.lnk"
  if FileExists(ExpandConstant('{userdesktop}\Hourglass.lnk')) then
    DeleteFile(ExpandConstant('{userdesktop}\Hourglass.lnk'));
  if FileExists(ExpandConstant('{userprograms}\Hourglass.lnk')) then
    DeleteFile(ExpandConstant('{userprograms}\Hourglass.lnk'));
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  StopRunningHourglass();
  MigrateLegacyInstall();
  Result := '';
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  CacheDir, DataDir: String;
begin
  if CurUninstallStep = usUninstall then
  begin
    StopRunningHourglass();
  end
  else if CurUninstallStep = usPostUninstall then
  begin
    // Always remove WebView2 cache directory
    CacheDir := ExpandConstant('{localappdata}\Hourglass\WebView2');
    if DirExists(CacheDir) then
      DelTree(CacheDir, True, True, True);
    RemoveDir(ExpandConstant('{localappdata}\Hourglass'));

    // Ask user whether to keep or delete personal SQLite data in %APPDATA%\Hourglass
    DataDir := ExpandConstant('{userappdata}\Hourglass');
    if DirExists(DataDir) and (not UninstallSilent) then
    begin
      if MsgBox('是否同时删除本地时间账本数据？' + #13#10 + DataDir + #13#10#13#10 +
                '选择「否」将保留全部历史记录与同步配置，便于日后重装恢复。',
                mbConfirmation, MB_YESNO or MB_DEFBUTTON2) = IDYES then
      begin
        DelTree(DataDir, True, True, True);
      end;
    end;
  end;
end;
