; Rouse Host Windows Installer Script (Inno Setup 6)
; Traditional Chinese language file source:
;   https://github.com/jrsoftware/issrc/blob/main/Files/Languages/ChineseTraditional.isl

#ifndef MyAppVersion
  #define MyAppVersion "0.0.0-dev"
#endif

#ifndef MyNumericVersion
  #define MyNumericVersion "0.0.0.0"
#endif

[Setup]
AppId={{8F6C2B9A-4D3E-4C1A-9E7B-5A2F1C8D3E4B}
AppName=Rouse Host
AppVersion={#MyAppVersion}
AppVerName=Rouse Host {#MyAppVersion}
AppPublisher=Rouse
VersionInfoVersion={#MyNumericVersion}
VersionInfoProductName=Rouse Host
VersionInfoProductTextVersion={#MyAppVersion}
VersionInfoDescription=Rouse Host 安裝程式
DefaultDirName={autopf}\Rouse
UsePreviousAppDir=no
DisableDirPage=yes
DisableProgramGroupPage=yes
PrivilegesRequired=admin
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
SetupIconFile=rouse-host-setup.ico
UninstallDisplayName=Rouse Host
UninstallDisplayIcon={app}\rouse-host.exe
OutputDir=..\..\dist
OutputBaseFilename=RouseHost-Setup-{#MyAppVersion}
Compression=lzma2/ultra64
SolidCompression=yes
WizardStyle=modern
CloseApplications=no

[Languages]
Name: "chinesetraditional"; MessagesFile: "languages\ChineseTraditional.isl"

[Files]
Source: "..\dist\rouse-host.exe"; DestDir: "{app}"; Flags: ignoreversion; AfterInstall: RunPostCopySteps

[Registry]
Root: HKLM; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "RouseHost"; ValueData: """{app}\rouse-host.exe"""; Flags: uninsdeletevalue

[Icons]
Name: "{commonprograms}\Rouse Host"; Filename: "{app}\rouse-host.exe"; IconFilename: "{app}\rouse-host.exe"

[Run]
Filename: "{app}\rouse-host.exe"; Parameters: "{code:GetLaunchParams}"; Description: "立即啟動 Rouse Host"; Flags: nowait postinstall runasoriginaluser

[Code]
var
  IsFirstInstall: Boolean;

function ExecHidden(const FileName, Params: String; var ResultCode: Integer): Boolean;
begin
  Result := Exec(FileName, Params, '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  TmpExe: String;
  AppDir: String;
  LegacyDir: String;
  ResultCode: Integer;
begin
  Result := '';
  AppDir := ExpandConstant('{app}');
  LegacyDir := ExpandConstant('{autopf}\WolAgent');

  // Detect fresh install before --init-config creates/migrates config.json
  IsFirstInstall :=
    (not FileExists(ExpandConstant('{commonappdata}\Rouse\config.json'))) and
    (not FileExists(ExpandConstant('{commonappdata}\WolAgent\config.json'))) and
    (not FileExists(LegacyDir + '\appsettings.json')) and
    (not FileExists(AppDir + '\appsettings.json'));

  // Extract the new rouse-host.exe to temp so upgrading from Go or legacy .NET works cleanly
  ExtractTemporaryFile('rouse-host.exe');
  TmpExe := ExpandConstant('{tmp}\rouse-host.exe');

  // 1. Gracefully stop any running rouse-host.exe or legacy wolagent.exe (10s timeout -> force stop)
  if not ExecHidden(TmpExe, '--quit', ResultCode) then
  begin
    Result := '無法執行 rouse-host.exe --quit，請稍後重試。';
    Exit;
  end;
  if ResultCode <> 0 then
  begin
    Result := '結束執行中的 Rouse Host／WolAgent 失敗（錯誤代碼 ' + IntToStr(ResultCode) + '），安裝已中止。';
    Exit;
  end;
end;

procedure RunPostCopySteps;
var
  TargetExe: String;
  AppDir: String;
  ResultCode: Integer;
begin
  AppDir := ExpandConstant('{app}');
  TargetExe := ExpandConstant('{app}\rouse-host.exe');

  // 2. Initialize or migrate C:\ProgramData\Rouse\config.json (copies legacy WolAgent config.json or migrates appsettings.json)
  if (not ExecHidden(TargetExe, '--init-config', ResultCode)) or (ResultCode <> 0) then
  begin
    RaiseException('初始化設定檔（--init-config）失敗（錯誤代碼 ' + IntToStr(ResultCode) + '），安裝已中止。');
  end;

  // 3. Clean up legacy .NET and Go WolAgent installations (processes, Run keys, firewall rules, files, and old ProgramData\WolAgent)
  if (not ExecHidden(TargetExe, '--cleanup-legacy "' + AppDir + '"', ResultCode)) or (ResultCode <> 0) then
  begin
    RaiseException('清理舊版 WolAgent 殘留項目（--cleanup-legacy）失敗（錯誤代碼 ' + IntToStr(ResultCode) + '），安裝已中止。');
  end;

  // 4. Add Private-profile-only firewall rules (TCP 47800 + ICMPv4 Echo type 8)
  if (not ExecHidden(TargetExe, '--firewall add "' + TargetExe + '"', ResultCode)) or (ResultCode <> 0) then
  begin
    RaiseException('設定 Windows 防火牆規則（--firewall add）失敗（錯誤代碼 ' + IntToStr(ResultCode) + '），安裝已中止。');
  end;
end;

function GetLaunchParams(Param: String): String;
begin
  if IsFirstInstall then
    Result := '--open-pair'
  else
    Result := '';
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  TargetExe: String;
  ResultCode: Integer;
  DataDir: String;
  LogDir: String;
  LocalAppDir: String;
begin
  if CurUninstallStep = usUninstall then
  begin
    TargetExe := ExpandConstant('{app}\rouse-host.exe');
    if FileExists(TargetExe) then
    begin
      ExecHidden(TargetExe, '--quit', ResultCode);
      ExecHidden(TargetExe, '--firewall remove', ResultCode);
    end;

    // Clean HKCU StartupApproved\Run entry left by tray toggle or Task Manager
    RegDeleteValue(
      HKEY_CURRENT_USER,
      'Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run',
      'RouseHost'
    );
  end
  else if CurUninstallStep = usPostUninstall then
  begin
    if not UninstallSilent then
    begin
      DataDir := ExpandConstant('{commonappdata}\Rouse');
      if DirExists(DataDir) then
      begin
        if MsgBox(
          '是否同時刪除設定（包含 API Key 與 HTTPS 憑證）？刪除後手機需要重新配對。',
          mbConfirmation,
          MB_YESNO or MB_DEFBUTTON2
        ) = IDYES then
        begin
          DelTree(DataDir, True, True, True);
        end;
      end;

      LogDir := ExpandConstant('{localappdata}\Rouse\logs');
      LocalAppDir := ExpandConstant('{localappdata}\Rouse');
      if DirExists(LogDir) then
      begin
        if MsgBox(
          '是否同時刪除日誌檔案（' + LogDir + '）？',
          mbConfirmation,
          MB_YESNO or MB_DEFBUTTON2
        ) = IDYES then
        begin
          DelTree(LogDir, True, True, True);
          RemoveDir(LocalAppDir);
        end;
      end;
    end;
  end;
end;
