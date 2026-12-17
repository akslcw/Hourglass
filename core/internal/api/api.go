// Package api implements the Hourglass local HTTP API and wires sync + webui.
package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/akslcw/hourglass/internal/assistant"
	"github.com/akslcw/hourglass/internal/classify"
	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/privacy"
	"github.com/akslcw/hourglass/internal/store"
	hgsync "github.com/akslcw/hourglass/internal/sync"
	"github.com/akslcw/hourglass/internal/timeline"
	"github.com/akslcw/hourglass/internal/tracker"
	"github.com/akslcw/hourglass/internal/webui"
)

// Server holds dependencies for the HTTP API.
type Server struct {
	store     *store.Store
	tracker   *tracker.Tracker
	assistant *assistant.Service
	mux       *http.ServeMux
}

// New constructs an HTTP handler implementing docs/api.md, /sync/v1/*, and the SPA.
func New(s *store.Store, tr *tracker.Tracker, asst *assistant.Service) *Server {
	srv := &Server{
		store:     s,
		tracker:   tr,
		assistant: asst,
		mux:       http.NewServeMux(),
	}
	srv.routes()
	return srv
}

func (srv *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	srv.mux.ServeHTTP(w, r)
}

func (srv *Server) routes() {
	m := srv.mux

	m.HandleFunc("GET /api/status", srv.handleStatus)
	m.HandleFunc("GET /api/timeline", srv.handleTimeline)

	m.HandleFunc("POST /api/life-entries", srv.handleCreateLifeEntry)
	m.HandleFunc("PATCH /api/life-entries/{id}", srv.handleUpdateLifeEntry)
	m.HandleFunc("DELETE /api/life-entries/{id}", srv.handleDeleteLifeEntry)

	m.HandleFunc("GET /api/rules", srv.handleListRules)
	m.HandleFunc("POST /api/rules", srv.handleCreateRule)
	m.HandleFunc("DELETE /api/rules/{id}", srv.handleDeleteRule)

	m.HandleFunc("POST /api/pause", srv.handlePause)
	m.HandleFunc("POST /api/resume", srv.handleResume)

	m.HandleFunc("GET /api/settings", srv.handleGetSettings)
	m.HandleFunc("PUT /api/settings", srv.handlePutSettings)

	m.HandleFunc("GET /api/assistant/review", srv.handleGetReview)
	m.HandleFunc("POST /api/assistant/review", srv.handlePostReview)
	m.HandleFunc("POST /api/assistant/chat", srv.handleChat)
	m.HandleFunc("POST /api/assistant/note", srv.handleNote)

	m.HandleFunc("GET /api/trends", srv.handleTrends)

	// Sync protocol
	hgsync.Register(m, srv.store)

	// Unknown /api/* and /sync/* return JSON 404 instead of SPA index.html
	m.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "api endpoint not found")
	})
	m.HandleFunc("/sync/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "sync endpoint not found")
	})

	// Embedded PWA / SPA fallback
	m.Handle("/", webui.Handler())
}

func (srv *Server) buildStatus() map[string]any {
	dev, _ := srv.store.SelfDevice()
	cfg := assistant.LoadConfig(srv.store)
	aiModel := ""
	if cfg.Configured() {
		aiModel = cfg.Model
	}
	return map[string]any{
		"version":     model.Version,
		"device":      dev,
		"collector":   srv.tracker.CollectorStatus(),
		"presence":    srv.tracker.Presence(),
		"pausedUntil": srv.tracker.PausedUntil(),
		"current":     srv.tracker.CurrentSnapshot(),
		"ai": map[string]any{
			"configured": cfg.Configured(),
			"model":      aiModel,
		},
	}
}

func (srv *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, srv.buildStatus())
}

func (srv *Server) handleTimeline(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	dateStr := strings.TrimSpace(r.URL.Query().Get("date"))
	if dateStr == "" {
		dateStr = now.Format("2006-01-02")
	}
	cfg := assistant.LoadConfig(srv.store)
	var open *model.Span
	if dateStr == now.Format("2006-01-02") {
		open = srv.tracker.OpenSpan()
	}
	dv, err := timeline.LoadDay(srv.store, dateStr, now, open, cfg.OfflineGapMinutes)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, dv)
}

func (srv *Server) handleCreateLifeEntry(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StartedAt int64  `json:"startedAt"`
		EndedAt   int64  `json:"endedAt"`
		Category  string `json:"category"`
		Title     string `json:"title"`
		Note      string `json:"note"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.EndedAt <= body.StartedAt {
		writeErr(w, http.StatusBadRequest, "endedAt must be greater than startedAt")
		return
	}
	if body.Category == "" {
		body.Category = model.CatOther
	}
	if !model.ValidCategory(body.Category) {
		writeErr(w, http.StatusBadRequest, "invalid category")
		return
	}
	created, err := srv.store.CreateLifeEntry(model.LifeEntry{
		StartedAt: body.StartedAt,
		EndedAt:   body.EndedAt,
		Category:  body.Category,
		Title:     strings.TrimSpace(body.Title),
		Note:      strings.TrimSpace(body.Note),
		Source:    model.SourceManual,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (srv *Server) handleUpdateLifeEntry(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		StartedAt *int64  `json:"startedAt"`
		EndedAt   *int64  `json:"endedAt"`
		Category  *string `json:"category"`
		Title     *string `json:"title"`
		Note      *string `json:"note"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	existing, err := srv.store.GetLifeEntry(id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "life entry not found")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	newStart := existing.StartedAt
	if body.StartedAt != nil {
		newStart = *body.StartedAt
	}
	newEnd := existing.EndedAt
	if body.EndedAt != nil {
		newEnd = *body.EndedAt
	}
	if newEnd <= newStart {
		writeErr(w, http.StatusBadRequest, "endedAt must be greater than startedAt")
		return
	}
	if body.Category != nil && !model.ValidCategory(*body.Category) {
		writeErr(w, http.StatusBadRequest, "invalid category")
		return
	}
	updated, err := srv.store.UpdateLifeEntry(id, store.LifeEntryPatch{
		StartedAt: body.StartedAt,
		EndedAt:   body.EndedAt,
		Category:  body.Category,
		Title:     body.Title,
		Note:      body.Note,
	})
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "life entry not found")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (srv *Server) handleDeleteLifeEntry(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := srv.store.DeleteLifeEntry(id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "life entry not found")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (srv *Server) handleListRules(w http.ResponseWriter, r *http.Request) {
	userRules, err := srv.store.ListRules()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	priv := privacy.BuiltinRules()
	cats := classify.BuiltinRules()
	builtin := make([]model.Rule, 0, len(priv)+len(cats))
	builtin = append(builtin, priv...)
	builtin = append(builtin, cats...)

	writeJSON(w, http.StatusOK, map[string]any{
		"rules":   userRules,
		"builtin": builtin,
	})
}

func (srv *Server) handleCreateRule(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RuleType   string `json:"ruleType"`
		MatchField string `json:"matchField"`
		Pattern    string `json:"pattern"`
		Category   string `json:"category"`
		Label      string `json:"label"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	switch body.RuleType {
	case model.RulePrivacySkip, model.RulePrivacyAppOnly, model.RuleCategory:
	default:
		writeErr(w, http.StatusBadRequest, "invalid ruleType")
		return
	}
	if body.MatchField == "" {
		body.MatchField = model.MatchAny
	}
	switch body.MatchField {
	case model.MatchApp, model.MatchTitle, model.MatchAny:
	default:
		writeErr(w, http.StatusBadRequest, "invalid matchField")
		return
	}
	body.Pattern = strings.TrimSpace(body.Pattern)
	if body.Pattern == "" {
		writeErr(w, http.StatusBadRequest, "pattern cannot be empty")
		return
	}
	if body.RuleType == model.RuleCategory && !model.ValidCategory(body.Category) {
		writeErr(w, http.StatusBadRequest, "invalid category for category rule")
		return
	}

	created, err := srv.store.CreateRule(model.Rule{
		RuleType:   body.RuleType,
		MatchField: body.MatchField,
		Pattern:    body.Pattern,
		Category:   body.Category,
		Label:      strings.TrimSpace(body.Label),
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = srv.tracker.ReloadRules()
	writeJSON(w, http.StatusCreated, created)
}

func (srv *Server) handleDeleteRule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := srv.store.DeleteRule(id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "rule not found")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = srv.tracker.ReloadRules()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (srv *Server) handlePause(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Minutes int `json:"minutes"`
	}
	if r.Body != nil {
		if err := decodeJSONOptional(w, r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if body.Minutes < 0 {
		writeErr(w, http.StatusBadRequest, "minutes cannot be negative")
		return
	}
	srv.tracker.Pause(body.Minutes)
	writeJSON(w, http.StatusOK, srv.buildStatus())
}

func (srv *Server) handleResume(w http.ResponseWriter, r *http.Request) {
	srv.tracker.Resume()
	writeJSON(w, http.StatusOK, srv.buildStatus())
}

func (srv *Server) buildSettings() map[string]any {
	cfg := assistant.LoadConfig(srv.store)
	dev, _ := srv.store.SelfDevice()
	return map[string]any{
		"ai": map[string]any{
			"baseUrl":       cfg.BaseURL,
			"model":         cfg.Model,
			"hasKey":        cfg.APIKey != "",
			"sendRawTitles": cfg.SendRawTitles,
		},
		"offlineGapMinutes": cfg.OfflineGapMinutes,
		"deviceName":        dev.Name,
	}
}

func (srv *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, srv.buildSettings())
}

func (srv *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AI *struct {
			BaseURL       *string `json:"baseUrl"`
			Model         *string `json:"model"`
			APIKey        *string `json:"apiKey"`
			SendRawTitles *bool   `json:"sendRawTitles"`
		} `json:"ai"`
		OfflineGapMinutes *int    `json:"offlineGapMinutes"`
		DeviceName        *string `json:"deviceName"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.AI != nil {
		if body.AI.BaseURL != nil {
			if err := srv.store.SetSetting(assistant.SettingBaseURL, strings.TrimSpace(*body.AI.BaseURL)); err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
		}
		if body.AI.Model != nil {
			if err := srv.store.SetSetting(assistant.SettingModel, strings.TrimSpace(*body.AI.Model)); err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
		}
		if body.AI.APIKey != nil {
			key := strings.TrimSpace(*body.AI.APIKey)
			if key == "" {
				_ = srv.store.DeleteSetting(assistant.SettingAPIKey)
			} else if err := srv.store.SetSetting(assistant.SettingAPIKey, key); err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
		}
		if body.AI.SendRawTitles != nil {
			val := "false"
			if *body.AI.SendRawTitles {
				val = "true"
			}
			if err := srv.store.SetSetting(assistant.SettingSendRawTitles, val); err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
		}
	}
	if body.OfflineGapMinutes != nil {
		if *body.OfflineGapMinutes < 5 || *body.OfflineGapMinutes > 24*60 {
			writeErr(w, http.StatusBadRequest, "offlineGapMinutes must be between 5 and 1440")
			return
		}
		if err := srv.store.SetSetting(assistant.SettingOfflineGapMin, strconv.Itoa(*body.OfflineGapMinutes)); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if body.DeviceName != nil {
		name := strings.TrimSpace(*body.DeviceName)
		if name == "" {
			writeErr(w, http.StatusBadRequest, "deviceName cannot be empty")
			return
		}
		if err := srv.store.SetDeviceName(srv.store.SelfID, name); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, srv.buildSettings())
}

func (srv *Server) handleGetReview(w http.ResponseWriter, r *http.Request) {
	dateStr := strings.TrimSpace(r.URL.Query().Get("date"))
	if dateStr == "" {
		dateStr = time.Now().Format("2006-01-02")
	}
	rev, err := srv.assistant.GetReview(dateStr)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "no review generated for this date yet")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rev)
}

func (srv *Server) handlePostReview(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Date string `json:"date"`
	}
	if err := decodeJSONOptional(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	dateStr := strings.TrimSpace(body.Date)
	if dateStr == "" {
		dateStr = time.Now().Format("2006-01-02")
	}
	rev, err := srv.assistant.GenerateReview(r.Context(), dateStr)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rev)
}

func (srv *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Messages []assistant.ChatMessage `json:"messages"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := srv.assistant.Chat(r.Context(), body.Messages)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (srv *Server) handleNote(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text string `json:"text"`
		At   int64  `json:"at"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(body.Text) == "" {
		writeErr(w, http.StatusBadRequest, "text cannot be empty")
		return
	}
	res, err := srv.assistant.ParseAndCreateNote(r.Context(), body.Text, body.At)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (srv *Server) handleTrends(w http.ResponseWriter, r *http.Request) {
	days := 7
	if raw := strings.TrimSpace(r.URL.Query().Get("days")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 || n > 90 {
			writeErr(w, http.StatusBadRequest, "days must be between 1 and 90")
			return
		}
		days = n
	}
	cfg := assistant.LoadConfig(srv.store)
	tr, err := timeline.LoadTrends(srv.store, days, time.Now(), srv.tracker.OpenSpan(), cfg.OfflineGapMinutes)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, tr)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4*1024*1024))
	if err := dec.Decode(dst); err != nil {
		return errors.New("invalid JSON request body")
	}
	return nil
}

func decodeJSONOptional(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4*1024*1024))
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return errors.New("invalid JSON request body")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
