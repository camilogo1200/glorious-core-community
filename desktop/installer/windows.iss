#define Product "Glorious Core Community"
#define Binary "GloriousCoreCommunity.exe"
#ifndef Version
  #error Supply Version from desktop/version.txt
#endif
#ifdef TestID
  ; The integration test uses a disposable installation and a private test key.
  #define Identity TestID
  #define StartupKey "Software\" + TestID
  #ifndef TestPayload
    #error Supply the isolated test payload
  #endif
  #define Payload TestPayload
#else
  #define Identity "GloriousCoreCommunity"
  #define StartupKey "Software\Microsoft\Windows\CurrentVersion\Run"
  #ifdef BuildPayload
    #define Payload BuildPayload
  #else
    #define Payload "..\..\bin\" + Binary
  #endif
#endif

[Setup]
AppId={#Identity}
AppName={#Product}
AppVersion={#Version}
AppPublisher=Glorious Core Community contributors
AppMutex={#Identity}.Desktop
SetupMutex={#Identity}.Setup
DefaultDirName={localappdata}\Programs\{#Product}
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
DisableDirPage=yes
DisableProgramGroupPage=yes
DisableReadyPage=yes
UsePreviousTasks=yes
CloseApplications=no
RestartApplications=no
WizardStyle=modern dynamic
SetupIconFile=..\..\design\icon\GMMK-Lighting.ico
UninstallDisplayIcon={app}\{#Binary}
UninstallDisplayName={#Product}
VersionInfoVersion={#Version}.0
VersionInfoProductName={#Product}
VersionInfoDescription={#Product} Setup
OutputDir=..\..\bin
OutputBaseFilename=GloriousCoreCommunity-{#Version}-windows-x64-Setup
Compression=lzma2/fast
SolidCompression=yes

[Messages]
SelectTasksLabel2=With Windows startup enabled, Setup closes Glorious CORE and disables its sign-in launch. A system-wide entry affects all users and may require administrator approval. CORE stays installed for firmware and calibration. Finish any updates and calibration before installing.
SetupAppRunningError=Choose Quit from the {#Product} system tray menu before installing. Then click OK to continue or Cancel to exit.
UninstallAppRunningError=Choose Quit from the {#Product} system tray menu before uninstalling. Then click OK to continue or Cancel to exit.

[Tasks]
Name: "startup"; Description: "Start with Windows in the system tray"
#ifdef WithFeed
Name: "updates"; Description: "Download and install verified updates automatically"
#endif

[Files]
#ifndef TestID
Source: "..\..\bin\build-tools\CommunitySetupHelper.exe"; Flags: dontcopy
#endif
Source: "{#Payload}"; DestDir: "{app}"; DestName: "{#Binary}"; Flags: ignoreversion
Source: "..\version.txt"; DestDir: "{app}"; DestName: "installed.txt"; Flags: ignoreversion
#ifdef WithFeed
Source: "..\version.txt"; DestDir: "{app}"; DestName: "automatic-updates.enabled"; Tasks: updates; Flags: ignoreversion
[InstallDelete]
Type: files; Name: "{app}\automatic-updates.enabled"; Tasks: not updates
#endif

[Registry]
Root: HKCU; Subkey: "{#StartupKey}"; ValueType: string; ValueName: "{#Product}"; ValueData: """{app}\{#Binary}"" --tray"; Tasks: startup; Flags: uninsdeletevalue
Root: HKCU; Subkey: "{#StartupKey}"; ValueType: none; ValueName: "{#Product}"; Tasks: not startup; Flags: deletevalue
#ifdef TestID
Root: HKCU; Subkey: "{#StartupKey}"; Flags: uninsdeletekeyifempty
#endif

[UninstallDelete]
Type: files; Name: "{app}\CommunityUpdate.exe"

#ifndef TestID
[Icons]
Name: "{userprograms}\{#Product}"; Filename: "{app}\{#Binary}"; WorkingDir: "{app}"

[Run]
Filename: "{app}\{#Binary}"; Parameters: "--tray"; Description: "Start {#Product} in the system tray"; Flags: postinstall nowait skipifsilent
Filename: "{app}\{#Binary}"; Parameters: "--tray"; Flags: nowait skipifnotsilent; Check: ResumeTray
#endif

[Code]
#include "core.iss"

function ResumeTray: Boolean;
begin
  Result := ExpandConstant('{param:RESUMETRAY|0}') = '1';
end;

function HasWebView(Root: Integer): Boolean;
var
  V: String;
begin
  Result := RegQueryStringValue(Root,
    'Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}', 'pv', V)
    and (V <> '') and (V <> '0.0.0.0');
end;

function InitializeSetup: Boolean;
begin
  Result := HasWebView(HKLM32) or HasWebView(HKCU);
  if not Result then
    SuppressibleMsgBox('Install Microsoft Edge WebView2 Runtime from https://developer.microsoft.com/microsoft-edge/webview2/ and run Setup again.', mbError, MB_OK, IDOK);
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  Installed, Offered: Int64;
begin
  Result := '';
  if GetPackedVersion(ExpandConstant('{app}\{#Binary}'), Installed)
      and StrToVersion('{#Version}.0', Offered)
      and (ComparePackedVersion(Installed, Offered) > 0) then
    Result := 'A newer version of {#Product} is already installed.';
  if WizardIsTaskSelected('startup') and (Length(ExpandConstant('"{app}\{#Binary}" --tray')) > 260) then
    Result := 'The path is too long for Windows sign-in. Go back and turn off Start with Windows.';
  if Result = '' then PlanHandoff;
end;
