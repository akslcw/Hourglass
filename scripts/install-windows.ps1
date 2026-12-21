# Hourglass Windows 11 One-Click Installer
# Usage: Right-click -> Run with PowerShell, or run: powershell -ExecutionPolicy Bypass -File install-windows.ps1
$ErrorActionPreference = "Stop"

$InstallDir = Join-Path $env:LOCALAPPDATA "Hourglass"
$ExeTarget = Join-Path $InstallDir "hourglass.exe"
$SourceExe = Join-Path $PSScriptRoot "hourglass-windows-amd64.exe"
if (-not (Test-Path $SourceExe)) {
    $SourceExe = Join-Path (Split-Path $PSScriptRoot -Parent) "bin\hourglass-windows-amd64.exe"
}
if (-not (Test-Path $SourceExe)) {
    Write-Error "Cannot find hourglass-windows-amd64.exe beside this script."
    exit 1
}

New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
Get-Process -Name "hourglass" -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
Start-Sleep -Milliseconds 400
Copy-Item -Force $SourceExe $ExeTarget

# 1. Auto-start silently on Windows 11 login (Registry Run key, no console window)
$RunKey = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Run"
Set-ItemProperty -Path $RunKey -Name "Hourglass" -Value "`"$ExeTarget`" run --addr 127.0.0.1:7468"

# 2. Create Desktop shortcut launching frameless Edge App window
$WshShell = New-Object -ComObject WScript.Shell
$Desktop = [Environment]::GetFolderPath("Desktop")
$EdgePath = "${env:ProgramFiles(x86)}\Microsoft\Edge\Application\msedge.exe"
if (-not (Test-Path $EdgePath)) { $EdgePath = "$env:ProgramFiles\Microsoft\Edge\Application\msedge.exe" }

$Shortcut = $WshShell.CreateShortcut((Join-Path $Desktop "沙漏 Hourglass.lnk"))
if (Test-Path $EdgePath) {
    $Shortcut.TargetPath = $EdgePath
    $Shortcut.Arguments = "--app=http://127.0.0.1:7468"
} else {
    $Shortcut.TargetPath = "http://127.0.0.1:7468"
}
$Shortcut.WorkingDirectory = $InstallDir
$Shortcut.Description = "沙漏 Hourglass — 跨设备时间节奏与阶段计划"
$Shortcut.Save()

# 3. Start background collector immediately
Start-Process -FilePath $ExeTarget -ArgumentList "run --addr 127.0.0.1:7468" -WindowStyle Hidden
Write-Host ""
Write-Host "沙漏 Hourglass 已安装并后台启动！" -ForegroundColor Green
Write-Host "  - 开机自动静默采集 Win11 窗口与闲置状态"
Write-Host "  - 桌面已创建「沙漏 Hourglass」独立窗口快捷方式"
Write-Host "  - 打开后在「设置」填入服务器地址与同步口令即可与 Linux / 手机 / 平板互通"
