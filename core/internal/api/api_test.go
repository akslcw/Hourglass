package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/akslcw/hourglass/internal/assistant"
	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/store"
	"github.com/akslcw/hourglass/internal/tracker"
)

func newTestServer(t *testing.T) (*Server, *tracker.Tracker) {
	t.Helper()
	s, err := store.OpenFile(filepath.Join(t.TempDir(), "api.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if _, err := s.EnsureSelfDevice("omarchy-laptop", "linux_hyprland"); err != nil {
		t.Fatal(err)
	}
	tr, err := tracker.New(s, "linux_hyprland")
	if err != nil {
		t.Fatal(err)
	}
	tr.SetCollector("hyprland", "running", "")
	asst := assistant.New(s, tr.OpenSpan)
	return New(s, tr, asst), tr
}

func doReq(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAPIEndpointsEndToEnd(t *testing.T) {
	srv, tr := newTestServer(t)
	now := time.Now()
	today := now.Format("2006-01-02")

	// Observe a live window
	tr.Observe(tracker.Observation{
		App:   "code",
		Title: "api.go — WorkLens — Visual Studio Code",
		At:    now.Add(-2 * time.Minute),
	})

	// 1. GET /api/status
	rec := doReq(t, srv, http.MethodGet, "/api/status", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	var st struct {
		Version   string `json:"version"`
		Presence  string `json:"presence"`
		Collector struct {
			State string `json:"state"`
		} `json:"collector"`
		Current *tracker.CurrentSnapshot `json:"current"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if st.Version != model.Version || st.Collector.State != "running" || st.Current == nil || st.Current.Label != "WorkLens · 开发" {
		t.Fatalf("unexpected status: %+v", st)
	}

	// 2. GET /api/timeline includes open span
	rec = doReq(t, srv, http.MethodGet, "/api/timeline?date="+today, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("timeline = %d: %s", rec.Code, rec.Body.String())
	}
	var tl struct {
		Date     string `json:"date"`
		ActiveMs int64  `json:"activeMs"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &tl)
	if tl.Date != today || tl.ActiveMs <= 0 {
		t.Fatalf("expected positive activeMs for today's open span, got %+v", tl)
	}

	// 3. Life entries CRUD
	rec = doReq(t, srv, http.MethodPost, "/api/life-entries", map[string]any{
		"startedAt": now.Add(-60 * time.Minute).UnixMilli(),
		"endedAt":   now.Add(-30 * time.Minute).UnixMilli(),
		"category":  "meal",
		"title":     "午饭",
		"note":      "面条",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create life = %d: %s", rec.Code, rec.Body.String())
	}
	var le model.LifeEntry
	_ = json.Unmarshal(rec.Body.Bytes(), &le)
	if le.ID == "" || le.Title != "午饭" {
		t.Fatalf("unexpected life entry: %+v", le)
	}

	rec = doReq(t, srv, http.MethodPatch, "/api/life-entries/"+le.ID, map[string]any{"title": "午餐"})
	if rec.Code != http.StatusOK {
		t.Fatalf("patch life = %d: %s", rec.Code, rec.Body.String())
	}
	rec = doReq(t, srv, http.MethodDelete, "/api/life-entries/"+le.ID, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete life = %d: %s", rec.Code, rec.Body.String())
	}

	// 4. Rules CRUD
	rec = doReq(t, srv, http.MethodGet, "/api/rules", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get rules = %d", rec.Code)
	}
	rec = doReq(t, srv, http.MethodPost, "/api/rules", map[string]any{
		"ruleType":   "category",
		"matchField": "title",
		"pattern":    "6.824",
		"category":   "study",
		"label":      "分布式课程",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create rule = %d: %s", rec.Code, rec.Body.String())
	}
	var rule model.Rule
	_ = json.Unmarshal(rec.Body.Bytes(), &rule)
	rec = doReq(t, srv, http.MethodDelete, "/api/rules/"+rule.ID, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete rule = %d", rec.Code)
	}

	// 5. Pause & Resume
	rec = doReq(t, srv, http.MethodPost, "/api/pause", map[string]any{"minutes": 0})
	if rec.Code != http.StatusOK {
		t.Fatalf("pause = %d", rec.Code)
	}
	var pausedSt struct {
		PausedUntil *int64 `json:"pausedUntil"`
		Collector   struct {
			State string `json:"state"`
		} `json:"collector"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &pausedSt)
	if pausedSt.PausedUntil == nil || *pausedSt.PausedUntil != -1 || pausedSt.Collector.State != "paused" {
		t.Fatalf("unexpected paused status: %+v", pausedSt)
	}
	rec = doReq(t, srv, http.MethodPost, "/api/resume", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("resume = %d", rec.Code)
	}

	// 6. Settings (apiKey write-only: set -> omitted keeps -> empty clears)
	rec = doReq(t, srv, http.MethodPut, "/api/settings", map[string]any{
		"ai": map[string]any{
			"baseUrl":       "https://api.deepseek.com/v1",
			"model":         "deepseek-chat",
			"apiKey":        "sk-secret",
			"sendRawTitles": true,
		},
		"offlineGapMinutes": 30,
		"deviceName":        "my-box",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("put settings = %d: %s", rec.Code, rec.Body.String())
	}
	var setResp struct {
		AI struct {
			HasKey        bool `json:"hasKey"`
			SendRawTitles bool `json:"sendRawTitles"`
		} `json:"ai"`
		OfflineGapMinutes int    `json:"offlineGapMinutes"`
		DeviceName        string `json:"deviceName"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &setResp)
	if !setResp.AI.HasKey || !setResp.AI.SendRawTitles || setResp.OfflineGapMinutes != 30 || setResp.DeviceName != "my-box" {
		t.Fatalf("unexpected settings after put: %+v", setResp)
	}
	// Clear key with empty string
	rec = doReq(t, srv, http.MethodPut, "/api/settings", map[string]any{
		"ai": map[string]any{"apiKey": ""},
	})
	_ = json.Unmarshal(rec.Body.Bytes(), &setResp)
	if setResp.AI.HasKey {
		t.Fatal("expected apiKey cleared when empty string passed")
	}

	// 7. Assistant review (404 -> POST -> 200), chat, note
	rec = doReq(t, srv, http.MethodGet, "/api/assistant/review?date="+today, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 before review exists, got %d", rec.Code)
	}
	rec = doReq(t, srv, http.MethodPost, "/api/assistant/review", map[string]any{"date": today})
	if rec.Code != http.StatusOK {
		t.Fatalf("post review = %d: %s", rec.Code, rec.Body.String())
	}
	rec = doReq(t, srv, http.MethodGet, "/api/assistant/review?date="+today, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get review after post = %d", rec.Code)
	}
	rec = doReq(t, srv, http.MethodPost, "/api/assistant/chat", map[string]any{
		"messages": []map[string]string{{"role": "user", "content": "总结今天"}},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("chat = %d", rec.Code)
	}
	rec = doReq(t, srv, http.MethodPost, "/api/assistant/note", map[string]any{
		"text": "出门跑步半小时",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("note = %d: %s", rec.Code, rec.Body.String())
	}

	// 8. Trends
	rec = doReq(t, srv, http.MethodGet, "/api/trends?days=7", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("trends = %d: %s", rec.Code, rec.Body.String())
	}
	var trResp struct {
		Days []any `json:"days"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &trResp)
	if len(trResp.Days) != 7 {
		t.Fatalf("expected 7 trend days, got %d", len(trResp.Days))
	}

	// 9. Unknown /api/ path returns JSON 404 (not HTML)
	rec = doReq(t, srv, http.MethodGet, "/api/does-not-exist", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown api path, got %d", rec.Code)
	}
}
