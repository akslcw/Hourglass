//go:build windows

package main

import (
	"context"
	"time"

	"github.com/akslcw/hourglass/internal/collector/win32"
	"github.com/akslcw/hourglass/internal/tracker"
)

func hostPlatform() string {
	return win32.Platform()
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
