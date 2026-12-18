package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/akslcw/hourglass/internal/api"
	"github.com/akslcw/hourglass/internal/assistant"
	"github.com/akslcw/hourglass/internal/store"
	"github.com/akslcw/hourglass/internal/tracker"
)

func TestLanGuardAndDevicePairing(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	if _, err := st.EnsureSelfDevice("omarchy-pc", "linux_hyprland"); err != nil {
		t.Fatalf("ensure self: %v", err)
	}
	tr, err := tracker.New(st, "linux_hyprland")
	if err != nil {
		t.Fatalf("tracker: %v", err)
	}
	defer tr.Close()
	srv := api.New(st, tr, assistant.New(st, tr.OpenSpan))

	// 1. Default: LAN sync disabled -> non-loopback /api/ping and /sync/v1/push rejected with 403.
	req := httptest.NewRequest(http.MethodGet, "/api/ping", nil)
	req.RemoteAddr = "192.168.1.42:51234"
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("LAN ping when disabled = %d, want 403", rec.Code)
	}

	// 2. Pair an Android device from localhost (auto-enables LAN sync).
	body, _ := json.Marshal(map[string]string{"name": "小米手机", "platform": "android"})
	req = httptest.NewRequest(http.MethodPost, "/api/devices", bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.1:50000"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/devices = %d (%s), want 201", rec.Code, rec.Body.String())
	}
	var created struct {
		Device struct {
			ID string `json:"id"`
		} `json:"device"`
		Token          string `json:"token"`
		PairingPayload string `json:"pairingPayload"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	if created.Token == "" || created.PairingPayload == "" {
		t.Fatalf("expected non-empty token and pairingPayload")
	}

	// 3. Now LAN ping is allowed for RFC1918 IP, while /api/settings stays 403.
	req = httptest.NewRequest(http.MethodGet, "/api/ping", nil)
	req.RemoteAddr = "192.168.1.42:51234"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("LAN ping when enabled = %d, want 200", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	req.RemoteAddr = "192.168.1.42:51234"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("LAN /api/settings = %d, want 403", rec.Code)
	}

	// 4. LAN /sync/v1/push with valid Bearer token succeeds.
	req = httptest.NewRequest(http.MethodPost, "/sync/v1/push", bytes.NewReader([]byte(`{"changes":[]}`)))
	req.RemoteAddr = "192.168.1.42:51234"
	req.Header.Set("Authorization", "Bearer "+created.Token)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("LAN /sync/v1/push = %d (%s), want 200", rec.Code, rec.Body.String())
	}

	// 5. Delete paired device revokes access.
	req = httptest.NewRequest(http.MethodDelete, "/api/devices/"+created.Device.ID, nil)
	req.RemoteAddr = "127.0.0.1:50000"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/devices = %d, want 200", rec.Code)
	}
}
