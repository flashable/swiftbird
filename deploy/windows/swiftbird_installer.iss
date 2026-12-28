#define MyAppName "飞羽加速"
#define MyAppFullName "飞羽加速 SwiftBird"
#define MyAppVersion "1.0.11"
#define MyAppPublisher "飞羽加速 SwiftBird"
#define MyAppExeName "SwiftBird.exe"
#define ReleaseDir "..\..\apps\client-flutter\build\windows\x64\runner\Release"

[Setup]
AppId={{B4E73E3A-6A7F-4D3C-9F60-845D0E6B2A11}
AppName={#MyAppName}
AppVerName={#MyAppName} {#MyAppVersion}
AppVersion={#MyAppVersion}
AppPublisher={#MyAppPublisher}
DefaultDirName={autopf}\SwiftBird
DefaultGroupName={#MyAppName}
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
OutputDir=..\..\deploy\dist\windows-installer
OutputBaseFilename=飞羽加速-{#MyAppVersion}-Windows-x64-Setup
SetupIconFile=..\..\apps\client-flutter\windows\runner\resources\app_icon.ico
UninstallDisplayIcon={app}\{#MyAppExeName}
UninstallDisplayName={#MyAppFullName}
Compression=lzma2/ultra64
SolidCompression=yes
WizardStyle=modern
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
CloseApplications=yes
RestartApplications=no

[Languages]
Name: "chinesesimplified"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "创建桌面快捷方式(&D)"; GroupDescription: "附加图标:"

[Files]
Source: "{#ReleaseDir}\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{autoprograms}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"; IconFilename: "{app}\{#MyAppExeName}"
Name: "{autodesktop}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"; IconFilename: "{app}\{#MyAppExeName}"; Tasks: desktopicon

[Run]
Filename: "{app}\{#MyAppExeName}"; Description: "立即启动 {#MyAppName}"; Flags: nowait postinstall skipifsilent

[Code]
function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  ResultCode: Integer;
begin
  Exec('taskkill.exe', '/F /IM SwiftBird.exe /IM swiftbird-core.exe /IM sing-box.exe', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  Result := '';
end;
