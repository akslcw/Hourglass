//go:build !linux

package hyprland

import (
	"context"
	"runtime"
	"time"
)

// Name returns the collector name for /api/status on non-Linux platforms.
func Name() string { return "stub" }

// Platform returns the OS platform identifier.
func Platform() string { return runtime.GOOS }

// Run reports that no window collector is implemented on this platform.
func Run(_ context.Context, _ func(app, title string, at time.Time), onStatus func(name, state, detail string)) {
	onStatus(Name(), "unavailable", "collector not available on "+runtime.GOOS)
}
