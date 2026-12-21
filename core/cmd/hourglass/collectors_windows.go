//go:build windows

package main

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/akslcw/hourglass/internal/collector/win32"
	"github.com/akslcw/hourglass/internal/tracker"
)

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

func openWindowsAppWindow(url string) {
	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
	}
	for _, bin := range candidates {
		if bin != "" {
			if _, err := os.Stat(bin); err == nil {
				_ = exec.Command(bin, "--app="+url).Start()
				return
			}
		}
	}
	_ = exec.Command("cmd", "/c", "start", "", url).Start()
}

// handleDesktopLaunch checks if Hourglass is already running on Windows when the user
// double-clicks the shortcut. If already running, opens the app window and exits cleanly;
// otherwise opens the app window right after this instance starts listening.
func handleDesktopLaunch(addr string, background bool) bool {
	if background {
		return false
	}
	url := clientURLFromAddr(addr)
	client := &http.Client{Timeout: 500 * time.Millisecond}
	if resp, err := client.Get(url + "/api/ping"); err == nil {
		resp.Body.Close()
		openWindowsAppWindow(url)
		return true
	}
	go func() {
		time.Sleep(700 * time.Millisecond)
		openWindowsAppWindow(url)
	}()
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
