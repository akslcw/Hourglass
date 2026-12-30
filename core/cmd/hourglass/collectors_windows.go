//go:build windows

package main

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows/registry"

	"github.com/akslcw/hourglass/internal/collector/win32"
	"github.com/akslcw/hourglass/internal/tracker"
)

const (
	winRunRegPath   = `Software\Microsoft\Windows\CurrentVersion\Run`
	winRunRegName   = "Hourglass"
	winMutexName    = `Local\HourglassSingleInstanceV2`
	errAlreadyExist = 183
)

var (
	singleInstanceMutex uintptr
	procCreateMutexW    = modKernel32.NewProc("CreateMutexW")
	procFindWindowW     = modUser32.NewProc("FindWindowW")
)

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

// openURLInBrowser opens a URL in the user's default Windows browser.
func openURLInBrowser(u string) {
	cmd := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", u)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = cmd.Start()
}

// migrateLegacyWindowsData ensures any stray hourglass.db in the legacy
// %LOCALAPPDATA%\Hourglass directory is safely copied to %APPDATA%\Hourglass
// before opening the store (never overwrites an existing database).
func migrateLegacyWindowsData() {
	localApp := os.Getenv("LOCALAPPDATA")
	appData, err := os.UserConfigDir()
	if localApp == "" || err != nil || appData == "" {
		return
	}
	legacyDir := filepath.Join(localApp, "Hourglass")
	targetDir := filepath.Join(appData, "Hourglass")
	legacyDB := filepath.Join(legacyDir, "hourglass.db")
	targetDB := filepath.Join(targetDir, "hourglass.db")

	if _, err := os.Stat(legacyDB); err != nil {
		return
	}
	if _, err := os.Stat(targetDB); err == nil {
		return // target already exists; do not overwrite
	}
	if err := os.MkdirAll(targetDir, 0o700); err != nil {
		return
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		src := legacyDB + suffix
		dst := targetDB + suffix
		if data, err := os.ReadFile(src); err == nil {
			_ = os.WriteFile(dst, data, 0o600)
		}
	}
}

func isAutostartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, winRunRegPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	val, _, err := k.GetStringValue(winRunRegName)
	return err == nil && strings.TrimSpace(val) != ""
}

func setAutostartEnabled(enable bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, winRunRegPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !enable {
		err = k.DeleteValue(winRunRegName)
		if err == registry.ErrNotExist {
			return nil
		}
		return err
	}
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := `"` + exePath + `" run --addr 127.0.0.1:7468 --background`
	return k.SetStringValue(winRunRegName, cmd)
}

var startWithWindowOpen bool

// handleDesktopLaunch enforces single-instance execution via a Win32 Named Mutex.
//   - If an instance is already running and launched with --background, exits silently.
//   - If already running and launched normally, wakes its tray popover via Win32 IPC and exits.
//   - If first instance, migrates any legacy DB and records whether to open the popover once ready.
func handleDesktopLaunch(addr string, background bool) bool {
	migrateLegacyWindowsData()

	namePtr, _ := syscall.UTF16PtrFromString(winMutexName)
	h, _, lastErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(namePtr)))
	if h != 0 {
		singleInstanceMutex = h
	}
	if errno, ok := lastErr.(syscall.Errno); ok && errno == errAlreadyExist {
		if !background {
			clsPtr, _ := syscall.UTF16PtrFromString("HourglassTrayWindowClass")
			hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(clsPtr)), 0)
			if hwnd != 0 {
				procPostMessageW.Call(hwnd, wmShowPopover, 0, 0)
			} else {
				openURLInBrowser(clientURLFromAddr(addr))
			}
		}
		return true
	}

	startWithWindowOpen = !background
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
