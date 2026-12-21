; Builds LocalSitesSetup.exe. Run through scripts/build-windows.sh, which passes:
;   VERSION, NUMBERS (the same as four numbers), PARTS (compiled programs and
;   icon), OUT (where to write the installer)
;
; It installs for the current person only, so Windows doesn't ask for an
; administrator here. The app asks once, when someone sets up .start addresses.

Unicode true
ManifestDPIAware true
SetCompressor /SOLID lzma
RequestExecutionLevel user

!include MUI2.nsh
!include x64.nsh
!include WinVer.nsh

!define APP "Local Sites"
!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APP}"
!define RUN_KEY "Software\Microsoft\Windows\CurrentVersion\Run"

Name "${APP}"
OutFile "${OUT}"
InstallDir "$LOCALAPPDATA\Programs\${APP}"
BrandingText "${APP} ${VERSION}"
ShowInstDetails nevershow
ShowUninstDetails nevershow

VIProductVersion "${NUMBERS}"
VIAddVersionKey ProductName "${APP}"
VIAddVersionKey FileDescription "${APP} Setup"
VIAddVersionKey FileVersion "${VERSION}"
VIAddVersionKey ProductVersion "${VERSION}"
VIAddVersionKey LegalCopyright ""

!define MUI_ICON "${PARTS}/icon.ico"
!define MUI_UNICON "${PARTS}/icon.ico"
!define MUI_ABORTWARNING
!define MUI_WELCOMEFINISHPAGE_BITMAP "${PARTS}/side.bmp"

!define MUI_WELCOMEPAGE_TITLE "Open local projects by name"
!define MUI_WELCOMEPAGE_TEXT "Local Sites will install for your Windows account.$\r$\n$\r$\nUpdating? Save your work first. Setup closes Local Sites and stops its running projects. Your project files and settings stay in place.$\r$\n$\r$\nAfter installation, you can allow .start addresses or open projects from the app without changing address settings."
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES

!define MUI_FINISHPAGE_TITLE "Local Sites is installed"
!define MUI_FINISHPAGE_TEXT "Open Local Sites from the Start menu. Choose Set up addresses to use names like my-app.start in your browser. Windows asks for permission at that step.$\r$\n$\r$\nChoose Import project to add your first folder."
!define MUI_FINISHPAGE_RUN "$INSTDIR\Local Sites.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Open Local Sites"
!insertmacro MUI_PAGE_FINISH

!define MUI_UNCONFIRMPAGE_TEXT_TOP "This stops running projects and removes Local Sites. Your project folders stay where they are."
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"

Function .onInit
  ${IfNot} ${AtLeastWin10}
    MessageBox MB_OK|MB_ICONSTOP "Local Sites needs Windows 10 or later." /SD IDOK
    Abort
  ${EndIf}
  ${IfNot} ${RunningX64}
  ${AndIfNot} ${IsNativeARM64}
    MessageBox MB_OK|MB_ICONSTOP "Local Sites needs a 64-bit version of Windows." /SD IDOK
    Abort
  ${EndIf}
FunctionEnd

; Closes the window, then lets the launcher stop its projects before files change.
!macro CloseRunning
  nsExec::Exec '"$SYSDIR\taskkill.exe" /F /IM "Local Sites.exe"'
  Pop $0
  ${If} ${FileExists} "$INSTDIR\localsites.exe"
    nsExec::Exec '"$INSTDIR\localsites.exe" quit'
    Pop $0
    Sleep 2500
  ${EndIf}
!macroend

Section
  SetDetailsPrint textonly
  DetailPrint "Closing any running copy of Local Sites…"
  !insertmacro CloseRunning
  DetailPrint "Installing Local Sites for your account…"
  SetOutPath "$INSTDIR"
  ${If} ${IsNativeARM64}
    File "${PARTS}/arm64/Local Sites.exe"
    File "${PARTS}/arm64/localsites.exe"
  ${Else}
    File "${PARTS}/amd64/Local Sites.exe"
    File "${PARTS}/amd64/localsites.exe"
  ${EndIf}
  RMDir /r "$INSTDIR\Licenses"
  SetOutPath "$INSTDIR\Licenses"
  File /r "${PARTS}/Licenses/*"
  SetOutPath "$INSTDIR"
  ; Remove the internal checklist left by earlier beta installers.
  Delete "$INSTDIR\Test checklist.txt"
  ; A launcher from the earlier zip would keep running the old code.
  nsExec::Exec '"$INSTDIR\localsites.exe" quit'
  Pop $0
  ${If} $0 == 0
    Sleep 2500
  ${EndIf}

  DetailPrint "Adding Local Sites to the Start menu…"
  CreateShortcut "$SMPROGRAMS\${APP}.lnk" "$INSTDIR\Local Sites.exe"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayName" "${APP}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\Local Sites.exe"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "Publisher" "${APP}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${UNINSTALL_KEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "EstimatedSize" 33000
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoRepair" 1
SectionEnd

Section Uninstall
  nsExec::Exec '"$SYSDIR\taskkill.exe" /F /IM "Local Sites.exe"'
  Pop $0
  ; The .start rule belongs to the whole PC, so Windows asks before removing it.
  addresses:
  ClearErrors
  ExecWait '"$INSTDIR\Local Sites.exe" --remove-addresses' $0
  ${If} ${Errors}
  ${OrIf} $0 != 0
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "The rule for .start names is still on this PC. Choose Retry and allow the change to remove it, or Cancel to leave it. It only affects names ending in .start." /SD IDCANCEL IDRETRY addresses
  ${EndIf}
  !insertmacro CloseRunning
  DeleteRegValue HKCU "${RUN_KEY}" "${APP}"
  DeleteRegKey HKCU "${UNINSTALL_KEY}"
  Delete "$SMPROGRAMS\${APP}.lnk"
  Delete "$INSTDIR\Local Sites.exe"
  Delete "$INSTDIR\localsites.exe"
  RMDir /r "$INSTDIR\Licenses"
  Delete "$INSTDIR\Test checklist.txt"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR" ; only when nothing else is in it
  RMDir /r "$LOCALAPPDATA\${APP}\WebView"
  RMDir "$LOCALAPPDATA\${APP}"

  MessageBox MB_YESNO|MB_ICONQUESTION|MB_DEFBUTTON2 "Delete your project list and logs too?$\r$\n$\r$\nYour project folders stay where they are either way." /SD IDNO IDNO keep
    Delete "$APPDATA\${APP}\projects.sqlite*"
    Delete "$APPDATA\${APP}\project-*.log"
    Delete "$APPDATA\${APP}\launcher.lock"
    Delete "$APPDATA\${APP}\launcher.sock"
    Delete "$APPDATA\${APP}\appearance"
    RMDir "$APPDATA\${APP}"
  keep:
SectionEnd
