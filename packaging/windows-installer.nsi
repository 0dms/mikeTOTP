; Windows installer for the current user, so it needs no administrator rights
; and the app can update itself. Built by the workflow:
;   makensis -DVERSION=1.2.3 packaging/windows-installer.nsi
; It expects the unpacked releases in dist/files-amd64 and dist/files-arm64.
Unicode true
!ifndef VERSION
  !error "Pass -DVERSION=x.y.z"
!endif
!include MUI2.nsh
!include LogicLib.nsh
!include x64.nsh

!define UNINSTALL "Software\Microsoft\Windows\CurrentVersion\Uninstall\mikeTOTP"

Name "mikeTOTP"
OutFile "..\dist\mikeTOTP-v${VERSION}-windows-setup.exe"
RequestExecutionLevel user
InstallDir "$LOCALAPPDATA\Programs\mikeTOTP"
InstallDirRegKey HKCU "${UNINSTALL}" "InstallLocation"
SetCompressor /SOLID lzma
VIProductVersion "${VERSION}.0"

!define MUI_COMPONENTSPAGE_NODESC
!define MUI_FINISHPAGE_RUN "$INSTDIR\mikeTOTP-tray.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Start mikeTOTP (its lock icon appears near the clock)"
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

VIAddVersionKey "ProductName" "mikeTOTP"
VIAddVersionKey "FileDescription" "mikeTOTP installer"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "mikeTOTP"

; Stops unless the program file can be replaced, which fails while it runs.
!macro RequireClosed file
  ${If} ${FileExists} "$INSTDIR\${file}"
    ${Do}
      ClearErrors
      FileOpen $0 "$INSTDIR\${file}" a
      ${IfNot} ${Errors}
        FileClose $0
        ${ExitDo}
      ${EndIf}
      MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "mikeTOTP is running. Choose Quit in its tray menu, then Retry." /SD IDCANCEL IDRETRY +3
      SetErrorLevel 2
      Abort "mikeTOTP is still running."
    ${Loop}
  ${EndIf}
!macroend

Function .onInit
  ${IfNot} ${RunningX64}
    MessageBox MB_OK|MB_ICONSTOP "mikeTOTP needs 64-bit Windows." /SD IDOK
    SetErrorLevel 2
    Quit
  ${EndIf}
FunctionEnd

Section "mikeTOTP" main
  SectionIn RO
  !insertmacro RequireClosed "mikeTOTP.exe"
  !insertmacro RequireClosed "mikeTOTP-tray.exe"
  SetOutPath "$INSTDIR"
  ${If} ${IsNativeARM64}
    File "..\dist\files-arm64\mikeTOTP.exe"
    File "..\dist\files-arm64\mikeTOTP-tray.exe"
  ${Else}
    File "..\dist\files-amd64\mikeTOTP.exe"
    File "..\dist\files-amd64\mikeTOTP-tray.exe"
  ${EndIf}
  File "..\README.md"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  CreateShortcut "$SMPROGRAMS\mikeTOTP.lnk" "$INSTDIR\mikeTOTP-tray.exe"
  WriteRegStr HKCU "${UNINSTALL}" "DisplayName" "mikeTOTP"
  WriteRegStr HKCU "${UNINSTALL}" "DisplayIcon" "$INSTDIR\mikeTOTP-tray.exe"
  WriteRegStr HKCU "${UNINSTALL}" "Publisher" "mikeTOTP"
  WriteRegStr HKCU "${UNINSTALL}" "URLInfoAbout" "https://github.com/0dms/mikeTOTP"
  WriteRegStr HKCU "${UNINSTALL}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${UNINSTALL}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINSTALL}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL}" "NoRepair" 1
SectionEnd

Section /o "Start when I sign in" startup
  CreateShortcut "$SMSTARTUP\mikeTOTP.lnk" "$INSTDIR\mikeTOTP-tray.exe"
SectionEnd

; Accounts and their secrets are kept. Only known files are deleted, as the
; user may have chosen a folder with other content.
Section "Uninstall"
  !insertmacro RequireClosed "mikeTOTP.exe"
  !insertmacro RequireClosed "mikeTOTP-tray.exe"
  Delete "$SMPROGRAMS\mikeTOTP.lnk"
  Delete "$SMSTARTUP\mikeTOTP.lnk"
  Delete "$INSTDIR\mikeTOTP.exe"
  Delete "$INSTDIR\mikeTOTP-tray.exe"
  Delete "$INSTDIR\README.md"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "${UNINSTALL}"
SectionEnd
