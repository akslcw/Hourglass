//go:build windows

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/akslcw/hourglass/internal/model"
)

const (
	wmDestroy     = 0x0002
	wmCommand     = 0x0111
	wmHotKey      = 0x0312
	wmUser        = 0x0400
	wmTrayIcon    = wmUser + 1
	wmShowPopover = wmUser + 2
	wmUpdateTip   = wmUser + 3
	wmRButtonUp   = 0x0205
	wmLButtonDbl  = 0x0203

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	imageIcon      = 1
	lrLoadFromFile = 0x00000010
	lrDefaultSize  = 0x00000040

	mfString    = 0x00000000
	mfChecked   = 0x00000008
	mfSeparator = 0x00000800

	tpmRightButton = 0x0002
	tpmBottomAlign = 0x0020

	modAlt   = 0x0001
	modShift = 0x0004
	vkKeyH   = 0x48
	hotkeyID = 1

	mbOK              = 0x00000000
	mbYesNo           = 0x00000004
	mbIconInformation = 0x00000040
	idYes             = 6

	trayCmdTogglePopover = 1001
	trayCmdExpandWindow  = 1002
	trayCmdSyncNow       = 1003
	trayCmdPause30       = 1004
	trayCmdResume        = 1005
	trayCmdAutostart     = 1006
	trayCmdCheckUpdate   = 1007
	trayCmdQuit          = 1008
)

var (
	modUser32               = syscall.NewLazyDLL("user32.dll")
	modShell32              = syscall.NewLazyDLL("shell32.dll")
	modKernel32             = syscall.NewLazyDLL("kernel32.dll")
	procRegisterClassExW    = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW     = modUser32.NewProc("CreateWindowExW")
	procDefWindowProcW      = modUser32.NewProc("DefWindowProcW")
	procGetMessageW         = modUser32.NewProc("GetMessageW")
	procTranslateMessage    = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW    = modUser32.NewProc("DispatchMessageW")
	procPostQuitMessage     = modUser32.NewProc("PostQuitMessage")
	procPostMessageW        = modUser32.NewProc("PostMessageW")
	procDestroyWindow       = modUser32.NewProc("DestroyWindow")
	procLoadImageW          = modUser32.NewProc("LoadImageW")
	procLoadIconW           = modUser32.NewProc("LoadIconW")
	procCreatePopupMenu     = modUser32.NewProc("CreatePopupMenu")
	procAppendMenuW         = modUser32.NewProc("AppendMenuW")
	procTrackPopupMenu      = modUser32.NewProc("TrackPopupMenu")
	procDestroyMenu         = modUser32.NewProc("DestroyMenu")
	procGetCursorPos        = modUser32.NewProc("GetCursorPos")
	procSetForegroundWindow = modUser32.NewProc("SetForegroundWindow")
	procRegisterHotKey      = modUser32.NewProc("RegisterHotKey")
	procUnregisterHotKey    = modUser32.NewProc("UnregisterHotKey")
	procMessageBoxW         = modUser32.NewProc("MessageBoxW")
	procShellNotifyIconW    = modShell32.NewProc("Shell_NotifyIconW")
	procGetModuleHandleW    = modKernel32.NewProc("GetModuleHandleW")
)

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

type notifyIconDataW struct {
	cbSize           uint32
	hwnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
}

var (
	trayURL    string
	trayCancel context.CancelFunc
	trayHwnd   uintptr
	tipMu      sync.Mutex
	latestTip  = "沙漏 Hourglass · 单击弹出浮窗 (Alt+Shift+H)"
)

func loadTrayIcon() uintptr {
	// 1. Prefer icon embedded directly inside hourglass.exe PE resources (ID 1).
	hInst, _, _ := procGetModuleHandleW.Call(0)
	if hInst != 0 {
		h, _, _ := procLoadImageW.Call(hInst, 1, imageIcon, 0, 0, lrDefaultSize)
		if h != 0 {
			return h
		}
	}
	// 2. Fallback to external hourglass.ico beside binary (dev builds).
	if exePath, err := os.Executable(); err == nil && exePath != "" {
		p := filepath.Join(filepath.Dir(exePath), "hourglass.ico")
		if _, err := os.Stat(p); err == nil {
			ptr, _ := syscall.UTF16PtrFromString(p)
			h, _, _ := procLoadImageW.Call(0, uintptr(unsafe.Pointer(ptr)), imageIcon, 0, 0, lrLoadFromFile|lrDefaultSize)
			if h != 0 {
				return h
			}
		}
	}
	h, _, _ := procLoadIconW.Call(0, 32512)
	return h
}

func postLocalAPI(path string, body string) {
	go func() {
		client := &http.Client{Timeout: 4 * time.Second}
		var req *http.Request
		var err error
		if body != "" {
			req, err = http.NewRequest(http.MethodPost, trayURL+path, stringsReader(body))
			if err == nil {
				req.Header.Set("Content-Type", "application/json")
			}
		} else {
			req, err = http.NewRequest(http.MethodPost, trayURL+path, nil)
		}
		if err != nil {
			return
		}
		if resp, err := client.Do(req); err == nil {
			resp.Body.Close()
		}
	}()
}

func checkWindowsUpdateAsync() {
	go func() {
		client := &http.Client{Timeout: 8 * time.Second}
		req, err := http.NewRequest(http.MethodGet, "https://api.github.com/repos/akslcw/Hourglass/releases/latest", nil)
		if err != nil {
			return
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("User-Agent", "Hourglass-Windows/"+model.Version)
		resp, err := client.Do(req)
		if err != nil {
			showMsgBox("检查更新", "无法连接 GitHub，请稍后重试。", mbOK|mbIconInformation)
			return
		}
		defer resp.Body.Close()
		var rel struct {
			TagName string `json:"tag_name"`
			HTMLURL string `json:"html_url"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil || rel.TagName == "" {
			showMsgBox("检查更新", "未能解析最新版本信息。", mbOK|mbIconInformation)
			return
		}
		latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
		if latest == model.Version {
			showMsgBox("检查更新", fmt.Sprintf("当前已是最新版本 v%s。", model.Version), mbOK|mbIconInformation)
			return
		}
		ans := showMsgBox("发现新版本", fmt.Sprintf("发现新版本 v%s（当前 v%s），是否前往下载页面？", latest, model.Version), mbYesNo|mbIconInformation)
		if ans == idYes {
			target := rel.HTMLURL
			if target == "" {
				target = "https://github.com/akslcw/Hourglass/releases/latest"
			}
			openURLInBrowser(target)
		}
	}()
}

func showMsgBox(title, text string, flags uintptr) int {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(text)
	r, _, _ := procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), flags)
	return int(r)
}

func showTrayContextMenu(hwnd uintptr) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	addItem := func(id uintptr, label string, flags uintptr) {
		p, _ := syscall.UTF16PtrFromString(label)
		procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(p)))
	}
	addItem(trayCmdTogglePopover, "打开 / 收起浮窗 (Alt+Shift+H)", mfString)
	addItem(trayCmdExpandWindow, "展开为独立窗口", mfString)
	procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	addItem(trayCmdSyncNow, "立即同步三端", mfString)
	addItem(trayCmdPause30, "暂停采集 30 分钟", mfString)
	addItem(trayCmdResume, "恢复采集", mfString)
	procAppendMenuW.Call(menu, mfSeparator, 0, 0)

	autoFlags := uintptr(mfString)
	if isAutostartEnabled() {
		autoFlags |= mfChecked
	}
	addItem(trayCmdAutostart, "开机静默自启", autoFlags)
	addItem(trayCmdCheckUpdate, fmt.Sprintf("检查更新 (v%s)", model.Version), mfString)
	procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	addItem(trayCmdQuit, "退出沙漏", mfString)

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(hwnd)
	procTrackPopupMenu.Call(menu, tpmRightButton|tpmBottomAlign, uintptr(pt.x), uintptr(pt.y), 0, hwnd, 0)
}

func updateTrayTooltip(hwnd uintptr) {
	tipMu.Lock()
	text := latestTip
	tipMu.Unlock()

	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hwnd = hwnd
	nid.uID = 1
	nid.uFlags = nifTip
	u16, _ := syscall.UTF16FromString(text)
	copy(nid.szTip[:], u16)
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func trayWndProc(hwnd uintptr, uMsg uint32, wParam, lParam uintptr) uintptr {
	switch uMsg {
	case wmTrayIcon:
		switch uint32(lParam) {
		case wmLButtonUp, wmLButtonDbl:
			if appPopover != nil {
				appPopover.toggle()
			}
		case wmRButtonUp:
			showTrayContextMenu(hwnd)
		}
		return 0

	case wmShowPopover:
		if appPopover != nil {
			appPopover.show(false)
		}
		return 0

	case wmUpdateTip:
		updateTrayTooltip(hwnd)
		return 0

	case wmHotKey:
		if int(wParam) == hotkeyID && appPopover != nil {
			appPopover.toggle()
		}
		return 0

	case wmCommand:
		switch uint16(wParam & 0xffff) {
		case trayCmdTogglePopover:
			if appPopover != nil {
				appPopover.toggle()
			}
		case trayCmdExpandWindow:
			if appPopover != nil {
				appPopover.show(true)
			}
		case trayCmdSyncNow:
			postLocalAPI("/api/sync/now", "")
		case trayCmdPause30:
			postLocalAPI("/api/pause", `{"minutes":30}`)
		case trayCmdResume:
			postLocalAPI("/api/resume", "")
		case trayCmdAutostart:
			_ = setAutostartEnabled(!isAutostartEnabled())
		case trayCmdCheckUpdate:
			checkWindowsUpdateAsync()
		case trayCmdQuit:
			if trayCancel != nil {
				trayCancel()
			}
			procDestroyWindow.Call(hwnd)
		}
		return 0

	case wmDestroy:
		procUnregisterHotKey.Call(hwnd, hotkeyID)
		if appPopover != nil {
			appPopover.destroy()
		}
		var nid notifyIconDataW
		nid.cbSize = uint32(unsafe.Sizeof(nid))
		nid.hwnd = hwnd
		nid.uID = 1
		procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
	return r
}

func pollTrayTooltip(ctx context.Context) {
	client := &http.Client{Timeout: 3 * time.Second}
	fetch := func() {
		resp, err := client.Get(trayURL + "/api/bar")
		if err != nil {
			return
		}
		defer resp.Body.Close()
		var bar struct {
			State         string `json:"state"`
			PausedUntil   *int64 `json:"pausedUntil"`
			ActiveMs      int64  `json:"activeMs"`
			BlocksDone    int    `json:"blocksDone"`
			BlocksTotal   int    `json:"blocksTotal"`
			DriftMin      int    `json:"driftMin"`
			DriftLimitMin int    `json:"driftLimitMin"`
			DriftExceeded bool   `json:"driftExceeded"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&bar); err != nil {
			return
		}
		paused := bar.State == "paused" || (bar.PausedUntil != nil && *bar.PausedUntil > time.Now().UnixMilli())
		focusMin := int(bar.ActiveMs / 60_000)
		var tip string
		switch {
		case paused:
			tip = "沙漏 Hourglass · 采集已暂停"
		case bar.DriftExceeded:
			tip = fmt.Sprintf("沙漏 · 偏航 %d/%dm 已超红线 · 今日 %d/%d 格", bar.DriftMin, bar.DriftLimitMin, bar.BlocksDone, bar.BlocksTotal)
		case bar.BlocksTotal > 0:
			tip = fmt.Sprintf("沙漏 · 今日 %d/%d 格 · 专注 %dm · 偏航 %d/%dm", bar.BlocksDone, bar.BlocksTotal, focusMin, bar.DriftMin, bar.DriftLimitMin)
		default:
			tip = fmt.Sprintf("沙漏 · 今日专注 %dm · 偏航 %d/%dm", focusMin, bar.DriftMin, bar.DriftLimitMin)
		}
		tipMu.Lock()
		changed := tip != latestTip
		latestTip = tip
		tipMu.Unlock()
		if changed && trayHwnd != 0 {
			procPostMessageW.Call(trayHwnd, wmUpdateTip, 0, 0)
		}
	}

	time.Sleep(2 * time.Second)
	fetch()
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			fetch()
		}
	}
}

// startSystemTray starts a silent Windows 11 notification-area icon + native WebView2
// bottom-right popover (like Omarchy's top-bar widget), staying off the taskbar until expanded.
func startSystemTray(ctx context.Context, addr string, cancel context.CancelFunc) {
	trayURL = clientURLFromAddr(addr)
	trayCancel = cancel

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		// Enable Per-Monitor DPIv2 awareness (-4 = DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2)
		if procSetProcessDpiCtx.Find() == nil {
			procSetProcessDpiCtx.Call(^uintptr(3))
		}
		// Initialize STA COM for WebView2 on this UI thread (COINIT_APARTMENTTHREADED = 2)
		if procCoInitializeEx.Find() == nil {
			procCoInitializeEx.Call(0, 2)
		}

		appPopover = &popoverHost{url: trayURL}

		hInst, _, _ := procGetModuleHandleW.Call(0)
		className, _ := syscall.UTF16PtrFromString("HourglassTrayWindowClass")
		wndName, _ := syscall.UTF16PtrFromString("Hourglass Tray")

		wc := wndClassExW{
			cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			lpfnWndProc:   syscall.NewCallback(trayWndProc),
			hInstance:     hInst,
			lpszClassName: className,
		}
		procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

		hwnd, _, _ := procCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(className)),
			uintptr(unsafe.Pointer(wndName)),
			0, 0, 0, 0, 0,
			0, 0, hInst, 0,
		)
		if hwnd == 0 {
			return
		}
		trayHwnd = hwnd

		// Register global hotkey Alt+Shift+H to toggle popover from anywhere.
		procRegisterHotKey.Call(hwnd, hotkeyID, modAlt|modShift, vkKeyH)

		var nid notifyIconDataW
		nid.cbSize = uint32(unsafe.Sizeof(nid))
		nid.hwnd = hwnd
		nid.uID = 1
		nid.uFlags = nifMessage | nifIcon | nifTip
		nid.uCallbackMessage = wmTrayIcon
		nid.hIcon = loadTrayIcon()
		tip, _ := syscall.UTF16FromString(latestTip)
		copy(nid.szTip[:], tip)
		procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))

		go pollTrayTooltip(ctx)

		if startWithWindowOpen {
			go func() {
				time.Sleep(550 * time.Millisecond)
				if trayHwnd != 0 {
					procPostMessageW.Call(trayHwnd, wmShowPopover, 0, 0)
				}
			}()
		}

		go func() {
			<-ctx.Done()
			if trayHwnd != 0 {
				procPostMessageW.Call(trayHwnd, wmDestroy, 0, 0)
			}
		}()

		var m msg
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
}
