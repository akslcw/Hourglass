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
	"github.com/akslcw/hourglass/internal/privacy"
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
	RegisterWithHook(mux, s, nil)
}

// RegisterWithHook attaches /sync/v1/* handlers to mux and invokes onSpansPushed
// asynchronously whenever a push accepts one or more activity_spans.
func RegisterWithHook(mux *http.ServeMux, s *store.Store, onSpansPushed func()) {
	h := &handler{store: s, onSpansPushed: onSpansPushed}
	mux.HandleFunc("POST /sync/v1/push", h.handlePush)
	mux.HandleFunc("GET /sync/v1/pull", h.handlePull)
}

type handler struct {
	store         *store.Store
	onSpansPushed func()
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
		Devices []model.Device     `json:"devices"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024*1024))
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json body")
		return
	}

	for _, d := range req.Devices {
		_ = h.store.UpsertDeviceMeta(d.ID, d.Name, d.Platform)
	}

	userRules, _ := h.store.ListRules()

	accepted := 0
	acceptedSpans := 0
	for _, ch := range req.Changes {
		if ch.Table == "activity_spans" && ch.Row != nil {
			if rowString(ch.Row, "device_id") == "" {
				ch.Row["device_id"] = dev.ID
			}
			if skip := applyRulesToSyncedSpan(ch.Row, userRules); skip {
				continue
			}
		} else if ch.Table == "life_entries" && ch.Row != nil {
			if rowString(ch.Row, "device_id") == "" {
				ch.Row["device_id"] = dev.ID
			}
		}
		applied, err := h.store.ApplySyncChange(dev.ID, ch)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if applied {
			accepted++
			if ch.Table == "activity_spans" {
				acceptedSpans++
			}
		}
	}
	if acceptedSpans > 0 && h.onSpansPushed != nil {
		h.onSpansPushed()
	}
	writeJSON(w, http.StatusOK, map[string]any{"accepted": accepted})
}

func rowString(row map[string]any, key string) string {
	v, ok := row[key]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// applyRulesToSyncedSpan enforces desktop privacy & custom category rules on incoming
// remote device spans (e.g. Android). Returns true if the span should be skipped.
func applyRulesToSyncedSpan(row map[string]any, userRules []model.Rule) bool {
	app := rowString(row, "app")
	label := rowString(row, "label")
	title := rowString(row, "title")
	matchTitle := strings.TrimSpace(label + " " + title)

	switch privacy.Evaluate(app, matchTitle, userRules) {
	case privacy.ActionSkip:
		return true
	case privacy.ActionAppOnly:
		row["title"] = ""
	}

	for _, r := range userRules {
		if r.RuleType != model.RuleCategory {
			continue
		}
		if privacy.MatchRule(r, app, matchTitle) || (label != "" && privacy.MatchRule(r, label, title)) {
			if r.Category != "" {
				row["category"] = r.Category
			}
			if r.Label != "" {
				row["label"] = r.Label
			}
			break
		}
	}
	return false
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
		"devices": h.store.ListDeviceMetas(),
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
