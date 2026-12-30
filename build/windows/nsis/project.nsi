# The installer of Cosmic. `wails3 package` makes it: bin\Cosmic-<version>-setup.exe.
#
# It is for one person, so it never asks for an administrator, and Cosmic can
# replace itself later. Two options are for that:
#   /S     asks nothing
#   /OPEN  opens Cosmic afterwards
#
# What is defined here can be given with -D, to try it without touching a real Cosmic.
Unicode true
SetCompressor /SOLID lzma

!define WAILS_INSTALL_SCOPE "user"
!ifndef ARG_WAILS_AMD64_BINARY
    !define ARG_WAILS_AMD64_BINARY "..\..\..\bin\cosmic-download-manager.exe"
!endif
!include "wails_tools.nsh"
!include "MUI2.nsh"
!include "nsDialogs.nsh"

!ifndef DATA_NAME
    !define DATA_NAME "Cosmic" # The folder with the list and the settings.
!endif
!ifndef APP_ID
    !define APP_ID "com.salahovich.cosmic" # The same as in main.go.
!endif
!ifndef OUTPUT
    !define OUTPUT "..\..\..\bin\Cosmic-${INFO_PRODUCTVERSION}-setup.exe"
!endif

Name "${INFO_PRODUCTNAME}"
OutFile "${OUTPUT}"
InstallDir "$LOCALAPPDATA\Programs\${INFO_PRODUCTNAME}"
InstallDirRegKey HKCU "${UNINST_KEY}" "InstallLocation"
SetFont "Segoe UI" 9
BrandingText "${INFO_PRODUCTNAME} ${INFO_PRODUCTVERSION}"
ManifestDPIAware true
ManifestSupportedOS Win10

VIProductVersion "${INFO_PRODUCTVERSION}.0"
VIFileVersion    "${INFO_PRODUCTVERSION}.0"
VIAddVersionKey "CompanyName"     "${INFO_COMPANYNAME}"
VIAddVersionKey "FileDescription" "${INFO_PRODUCTNAME} Setup"
VIAddVersionKey "ProductVersion"  "${INFO_PRODUCTVERSION}"
VIAddVersionKey "FileVersion"     "${INFO_PRODUCTVERSION}"
VIAddVersionKey "LegalCopyright"  "${INFO_COPYRIGHT}"
VIAddVersionKey "ProductName"     "${INFO_PRODUCTNAME}"

!define MUI_ICON "..\icon.ico"
!define MUI_UNICON "..\icon.ico"
!define MUI_ABORTWARNING
!define MUI_WELCOMEFINISHPAGE_BITMAP "side.bmp"

!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_TITLE "${INFO_PRODUCTNAME} is ready"
!define MUI_FINISHPAGE_TEXT "You find it in the Start menu."
!define MUI_FINISHPAGE_RUN "$INSTDIR\${PRODUCT_EXECUTABLE}"
!define MUI_FINISHPAGE_RUN_TEXT "Open ${INFO_PRODUCTNAME}"
# The page has room for a second question, which is meant for a text file.
!define MUI_FINISHPAGE_SHOWREADME ""
!define MUI_FINISHPAGE_SHOWREADME_TEXT "Put an icon on the desktop"
!define MUI_FINISHPAGE_SHOWREADME_FUNCTION desktopIcon
!insertmacro MUI_PAGE_FINISH

UninstPage custom un.askData un.answerData
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

Var askData
Var deleteData

# Ends the Cosmic that is open, and waits until it is gone.
#
# Apps with AI agents have a Cosmic of their own running, which ends when they do.
# It only passes on what an agent asks, so it can go on: Windows does not let
# anybody delete or change its file, but it can get another name.
!macro quit PREFIX
Function ${PREFIX}quit
    IfFileExists "$INSTDIR\${PRODUCT_EXECUTABLE}" 0 free
    again:
    DetailPrint "Closing ${INFO_PRODUCTNAME}"
    ExecWait '"$INSTDIR\${PRODUCT_EXECUTABLE}" --quit'
    StrCpy $1 0
    StrCpy $3 0
    try:
        ClearErrors
        FileOpen $0 "$INSTDIR\${PRODUCT_EXECUTABLE}" a
        IfErrors 0 opened
        # There is one for as long as the real Cosmic is open.
        System::Call 'kernel32::OpenMutexW(i 0x100000, i 0, w "wails-app-${APP_ID}-sim") p .r2'
        StrCmp $2 0 0 open
            # It may still be saving something.
            IntOp $3 $3 + 1
            IntCmp $3 16 free 0 free
            Goto wait
        open:
            System::Call 'kernel32::CloseHandle(p r2)'
        wait:
        IntOp $1 $1 + 1
        Sleep 250
        IntCmp $1 120 0 try
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "${INFO_PRODUCTNAME} is still open. Quit it in its menu next to the clock, then try again." /SD IDCANCEL IDRETRY again
    SetErrorLevel 2
    Abort "${INFO_PRODUCTNAME} is still open."
    opened:
    FileClose $0
    free:
FunctionEnd
!macroend
!insertmacro quit ""
!insertmacro quit "un."

Function .onInit
    !insertmacro wails.checkArchitecture
    SetShellVarContext current
FunctionEnd

Function desktopIcon
    CreateShortcut "$DESKTOP\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"
FunctionEnd

Section
    !insertmacro wails.webview2runtime

    Call quit
    # The old one stays until the new one is complete.
    SetOutPath $INSTDIR
    ClearErrors
    File "/oname=${PRODUCT_EXECUTABLE}.new" "${ARG_WAILS_AMD64_BINARY}"
    IfErrors failed
    # Those of earlier updates, unless an app still uses them.
    Delete "$INSTDIR\${PRODUCT_EXECUTABLE}.old*"
    Delete "$INSTDIR\${PRODUCT_EXECUTABLE}"
    ${If} ${FileExists} "$INSTDIR\${PRODUCT_EXECUTABLE}"
        System::Call 'kernel32::GetTickCount() i .r3'
        Rename "$INSTDIR\${PRODUCT_EXECUTABLE}" "$INSTDIR\${PRODUCT_EXECUTABLE}.old$3"
    ${EndIf}
    ClearErrors
    Rename "$INSTDIR\${PRODUCT_EXECUTABLE}.new" "$INSTDIR\${PRODUCT_EXECUTABLE}"
    IfErrors 0 written
    failed:
        Delete "$INSTDIR\${PRODUCT_EXECUTABLE}.new"
        SetErrorLevel 2
        Abort "The files could not be written."
    written:

    CreateShortcut "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"
    !insertmacro wails.writeUninstaller
    WriteRegStr HKCU "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
    WriteRegDWORD HKCU "${UNINST_KEY}" "NoModify" 1
    WriteRegDWORD HKCU "${UNINST_KEY}" "NoRepair" 1
SectionEnd

# Also after a failure, so that the person is not left without Cosmic.
!macro openAgain
    ${GetParameters} $0
    ClearErrors
    ${GetOptions} $0 "/OPEN" $1
    ${IfNot} ${Errors}
        Exec '"$INSTDIR\${PRODUCT_EXECUTABLE}"'
    ${EndIf}
!macroend

Function .onInstSuccess
    !insertmacro openAgain
FunctionEnd

Function .onInstFailed
    !insertmacro openAgain
FunctionEnd

Section "uninstall"
    SetShellVarContext current
    Call un.quit
    # Takes Cosmic out of the browsers, the apps with AI agents, the start of Windows and the programs for torrents.
    ExecWait '"$INSTDIR\${PRODUCT_EXECUTABLE}" --uninstall'

    # Only what the installer has put there: the person may keep other files in this folder.
    Delete "$INSTDIR\${PRODUCT_EXECUTABLE}"
    Delete "$INSTDIR\${PRODUCT_EXECUTABLE}.old*"
    # What an app still uses goes where Windows cleans up later.
    System::Call 'kernel32::GetTickCount() i .r3'
    FindFirst $0 $1 "$INSTDIR\${PRODUCT_EXECUTABLE}*"
    ${DoWhile} $1 != ""
        Rename "$INSTDIR\$1" "$TEMP\$1.$3.tmp"
        FindNext $0 $1
    ${Loop}
    FindClose $0
    Delete "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk"
    Delete "$DESKTOP\${INFO_PRODUCTNAME}.lnk"
    # What Windows needs for notifications.
    DeleteRegKey HKCU "Software\Classes\AppUserModelId\${INFO_PRODUCTNAME}"
    DeleteRegKey HKCU "Software\${INFO_PRODUCTNAME}\NotificationCategories"
    DeleteRegKey /ifempty HKCU "Software\${INFO_PRODUCTNAME}"
    !insertmacro wails.deleteUninstaller
    SetOutPath $TEMP
    RMDir "$INSTDIR"

    ${If} $deleteData == ${BST_CHECKED}
        RMDir /r "$APPDATA\${DATA_NAME}"
        RMDir /r "$LOCALAPPDATA\${DATA_NAME}"
        RMDir /r "$APPDATA\${PRODUCT_EXECUTABLE}" # What the window has kept.
    ${EndIf}
SectionEnd

# Nobody sees this page with /S, and then the list stays.
Function un.askData
    !insertmacro MUI_HEADER_TEXT "Uninstall ${INFO_PRODUCTNAME}" "The files that you have downloaded stay where they are."
    nsDialogs::Create 1018
    Pop $0
    ${NSD_CreateCheckbox} 0 0 100% 12u "Also delete my list, my settings and my history"
    Pop $askData
    nsDialogs::Show
FunctionEnd

Function un.answerData
    ${NSD_GetState} $askData $deleteData
FunctionEnd
