//go:build windows

package main

import (
	_ "embed"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

//go:embed assets/hourglass.exe
var embeddedAppExe []byte

//go:embed assets/hourglass.ico
var embeddedIcon []byte

const (
	appVersion = "0.9.1"

	// MessageBox flags
	mbOK              = 0x00000000
	mbYesNo           = 0x00000004
	mbIconError       = 0x00000010
	mbIconQuestion    = 0x00000020
	mbIconInformation = 0x00000040
	idYes             = 6

	// Window styles
	wsOverlapped  = 0x00000000
	wsCaption     = 0x00C00000
	wsSysMenu     = 0x00080000
	wsMinimizeBox = 0x00020000
	wsVisible     = 0x10000000
	wsChild       = 0x40000000
	wsTabStop     = 0x00010000

	// Button styles
	bsPushButton    = 0x00000000
	bsDefPushButton = 0x00000001
	bsAutoCheckBox  = 0x00000003
	bmGetCheck      = 0x00F0
	bmSetCheck      = 0x00F1
	bstChecked      = 1

	// Window messages
	wmDestroy        = 0x0002
	wmPaint          = 0x000F
	wmClose          = 0x0010
	wmSetFont        = 0x0030
	wmSetIcon        = 0x0080
	wmCommand        = 0x0111
	wmCtlColorStatic = 0x0138
	wmCtlColorBtn    = 0x0135
	wmUser           = 0x0400
	wmInstallStep    = wmUser + 10
	wmInstallDone    = wmUser + 11
	wmInstallFail    = wmUser + 12

	// Progress bar messages
	pbmSetRange32 = 0x0406
	pbmSetPos     = 0x0402

	// Icon / drawing
	imageIcon      = 1
	lrLoadFromFile = 0x00000010
	diNormal       = 0x0003
	dtLeft         = 0x00000000
	dtVCenter      = 0x00000004
	dtSingleLine   = 0x00000020
	transparentBk  = 1

	// System metrics
	smCxScreen = 0
	smCyScreen = 1

	// ShowWindow
	swHide = 0
	swShow = 5

	// Control IDs
	idChkAutostart = 201
	idChkStartMenu = 202
	idChkDesktop   = 203
	idBtnPrimary   = 204
	idBtnSecondary = 205
	idProgress     = 206
	idLblStatus    = 207
	idLblDesc      = 208
	idLblPath      = 209
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")

	procMessageBoxW        = user32.NewProc("MessageBoxW")
	procRegisterClassExW   = user32.NewProc("RegisterClassExW")
	procCreateWindowExW    = user32.NewProc("CreateWindowExW")
	procDefWindowProcW     = user32.NewProc("DefWindowProcW")
	procGetMessageW        = user32.NewProc("GetMessageW")
	procTranslateMessage   = user32.NewProc("TranslateMessage")
	procDispatchMessageW   = user32.NewProc("DispatchMessageW")
	procPostQuitMessage    = user32.NewProc("PostQuitMessage")
	procPostMessageW       = user32.NewProc("PostMessageW")
	procSendMessageW       = user32.NewProc("SendMessageW")
	procShowWindow         = user32.NewProc("ShowWindow")
	procUpdateWindow       = user32.NewProc("UpdateWindow")
	procDestroyWindow      = user32.NewProc("DestroyWindow")
	procEnableWindow       = user32.NewProc("EnableWindow")
	procSetWindowTextW     = user32.NewProc("SetWindowTextW")
	procBeginPaint         = user32.NewProc("BeginPaint")
	procEndPaint           = user32.NewProc("EndPaint")
	procFillRect           = user32.NewProc("FillRect")
	procDrawTextW          = user32.NewProc("DrawTextW")
	procDrawIconEx         = user32.NewProc("DrawIconEx")
	procLoadImageW         = user32.NewProc("LoadImageW")
	procLoadCursorW        = user32.NewProc("LoadCursorW")
	procGetSystemMetrics   = user32.NewProc("GetSystemMetrics")
	procGetModuleHandleW   = kernel32.NewProc("GetModuleHandleW")
	procCreateSolidBrush   = gdi32.NewProc("CreateSolidBrush")
	procCreateFontW        = gdi32.NewProc("CreateFontW")
	procSelectObject       = gdi32.NewProc("SelectObject")
	procSetBkMode          = gdi32.NewProc("SetBkMode")
	procSetTextColor       = gdi32.NewProc("SetTextColor")
	procInitCommonControls = comctl32.NewProc("InitCommonControlsEx")
	procDwmSetWindowAttr   = dwmapi.NewProc("DwmSetWindowAttribute")
)

type rect struct {
	left, top, right, bottom int32
}

type point struct {
	x, y int32
}

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type paintStruct struct {
	hdc        uintptr
	fErase     int32
	rcPaint    rect
	fRestore   int32
	fIncUpdate int32
	rgbRes     [32]byte
}

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type initCommonControlsEx struct {
	dwSize uint32
	dwICC  uint32
}

type installOptions struct {
	autostart bool
	startMenu bool
	desktop   bool
}

var (
	wizardHwnd     uintptr
	chkAutostart   uintptr
	chkStartMenu   uintptr
	chkDesktop     uintptr
	btnPrimary     uintptr
	btnSecondary   uintptr
	progressBar    uintptr
	lblStatus      uintptr
	lblDesc        uintptr
	lblPath        uintptr
	hIconApp       uintptr
	hBrushBg       uintptr
	hBrushHeader   uintptr
	hBrushAccent   uintptr
	hFontTitle     uintptr
	hFontSub       uintptr
	hFontBody      uintptr
	hFontSmall     uintptr
	installing     bool
	installDone    bool
	installedExe   string
	installedDir   string
	lastStatusText string
	lastErrText    string
)

func rgb(r, g, b byte) uintptr {
	return uintptr(uint32(r) | uint32(g)<<8 | uint32(b)<<16)
}

func u16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func messageBox(title, text string, flags uintptr) int {
	r, _, _ := procMessageBoxW.Call(0, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16(title))), flags)
	return int(r)
}

func runHiddenPowerShell(script string) error {
	units := utf16.Encode([]rune(script))
	raw := make([]byte, len(units)*2)
	for i, u := range units {
		raw[2*i] = byte(u)
		raw[2*i+1] = byte(u >> 8)
	}
	encoded := base64.StdEncoding.EncodeToString(raw)
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-ExecutionPolicy", "Bypass", "-EncodedCommand", encoded)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func stopRunningApp() {
	cmd := exec.Command("taskkill.exe", "/F", "/IM", "hourglass.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = cmd.Run()
	time.Sleep(350 * time.Millisecond)
}

func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func loadEmbeddedIcon() uintptr {
	tmp := filepath.Join(os.TempDir(), "hourglass-setup-icon.ico")
	_ = os.WriteFile(tmp, embeddedIcon, 0o644)
	h, _, _ := procLoadImageW.Call(0, uintptr(unsafe.Pointer(u16(tmp))), imageIcon, 48, 48, lrLoadFromFile)
	return h
}

func setControlFont(hwnd, font uintptr) {
	procSendMessageW.Call(hwnd, wmSetFont, font, 1)
}

func setStatus(text string, pct int) {
	lastStatusText = text
	procPostMessageW.Call(wizardHwnd, wmInstallStep, uintptr(pct), 0)
}

func runInstallWorker(opts installOptions) {
	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" {
		lastErrText = "未找到 LOCALAPPDATA 环境变量"
		procPostMessageW.Call(wizardHwnd, wmInstallFail, 0, 0)
		return
	}
	installDir := filepath.Join(localAppData, "Hourglass")
	installedDir = installDir
	exePath := filepath.Join(installDir, "hourglass.exe")
	icoPath := filepath.Join(installDir, "hourglass.ico")
	uninstPath := filepath.Join(installDir, "uninstall.exe")
	installedExe = exePath

	setStatus("正在准备安装目录…", 15)
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		lastErrText = fmt.Sprintf("创建安装目录失败: %v", err)
		procPostMessageW.Call(wizardHwnd, wmInstallFail, 0, 0)
		return
	}

	setStatus("正在停止旧版后台进程…", 30)
	stopRunningApp()

	setStatus("正在释放 沙漏 Hourglass 主程序与图标…", 55)
	if err := os.WriteFile(exePath, embeddedAppExe, 0o755); err != nil {
		lastErrText = fmt.Sprintf("写入主程序失败: %v", err)
		procPostMessageW.Call(wizardHwnd, wmInstallFail, 0, 0)
		return
	}
	if err := os.WriteFile(icoPath, embeddedIcon, 0o644); err != nil {
		lastErrText = fmt.Sprintf("写入图标失败: %v", err)
		procPostMessageW.Call(wizardHwnd, wmInstallFail, 0, 0)
		return
	}
	if selfPath, err := os.Executable(); err == nil {
		if selfBytes, err := os.ReadFile(selfPath); err == nil {
			_ = os.WriteFile(uninstPath, selfBytes, 0o755)
		}
	}

	setStatus("正在配置托盘自启、快捷方式与卸载入口…", 80)
	var ps strings.Builder
	ps.WriteString("$ErrorActionPreference = 'Stop'\n")
	ps.WriteString(fmt.Sprintf("$exe = %s\n$ico = %s\n$dir = %s\n$uninst = %s\n", psQuote(exePath), psQuote(icoPath), psQuote(installDir), psQuote(uninstPath)))
	ps.WriteString("$ws = New-Object -ComObject WScript.Shell\n")

	if opts.desktop {
		ps.WriteString(`
$desktop = [Environment]::GetFolderPath('Desktop')
if ($desktop -and (Test-Path $desktop)) {
  $sc1 = $ws.CreateShortcut((Join-Path $desktop 'Hourglass.lnk'))
  $sc1.TargetPath = $exe
  $sc1.WorkingDirectory = $dir
  $sc1.IconLocation = $ico
  $sc1.Description = '沙漏 Hourglass - 跨设备时间节奏与阶段计划小工具'
  $sc1.Save()
}
`)
	}
	if opts.startMenu {
		ps.WriteString(`
$programs = [Environment]::GetFolderPath('Programs')
if ($programs -and (Test-Path $programs)) {
  $sc2 = $ws.CreateShortcut((Join-Path $programs 'Hourglass.lnk'))
  $sc2.TargetPath = $exe
  $sc2.WorkingDirectory = $dir
  $sc2.IconLocation = $ico
  $sc2.Description = '沙漏 Hourglass - 跨设备时间节奏与阶段计划小工具'
  $sc2.Save()
}
`)
	}
	if opts.autostart {
		ps.WriteString(`Set-ItemProperty -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -Name 'Hourglass' -Value ('"' + $exe + '" run --addr 127.0.0.1:7468 --background')` + "\n")
	} else {
		ps.WriteString(`Remove-ItemProperty -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -Name 'Hourglass' -ErrorAction SilentlyContinue` + "\n")
	}

	ps.WriteString(fmt.Sprintf(`
$uKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Hourglass'
New-Item -Path $uKey -Force | Out-Null
Set-ItemProperty -Path $uKey -Name 'DisplayName' -Value '沙漏 Hourglass'
Set-ItemProperty -Path $uKey -Name 'DisplayVersion' -Value '%s'
Set-ItemProperty -Path $uKey -Name 'Publisher' -Value 'akslcw'
Set-ItemProperty -Path $uKey -Name 'DisplayIcon' -Value $ico
Set-ItemProperty -Path $uKey -Name 'InstallLocation' -Value $dir
Set-ItemProperty -Path $uKey -Name 'UninstallString' -Value ('"' + $uninst + '" --uninstall')
Set-ItemProperty -Path $uKey -Name 'NoModify' -Value 1 -Type DWord
Set-ItemProperty -Path $uKey -Name 'NoRepair' -Value 1 -Type DWord
`, appVersion))

	if err := runHiddenPowerShell(ps.String()); err != nil {
		lastErrText = fmt.Sprintf("配置系统集成失败: %v", err)
		procPostMessageW.Call(wizardHwnd, wmInstallFail, 0, 0)
		return
	}

	setStatus("正在右下角托盘静默启动 沙漏 Hourglass…", 95)
	cmd := exec.Command(exePath, "run", "--addr", "127.0.0.1:7468", "--background")
	cmd.Dir = installDir
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = cmd.Start()
	time.Sleep(500 * time.Millisecond)

	setStatus("安装完成！沙漏已静默驻留任务栏右下角托盘。", 100)
	procPostMessageW.Call(wizardHwnd, wmInstallDone, 0, 0)
}

func isChecked(hwnd uintptr) bool {
	r, _, _ := procSendMessageW.Call(hwnd, bmGetCheck, 0, 0)
	return r == bstChecked
}

func wizardWndProc(hwnd uintptr, uMsg uint32, wParam, lParam uintptr) uintptr {
	switch uMsg {
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		// Paint Horological Minimalism cool mist-white background (#F5F6F8)
		full := rect{0, 0, 480, 380}
		procFillRect.Call(hdc, uintptr(unsafe.Pointer(&full)), hBrushBg)
		// Paint deep obsidian header banner (#0D0F12)
		hdr := rect{0, 0, 480, 94}
		procFillRect.Call(hdc, uintptr(unsafe.Pointer(&hdr)), hBrushHeader)
		// Crisp 2px sapphire accent divider (#3B82F6)
		rule := rect{0, 94, 480, 96}
		procFillRect.Call(hdc, uintptr(unsafe.Pointer(&rule)), hBrushAccent)
		// Draw crisp Horological Hourglass icon
		if hIconApp != 0 {
			procDrawIconEx.Call(hdc, 24, 23, hIconApp, 48, 48, 0, 0, diNormal)
		}
		procSetBkMode.Call(hdc, transparentBk)
		// Title
		procSelectObject.Call(hdc, hFontTitle)
		procSetTextColor.Call(hdc, rgb(0xF3, 0xF5, 0xF8))
		rcTitle := rect{86, 22, 456, 52}
		procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(u16("沙漏 Hourglass"))), ^uintptr(0), uintptr(unsafe.Pointer(&rcTitle)), dtLeft|dtVCenter|dtSingleLine)
		// Subtitle
		procSelectObject.Call(hdc, hFontSub)
		procSetTextColor.Call(hdc, rgb(0x84, 0x8C, 0x9B))
		rcSub := rect{86, 52, 456, 76}
		procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(u16("v"+appVersion+" · 表盘极简跨端个人时间账本"))), ^uintptr(0), uintptr(unsafe.Pointer(&rcSub)), dtLeft|dtVCenter|dtSingleLine)

		procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0

	case wmCtlColorStatic, wmCtlColorBtn:
		hdc := wParam
		procSetBkMode.Call(hdc, transparentBk)
		procSetTextColor.Call(hdc, rgb(0x14, 0x16, 0x19))
		return hBrushBg

	case wmCommand:
		id := uint16(wParam & 0xffff)
		switch id {
		case idBtnPrimary:
			if installDone {
				// Open compact bottom-right widget immediately & close wizard
				if installedExe != "" {
					cmd := exec.Command(installedExe, "run", "--addr", "127.0.0.1:7468")
					cmd.Dir = installedDir
					cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
					_ = cmd.Start()
				}
				procDestroyWindow.Call(hwnd)
				return 0
			}
			if installing {
				return 0
			}
			installing = true
			opts := installOptions{
				autostart: isChecked(chkAutostart),
				startMenu: isChecked(chkStartMenu),
				desktop:   isChecked(chkDesktop),
			}
			procEnableWindow.Call(chkAutostart, 0)
			procEnableWindow.Call(chkStartMenu, 0)
			procEnableWindow.Call(chkDesktop, 0)
			procEnableWindow.Call(btnPrimary, 0)
			procEnableWindow.Call(btnSecondary, 0)
			procShowWindow.Call(progressBar, swShow)
			procShowWindow.Call(lblStatus, swShow)
			go runInstallWorker(opts)
			return 0

		case idBtnSecondary:
			if !installing {
				procDestroyWindow.Call(hwnd)
			}
			return 0
		}

	case wmInstallStep:
		procSendMessageW.Call(progressBar, pbmSetPos, wParam, 0)
		procSetWindowTextW.Call(lblStatus, uintptr(unsafe.Pointer(u16(lastStatusText))))
		return 0

	case wmInstallDone:
		installing = false
		installDone = true
		procSendMessageW.Call(progressBar, pbmSetPos, 100, 0)
		procSetWindowTextW.Call(lblStatus, uintptr(unsafe.Pointer(u16("安装完成！单击任务栏右下角沙漏图标即可随时弹出小窗。"))))
		procSetWindowTextW.Call(btnPrimary, uintptr(unsafe.Pointer(u16("打开右下角小窗"))))
		procSetWindowTextW.Call(btnSecondary, uintptr(unsafe.Pointer(u16("仅静默驻留"))))
		procEnableWindow.Call(btnPrimary, 1)
		procEnableWindow.Call(btnSecondary, 1)
		return 0

	case wmInstallFail:
		installing = false
		procEnableWindow.Call(chkAutostart, 1)
		procEnableWindow.Call(chkStartMenu, 1)
		procEnableWindow.Call(chkDesktop, 1)
		procEnableWindow.Call(btnPrimary, 1)
		procEnableWindow.Call(btnSecondary, 1)
		procSetWindowTextW.Call(lblStatus, uintptr(unsafe.Pointer(u16("安装失败，请查看提示。"))))
		messageBox("安装失败", lastErrText, mbOK|mbIconError)
		return 0

	case wmClose:
		if !installing {
			procDestroyWindow.Call(hwnd)
		}
		return 0

	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
	return r
}

func runWizardGUI() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	icc := initCommonControlsEx{dwSize: uint32(unsafe.Sizeof(initCommonControlsEx{})), dwICC: 0x00000020} // ICC_PROGRESS_CLASS
	procInitCommonControls.Call(uintptr(unsafe.Pointer(&icc)))

	hInst, _, _ := procGetModuleHandleW.Call(0)
	hIconApp = loadEmbeddedIcon()
	hBrushBg, _, _ = procCreateSolidBrush.Call(rgb(0xF5, 0xF6, 0xF8))
	hBrushHeader, _, _ = procCreateSolidBrush.Call(rgb(0x0D, 0x0F, 0x12))
	hBrushAccent, _, _ = procCreateSolidBrush.Call(rgb(0x3B, 0x82, 0xF6))

	fontFace := u16("Microsoft YaHei UI")
	hFontTitle, _, _ = procCreateFontW.Call(^uintptr(21), 0, 0, 0, 700, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(fontFace)))
	hFontSub, _, _ = procCreateFontW.Call(^uintptr(13), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(fontFace)))
	hFontBody, _, _ = procCreateFontW.Call(^uintptr(14), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(fontFace)))
	hFontSmall, _, _ = procCreateFontW.Call(^uintptr(12), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(fontFace)))

	className := u16("HourglassSetupWizardClass")
	cursor, _, _ := procLoadCursorW.Call(0, 32512) // IDC_ARROW
	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(wizardWndProc),
		hInstance:     hInst,
		hIcon:         hIconApp,
		hIconSm:       hIconApp,
		hCursor:       cursor,
		hbrBackground: hBrushBg,
		lpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	winW, winH := int32(480), int32(380)
	scrW, _, _ := procGetSystemMetrics.Call(smCxScreen)
	scrH, _, _ := procGetSystemMetrics.Call(smCyScreen)
	posX := (int32(scrW) - winW) / 2
	posY := (int32(scrH) - winH) / 2

	style := uintptr(wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox | wsVisible)
	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(u16("沙漏 Hourglass 安装向导"))),
		style,
		uintptr(posX), uintptr(posY), uintptr(winW), uintptr(winH),
		0, 0, hInst, 0,
	)
	wizardHwnd = hwnd
	if hIconApp != 0 {
		procSendMessageW.Call(hwnd, wmSetIcon, 0, hIconApp)
		procSendMessageW.Call(hwnd, wmSetIcon, 1, hIconApp)
	}
	// Enable Windows 11 native rounded corners (DWMWA_WINDOW_CORNER_PREFERENCE = 33, DWMWCP_ROUND = 2)
	// and dark title bar caption (DWMWA_USE_IMMERSIVE_DARK_MODE = 20) to match obsidian header
	cornerPref := uint32(2)
	procDwmSetWindowAttr.Call(hwnd, 33, uintptr(unsafe.Pointer(&cornerPref)), unsafe.Sizeof(cornerPref))
	darkCaption := uint32(1)
	procDwmSetWindowAttr.Call(hwnd, 20, uintptr(unsafe.Pointer(&darkCaption)), unsafe.Sizeof(darkCaption))

	// Description text
	lblDesc, _, _ = procCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(u16("STATIC"))),
		uintptr(unsafe.Pointer(u16("安装后将静默驻留右下角任务栏托盘，单击沙漏图标即可弹出紧凑小窗，与手机 / Omarchy 实时同步。"))),
		wsChild|wsVisible, 24, 112, 424, 40, hwnd, idLblDesc, hInst, 0,
	)
	setControlFont(lblDesc, hFontBody)

	// Option checkboxes
	chkAutostart, _, _ = procCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(u16("BUTTON"))),
		uintptr(unsafe.Pointer(u16("开机自动静默驻留右下角托盘（推荐）"))),
		wsChild|wsVisible|wsTabStop|bsAutoCheckBox, 24, 160, 420, 24, hwnd, idChkAutostart, hInst, 0,
	)
	setControlFont(chkAutostart, hFontBody)
	procSendMessageW.Call(chkAutostart, bmSetCheck, bstChecked, 0)

	chkStartMenu, _, _ = procCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(u16("BUTTON"))),
		uintptr(unsafe.Pointer(u16("创建开始菜单快捷方式"))),
		wsChild|wsVisible|wsTabStop|bsAutoCheckBox, 24, 188, 420, 24, hwnd, idChkStartMenu, hInst, 0,
	)
	setControlFont(chkStartMenu, hFontBody)
	procSendMessageW.Call(chkStartMenu, bmSetCheck, bstChecked, 0)

	chkDesktop, _, _ = procCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(u16("BUTTON"))),
		uintptr(unsafe.Pointer(u16("创建桌面快捷方式（仅用右下角托盘时可不勾）"))),
		wsChild|wsVisible|wsTabStop|bsAutoCheckBox, 24, 216, 420, 24, hwnd, idChkDesktop, hInst, 0,
	)
	setControlFont(chkDesktop, hFontBody)

	// Install path note
	installDir := filepath.Join(os.Getenv("LOCALAPPDATA"), "Hourglass")
	lblPath, _, _ = procCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(u16("STATIC"))),
		uintptr(unsafe.Pointer(u16("安装目录："+installDir))),
		wsChild|wsVisible, 24, 248, 424, 20, hwnd, idLblPath, hInst, 0,
	)
	setControlFont(lblPath, hFontSmall)

	// Progress bar + live status (shown during/after installation)
	progressBar, _, _ = procCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(u16("msctls_progress32"))), 0,
		wsChild, 24, 272, 420, 14, hwnd, idProgress, hInst, 0,
	)
	procSendMessageW.Call(progressBar, pbmSetRange32, 0, 100)

	lblStatus, _, _ = procCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(u16("STATIC"))),
		uintptr(unsafe.Pointer(u16(""))),
		wsChild, 24, 290, 424, 20, hwnd, idLblStatus, hInst, 0,
	)
	setControlFont(lblStatus, hFontSmall)

	// Action buttons
	btnSecondary, _, _ = procCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(u16("BUTTON"))),
		uintptr(unsafe.Pointer(u16("取消"))),
		wsChild|wsVisible|wsTabStop|bsPushButton, 212, 304, 108, 32, hwnd, idBtnSecondary, hInst, 0,
	)
	setControlFont(btnSecondary, hFontBody)

	btnPrimary, _, _ = procCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(u16("BUTTON"))),
		uintptr(unsafe.Pointer(u16("立即安装"))),
		wsChild|wsVisible|wsTabStop|bsDefPushButton, 330, 304, 118, 32, hwnd, idBtnPrimary, hInst, 0,
	)
	setControlFont(btnPrimary, hFontBody)

	procShowWindow.Call(hwnd, swShow)
	procUpdateWindow.Call(hwnd)

	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func doUninstall() error {
	ans := messageBox(
		"卸载 沙漏 Hourglass",
		"确定要卸载「沙漏 Hourglass」吗？\n（仅移除程序、托盘自启与快捷方式，保留本机数据目录 %APPDATA%\\Hourglass）",
		mbYesNo|mbIconQuestion,
	)
	if ans != idYes {
		return nil
	}
	stopRunningApp()
	localAppData := os.Getenv("LOCALAPPDATA")
	installDir := filepath.Join(localAppData, "Hourglass")
	psScript := fmt.Sprintf(`
$desktop = [Environment]::GetFolderPath('Desktop')
if ($desktop) { Remove-Item -Force -ErrorAction SilentlyContinue (Join-Path $desktop 'Hourglass.lnk') }
$programs = [Environment]::GetFolderPath('Programs')
if ($programs) { Remove-Item -Force -ErrorAction SilentlyContinue (Join-Path $programs 'Hourglass.lnk') }
Remove-ItemProperty -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -Name 'Hourglass' -ErrorAction SilentlyContinue
Remove-Item -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Hourglass' -Recurse -Force -ErrorAction SilentlyContinue
Remove-Item -Force -ErrorAction SilentlyContinue (Join-Path %s 'hourglass.exe')
Remove-Item -Force -ErrorAction SilentlyContinue (Join-Path %s 'hourglass.ico')
`, psQuote(installDir), psQuote(installDir))
	_ = runHiddenPowerShell(psScript)

	messageBox("卸载完成", "「沙漏 Hourglass」已卸载完成。", mbOK|mbIconInformation)
	return nil
}

func main() {
	for _, a := range os.Args[1:] {
		if a == "--uninstall" {
			if err := doUninstall(); err != nil {
				messageBox("卸载失败", err.Error(), mbOK|mbIconError)
				os.Exit(1)
			}
			return
		}
	}
	runWizardGUI()
}
