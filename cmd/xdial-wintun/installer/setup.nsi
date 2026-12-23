Unicode true
RequestExecutionLevel user
ManifestDPIAware true
SetCompressor /SOLID lzma
CRCCheck force
!include "MUI2.nsh"
; Relative to this script: makensis runs in its directory. The Mac app icon, also embedded in the tray executable as resource 1.
!define MUI_ICON "xdial.ico"
!define MUI_UNICON "xdial.ico"
!include "x64.nsh"
!include "FileFunc.nsh"
!ifdef EDITION
!define APP "XDial ${EDITION} ${REV}"
!else
!define APP "XDial Wintun ${REV}"
!endif
!define KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\XDialWintunLab-${REV}"
!define GUI "xdial-wintun-tray.exe"
Name "${APP}"
OutFile "${SETUP}"
InstallDir "$LOCALAPPDATA\Programs\XDial-Wintun-Lab\${REV}"
ShowInstDetails show
!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE "安装 XDial Wintun 实验版"
!define MUI_WELCOMEPAGE_TEXT "版本 ${REV}$\r$\n$\r$\n仅为当前用户安装。安装过程不会登录、添加驱动或更改网络设置。$\r$\n$\r$\n如已有 XDial Wintun 正在运行，请先从托盘菜单正常退出。"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_TITLE "安装完成"
!define MUI_FINISHPAGE_TEXT "从开始菜单打开「${APP}」。面板关闭后，点击任务栏通知区的 XDial 图标可再次打开。$\r$\n$\r$\n打开账号并确认保存，点按拨盘连接。"
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_TEXT "立即打开 XDial Wintun"
!define MUI_FINISHPAGE_RUN_FUNCTION LaunchTray
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_COMPONENTS
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_UNPAGE_FINISH
!insertmacro MUI_LANGUAGE "SimpChinese"

Function .onInit
 SetShellVarContext current
 ${IfNot} ${RunningX64}
  MessageBox MB_ICONSTOP "此版本需要 64 位 Windows。" /SD IDOK
  SetErrorLevel 1
  Abort
 ${EndIf}
 ReadRegStr $0 HKCU "${KEY}" "InstallLocation"
 ${If} $0 != ""
  MessageBox MB_ICONINFORMATION "此版本已安装。请从开始菜单打开「${APP}」，或先在 Windows 设置的“已安装的应用”中卸载此版本。" /SD IDOK
  SetErrorLevel 1
  Abort
 ${EndIf}
FunctionEnd

Function LaunchTray
 System::Call 'kernel32::OpenMutexW(i 0x100000,i 0,w "Local\XDialWintunTray-v1") p.r0'
 ${If} $0 != 0
  System::Call 'kernel32::CloseHandle(p r0)'
  MessageBox MB_ICONINFORMATION "已有托盘程序运行。请从旧版托盘菜单退出，再从开始菜单打开「${APP}」。"
  Return
 ${EndIf}
 ClearErrors
 Exec '"$INSTDIR\${GUI}"'
 IfErrors 0 +2
 MessageBox MB_ICONSTOP "启动失败。请检查安装目录 $INSTDIR。"
FunctionEnd

Section "主程序和开始菜单入口（必选）" Main
 SectionIn RO
 ; Never replace an existing program, shortcut or uninstaller.
 IfFileExists "$INSTDIR\${GUI}" collision
 IfFileExists "$INSTDIR\Uninstall.exe" collision
 IfFileExists "$SMPROGRAMS\${APP}.lnk" collision
 SectionGetFlags 1 $0
 IntOp $0 $0 & ${SF_SELECTED}
 ${If} $0 != 0
  IfFileExists "$DESKTOP\${APP}.lnk" collision
 ${EndIf}
 ClearErrors
 SetOutPath "$INSTDIR"
 IfErrors failed
 File /oname=${GUI} "${PAYLOAD}"
 IfErrors failed
 WriteUninstaller "$INSTDIR\Uninstall.exe"
 IfErrors rollback
 CreateShortCut "$SMPROGRAMS\${APP}.lnk" "$INSTDIR\${GUI}"
 IfErrors rollback
 WriteRegStr HKCU "${KEY}" "DisplayName" "${APP}"
 WriteRegStr HKCU "${KEY}" "DisplayVersion" "${REV}"
 WriteRegStr HKCU "${KEY}" "DisplayIcon" "$INSTDIR\${GUI}"
 WriteRegStr HKCU "${KEY}" "InstallLocation" "$INSTDIR"
 WriteRegStr HKCU "${KEY}" "UninstallString" '$\"$INSTDIR\Uninstall.exe$\"'
 WriteRegDWORD HKCU "${KEY}" "NoModify" 1
 WriteRegDWORD HKCU "${KEY}" "NoRepair" 1
 WriteRegStr HKCU "${KEY}" "Publisher" "X.D. Network Inc."
 IfErrors rollback
 ; GetSize clears the error flag, so check before and after.
 ${GetSize} "$INSTDIR" "/M=*.exe /S=0K /G=0" $R0 $R1 $R2
 WriteRegDWORD HKCU "${KEY}" "EstimatedSize" $R0
 IfErrors rollback
 Goto done
 collision:
  MessageBox MB_ICONSTOP "所选目录或快捷方式已存在同名文件，未覆盖。请检查已安装的版本。" /SD IDOK
  SetErrorLevel 1
  Abort
 rollback:
  DeleteRegKey HKCU "${KEY}"
  Delete "$SMPROGRAMS\${APP}.lnk"
  Delete "$INSTDIR\Uninstall.exe"
  Delete "$INSTDIR\${GUI}"
 failed:
  MessageBox MB_ICONSTOP "安装未完成。请检查当前用户对所选目录的写入权限和可用空间。" /SD IDOK
  SetErrorLevel 1
  Abort
 done:
SectionEnd

Section "创建桌面快捷方式" Desktop
 ClearErrors
 CreateShortCut "$DESKTOP\${APP}.lnk" "$INSTDIR\${GUI}"
 ${If} ${Errors}
  MessageBox MB_ICONEXCLAMATION "桌面快捷方式创建失败，仍可从开始菜单打开。" /SD IDOK
 ${Else}
  WriteRegDWORD HKCU "${KEY}" "DesktopShortcut" 1
 ${EndIf}
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
 !insertmacro MUI_DESCRIPTION_TEXT ${Main} "仅安装托盘程序和卸载入口，保留现有配置。"
 !insertmacro MUI_DESCRIPTION_TEXT ${Desktop} "在当前用户桌面添加带版本号的启动图标。"
!insertmacro MUI_FUNCTION_DESCRIPTION_END

; Off by default, and silent uninstalls keep the data. The main section
; below reads its state.
Section /o "un.删除所有数据（配置和已保存的账号）" SecData
SectionEnd

Section "-Uninstall"
 SetShellVarContext current
 ReadRegStr $0 HKCU "${KEY}" "InstallLocation"
 ${If} $0 != $INSTDIR
  MessageBox MB_ICONSTOP "安装位置不匹配，已停止卸载。" /SD IDOK
  SetErrorLevel 1
  Abort
 ${EndIf}
 ; Delete the data while the program is still present. 46: a tray is
 ; running and nothing changed. 45: the data stays or is partly deleted.
 StrCpy $2 0
 SectionGetFlags ${SecData} $1
 IntOp $1 $1 & ${SF_SELECTED}
 ${If} $1 != 0
  ClearErrors
  ExecWait '"$INSTDIR\${GUI}" -remove-user-data' $0
  ${If} ${Errors}
   StrCpy $2 1
  ${ElseIf} $0 == 46
   MessageBox MB_ICONSTOP "XDial 托盘仍在运行，未做任何更改。请先从托盘菜单退出，再卸载。" /SD IDOK
   SetErrorLevel 1
   Abort
  ${ElseIf} $0 != 0
   StrCpy $2 1
  ${EndIf}
 ${EndIf}
 ClearErrors
 Delete "$INSTDIR\${GUI}"
 ${If} ${Errors}
  MessageBox MB_ICONSTOP "请退出此版本的托盘程序后再卸载。" /SD IDOK
  SetErrorLevel 1
  Abort
 ${EndIf}
 Delete "$SMPROGRAMS\${APP}.lnk"
 ReadRegDWORD $0 HKCU "${KEY}" "DesktopShortcut"
 ${If} $0 == 1
  Delete "$DESKTOP\${APP}.lnk"
 ${EndIf}
 DeleteRegKey HKCU "${KEY}"
 Delete "$INSTDIR\Uninstall.exe"
 RMDir "$INSTDIR"
 ${If} $2 != 0
  MessageBox MB_ICONEXCLAMATION "程序已卸载，但配置和账号未能全部删除。可在 %LOCALAPPDATA%\XDial-Wintun 中手动删除此版别的文件夹。" /SD IDOK
 ${EndIf}
SectionEnd

!insertmacro MUI_UNFUNCTION_DESCRIPTION_BEGIN
 !insertmacro MUI_DESCRIPTION_TEXT ${SecData} "删除当前 Windows 用户在本机保存的此版别配置库、启动设置和加密账号。同版别的其他已安装版本和便携版共用这些数据。不勾选则保留。"
!insertmacro MUI_UNFUNCTION_DESCRIPTION_END
