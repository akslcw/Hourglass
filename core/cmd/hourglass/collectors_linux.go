//go:build !windows

package main

import (
	"context"
	"time"

	"github.com/akslcw/hourglass/internal/collector/hyprland"
	"github.com/akslcw/hourglass/internal/collector/wlidle"
	"github.com/akslcw/hourglass/internal/tracker"
)

func hostPlatform() string {
	return hyprland.Platform()
}

func handleDesktopLaunch(addr string, background bool) bool {
	return false
}

func startSystemTray(ctx context.Context, addr string, cancel context.CancelFunc) {}

func startCollectors(ctx context.Context, tr *tracker.Tracker) {
	go hyprland.Run(ctx,
		func(app, title string, at time.Time) {
			tr.Observe(tracker.Observation{App: app, Title: title, At: at})
		},
		func(name, state, detail string) {
			tr.SetCollector(name, state, detail)
		},
	)
	go wlidle.Run(ctx, wlidle.DefaultTimeout, func(idle bool, at time.Time) {
		if idle {
			tr.SetPresence(tracker.PresenceIdle, at)
		} else {
			tr.SetPresence(tracker.PresenceActive, at)
		}
	})
}
