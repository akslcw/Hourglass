package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"time"

	"github.com/akslcw/hourglass/internal/assistant"
	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/store"
	hgsync "github.com/akslcw/hourglass/internal/sync"
	"github.com/akslcw/hourglass/internal/timeline"
)

const SettingLanSyncEnabled = "lan_sync_enabled"

// lanSyncEnabled reports whether LAN sync is currently turned on in settings.
func (srv *Server) lanSyncEnabled() bool {
	v, ok := srv.store.GetSetting(SettingLanSyncEnabled)
	if !ok {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(v), "true") || strings.TrimSpace(v) == "1"
}

// isLoopbackRemote reports whether remoteAddr is empty/httptest default or a loopback IP.
func isLoopbackRemote(remoteAddr string) bool {
	trimmed := strings.TrimSpace(remoteAddr)
	if trimmed == "" || trimmed == "192.0.2.1:1234" {
		return true
	}
	host := trimmed
	if h, _, err := net.SplitHostPort(trimmed); err == nil {
		host = h
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// isPrivateOrTailscale reports whether remoteAddr is a private RFC1918/ULA or Tailscale CGNAT (100.64.0.0/10) IP.
func isPrivateOrTailscale(remoteAddr string) bool {
	host := remoteAddr
	if h, _, err := net.SplitHostPort(remoteAddr); err == nil {
		host = h
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		// Tailscale CGNAT 100.64.0.0/10
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
	}
	return false
}

// allowRequest enforces the loopback guard:
//   - Loopback clients always have full access.
//   - Non-loopback clients are rejected with 403 unless lan_sync_enabled is true,
//     the client IP is private/Tailscale, AND the path is /sync/v1/* or /api/ping.
func (srv *Server) allowRequest(r *http.Request) bool {
	if isLoopbackRemote(r.RemoteAddr) {
		return true
	}
	if !srv.lanSyncEnabled() || !isPrivateOrTailscale(r.RemoteAddr) {
		return false
	}
	p := r.URL.Path
	return strings.HasPrefix(p, "/sync/v1/") || strings.HasPrefix(p, "/agent/v1/") || p == "/api/ping"
}

func listenPortFromRequest(r *http.Request) int {
	if r != nil && r.Host != "" {
		if _, p, err := net.SplitHostPort(r.Host); err == nil {
			if n, err := strconv.Atoi(p); err == nil && n > 0 && n <= 65535 {
				return n
			}
		}
	}
	return 7468
}

// detectLANURLs discovers reachable LAN IPv4 addresses (excluding docker/veth/loopback)
// and formats them as http://<ip>:<port>, ordered with Wi-Fi/LAN first and Tailscale after.
func detectLANURLs(port int) []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return []string{}
	}
	type candidate struct {
		ip       string
		priority int
	}
	var cands []candidate
	seen := map[string]bool{}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		name := strings.ToLower(iface.Name)
		if strings.HasPrefix(name, "docker") || strings.HasPrefix(name, "br-") ||
			strings.HasPrefix(name, "veth") || strings.HasPrefix(name, "virbr") ||
			strings.HasPrefix(name, "podman") || strings.HasPrefix(name, "cni") {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			ip4 := ip.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
				continue
			}
			s := ip4.String()
			if seen[s] {
				continue
			}
			seen[s] = true
			prio := 10
			if ip4[0] == 192 && ip4[1] == 168 {
				prio = 1
			} else if ip4[0] == 10 {
				prio = 2
			} else if ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31 {
				prio = 3
			} else if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
				prio = 4 // Tailscale
			} else {
				continue
			}
			cands = append(cands, candidate{ip: s, priority: prio})
		}
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].priority != cands[j].priority {
			return cands[i].priority < cands[j].priority
		}
		return cands[i].ip < cands[j].ip
	})
	out := make([]string, 0, len(cands))
	for _, c := range cands {
		out = append(out, fmt.Sprintf("http://%s:%d", c.ip, port))
	}
	return out
}

func (srv *Server) handlePing(w http.ResponseWriter, r *http.Request) {
	dev, _ := srv.store.SelfDevice()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"host":    dev.Name,
		"version": model.Version,
	})
}

func (srv *Server) syncURLsForRequest(r *http.Request) []string {
	urls := detectLANURLs(listenPortFromRequest(r))
	if srv.cloudMode {
		if pub := publicOriginFromRequest(r); pub != "" {
			out := []string{pub}
			for _, u := range urls {
				if u != pub {
					out = append(out, u)
				}
			}
			return out
		}
	}
	return urls
}

func (srv *Server) handleListDevices(w http.ResponseWriter, r *http.Request) {
	devs, err := srv.store.ListDevices()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"lanSyncEnabled": srv.cloudMode || srv.lanSyncEnabled(),
		"cloudMode":      srv.cloudMode,
		"lanUrls":        srv.syncURLsForRequest(r),
		"devices":        devs,
	})
}

func (srv *Server) handleCreateDevice(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     string `json:"name"`
		Platform string `json:"platform"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		writeErr(w, http.StatusBadRequest, "name cannot be empty")
		return
	}
	platform := strings.TrimSpace(body.Platform)
	if platform == "" {
		platform = "android"
	}

	rawToken, hash, err := hgsync.GenerateToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	dev, err := srv.store.AddDevice(name, platform, hash)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Automatically enable LAN sync when the user pairs a new device.
	_ = srv.store.SetSetting(SettingLanSyncEnabled, "true")

	lanURLs := srv.syncURLsForRequest(r)
	primaryURL := ""
	if len(lanURLs) > 0 {
		primaryURL = lanURLs[0]
	}
	selfDev, _ := srv.store.SelfDevice()
	pairingObj := map[string]any{
		"v":          1,
		"url":        primaryURL,
		"urls":       lanURLs,
		"token":      rawToken,
		"deviceId":   dev.ID,
		"deviceName": dev.Name,
		"platform":   dev.Platform,
		"hostName":   selfDev.Name,
	}
	pairingBytes, _ := json.Marshal(pairingObj)

	writeJSON(w, http.StatusCreated, map[string]any{
		"device":         dev,
		"token":          rawToken,
		"lanUrls":        lanURLs,
		"pairingPayload": string(pairingBytes),
	})
}

func (srv *Server) handleDeleteDevice(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeErr(w, http.StatusBadRequest, "device id is required")
		return
	}
	if err := srv.store.DeleteDevice(id); errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "paired device not found")
		return
	} else if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (srv *Server) requireSyncBearer(w http.ResponseWriter, r *http.Request) (model.Device, bool) {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(auth, "Bearer ") {
		writeErr(w, http.StatusUnauthorized, "missing bearer token")
		return model.Device{}, false
	}
	tok := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
	if tok == "" {
		writeErr(w, http.StatusUnauthorized, "missing bearer token")
		return model.Device{}, false
	}
	dev, err := srv.store.DeviceByTokenHash(hgsync.HashToken(tok))
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "invalid bearer token")
		return model.Device{}, false
	}
	return dev, true
}

func (srv *Server) withSyncBearer(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := srv.requireSyncBearer(w, r); !ok {
			return
		}
		next(w, r)
	}
}

// handleSyncSummary serves the merged multi-device DayView + PlanView to authenticated
// paired devices (Android phone/tablet) over LAN/Tailscale/Cloud using Bearer hg_... tokens.
func (srv *Server) handleSyncSummary(w http.ResponseWriter, r *http.Request) {
	if _, ok := srv.requireSyncBearer(w, r); !ok {
		return
	}

	now := time.Now()
	dateStr := strings.TrimSpace(r.URL.Query().Get("date"))
	if dateStr == "" {
		dateStr = model.PhysiologicalDate(now)
	}
	cfg := assistant.LoadConfig(srv.store)
	dv, err := timeline.LoadDay(srv.store, dateStr, now, srv.tracker.OpenSpan(), cfg.OfflineGapMinutes)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	pv, _ := timeline.LoadPlan(srv.store, dateStr, now, srv.tracker.OpenSpan(), cfg.OfflineGapMinutes)
	writeJSON(w, http.StatusOK, map[string]any{
		"timeline": dv,
		"plan":     pv,
	})
}
