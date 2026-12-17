//go:build linux

package hyprland

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"time"
)

// Name returns the collector name for /api/status.
func Name() string { return "hyprland" }

// Platform returns the platform identifier for this device.
func Platform() string {
	if os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") != "" {
		return "linux_hyprland"
	}
	return "linux"
}

// Run connects to Hyprland's IPC sockets and streams active window events until
// ctx is cancelled. If not running under Hyprland, it reports state "unavailable"
// and returns cleanly.
func Run(ctx context.Context, onWindow func(app, title string, at time.Time), onStatus func(name, state, detail string)) {
	sig := os.Getenv("HYPRLAND_INSTANCE_SIGNATURE")
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	if sig == "" || runtimeDir == "" {
		onStatus(Name(), "unavailable", "not running under Hyprland")
		return
	}
	hyprDir := filepath.Join(runtimeDir, "hypr", sig)
	sock1 := filepath.Join(hyprDir, ".socket.sock")
	sock2 := filepath.Join(hyprDir, ".socket2.sock")

	runSockets(ctx, sock1, sock2, onWindow, onStatus)
}

func runSockets(ctx context.Context, sock1, sock2 string, onWindow func(app, title string, at time.Time), onStatus func(name, state, detail string)) {
	backoff := time.Second
	const maxBackoff = 30 * time.Second

	for ctx.Err() == nil {
		conn, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "unix", sock2)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			onStatus(Name(), "unavailable", fmt.Sprintf("connect failed: %v", err))
			slog.Warn("hyprland socket2 connect failed", "err", err, "retryIn", backoff)
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			if backoff < maxBackoff {
				backoff *= 2
				if backoff > maxBackoff {
					backoff = maxBackoff
				}
			}
			continue
		}

		backoff = time.Second
		onStatus(Name(), "running", "")

		var st State
		if addr, class, title, ok := queryInitialWindow(sock1); ok {
			st.Seed(addr, class, title)
			onWindow(class, title, time.Now())
		}

		done := make(chan struct{})
		go func() {
			select {
			case <-ctx.Done():
				_ = conn.Close()
			case <-done:
			}
		}()

		scanner := bufio.NewScanner(conn)
		scanner.Buffer(make([]byte, 0, 16*1024), 1024*1024)
		for scanner.Scan() {
			if app, title, emit := st.HandleLine(scanner.Text()); emit {
				onWindow(app, title, time.Now())
			}
		}
		close(done)
		_ = conn.Close()

		if ctx.Err() != nil {
			return
		}
		detail := "socket closed"
		if err := scanner.Err(); err != nil {
			detail = err.Error()
		}
		onStatus(Name(), "unavailable", "reconnecting: "+detail)
		slog.Warn("hyprland socket2 disconnected, reconnecting", "detail", detail, "retryIn", backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
	}
}

func queryInitialWindow(sock1 string) (addr, class, title string, ok bool) {
	conn, err := net.DialTimeout("unix", sock1, 2*time.Second)
	if err != nil {
		return "", "", "", false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write([]byte("j/activewindow")); err != nil {
		return "", "", "", false
	}
	data, err := io.ReadAll(io.LimitReader(conn, 1024*1024))
	if err != nil {
		return "", "", "", false
	}
	return ParseInitialJSON(data)
}
