package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
	"time"
)

const sessionCookieName = "hg_session"

// ConfigureCloud enables headless cloud relay mode. When password is non-empty,
// all /api/* routes (except /api/ping and /api/auth/*) require a valid session cookie.
func (srv *Server) ConfigureCloud(password string) {
	srv.cloudMode = true
	p := strings.TrimSpace(password)
	if p != "" {
		sum := sha256.Sum256([]byte("hg_web_v1:" + p))
		srv.webPassToken = hex.EncodeToString(sum[:])
	} else {
		srv.webPassToken = ""
	}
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
