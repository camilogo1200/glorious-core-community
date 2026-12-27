// Included in [Code]. Community stays per-user. Only the machine Run
// change needs elevation. No user-controlled command is passed to the helper.
const
  NeedAdmin = 1;
  StartupFailed = 2;
  StillRunning = 4;
  Updating = 8;

var
  SwitchToCommunity: Boolean;

procedure CurPageChanged(CurPageID: Integer);
begin
  if CurPageID = wpSelectTasks then
    WizardForm.NextButton.Caption := SetupMessage(msgButtonInstall);
end;

procedure PlanHandoff;
begin
  // Never disturb a manually started firmware/calibration session during
  // a silent upgrade. An interactive reinstallation can reapply the choice.
  SwitchToCommunity := WizardIsTaskSelected('startup') and
    (not WizardSilent or not FileExists(ExpandConstant('{app}\installed.txt')));
end;

function SwitchController: Integer;
#ifndef TestID
var
  Helper: String;
  Flags, Code: Integer;
#endif
begin
#ifdef TestID
  // No vendor-facing executable is even embedded in a test installer.
  Log('Test handoff requested');
  Result := 0;
#else
  Result := StartupFailed or StillRunning;
  try
    ExtractTemporaryFile('CommunitySetupHelper.exe');
    Helper := ExpandConstant('{tmp}\CommunitySetupHelper.exe');
    if not Exec(Helper, '--user', ExpandConstant('{tmp}'), SW_HIDE, ewWaitUntilTerminated, Flags) then exit;
    if (Flags < 0) or (Flags > 15) then exit;
    Result := Flags;
    if (Flags and NeedAdmin) <> 0 then begin
      // Never prompt an unattended session. A silent first installation
      // launched by an administrator can still apply the machine change.
      if WizardSilent and not IsAdmin then exit;
      if ShellExec('runas', Helper, '--machine', ExpandConstant('{tmp}'), SW_HIDE, ewWaitUntilTerminated, Code)
        and (Code = 0) then
        Result := Flags - NeedAdmin;
    end;
  except
    Log('Failed to switch controllers: ' + GetExceptionMessage);
  end;
#endif
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  Flags: Integer;
  Notice: String;
begin
  if (CurStep <> ssPostInstall) or not SwitchToCommunity then exit;
  Flags := SwitchController;
  Log('CORE handoff result: ' + IntToStr(Flags));
  if Flags = 0 then exit;
  Notice := 'Community is installed. Glorious CORE is still available for firmware and calibration.';
  if (Flags and (NeedAdmin or StartupFailed)) <> 0 then
    Notice := Notice + #13#10#13#10 + 'Setup could not disable every CORE startup entry. Turn off Glorious CORE in Windows Settings > Apps > Startup, or rerun Setup and allow the administrator prompt.';
  if (Flags and Updating) <> 0 then
    Notice := Notice + #13#10#13#10 + 'A firmware updater is running. Finish the update before quitting CORE from its tray icon.'
  else if (Flags and StillRunning) <> 0 then
    Notice := Notice + #13#10#13#10 + 'CORE may still be running. Quit it from the Windows tray. Community resumes keyboard access automatically.';
  Log(Notice);
  SuppressibleMsgBox(Notice, mbInformation, MB_OK, IDOK);
end;
