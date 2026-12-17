// Package sync implements the Phase 1 HTTP sync protocol (/sync/v1/push and /sync/v1/pull).
package sync

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/store"
)

// HashToken computes the SHA-256 hex digest of a raw sync bearer token.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// GenerateToken returns a fresh random sync token and its SHA-256 hash.
func GenerateToken() (raw, hash string, err error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", "", err
	}
	raw = "hg_" + hex.EncodeToString(b[:])
	return raw, HashToken(raw), nil
}

// Register attaches /sync/v1/* handlers to mux.
func Register(mux *http.ServeMux, s *store.Store) {
	h := &handler{store: s}
	mux.HandleFunc("POST /sync/v1/push", h.handlePush)
	mux.HandleFunc("GET /sync/v1/pull", h.handlePull)
}

type handler struct {
	store *store.Store
}

func (h *handler) authenticate(r *http.Request) (model.Device, bool) {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(auth, "Bearer ") {
		return model.Device{}, false
	}
	tok := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
	if tok == "" {
		return model.Device{}, false
	}
	dev, err := h.store.DeviceByTokenHash(HashToken(tok))
	if err != nil {
		return model.Device{}, false
	}
	return dev, true
}

func (h *handler) handlePush(w http.ResponseWriter, r *http.Request) {
	dev, ok := h.authenticate(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "invalid or missing bearer token")
		return
	}

	var req struct {
		Changes []store.SyncChange `json:"changes"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024*1024))
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json body")
		return
	}

	accepted := 0
	for _, ch := range req.Changes {
		applied, err := h.store.ApplySyncChange(dev.ID, ch)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if applied {
			accepted++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"accepted": accepted})
}

func (h *handler) handlePull(w http.ResponseWriter, r *http.Request) {
	dev, ok := h.authenticate(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "invalid or missing bearer token")
		return
	}

	var since int64
	if raw := r.URL.Query().Get("since"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			writeErr(w, http.StatusBadRequest, "invalid since cursor")
			return
		}
		since = n
	}

	limit := 500
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			writeErr(w, http.StatusBadRequest, "invalid limit")
			return
		}
		limit = n
	}

	changes, cursor, more, err := h.store.PullSyncChanges(dev.ID, since, limit)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"changes": changes,
		"cursor":  cursor,
		"more":    more,
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
