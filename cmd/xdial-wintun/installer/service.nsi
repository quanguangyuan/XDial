Unicode true
RequestExecutionLevel admin
ManifestDPIAware true
SetCompressor /SOLID lzma
CRCCheck force
!include "MUI2.nsh"
!include "x64.nsh"
!define APP "XDial ${EDITION} ${REV} 网卡服务版"
!define GUI "xdial-wintun-tray.exe"
!define KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\XDialWintun${MODE}"
!define ROOT "$PROGRAMFILES64\XDialWintun${MODE}"
Name "${APP}"
OutFile "${SETUP}"
!define MUI_WELCOMEPAGE_TITLE "安装 XDial 网卡服务版"
!define MUI_WELCOMEPAGE_TEXT "安装会注册自动启动的本机服务并创建 Wintun 虚拟网卡，可能安装驱动。服务仅供安装时的桌面用户使用。退出托盘后仍保留网卡。默认不会自动登录，可在设置的「启动与连接」开启。请先退出旧版托盘。$\r$\n$\r$\n点拨盘即使用已保存的账号连接，临时路由和 DNS 会影响所有应用。断开后清理，卸载时移除服务和网卡。"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_TEXT "从开始菜单打开「${APP}」。确认账号后，点击拨盘连接。请勿以管理员身份运行托盘。"
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_UNPAGE_FINISH
!insertmacro MUI_LANGUAGE "SimpChinese"

Section
 SetShellVarContext all
 SetRegView 64
 ${IfNot} ${RunningX64}
  SetErrorLevel 1
  Abort
 ${EndIf}
 ; Do not honor /D for the service image. Require a fresh protected directory.
 StrCpy $INSTDIR "${ROOT}"
 IfFileExists "$SMPROGRAMS\${APP}.lnk" collision
 ReadRegStr $0 HKLM "${KEY}" "InstallLocation"
 StrCmp $0 "" 0 collision
 System::Call 'kernel32::CreateDirectoryW(w "$INSTDIR", p 0) i.r0'
 StrCmp $0 0 collision
 ClearErrors
 SetOutPath "$INSTDIR"
 IfErrors failed
 File /oname=${GUI} "${PAYLOAD}"
 IfErrors failed
 WriteUninstaller "$INSTDIR\Uninstall.exe"
 IfErrors failed
 CreateShortCut "$SMPROGRAMS\${APP}.lnk" "$INSTDIR\${GUI}"
 IfErrors failed
 WriteRegStr HKLM "${KEY}" "DisplayName" "${APP}"
 WriteRegStr HKLM "${KEY}" "DisplayVersion" "${REV}"
 WriteRegStr HKLM "${KEY}" "InstallLocation" "$INSTDIR"
 WriteRegStr HKLM "${KEY}" "UninstallString" '$\"$INSTDIR\Uninstall.exe$\"'
 WriteRegDWORD HKLM "${KEY}" "NoModify" 1
 WriteRegDWORD HKLM "${KEY}" "NoRepair" 1
 IfErrors failed
 ExecWait '"$INSTDIR\${GUI}" -install-adapter' $0
 IfErrors failed
 StrCmp $0 0 done failed
 collision:
 MessageBox MB_ICONSTOP "已有同版别服务或安装目录。请先卸载原网卡服务版。" /SD IDOK
 SetErrorLevel 1
 Abort
 failed:
 DeleteRegKey HKLM "${KEY}"
 Delete "$SMPROGRAMS\${APP}.lnk"
 Delete "$INSTDIR\Uninstall.exe"
 Delete "$INSTDIR\${GUI}"
 SetOutPath "$TEMP"
 RMDir "$INSTDIR"
 MessageBox MB_ICONSTOP "网卡服务安装失败。请检查桌面用户、系统服务和驱动授权。" /SD IDOK
 SetErrorLevel 1
 Abort
 done:
SectionEnd

Section "Uninstall"
 SetShellVarContext all
 SetRegView 64
 StrCmp $INSTDIR "${ROOT}" 0 failed
 ReadRegStr $0 HKLM "${KEY}" "DisplayVersion"
 StrCmp $0 "${REV}" 0 failed
 ClearErrors
 ExecWait '"$INSTDIR\${GUI}" -remove-adapter' $0
 IfErrors failed
 StrCmp $0 0 0 failed
 Delete "$INSTDIR\${GUI}"
 IfErrors failed
 Delete "$SMPROGRAMS\${APP}.lnk"
 DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "XDialWintun${MODE}"
 DeleteRegKey HKLM "${KEY}"
 Delete "$INSTDIR\Uninstall.exe"
 RMDir "$INSTDIR"
 Goto done
 failed:
 MessageBox MB_ICONSTOP "请先断开连接并正常退出此版本的托盘，再从系统设置卸载。" /SD IDOK
 SetErrorLevel 1
 Abort
 done:
SectionEnd
