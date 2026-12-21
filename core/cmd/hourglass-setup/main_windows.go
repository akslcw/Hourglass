//go:build windows

package main

import (
	_ "embed"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
	appVersion = "0.4.4"

	mbOK              = 0x00000000
	mbYesNo           = 0x00000004
	mbIconError       = 0x00000010
	mbIconQuestion    = 0x00000020
	mbIconInformation = 0x00000040
	idYes             = 6
)

var (
	user32         = syscall.NewLazyDLL("user32.dll")
	procMessageBox = user32.NewProc("MessageBoxW")
)

func messageBox(title, text string, flags uintptr) int {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(text)
	r, _, _ := procMessageBox.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), flags)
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

func doInstall() error {
	ans := messageBox(
		"安装 沙漏 Hourglass v"+appVersion,
		"是否将「沙漏 Hourglass」安装到本机？\n\n将自动完成：\n• 安装到本机应用目录并配置开机静默采集\n• 在桌面与开始菜单创建带图标的「Hourglass」快捷方式\n• 注册系统「已安装的应用」卸载入口\n• 安装完成后立即打开软件",
		mbYesNo|mbIconQuestion,
	)
	if ans != idYes {
		return nil
	}

	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" {
		return fmt.Errorf("未找到 LOCALAPPDATA 环境变量")
	}
	installDir := filepath.Join(localAppData, "Hourglass")
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		return fmt.Errorf("创建安装目录失败: %w", err)
	}

	stopRunningApp()

	exePath := filepath.Join(installDir, "hourglass.exe")
	icoPath := filepath.Join(installDir, "hourglass.ico")
	uninstPath := filepath.Join(installDir, "uninstall.exe")

	if err := os.WriteFile(exePath, embeddedAppExe, 0o755); err != nil {
		return fmt.Errorf("写入主程序失败: %w", err)
	}
	if err := os.WriteFile(icoPath, embeddedIcon, 0o644); err != nil {
		return fmt.Errorf("写入图标失败: %w", err)
	}
	if selfPath, err := os.Executable(); err == nil {
		if selfBytes, err := os.ReadFile(selfPath); err == nil {
			_ = os.WriteFile(uninstPath, selfBytes, 0o755)
		}
	}

	psScript := fmt.Sprintf(`
$ErrorActionPreference = 'Stop'
$exe = %s
$ico = %s
$dir = %s
$uninst = %s

$ws = New-Object -ComObject WScript.Shell

$desktop = [Environment]::GetFolderPath('Desktop')
if ($desktop -and (Test-Path $desktop)) {
  $sc1 = $ws.CreateShortcut((Join-Path $desktop 'Hourglass.lnk'))
  $sc1.TargetPath = $exe
  $sc1.WorkingDirectory = $dir
  $sc1.IconLocation = $ico
  $sc1.Description = '沙漏 Hourglass - 跨设备时间节奏与阶段计划'
  $sc1.Save()
}

$programs = [Environment]::GetFolderPath('Programs')
if ($programs -and (Test-Path $programs)) {
  $sc2 = $ws.CreateShortcut((Join-Path $programs 'Hourglass.lnk'))
  $sc2.TargetPath = $exe
  $sc2.WorkingDirectory = $dir
  $sc2.IconLocation = $ico
  $sc2.Description = '沙漏 Hourglass - 跨设备时间节奏与阶段计划'
  $sc2.Save()
}

Set-ItemProperty -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -Name 'Hourglass' -Value ('"' + $exe + '" run --addr 127.0.0.1:7468 --background')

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
`, psQuote(exePath), psQuote(icoPath), psQuote(installDir), psQuote(uninstPath), appVersion)

	if err := runHiddenPowerShell(psScript); err != nil {
		return fmt.Errorf("创建快捷方式与开机启动失败: %w", err)
	}

	// Launch Hourglass right away (starts collector + opens frameless app window)
	cmd := exec.Command(exePath, "run", "--addr", "127.0.0.1:7468")
	cmd.Dir = installDir
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = cmd.Start()

	messageBox(
		"安装完成",
		"「沙漏 Hourglass」已安装成功！\n\n• 桌面与开始菜单已创建「Hourglass」快捷方式\n• 已开启开机后台静默采集\n• 打开后在「设置」填入你的云服务器地址与同步口令即可三端互通",
		mbOK|mbIconInformation,
	)
	return nil
}

func doUninstall() error {
	ans := messageBox(
		"卸载 沙漏 Hourglass",
		"确定要卸载「沙漏 Hourglass」吗？\n（仅移除程序、快捷方式与开机自启，保留本机数据目录 %APPDATA%\\Hourglass）",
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
	if err := doInstall(); err != nil {
		messageBox("安装失败", err.Error(), mbOK|mbIconError)
		os.Exit(1)
	}
}
