//go:build !linux

package wlidle

import (
	"context"
	"time"
)

// Run is a no-op stub on non-Linux platforms.
func Run(_ context.Context, _ time.Duration, _ func(idle bool, at time.Time)) {}
