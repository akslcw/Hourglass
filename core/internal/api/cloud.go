package api

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	hgsync "github.com/akslcw/hourglass/internal/sync"
)

const sessionCookieName = "hg_session"

// ConfigureCloud enables headless cloud sync server mode (no web UI by default).
// Clients authenticate via POST /sync/v1/login with the shared account password.
func (srv *Server) ConfigureCloud(password string) {
	srv.cloudMode = true
	srv.headless = true
	p := strings.TrimSpace(password)
	if p != "" {
		sum := sha256.Sum256([]byte("hg_web_v1:" + p))
		srv.webPassToken = hex.EncodeToString(sum[:])
	} else {
		srv.webPassToken = ""
	}
}

// EnableCloudWeb opts back into serving the embedded web UI in cloud mode (--web).
func (srv *Server) EnableCloudWeb() {
	srv.headless = false
}

func (srv *Server) verifyPassword(raw string) bool {
	if srv.webPassToken == "" {
		return false
	}
	sum := sha256.Sum256([]byte("hg_web_v1:" + strings.TrimSpace(raw)))
	got := hex.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(got), []byte(srv.webPassToken)) == 1
}

// handleSyncLogin allows any device (Omarchy desktop, Android phone/tablet) to sign in
// to the personal cloud sync server with the shared account password + its stable deviceId,
// issuing a Bearer token without needing a web UI or QR codes.
func (srv *Server) handleSyncLogin(w http.ResponseWriter, r *http.Request) {
	if !srv.cloudMode {
		writeErr(w, http.StatusForbidden, "sync login is only available on cloud server")
		return
	}
	if srv.webPassToken == "" {
		writeErr(w, http.StatusForbidden, "cloud server password is not configured")
		return
	}
	var body struct {
		Password   string `json:"password"`
		DeviceID   string `json:"deviceId"`
		DeviceName string `json:"deviceName"`
		Platform   string `json:"platform"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if !srv.verifyPassword(body.Password) {
		writeErr(w, http.StatusUnauthorized, "同步口令不正确")
		return
	}
	rawTok, hash, err := hgsync.GenerateToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	dev, err := srv.store.UpsertPairedDevice(body.DeviceID, body.DeviceName, body.Platform, hash)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	selfDev, _ := srv.store.SelfDevice()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"token":      rawTok,
		"deviceId":   dev.ID,
		"deviceName": dev.Name,
		"platform":   dev.Platform,
		"host":       selfDev.Name,
	})
}

// handleLocalSyncLogin lets the local desktop app sign into the user's cloud server
// with just server URL + account password; the daemon registers itself and syncs immediately.
func (srv *Server) handleLocalSyncLogin(w http.ResponseWriter, r *http.Request) {
	if srv.cloudMode {
		writeErr(w, http.StatusBadRequest, "already running in cloud server mode")
		return
	}
	var body struct {
		URL      string `json:"url"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	baseURL := strings.TrimRight(strings.TrimSpace(body.URL), "/")
	if baseURL == "" || (!strings.HasPrefix(baseURL, "http://") && !strings.HasPrefix(baseURL, "https://")) {
		writeErr(w, http.StatusBadRequest, "请填写有效的服务器地址（http:// 或 https://）")
		return
	}
	if strings.TrimSpace(body.Password) == "" {
		writeErr(w, http.StatusBadRequest, "请输入同步口令")
		return
	}
	selfDev, _ := srv.store.SelfDevice()
	reqBytes, _ := json.Marshal(map[string]string{
		"password":   strings.TrimSpace(body.Password),
		"deviceId":   selfDev.ID,
		"deviceName": selfDev.Name,
		"platform":   selfDev.Platform,
	})
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Post(baseURL+"/sync/v1/login", "application/json", bytes.NewReader(reqBytes))
	if err != nil {
		writeErr(w, http.StatusBadGateway, "无法连接云服务器："+err.Error())
		return
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var loginResp struct {
		OK    bool   `json:"ok"`
		Token string `json:"token"`
		Host  string `json:"host"`
		Error string `json:"error"`
	}
	_ = json.Unmarshal(respBody, &loginResp)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || loginResp.Token == "" {
		msg := loginResp.Error
		if msg == "" {
			msg = "登录失败（HTTP " + http.StatusText(resp.StatusCode) + "）"
		}
		writeErr(w, resp.StatusCode, msg)
		return
	}

	prevURL, _ := srv.store.GetSetting(hgsync.SettingRemoteURL)
	_ = srv.store.SetSetting(hgsync.SettingRemoteURL, baseURL)
	_ = srv.store.SetSetting(hgsync.SettingRemoteToken, loginResp.Token)
	if baseURL != strings.TrimRight(strings.TrimSpace(prevURL), "/") {
		_ = srv.store.DeleteSetting(hgsync.SettingRemotePushCursor)
		_ = srv.store.DeleteSetting(hgsync.SettingRemotePullCursor)
	}

	pushed, pulled := 0, 0
	if srv.syncTrigger != nil {
		p, l, err := srv.syncTrigger()
		if err != nil {
			writeErr(w, http.StatusBadGateway, "已登录，但首次同步失败："+err.Error())
			return
		}
		pushed, pulled = p, l
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"host":   loginResp.Host,
		"pushed": pushed,
		"pulled": pulled,
	})
}

func (srv *Server) sessionSignature() string {
	mac := hmac.New(sha256.New, []byte(srv.webPassToken))
	mac.Write([]byte("hourglass-session-v1"))
	return hex.EncodeToString(mac.Sum(nil))
}

func (srv *Server) isAuthenticatedWeb(r *http.Request) bool {
	if !srv.cloudMode || srv.webPassToken == "" {
		return true
	}
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c.Value == "" {
		return false
	}
	expected := srv.sessionSignature()
	return subtle.ConstantTimeCompare([]byte(c.Value), []byte(expected)) == 1
}

func (srv *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if !srv.cloudMode || srv.webPassToken == "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	sum := sha256.Sum256([]byte("hg_web_v1:" + strings.TrimSpace(body.Password)))
	got := hex.EncodeToString(sum[:])
	if subtle.ConstantTimeCompare([]byte(got), []byte(srv.webPassToken)) != 1 {
		writeErr(w, http.StatusUnauthorized, "口令不正确")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    srv.sessionSignature(),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   30 * 24 * 3600,
		Expires:  time.Now().Add(30 * 24 * time.Hour),
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (srv *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func publicOriginFromRequest(r *http.Request) string {
	if r == nil || strings.TrimSpace(r.Host) == "" {
		return ""
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + strings.TrimSpace(r.Host)
}
