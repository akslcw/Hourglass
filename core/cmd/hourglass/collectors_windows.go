//go:build windows

package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/akslcw/hourglass/internal/collector/win32"
	"github.com/akslcw/hourglass/internal/tracker"
)

const spiGetWorkArea = 0x0030

type winRect struct {
	left, top, right, bottom int32
}

var procSystemParametersInfoW = modUser32.NewProc("SystemParametersInfoW")

func stringsReader(s string) io.Reader {
	return strings.NewReader(s)
}

func hostPlatform() string {
	return win32.Platform()
}

func clientURLFromAddr(addr string) string {
	a := strings.TrimSpace(addr)
	if a == "" || strings.HasPrefix(a, ":") {
		if a == "" {
			return "http://127.0.0.1:7468"
		}
		return "http://127.0.0.1" + a
	}
	if strings.HasPrefix(a, "0.0.0.0:") {
		return "http://127.0.0.1:" + strings.TrimPrefix(a, "0.0.0.0:")
	}
	return "http://" + a
}

// widgetWindowBounds computes a compact bottom-right popover geometry right above
// the Windows 11 taskbar, similar to the Omarchy top-bar plugin card.
func widgetWindowBounds() (x, y, w, h int32) {
	w, h = 420, 680
	var rc winRect
	r, _, _ := procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&rc)), 0)
	if r != 0 && rc.right > rc.left && rc.bottom > rc.top {
		workW := rc.right - rc.left
		workH := rc.bottom - rc.top
		if h > workH-24 {
			h = workH - 24
		}
		if w > workW-24 {
			w = workW - 24
		}
		x = rc.right - w - 14
		y = rc.bottom - h - 14
		if x < rc.left {
			x = rc.left
		}
		if y < rc.top {
			y = rc.top
		}
		return x, y, w, h
	}
	return 960, 180, w, h
}

func openWindowsAppWindow(url string) {
	x, y, w, h := widgetWindowBounds()
	profileDir := filepath.Join(os.Getenv("LOCALAPPDATA"), "Hourglass", "widget-profile")
	_ = os.MkdirAll(profileDir, 0o755)

	args := []string{
		"--app=" + url,
		fmt.Sprintf("--window-size=%d,%d", w, h),
		fmt.Sprintf("--window-position=%d,%d", x, y),
		"--user-data-dir=" + profileDir,
		"--no-first-run",
		"--no-default-browser-check",
	}

	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
	}
	for _, bin := range candidates {
		if bin != "" {
			if _, err := os.Stat(bin); err == nil {
				cmd := exec.Command(bin, args...)
				cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
				_ = cmd.Start()
				return
			}
		}
	}
	_ = exec.Command("cmd", "/c", "start", "", url).Start()
}

// handleDesktopLaunch checks if Hourglass is already running on Windows.
//   - If already running in background mode (--background), exits silently (avoid duplicate tray).
//   - If already running and launched normally, pops open the compact bottom-right widget and exits.
//   - If not running yet, starts the daemon (silently in tray when --background, or opens widget once ready).
func handleDesktopLaunch(addr string, background bool) bool {
	url := clientURLFromAddr(addr)
	client := &http.Client{Timeout: 400 * time.Millisecond}
	if resp, err := client.Get(url + "/api/ping"); err == nil {
		resp.Body.Close()
		if !background {
			openWindowsAppWindow(url)
		}
		return true
	}
	if !background {
		go func() {
			time.Sleep(650 * time.Millisecond)
			openWindowsAppWindow(url)
		}()
	}
	return false
}

func startCollectors(ctx context.Context, tr *tracker.Tracker) {
	go win32.Run(ctx,
		func(app, title string, at time.Time) {
			tr.Observe(tracker.Observation{App: app, Title: title, At: at})
		},
		func(name, state, detail string) {
			tr.SetCollector(name, state, detail)
		},
	)
	go win32.RunIdle(ctx, win32.DefaultIdleTimeout, func(idle bool, at time.Time) {
		if idle {
			tr.SetPresence(tracker.PresenceIdle, at)
		} else {
			tr.SetPresence(tracker.PresenceActive, at)
		}
	})
}
