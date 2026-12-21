//go:build !windows

package win32

import (
	"context"
	"time"
)

const DefaultIdleTimeout = 5 * time.Minute

func Platform() string { return "windows" }

func Run(ctx context.Context, onFocus func(app, title string, at time.Time), onStatus func(name, state, detail string)) {
	<-ctx.Done()
}

func RunIdle(ctx context.Context, timeout time.Duration, onIdle func(idle bool, at time.Time)) {
	<-ctx.Done()
}
