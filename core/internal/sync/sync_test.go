package sync

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/store"
)

func TestSyncHTTPPushPullAndAuth(t *testing.T) {
	s, err := store.OpenFile(filepath.Join(t.TempDir(), "sync.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.EnsureSelfDevice("laptop", "linux_hyprland"); err != nil {
		t.Fatal(err)
	}

	tok1, hash1, err := GenerateToken()
	if err != nil {
		t.Fatal(err)
	}
	peer1, err := s.AddDevice("phone", "android_phone", hash1)
	if err != nil {
		t.Fatal(err)
	}
	tok2, hash2, _ := GenerateToken()
	if _, err := s.AddDevice("tablet", "android_tablet", hash2); err != nil {
		t.Fatal(err)
	}

	// Seed a local life entry
	if _, err := s.CreateLifeEntry(model.LifeEntry{
		StartedAt: 1000,
		EndedAt:   2000,
		Category:  model.CatMeal,
		Title:     "午饭",
	}); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	Register(mux, s)

	// Unauthenticated request -> 401
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sync/v1/pull?since=0", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// Peer 1 pushes two versions of the same row (newer then older -> accepted=1)
	pushBody, _ := json.Marshal(map[string]any{
		"changes": []map[string]any{
			{
				"table": "life_entries",
				"row": map[string]any{
					"id":            "peer-life-1",
					"device_id":     peer1.ID,
					"started_at":    3000,
					"ended_at":      6000,
					"category":      "exercise",
					"title":         "跑步",
					"note":          "5km",
					"source":        "manual",
					"updated_at":    500,
					"deleted":       0,
					"tz_offset_min": 480,
				},
			},
			{
				"table": "life_entries",
				"row": map[string]any{
					"id":         "peer-life-1",
					"device_id":  peer1.ID,
					"started_at": 3000,
					"ended_at":   5000,
					"title":      "stale",
					"updated_at": 400,
				},
			},
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/sync/v1/push", bytes.NewReader(pushBody))
	req.Header.Set("Authorization", "Bearer "+tok1)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("push failed: %d %s", rec.Code, rec.Body.String())
	}
	var pushResp struct {
		Accepted int `json:"accepted"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &pushResp)
	if pushResp.Accepted != 1 {
		t.Fatalf("expected accepted=1 (LWW rejects stale), got %d", pushResp.Accepted)
	}

	// Peer 1 pulls -> excludes its own push, sees only laptop's entry
	req = httptest.NewRequest(http.MethodGet, "/sync/v1/pull?since=0&limit=500", nil)
	req.Header.Set("Authorization", "Bearer "+tok1)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pull1 failed: %d %s", rec.Code, rec.Body.String())
	}
	var pullResp struct {
		Changes []store.SyncChange `json:"changes"`
		Cursor  int64              `json:"cursor"`
		More    bool               `json:"more"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &pullResp)
	if len(pullResp.Changes) != 1 || pullResp.More {
		t.Fatalf("peer1 expected 1 change, got %+v", pullResp)
	}

	// Peer 2 pulls with limit=1 -> pagination (more=true)
	req = httptest.NewRequest(http.MethodGet, "/sync/v1/pull?since=0&limit=1", nil)
	req.Header.Set("Authorization", "Bearer "+tok2)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	_ = json.Unmarshal(rec.Body.Bytes(), &pullResp)
	if len(pullResp.Changes) != 1 || !pullResp.More {
		t.Fatalf("peer2 page 1 expected 1 change + more=true, got %+v", pullResp)
	}
}
