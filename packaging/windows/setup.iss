; Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
; SPDX-License-Identifier: GPL-2.0-only
;
; The installer of HD Satelit Mirror for Windows (Inno Setup 6.3 or newer): one window, one click, then the program opens. For the person at
; the computer only, so Windows asks for no permission. Made by build.py.
;   ISCC.exe /DVersion=0.8.3 /DSource=<folder with the program> /DOutput=<folder> setup.iss

[Setup]
AppId={{5D0C6A37-8B1E-4F6B-9C42-6E2F7A914D83}
AppName=HD Satelit Mirror
AppVersion={#Version}
AppVerName=HD Satelit Mirror {#Version}
AppPublisher=Monea Software / HD Satelit
AppPublisherURL=https://stb.hdsatelit.com/mirror/
AppSupportURL=https://stb.hdsatelit.com/forum/
AppUpdatesURL=https://stb.hdsatelit.com/mirror/
VersionInfoVersion={#Version}
DefaultDirName={autopf}\HD Satelit Mirror
OutputDir={#Output}
OutputBaseFilename=HDSatelit-Mirror-{#Version}-Windows-x64
Compression=lzma2/ultra64
SolidCompression=yes
LZMAUseSeparateProcess=yes
MinVersion=10.0
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=commandline
; the program is asked to leave by us (PrepareToInstall); nobody has to look for a window
CloseApplications=no
RestartApplications=no
UninstallDisplayName=HD Satelit Mirror
UninstallDisplayIcon={app}\hdsatelit-mirror.exe
SetupIconFile={#Source}\icon.ico
WizardStyle=modern
WizardSmallImageFile={#Source}\setup-small.bmp
ShowLanguageDialog=no
LanguageDetectionMethod=uilanguage
UsePreviousLanguage=no
DisableWelcomePage=yes
DisableDirPage=yes
DisableProgramGroupPage=yes
DisableReadyPage=yes
DisableFinishedPage=yes

#include "languages.iss"

[Files]
Source: "{#Source}\*"; DestDir: "{app}"; Excludes: "icon.ico,setup-small.bmp"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "{#Source}\LICENSE.txt"; Flags: dontcopy

[Icons]
Name: "{autoprograms}\HD Satelit Mirror"; Filename: "{app}\hdsatelit-mirror.exe"; Check: Icons
Name: "{autodesktop}\HD Satelit Mirror"; Filename: "{app}\hdsatelit-mirror.exe"; Check: DesktopIcon

[Run]
; one click only: when everything is in its place the program opens by itself
Filename: "{app}\hdsatelit-mirror.exe"; Flags: nowait skipifsilent

[UninstallDelete]
; what the program has written for itself: the receiver, the window, the journal
Type: filesandordirs; Name: "{userappdata}\HDSatelitMirror"

[Code]
const
  EVENT_MODIFY_STATE = 2;
  SW_RESTORE = 9;
  Leave = 'Local\HDSatelitMirror.leave';
  Mine = 'Local\HDSatelitMirror.setup';

function OpenEvent(Access: LongWord; Inherit: BOOL; Name: String): THandle; external 'OpenEventW@kernel32.dll stdcall';
function SetEvent(H: THandle): BOOL; external 'SetEvent@kernel32.dll stdcall';
function CloseHandle(H: THandle): BOOL; external 'CloseHandle@kernel32.dll stdcall';
function ShowWindow(W: HWND; How: Integer): BOOL; external 'ShowWindow@user32.dll stdcall';
function SetForegroundWindow(W: HWND): BOOL; external 'SetForegroundWindow@user32.dll stdcall';

var
  Icon: TNewCheckBox;

{ /PROBE = a test on somebody's computer: nothing on the desktop, nothing in the menu }
function Icons: Boolean;
begin
  Result := ExpandConstant('{param:probe|no}') = 'no';
end;

function DesktopIcon: Boolean;
begin
  Result := Icons and ((Icon = nil) or Icon.Checked);
end;

{ a program that has ended still holds its files for a moment, a long one on a busy computer }
procedure WaitForFile(Name: String);
var
  I: Integer;
  S: TFileStream;
begin
  for I := 0 to 150 do
  begin
    if not FileExists(Name) then
      Exit;
    try
      S := TFileStream.Create(Name, fmOpenReadWrite or fmShareExclusive);
      S.Free;
      Exit;
    except
      Sleep(100);
    end;
  end;
end;

procedure WaitForFiles;
begin
  WaitForFile(ExpandConstant('{app}\hdsatelit-mirror.exe'));
  WaitForFile(ExpandConstant('{app}\libmpv-2.dll'));
  WaitForFile(ExpandConstant('{app}\SDL3_ttf.dll'));
  WaitForFile(ExpandConstant('{app}\SDL3.dll'));
end;

{ the program that runs now is asked to leave, and waited for; one that does not listen is stopped: its files cannot be replaced otherwise }
procedure CloseProgram;
var
  H: THandle;
  I, Code: Integer;
begin
  for I := 0 to 60 do
  begin
    H := OpenEvent(EVENT_MODIFY_STATE, False, Leave);
    if H = 0 then
    begin
      WaitForFiles;
      Exit;
    end;
    if I = 0 then
      SetEvent(H);
    CloseHandle(H);
    Sleep(150);
  end;
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/F /IM hdsatelit-mirror.exe', '', SW_HIDE, ewWaitUntilTerminated, Code);
  WaitForFiles;
end;

{ opened a second time: the window that is already there comes to the front, and this one goes away without a word }
function InitializeSetup: Boolean;
var
  W: HWND;
begin
  Result := not CheckForMutexes(Mine);
  if Result then
    CreateMutex(Mine)
  else if not WizardSilent then
  begin
    W := FindWindowByWindowName(FmtMessage(SetupMessage(msgSetupWindowTitle), ['HD Satelit Mirror {#Version}']));
    if W <> 0 then
    begin
      ShowWindow(W, SW_RESTORE);
      SetForegroundWindow(W);
    end;
  end;
end;

procedure ShowLicence(Sender: TObject);
var
  F: TSetupForm;
  M: TNewMemo;
  B: TNewButton;
  T: AnsiString;
begin
  F := CreateCustomForm(ScaleX(560), ScaleY(420), False, False);
  try
    F.Caption := SetupMessage(msgWizardLicense);
    M := TNewMemo.Create(F);
    M.Parent := F;
    M.SetBounds(ScaleX(10), ScaleY(10), F.ClientWidth - ScaleX(20), F.ClientHeight - ScaleY(56));
    M.ReadOnly := True;
    M.ScrollBars := ssVertical;
    M.Font.Name := 'Consolas';
    ExtractTemporaryFile('LICENSE.txt');
    if LoadStringFromFile(ExpandConstant('{tmp}\LICENSE.txt'), T) then
      M.Text := String(T);
    B := TNewButton.Create(F);
    B.Parent := F;
    B.Caption := SetupMessage(msgButtonOK);
    B.SetBounds(F.ClientWidth - ScaleX(100), F.ClientHeight - ScaleY(36), ScaleX(90), ScaleY(26));
    B.ModalResult := mrOk;
    B.Default := True;
    B.Cancel := True;
    F.ActiveControl := B;
    F.ShowModal;
  finally
    F.Free;
  end;
end;

procedure InitializeWizard;
var
  P: TWizardPage;
  Note, Link: TNewStaticText;
begin
  P := CreateCustomPage(wpWelcome, 'HD Satelit Mirror {#Version}', FmtMessage(SetupMessage(msgSetupWindowTitle), ['HD Satelit Mirror']));
  Icon := TNewCheckBox.Create(P);
  Icon.Parent := P.Surface;
  Icon.SetBounds(0, ScaleY(8), P.SurfaceWidth, ScaleY(20));
  Icon.Caption := CustomMessage('CreateDesktopIcon');
  Icon.Checked := True;
  Note := TNewStaticText.Create(P);
  Note.Parent := P.Surface;
  Note.WordWrap := True;
  Note.AutoSize := False;
  Note.SetBounds(0, ScaleY(52), P.SurfaceWidth, ScaleY(36));
  Note.Caption := CustomMessage('accept');
  Link := TNewStaticText.Create(P);
  Link.Parent := P.Surface;
  Link.SetBounds(0, ScaleY(92), P.SurfaceWidth, ScaleY(20));
  Link.Caption := SetupMessage(msgWizardLicense);
  Link.Cursor := crHand;
  Link.Font.Color := clHotLight;
  Link.Font.Style := [fsUnderline];
  Link.OnClick := @ShowLicence;
end;

procedure CurPageChanged(Page: Integer);
begin
  if Page <> wpInstalling then
    WizardForm.NextButton.Caption := SetupMessage(msgButtonInstall);
end;

{ closed means closed: no question that could stay behind another window }
procedure CancelButtonClick(Page: Integer; var Cancel, Confirm: Boolean);
begin
  Confirm := False;
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  CloseProgram;
  Result := '';
end;

function InitializeUninstall: Boolean;
begin
  CloseProgram;
  Result := True;
end;
