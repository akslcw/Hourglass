//go:build linux

package wlidle

import (
	"context"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"time"
)

// Run connects to the Wayland display socket and listens for ext-idle-notify-v1
// idled/resumed events without polling. If Wayland or ext-idle-notify-v1 is
// unavailable, it logs gracefully and returns.
func Run(ctx context.Context, timeout time.Duration, onIdle func(idle bool, at time.Time)) {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	sockPath := resolveSocketPath()
	if sockPath == "" {
		slog.Info("wlidle disabled: WAYLAND_DISPLAY not set")
		return
	}

	conn, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "unix", sockPath)
	if err != nil {
		slog.Info("wlidle unavailable: could not connect to Wayland socket", "path", sockPath, "err", err)
		return
	}
	defer conn.Close()

	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()
	defer close(done)

	// Request registry and initial sync barrier.
	initMsgs := append(EncodeGetRegistry(ObjRegistry), EncodeSync(ObjSyncCB)...)
	if _, err := conn.Write(initMsgs); err != nil {
		slog.Warn("wlidle handshake write failed", "err", err)
		return
	}

	var (
		hasSeat, hasNotifier  bool
		seatName, seatVer     uint32
		notifName, notifVer   uint32
		subscribed            bool
	)

	for {
		msg, err := ReadMessage(conn)
		if err != nil {
			if ctx.Err() != nil || err == io.EOF {
				return
			}
			slog.Warn("wlidle read failed", "err", err)
			return
		}

		switch msg.ObjectID {
		case ObjDisplay:
			switch msg.Opcode {
			case EvDisplayError:
				oid, code, text, _ := DecodeDisplayError(msg.Payload)
				slog.Warn("wlidle display protocol error", "object", oid, "code", code, "message", text)
				return
			case EvDisplayDeleteID:
				_, _ = DecodeDisplayDeleteID(msg.Payload)
			}

		case ObjRegistry:
			if msg.Opcode == EvRegistryGlobal {
				name, iface, ver, err := DecodeRegistryGlobal(msg.Payload)
				if err != nil {
					continue
				}
				switch iface {
				case "wl_seat":
					if !hasSeat {
						hasSeat, seatName, seatVer = true, name, ver
					}
				case "ext_idle_notifier_v1":
					if !hasNotifier {
						hasNotifier, notifName, notifVer = true, name, ver
					}
				}
			}

		case ObjSyncCB:
			if msg.Opcode == EvCallbackDone && !subscribed {
				if !hasSeat || !hasNotifier {
					slog.Info("wlidle unavailable: compositor missing wl_seat or ext_idle_notifier_v1",
						"hasSeat", hasSeat, "hasNotifier", hasNotifier)
					return
				}
				if seatVer > 1 {
					seatVer = 1
				}
				if notifVer > 1 {
					notifVer = 1
				}
				var req []byte
				req = append(req, EncodeRegistryBind(ObjRegistry, seatName, "wl_seat", seatVer, ObjSeat)...)
				req = append(req, EncodeRegistryBind(ObjRegistry, notifName, "ext_idle_notifier_v1", notifVer, ObjNotifier)...)
				req = append(req, EncodeGetIdleNotification(ObjNotifier, ObjNotif, uint32(timeout.Milliseconds()), ObjSeat)...)
				if _, err := conn.Write(req); err != nil {
					slog.Warn("wlidle bind failed", "err", err)
					return
				}
				subscribed = true
				slog.Info("wlidle subscribed to ext_idle_notifier_v1", "timeout", timeout)
			}

		case ObjNotif:
			switch msg.Opcode {
			case EvNotifIdled:
				onIdle(true, time.Now())
			case EvNotifResumed:
				onIdle(false, time.Now())
			}
		}
	}
}

func resolveSocketPath() string {
	disp := os.Getenv("WAYLAND_DISPLAY")
	if disp == "" {
		return ""
	}
	if filepath.IsAbs(disp) {
		return disp
	}
	rt := os.Getenv("XDG_RUNTIME_DIR")
	if rt == "" {
		return ""
	}
	return filepath.Join(rt, disp)
}
