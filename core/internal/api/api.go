// Package api implements the Hourglass local HTTP API and wires sync + webui.
package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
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
	store        *store.Store
	tracker      *tracker.Tracker
	assistant    *assistant.Service
	mux          *http.ServeMux
	cloudMode    bool
	headless     bool
	webPassToken string
	agentKey     string
	syncTrigger  func() (int, int, error)
	syncMu       sync.Mutex
	lastSyncAt   time.Time
}

// New constructs an HTTP handler implementing docs/api.md, /sync/v1/*, and the SPA.
func New(s *store.Store, tr *tracker.Tracker, asst *assistant.Service) *Server {
	srv := &Server{
		store:     s,
		tracker:   tr,
		assistant: asst,
		mux:       http.NewServeMux(),
	}
	if asst != nil {
		asst.SetOnRulesChanged(func() {
			if srv.tracker != nil {
				_ = srv.tracker.ReloadRules()
			}
			srv.triggerAsyncSync()
		})
	}
	srv.routes()
	return srv
}

func (srv *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if srv.cloudMode {
		p := r.URL.Path
		if srv.headless {
			if strings.HasPrefix(p, "/sync/") || strings.HasPrefix(p, "/agent/") || p == "/api/ping" {
				srv.mux.ServeHTTP(w, r)
				return
			}
			if p == "/" || p == "/healthz" {
				writeJSON(w, http.StatusOK, map[string]any{
					"ok":       true,
					"service":  "hourglass-sync",
					"headless": true,
				})
				return
			}
			writeErr(w, http.StatusNotFound, "headless sync server: web UI is disabled")
			return
		}
		if strings.HasPrefix(p, "/api/") && p != "/api/ping" && !strings.HasPrefix(p, "/api/auth/") {
			if !srv.isAuthenticatedWeb(r) {
				writeJSON(w, http.StatusUnauthorized, map[string]any{
					"error":        "login required",
					"authRequired": true,
				})
				return
			}
		}
		srv.mux.ServeHTTP(w, r)
		return
	}
	if !srv.allowRequest(r) {
		writeErr(w, http.StatusForbidden, "LAN access is disabled or restricted to sync endpoints")
		return
	}
	srv.mux.ServeHTTP(w, r)
}

func (srv *Server) routes() {
	m := srv.mux

	m.HandleFunc("GET /api/ping", srv.handlePing)
	m.HandleFunc("POST /api/auth/login", srv.handleAuthLogin)
	m.HandleFunc("POST /api/auth/logout", srv.handleAuthLogout)
	m.HandleFunc("GET /api/status", srv.handleStatus)
	m.HandleFunc("GET /api/devices", srv.handleListDevices)
	m.HandleFunc("POST /api/devices", srv.handleCreateDevice)
	m.HandleFunc("DELETE /api/devices/{id}", srv.handleDeleteDevice)
	m.HandleFunc("GET /api/timeline", srv.handleTimeline)
	m.HandleFunc("POST /api/timeline/bind", srv.handleBindTimeline)

	m.HandleFunc("GET /api/plan", srv.handleGetPlan)
	m.HandleFunc("PUT /api/plan", srv.handlePutPlan)
	m.HandleFunc("POST /api/plan/import", srv.handleImportPlan)
	m.HandleFunc("POST /api/plan/tasks", srv.handleCreatePlanTask)
	m.HandleFunc("PATCH /api/plan/tasks/{id}", srv.handleUpdatePlanTask)
	m.HandleFunc("PUT /api/plan/tasks/{id}", srv.handleUpdatePlanTask)
	m.HandleFunc("DELETE /api/plan/tasks/{id}", srv.handleDeletePlanTask)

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
	m.HandleFunc("POST /api/sync/now", srv.handleSyncNow)
	m.HandleFunc("POST /api/sync/login", srv.handleLocalSyncLogin)

	m.HandleFunc("GET /api/assistant/review", srv.handleGetReview)
	m.HandleFunc("POST /api/assistant/review", srv.handlePostReview)
	m.HandleFunc("POST /api/assistant/chat", srv.handleChat)
	m.HandleFunc("POST /api/assistant/note", srv.handleNote)
	m.HandleFunc("POST /api/assistant/test", srv.handleTestAssistant)
	m.HandleFunc("GET /api/assistant/playbook", srv.handleGetPlaybook)
	m.HandleFunc("PUT /api/assistant/playbook", srv.handlePutPlaybook)
	m.HandleFunc("GET /api/assistant/brief", srv.handleGetMuseBrief)
	m.HandleFunc("PUT /api/assistant/brief", srv.handlePutMuseBrief)
	m.HandleFunc("GET /api/assistant/memory", srv.handleGetMuseMemory)
	m.HandleFunc("PUT /api/assistant/memory", srv.handlePutMuseMemory)
	m.HandleFunc("DELETE /api/assistant/reply", srv.handleDismissMuseReply)

	// Orbit v0.6 (Anchors, Elastic Daily Blocks, Change Board, Proposals, Agent Config)
	m.HandleFunc("GET /api/orbit", srv.handleGetOrbit)
	m.HandleFunc("GET /api/bar", srv.handleGetBar)
	m.HandleFunc("POST /api/orbit/plan-day", srv.handlePlanDay)
	m.HandleFunc("GET /api/anchors", srv.handleListAnchors)
	m.HandleFunc("POST /api/anchors", srv.handleUpsertAnchor)
	m.HandleFunc("DELETE /api/anchors/{id}", srv.handleDeleteAnchor)
	m.HandleFunc("POST /api/anchors/{id}/scores", srv.handleAddAnchorScore)
	m.HandleFunc("POST /api/daily-blocks", srv.handleUpsertDailyBlock)
	m.HandleFunc("PATCH /api/daily-blocks/{id}", srv.handlePatchDailyBlock)
	m.HandleFunc("PUT /api/daily-blocks/{id}", srv.handlePatchDailyBlock)
	m.HandleFunc("DELETE /api/daily-blocks/{id}", srv.handleDeleteDailyBlock)
	m.HandleFunc("POST /api/change-notes", srv.handleCreateChangeNote)
	m.HandleFunc("POST /api/change-notes/{id}/propose", srv.handleProposeForNote)
	m.HandleFunc("POST /api/proposals/{id}/apply", srv.handleApplyProposal)
	m.HandleFunc("POST /api/proposals/{id}/reject", srv.handleRejectProposal)
	m.HandleFunc("POST /api/say", srv.handleSay)
	m.HandleFunc("PUT /api/guardrails", srv.handlePutGuardrails)
	m.HandleFunc("POST /api/goals/generate", srv.handleGenerateGoalBlueprint)
	m.HandleFunc("POST /api/goals/clear", srv.handleClearGoals)
	m.HandleFunc("POST /api/classify/ai", srv.handleClassifyAI)
	m.HandleFunc("GET /api/agent/config", srv.handleGetAgentConfig)
	m.HandleFunc("POST /api/agent/config", srv.handleRotateAgentConfig)

	m.HandleFunc("GET /api/trends", srv.handleTrends)
	m.HandleFunc("GET /api/export/json", srv.handleExportJSON)
	m.HandleFunc("GET /api/export/sqlite", srv.handleExportSQLite)

	// Sync protocol
	hgsync.RegisterWithHook(m, srv.store, func() {
		if srv.assistant != nil {
			srv.assistant.MaybeAutoClassifyAsync()
		}
	})
	m.HandleFunc("POST /sync/v1/login", srv.handleSyncLogin)
	m.HandleFunc("GET /sync/v1/summary", srv.handleSyncSummary)
	m.HandleFunc("POST /sync/v1/plan/tasks", srv.withSyncBearer(srv.handleCreatePlanTask))
	m.HandleFunc("PATCH /sync/v1/plan/tasks/{id}", srv.withSyncBearer(srv.handleUpdatePlanTask))
	m.HandleFunc("PUT /sync/v1/plan/tasks/{id}", srv.withSyncBearer(srv.handleUpdatePlanTask))
	m.HandleFunc("DELETE /sync/v1/plan/tasks/{id}", srv.withSyncBearer(srv.handleDeletePlanTask))
	m.HandleFunc("POST /sync/v1/plan/import", srv.withSyncBearer(srv.handleImportPlan))
	m.HandleFunc("POST /sync/v1/life-entries", srv.withSyncBearer(srv.handleCreateLifeEntry))
	m.HandleFunc("GET /sync/v1/rules", srv.withSyncBearer(srv.handleListRules))
	m.HandleFunc("POST /sync/v1/rules", srv.withSyncBearer(srv.handleCreateRule))
	m.HandleFunc("DELETE /sync/v1/rules/{id}", srv.withSyncBearer(srv.handleDeleteRule))
	m.HandleFunc("GET /sync/v1/android/latest", srv.handleAndroidLatest)
	m.HandleFunc("GET /sync/v1/android/apk", srv.handleAndroidAPK)
	m.HandleFunc("GET /sync/v1/assistant/review", srv.withSyncBearer(srv.handleGetReview))
	m.HandleFunc("POST /sync/v1/assistant/review", srv.withSyncBearer(srv.handlePostReview))
	m.HandleFunc("POST /sync/v1/assistant/chat", srv.withSyncBearer(srv.handleChat))
	m.HandleFunc("GET /sync/v1/assistant/playbook", srv.withSyncBearer(srv.handleGetPlaybook))
	m.HandleFunc("PUT /sync/v1/assistant/playbook", srv.withSyncBearer(srv.handlePutPlaybook))
	m.HandleFunc("GET /sync/v1/assistant/brief", srv.withSyncBearer(srv.handleGetMuseBrief))
	m.HandleFunc("PUT /sync/v1/assistant/brief", srv.withSyncBearer(srv.handlePutMuseBrief))
	m.HandleFunc("GET /sync/v1/assistant/memory", srv.withSyncBearer(srv.handleGetMuseMemory))
	m.HandleFunc("PUT /sync/v1/assistant/memory", srv.withSyncBearer(srv.handlePutMuseMemory))
	m.HandleFunc("DELETE /sync/v1/assistant/reply", srv.withSyncBearer(srv.handleDismissMuseReply))
	m.HandleFunc("GET /sync/v1/orbit", srv.withSyncBearer(srv.handleGetOrbit))
	m.HandleFunc("POST /sync/v1/orbit/plan-day", srv.withSyncBearer(srv.handlePlanDay))
	m.HandleFunc("POST /sync/v1/anchors", srv.withSyncBearer(srv.handleUpsertAnchor))
	m.HandleFunc("DELETE /sync/v1/anchors/{id}", srv.withSyncBearer(srv.handleDeleteAnchor))
	m.HandleFunc("POST /sync/v1/anchors/{id}/scores", srv.withSyncBearer(srv.handleAddAnchorScore))
	m.HandleFunc("POST /sync/v1/daily-blocks", srv.withSyncBearer(srv.handleUpsertDailyBlock))
	m.HandleFunc("PATCH /sync/v1/daily-blocks/{id}", srv.withSyncBearer(srv.handlePatchDailyBlock))
	m.HandleFunc("PUT /sync/v1/daily-blocks/{id}", srv.withSyncBearer(srv.handlePatchDailyBlock))
	m.HandleFunc("DELETE /sync/v1/daily-blocks/{id}", srv.withSyncBearer(srv.handleDeleteDailyBlock))
	m.HandleFunc("POST /sync/v1/change-notes", srv.withSyncBearer(srv.handleCreateChangeNote))
	m.HandleFunc("POST /sync/v1/change-notes/{id}/propose", srv.withSyncBearer(srv.handleProposeForNote))
	m.HandleFunc("POST /sync/v1/proposals/{id}/apply", srv.withSyncBearer(srv.handleApplyProposal))
	m.HandleFunc("POST /sync/v1/proposals/{id}/reject", srv.withSyncBearer(srv.handleRejectProposal))
	m.HandleFunc("POST /sync/v1/say", srv.withSyncBearer(srv.handleSay))
	m.HandleFunc("PUT /sync/v1/guardrails", srv.withSyncBearer(srv.handlePutGuardrails))
	m.HandleFunc("POST /sync/v1/goals/generate", srv.withSyncBearer(srv.handleGenerateGoalBlueprint))
	m.HandleFunc("POST /sync/v1/goals/clear", srv.withSyncBearer(srv.handleClearGoals))
	m.HandleFunc("POST /sync/v1/classify/ai", srv.withSyncBearer(srv.handleClassifyAI))

	// External AI Agent REST API + Zero-Token Hook Inbox + Built-in Streamable HTTP MCP Endpoint
	m.HandleFunc("GET /agent/v1/inbox", srv.handleAgentInbox)
	m.HandleFunc("POST /agent/v1/inbox/ack", srv.withAgentBearer(srv.handleAgentInboxAck))
	m.HandleFunc("GET /agent/v1/context", srv.withAgentBearer(srv.handleAgentContext))
	m.HandleFunc("GET /agent/v1/change-notes", srv.withAgentBearer(srv.handleAgentChangeNotes))
	m.HandleFunc("POST /agent/v1/proposals", srv.withAgentBearer(srv.handleAgentSubmitProposal))
	m.HandleFunc("POST /agent/v1/reconcile", srv.withAgentBearer(srv.handleAgentReconcile))
	m.HandleFunc("POST /agent/v1/anchors/score", srv.withAgentBearer(srv.handleAgentAnchorScore))
	m.HandleFunc("GET /agent/v1/playbook", srv.withAgentBearer(srv.handleGetPlaybook))
	m.HandleFunc("PUT /agent/v1/playbook", srv.withAgentBearer(srv.handlePutPlaybook))
	m.HandleFunc("GET /agent/v1/brief", srv.withAgentBearer(srv.handleGetMuseBrief))
	m.HandleFunc("PUT /agent/v1/brief", srv.withAgentBearer(srv.handlePutMuseBrief))
	m.HandleFunc("GET /agent/v1/memory", srv.withAgentBearer(srv.handleGetMuseMemory))
	m.HandleFunc("PUT /agent/v1/memory", srv.withAgentBearer(srv.handlePutMuseMemory))
	m.HandleFunc("POST /agent/v1/mcp", srv.withAgentBearer(srv.handleAgentMCP))

	// Unknown /api/*, /sync/*, and /agent/* return JSON 404 instead of SPA index.html
	m.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "api endpoint not found")
	})
	m.HandleFunc("/sync/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "sync endpoint not found")
	})
	m.HandleFunc("/agent/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "agent endpoint not found")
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
		dateStr = model.PhysiologicalDate(now)
	}
	cfg := assistant.LoadConfig(srv.store)
	dv, err := timeline.LoadDay(srv.store, dateStr, now, srv.tracker.OpenSpan(), cfg.OfflineGapMinutes)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, dv)
}

func (srv *Server) handleBindTimeline(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Kind      string `json:"kind"`
		ID        string `json:"id"`
		StartedAt int64  `json:"startedAt"`
		EndedAt   int64  `json:"endedAt"`
		App       string `json:"app"`
		TaskID    string `json:"taskId"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	taskID := strings.TrimSpace(body.TaskID)
	if taskID != "" {
		if _, err := srv.store.GetPlanTask(taskID); errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "plan task not found")
			return
		} else if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	switch strings.TrimSpace(body.Kind) {
	case "life":
		id := strings.TrimSpace(body.ID)
		if id == "" {
			writeErr(w, http.StatusBadRequest, "id is required for life segment binding")
			return
		}
		n, err := srv.store.BindLifeEntryTask(id, taskID)
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "life entry not found")
			return
		}
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "updated": n})

	case "activity":
		if body.EndedAt <= body.StartedAt && strings.TrimSpace(body.ID) == "" {
			writeErr(w, http.StatusBadRequest, "endedAt > startedAt or id is required for activity binding")
			return
		}
		ids, err := srv.store.BindActivitySpansTask(body.StartedAt, body.EndedAt, body.App, body.ID, taskID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		srv.tracker.SetSpanTaskID(ids, taskID)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "updated": len(ids)})

	default:
		writeErr(w, http.StatusBadRequest, "kind must be activity or life")
	}
}

func (srv *Server) handleGetPlan(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	dateStr := strings.TrimSpace(r.URL.Query().Get("date"))
	if dateStr == "" {
		dateStr = model.PhysiologicalDate(now)
	}
	cfg := assistant.LoadConfig(srv.store)
	pv, err := timeline.LoadPlan(srv.store, dateStr, now, srv.tracker.OpenSpan(), cfg.OfflineGapMinutes)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, pv)
}

func (srv *Server) handlePutPlan(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title     string `json:"title"`
		Guardrail string `json:"guardrail"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := srv.store.UpsertActiveStagePlan(strings.TrimSpace(body.Title), strings.TrimSpace(body.Guardrail)); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	srv.triggerAsyncSync()
	now := time.Now()
	dateStr := strings.TrimSpace(r.URL.Query().Get("date"))
	if dateStr == "" {
		dateStr = model.PhysiologicalDate(now)
	}
	cfg := assistant.LoadConfig(srv.store)
	pv, err := timeline.LoadPlan(srv.store, dateStr, now, srv.tracker.OpenSpan(), cfg.OfflineGapMinutes)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, pv)
}

func (srv *Server) handleCreatePlanTask(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title          string                `json:"title"`
		Code           string                `json:"code"`
		GroupName      string                `json:"groupName"`
		Deadline       string                `json:"deadline"`
		TargetDailyMin *int                  `json:"targetDailyMin"`
		MatchPattern   string                `json:"matchPattern"`
		Status         string                `json:"status"`
		SortOrder      *int                  `json:"sortOrder"`
		Checklist      []model.ChecklistItem `json:"checklist"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	title := strings.TrimSpace(body.Title)
	if title == "" {
		writeErr(w, http.StatusBadRequest, "title cannot be empty")
		return
	}
	targetMin := 60
	if body.TargetDailyMin != nil {
		if *body.TargetDailyMin < 0 {
			writeErr(w, http.StatusBadRequest, "targetDailyMin cannot be negative")
			return
		}
		if *body.TargetDailyMin > 0 {
			targetMin = *body.TargetDailyMin
		}
	}
	status := strings.TrimSpace(body.Status)
	if status == "" {
		status = model.TaskStatusActive
	} else if !model.ValidTaskStatus(status) {
		writeErr(w, http.StatusBadRequest, "status must be active or done")
		return
	}
	sortOrder := 0
	if body.SortOrder != nil {
		sortOrder = *body.SortOrder
	}

	created, err := srv.store.CreatePlanTask(model.PlanTask{
		Title:          title,
		Code:           strings.TrimSpace(body.Code),
		GroupName:      strings.TrimSpace(body.GroupName),
		Deadline:       strings.TrimSpace(body.Deadline),
		TargetDailyMin: targetMin,
		MatchPattern:   strings.TrimSpace(body.MatchPattern),
		Status:         status,
		SortOrder:      sortOrder,
		Checklist:      body.Checklist,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	srv.triggerAsyncSync()
	cfg := assistant.LoadConfig(srv.store)
	tv, err := timeline.LoadPlanTaskView(srv.store, created, time.Now(), srv.tracker.OpenSpan(), cfg.OfflineGapMinutes)
	if err != nil {
		writeJSON(w, http.StatusCreated, created)
		return
	}
	writeJSON(w, http.StatusCreated, tv)
}

func (srv *Server) handleUpdatePlanTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Title          *string                `json:"title"`
		Code           *string                `json:"code"`
		GroupName      *string                `json:"groupName"`
		Deadline       *string                `json:"deadline"`
		TargetDailyMin *int                   `json:"targetDailyMin"`
		MatchPattern   *string                `json:"matchPattern"`
		Status         *string                `json:"status"`
		SortOrder      *int                   `json:"sortOrder"`
		Checklist      *[]model.ChecklistItem `json:"checklist"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.Title != nil && strings.TrimSpace(*body.Title) == "" {
		writeErr(w, http.StatusBadRequest, "title cannot be empty")
		return
	}
	if body.Code != nil && strings.TrimSpace(*body.Code) == "" {
		writeErr(w, http.StatusBadRequest, "code cannot be empty")
		return
	}
	if body.TargetDailyMin != nil && *body.TargetDailyMin < 0 {
		writeErr(w, http.StatusBadRequest, "targetDailyMin cannot be negative")
		return
	}
	if body.Status != nil && !model.ValidTaskStatus(strings.TrimSpace(*body.Status)) {
		writeErr(w, http.StatusBadRequest, "status must be active or done")
		return
	}

	updated, err := srv.store.UpdatePlanTask(id, store.PlanTaskPatch{
		Title:          body.Title,
		Code:           body.Code,
		GroupName:      body.GroupName,
		Deadline:       body.Deadline,
		TargetDailyMin: body.TargetDailyMin,
		MatchPattern:   body.MatchPattern,
		Status:         body.Status,
		SortOrder:      body.SortOrder,
		Checklist:      body.Checklist,
	})
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "plan task not found")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	srv.triggerAsyncSync()
	cfg := assistant.LoadConfig(srv.store)
	tv, err := timeline.LoadPlanTaskView(srv.store, updated, time.Now(), srv.tracker.OpenSpan(), cfg.OfflineGapMinutes)
	if err != nil {
		writeJSON(w, http.StatusOK, updated)
		return
	}
	writeJSON(w, http.StatusOK, tv)
}

func (srv *Server) handleDeletePlanTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := srv.store.DeletePlanTask(id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "plan task not found")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	srv.triggerAsyncSync()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (srv *Server) handleCreateLifeEntry(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StartedAt int64  `json:"startedAt"`
		EndedAt   int64  `json:"endedAt"`
		Category  string `json:"category"`
		Title     string `json:"title"`
		Note      string `json:"note"`
		TaskID    string `json:"taskId"`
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
	taskID := strings.TrimSpace(body.TaskID)
	if taskID != "" {
		if _, err := srv.store.GetPlanTask(taskID); errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusBadRequest, "invalid taskId")
			return
		} else if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	created, err := srv.store.CreateLifeEntry(model.LifeEntry{
		StartedAt: body.StartedAt,
		EndedAt:   body.EndedAt,
		Category:  body.Category,
		Title:     strings.TrimSpace(body.Title),
		Note:      strings.TrimSpace(body.Note),
		Source:    model.SourceManual,
		TaskID:    taskID,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	srv.triggerAsyncSync()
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
		TaskID    *string `json:"taskId"`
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
	if body.TaskID != nil {
		tid := strings.TrimSpace(*body.TaskID)
		if tid != "" {
			if _, err := srv.store.GetPlanTask(tid); errors.Is(err, store.ErrNotFound) {
				writeErr(w, http.StatusBadRequest, "invalid taskId")
				return
			} else if err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
		}
	}
	updated, err := srv.store.UpdateLifeEntry(id, store.LifeEntryPatch{
		StartedAt: body.StartedAt,
		EndedAt:   body.EndedAt,
		Category:  body.Category,
		Title:     body.Title,
		Note:      body.Note,
		TaskID:    body.TaskID,
	})
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "life entry not found")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	srv.triggerAsyncSync()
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
	srv.triggerAsyncSync()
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

	// Idempotency / deduplication: reuse identical existing rule or replace stale category rule.
	if existingRules, err := srv.store.ListRules(); err == nil {
		for _, r := range existingRules {
			if r.RuleType == body.RuleType && r.MatchField == body.MatchField &&
				strings.EqualFold(strings.TrimSpace(r.Pattern), body.Pattern) {
				if body.RuleType != model.RuleCategory || r.Category == body.Category {
					writeJSON(w, http.StatusOK, r)
					return
				}
				_ = srv.store.DeleteRule(r.ID)
			}
		}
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
	srv.triggerAsyncSync()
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
	srv.triggerAsyncSync()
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

func (srv *Server) SetSyncTrigger(fn func() (int, int, error)) {
	srv.syncTrigger = fn
}

func (srv *Server) triggerAsyncSync() {
	if srv.syncTrigger == nil {
		return
	}
	go func() {
		_, _, _ = srv.syncTrigger()
	}()
}

// triggerThrottledSync runs a bounded cloud sync at most once per minInterval,
// waiting up to maxWait so interactive refreshes (/api/orbit?sync=1) see fresh
// cloud proposals without ever stalling on slow/offline networks.
func (srv *Server) triggerThrottledSync(minInterval, maxWait time.Duration) {
	if srv.syncTrigger == nil {
		return
	}
	srv.syncMu.Lock()
	if time.Since(srv.lastSyncAt) < minInterval {
		srv.syncMu.Unlock()
		return
	}
	srv.lastSyncAt = time.Now()
	srv.syncMu.Unlock()

	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _, _ = srv.syncTrigger()
	}()
	select {
	case <-done:
	case <-time.After(maxWait):
	}
}

func (srv *Server) handleSyncNow(w http.ResponseWriter, r *http.Request) {
	if srv.syncTrigger == nil {
		writeErr(w, http.StatusBadRequest, "当前处于云端中转模式，无需向上游同步")
		return
	}
	if r.URL.Query().Get("full") == "1" {
		_ = srv.store.DeleteSetting(hgsync.SettingRemotePushCursor)
		_ = srv.store.DeleteSetting(hgsync.SettingRemotePullCursor)
	}
	pushed, pulled, err := srv.syncTrigger()
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"pushed": pushed,
		"pulled": pulled,
	})
}

func (srv *Server) buildSettings() map[string]any {
	cfg := assistant.LoadConfig(srv.store)
	dev, _ := srv.store.SelfDevice()
	remoteURL, _ := srv.store.GetSetting(hgsync.SettingRemoteURL)
	remoteTok, _ := srv.store.GetSetting(hgsync.SettingRemoteToken)
	remoteLastStr, _ := srv.store.GetSetting(hgsync.SettingRemoteLastSyncAt)
	remoteLastErr, _ := srv.store.GetSetting(hgsync.SettingRemoteLastError)
	remoteLastAt, _ := strconv.ParseInt(strings.TrimSpace(remoteLastStr), 10, 64)
	return map[string]any{
		"ai": map[string]any{
			"baseUrl":       cfg.BaseURL,
			"model":         cfg.Model,
			"hasKey":        cfg.APIKey != "",
			"sendRawTitles": cfg.SendRawTitles,
		},
		"offlineGapMinutes": cfg.OfflineGapMinutes,
		"deviceName":        dev.Name,
		"lanSyncEnabled":    srv.cloudMode || srv.lanSyncEnabled(),
		"cloudMode":         srv.cloudMode,
		"remoteSync": map[string]any{
			"url":        strings.TrimSpace(remoteURL),
			"hasToken":   strings.TrimSpace(remoteTok) != "",
			"lastSyncAt": remoteLastAt,
			"lastError":  strings.TrimSpace(remoteLastErr),
		},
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
		LanSyncEnabled    *bool   `json:"lanSyncEnabled"`
		RemoteSync        *struct {
			URL   *string `json:"url"`
			Token *string `json:"token"`
		} `json:"remoteSync"`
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
	if body.LanSyncEnabled != nil {
		val := "false"
		if *body.LanSyncEnabled {
			val = "true"
		}
		if err := srv.store.SetSetting(SettingLanSyncEnabled, val); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if body.RemoteSync != nil {
		resetCursors := false
		if body.RemoteSync.URL != nil {
			u := strings.TrimRight(strings.TrimSpace(*body.RemoteSync.URL), "/")
			prev, _ := srv.store.GetSetting(hgsync.SettingRemoteURL)
			_ = srv.store.SetSetting(hgsync.SettingRemoteURL, u)
			if u == "" || u != strings.TrimRight(strings.TrimSpace(prev), "/") {
				resetCursors = true
			}
		}
		if body.RemoteSync.Token != nil {
			tok := strings.TrimSpace(*body.RemoteSync.Token)
			prev, _ := srv.store.GetSetting(hgsync.SettingRemoteToken)
			if tok == "" {
				_ = srv.store.DeleteSetting(hgsync.SettingRemoteToken)
				resetCursors = true
			} else {
				_ = srv.store.SetSetting(hgsync.SettingRemoteToken, tok)
				if tok != strings.TrimSpace(prev) {
					resetCursors = true
				}
			}
		}
		if resetCursors {
			_ = srv.store.DeleteSetting(hgsync.SettingRemotePushCursor)
			_ = srv.store.DeleteSetting(hgsync.SettingRemotePullCursor)
		}
	}
	writeJSON(w, http.StatusOK, srv.buildSettings())
}

func (srv *Server) handleGetReview(w http.ResponseWriter, r *http.Request) {
	dateStr := strings.TrimSpace(r.URL.Query().Get("date"))
	if dateStr == "" {
		dateStr = model.PhysiologicalDate(time.Now())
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
		dateStr = model.PhysiologicalDate(time.Now())
	}
	rev, err := srv.assistant.GenerateReview(r.Context(), dateStr)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	srv.triggerAsyncSync()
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
		Text   string `json:"text"`
		At     int64  `json:"at"`
		TaskID string `json:"taskId"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(body.Text) == "" {
		writeErr(w, http.StatusBadRequest, "text cannot be empty")
		return
	}
	taskID := strings.TrimSpace(body.TaskID)
	if taskID != "" {
		if _, err := srv.store.GetPlanTask(taskID); errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusBadRequest, "invalid taskId")
			return
		} else if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	res, err := srv.assistant.ParseAndCreateNote(r.Context(), body.Text, body.At, taskID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (srv *Server) handleTestAssistant(w http.ResponseWriter, r *http.Request) {
	var body assistant.TestOverride
	if r.Body != nil {
		if err := decodeJSONOptional(w, r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	res, status, err := srv.assistant.TestConnection(r.Context(), body)
	if err != nil {
		writeErr(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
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
