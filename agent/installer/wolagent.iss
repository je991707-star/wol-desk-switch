; WolAgent Windows Installer Script (Inno Setup 6)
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
AppName=WolAgent
AppVersion={#MyAppVersion}
AppVerName=WolAgent {#MyAppVersion}
AppPublisher=WolAgent
VersionInfoVersion={#MyNumericVersion}
VersionInfoProductName=WolAgent
VersionInfoProductTextVersion={#MyAppVersion}
VersionInfoDescription=WolAgent 安裝程式
DefaultDirName={autopf}\WolAgent
DisableDirPage=yes
DisableProgramGroupPage=yes
PrivilegesRequired=admin
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
SetupIconFile=wolagent-setup.ico
UninstallDisplayName=WolAgent
UninstallDisplayIcon={app}\wolagent.exe
OutputDir=..\..\dist
OutputBaseFilename=WolAgent-Setup-{#MyAppVersion}
Compression=lzma2/ultra64
SolidCompression=yes
WizardStyle=modern
CloseApplications=no

[Languages]
Name: "chinesetraditional"; MessagesFile: "languages\ChineseTraditional.isl"

[Files]
Source: "..\dist\wolagent.exe"; DestDir: "{app}"; Flags: ignoreversion; AfterInstall: RunPostCopySteps

[Registry]
Root: HKLM; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "WolAgent"; ValueData: """{app}\wolagent.exe"""; Flags: uninsdeletevalue

[Icons]
Name: "{commonprograms}\WolAgent"; Filename: "{app}\wolagent.exe"; IconFilename: "{app}\wolagent.exe"

[Run]
Filename: "{app}\wolagent.exe"; Parameters: "{code:GetLaunchParams}"; Description: "立即啟動 WolAgent"; Flags: nowait postinstall runasoriginaluser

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
  ResultCode: Integer;
begin
  Result := '';
  AppDir := ExpandConstant('{app}');

  // Detect fresh install before --init-config creates config.json
  IsFirstInstall :=
    (not FileExists(ExpandConstant('{commonappdata}\WolAgent\config.json'))) and
    (not FileExists(AppDir + '\appsettings.json'));

  // Extract the new wolagent.exe to temp so upgrade from either Go or legacy .NET works cleanly
  ExtractTemporaryFile('wolagent.exe');
  TmpExe := ExpandConstant('{tmp}\wolagent.exe');

  // 1. Gracefully stop any running wolagent.exe (10s timeout -> force stop)
  if not ExecHidden(TmpExe, '--quit', ResultCode) then
  begin
    Result := '無法執行 wolagent.exe --quit，請稍後重試。';
    Exit;
  end;
  if ResultCode <> 0 then
  begin
    Result := '結束執行中的 WolAgent 失敗（錯誤代碼 ' + IntToStr(ResultCode) + '），安裝已中止。';
    Exit;
  end;

  // 2. Clean up legacy .NET service, processes, registry Run entries, and legacy binaries
  //    (appsettings.json is preserved until --init-config migrates it)
  if not ExecHidden(TmpExe, '--cleanup-legacy "' + AppDir + '"', ResultCode) then
  begin
    Result := '無法執行 wolagent.exe --cleanup-legacy，請確認權限後重試。';
    Exit;
  end;
  if ResultCode <> 0 then
  begin
    Result := '清理舊版 .NET 服務或殘留檔案失敗（錯誤代碼 ' + IntToStr(ResultCode) + '），安裝已中止。';
    Exit;
  end;
end;

procedure RunPostCopySteps;
var
  TargetExe: String;
  ResultCode: Integer;
begin
  TargetExe := ExpandConstant('{app}\wolagent.exe');

  // 3. Initialize or migrate C:\ProgramData\WolAgent\config.json (deletes legacy appsettings.json afterwards)
  if (not ExecHidden(TargetExe, '--init-config', ResultCode)) or (ResultCode <> 0) then
  begin
    RaiseException('初始化設定檔（--init-config）失敗（錯誤代碼 ' + IntToStr(ResultCode) + '），安裝已中止。');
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
    TargetExe := ExpandConstant('{app}\wolagent.exe');
    if FileExists(TargetExe) then
    begin
      ExecHidden(TargetExe, '--quit', ResultCode);
      ExecHidden(TargetExe, '--firewall remove', ResultCode);
    end;

    // Clean HKCU StartupApproved\Run entry left by tray toggle or Task Manager
    RegDeleteValue(
      HKEY_CURRENT_USER,
      'Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run',
      'WolAgent'
    );
  end
  else if CurUninstallStep = usPostUninstall then
  begin
    if not UninstallSilent then
    begin
      DataDir := ExpandConstant('{commonappdata}\WolAgent');
      if DirExists(DataDir) then
      begin
        if MsgBox(
          '是否同時刪除設定（包含 API Key）？刪除後手機需要重新配對。',
          mbConfirmation,
          MB_YESNO or MB_DEFBUTTON2
        ) = IDYES then
        begin
          DelTree(DataDir, True, True, True);
        end;
      end;

      LogDir := ExpandConstant('{localappdata}\WolAgent\logs');
      LocalAppDir := ExpandConstant('{localappdata}\WolAgent');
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
