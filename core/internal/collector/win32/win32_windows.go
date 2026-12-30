//go:build windows

// Package win32 implements native Windows 11 foreground window and idle collectors
// using Win32 user32.dll / kernel32.dll without CGO.
package win32

import (
	"context"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var winUserIdle atomic.Bool

const (
	DefaultIdleTimeout = 5 * time.Minute

	processQueryLimitedInformation = 0x1000
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procGetLastInputInfo         = user32.NewProc("GetLastInputInfo")

	procOpenProcess                = kernel32.NewProc("OpenProcess")
	procQueryFullProcessImageNameW = kernel32.NewProc("QueryFullProcessImageNameW")
	procCloseHandle                = kernel32.NewProc("CloseHandle")
	procGetTickCount64             = kernel32.NewProc("GetTickCount64")
)

type lastInputInfo struct {
	cbSize uint32
	dwTime uint32
}

// Platform returns the device platform identifier for Windows.
func Platform() string { return "windows" }

func foregroundWindow() (app, title string) {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return "", ""
	}
	var titleBuf [512]uint16
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&titleBuf[0])), uintptr(len(titleBuf)))
	if n > 0 {
		title = strings.TrimSpace(syscall.UTF16ToString(titleBuf[:n]))
	}

	var pid uint32
	_, _, _ = procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return "", title
	}
	hProc, _, _ := procOpenProcess.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if hProc == 0 {
		return "", title
	}
	defer procCloseHandle.Call(hProc)

	var pathBuf [1024]uint16
	size := uint32(len(pathBuf))
	r, _, _ := procQueryFullProcessImageNameW.Call(hProc, 0, uintptr(unsafe.Pointer(&pathBuf[0])), uintptr(unsafe.Pointer(&size)))
	if r != 0 && size > 0 {
		exe := filepath.Base(syscall.UTF16ToString(pathBuf[:size]))
		app = strings.ToLower(strings.TrimSuffix(exe, filepath.Ext(exe)))
	}
	return app, title
}

func idleDuration() time.Duration {
	var lii lastInputInfo
	lii.cbSize = uint32(unsafe.Sizeof(lii))
	r, _, _ := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&lii)))
	if r == 0 {
		return 0
	}
	tick64, _, _ := procGetTickCount64.Call()
	nowTick32 := uint32(tick64)
	elapsedMs := nowTick32 - lii.dwTime
	return time.Duration(elapsedMs) * time.Millisecond
}

// Run polls the active Windows foreground window every second and notifies onFocus when it changes.
func Run(ctx context.Context, onFocus func(app, title string, at time.Time), onStatus func(name, state, detail string)) {
	if onStatus != nil {
		onStatus("win32", "running", "Windows 11 foreground window collector")
	}
	var lastApp, lastTitle string
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	check := func() {
		app, title := foregroundWindow()
		if app == "" && title == "" {
			return
		}
		if app != lastApp || title != lastTitle {
			lastApp, lastTitle = app, title
			if onFocus != nil {
				onFocus(app, title, time.Now())
			}
		}
	}
	var tickCount uint64
	check()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			tickCount++
			// When user is idle / screen locked, back off foreground polling from 1s to 5s to save laptop battery.
			if winUserIdle.Load() && tickCount%5 != 0 {
				continue
			}
			check()
		}
	}
}

// RunIdle monitors Windows user input idle time via GetLastInputInfo.
func RunIdle(ctx context.Context, timeout time.Duration, onIdle func(idle bool, at time.Time)) {
	if timeout <= 0 {
		timeout = DefaultIdleTimeout
	}
	var isIdle bool
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			d := idleDuration()
			if !isIdle && d >= timeout {
				isIdle = true
				winUserIdle.Store(true)
				if onIdle != nil {
					onIdle(true, time.Now().Add(-d))
				}
			} else if isIdle && d < 5*time.Second {
				isIdle = false
				winUserIdle.Store(false)
				if onIdle != nil {
					onIdle(false, time.Now())
				}
			}
		}
	}
}
