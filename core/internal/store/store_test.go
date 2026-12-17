package store

import (
	"path/filepath"
	"testing"

	"github.com/akslcw/hourglass/internal/model"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenFile(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	if _, err := s.EnsureSelfDevice("laptop", "linux_hyprland"); err != nil {
		t.Fatalf("EnsureSelfDevice: %v", err)
	}
	return s
}

func TestStoreCRUDAndRecovery(t *testing.T) {
	s := openTestStore(t)

	// Settings
	if err := s.SetSetting("offline_gap_minutes", "30"); err != nil {
		t.Fatal(err)
	}
	if v, ok := s.GetSetting("offline_gap_minutes"); !ok || v != "30" {
		t.Fatalf("GetSetting = %q, %v", v, ok)
	}

	// Spans: insert, checkpoint, crash recovery
	sp := &model.Span{
		StartedAt: 1000,
		EndedAt:   1000,
		App:       "code",
		Title:     "main.go — WorkLens — Visual Studio Code",
		Category:  model.CatWork,
		Label:     "WorkLens · 开发",
		Project:   "WorkLens",
		Platform:  "linux_hyprland",
		Open:      true,
	}
	if err := s.InsertSpan(sp); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckpointSpan(sp.ID, 61000); err != nil {
		t.Fatal(err)
	}
	n, err := s.CloseStaleOpenSpans()
	if err != nil || n != 1 {
		t.Fatalf("CloseStaleOpenSpans = %d, %v", n, err)
	}
	gotSpans, err := s.SpansInRange(0, 100000)
	if err != nil || len(gotSpans) != 1 {
		t.Fatalf("SpansInRange = %v, %v", gotSpans, err)
	}
	if gotSpans[0].Open || gotSpans[0].EndedAt != 61000 {
		t.Fatalf("expected closed span at checkpoint 61000, got open=%v endedAt=%d", gotSpans[0].Open, gotSpans[0].EndedAt)
	}

	// Life entries
	le, err := s.CreateLifeEntry(model.LifeEntry{
		StartedAt: 2000,
		EndedAt:   5000,
		Category:  model.CatMeal,
		Title:     "午饭",
		Note:      "拉面",
	})
	if err != nil {
		t.Fatal(err)
	}
	newTitle := "午餐"
	le, err = s.UpdateLifeEntry(le.ID, LifeEntryPatch{Title: &newTitle})
	if err != nil || le.Title != "午餐" {
		t.Fatalf("UpdateLifeEntry = %+v, %v", le, err)
	}
	if err := s.DeleteLifeEntry(le.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetLifeEntry(le.ID); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}

	// Rules
	r, err := s.CreateRule(model.Rule{
		RuleType:   model.RuleCategory,
		MatchField: model.MatchTitle,
		Pattern:    "6.824",
		Category:   model.CatStudy,
		Label:      "分布式系统",
	})
	if err != nil {
		t.Fatal(err)
	}
	rules, err := s.ListRules()
	if err != nil || len(rules) != 1 || rules[0].ID != r.ID {
		t.Fatalf("ListRules = %+v, %v", rules, err)
	}
	if err := s.DeleteRule(r.ID); err != nil {
		t.Fatal(err)
	}
	rules, _ = s.ListRules()
	if len(rules) != 0 {
		t.Fatalf("expected 0 rules after delete, got %d", len(rules))
	}

	// Assistant notes
	if _, err := s.GetAssistantNote("2026-12-17", "review"); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	n1, err := s.SaveAssistantNote(model.AssistantNote{
		Date:    "2026-12-17",
		Kind:    "review",
		Content: "初版复盘",
		Model:   "template",
	})
	if err != nil {
		t.Fatal(err)
	}
	n2, err := s.SaveAssistantNote(model.AssistantNote{
		Date:    "2026-12-17",
		Kind:    "review",
		Content: "更新复盘",
		Model:   "deepseek-chat",
	})
	if err != nil {
		t.Fatal(err)
	}
	if n1.ID != n2.ID {
		t.Fatalf("expected upsert to keep id %s, got %s", n1.ID, n2.ID)
	}
	gotNote, err := s.GetAssistantNote("2026-12-17", "review")
	if err != nil || gotNote.Content != "更新复盘" {
		t.Fatalf("GetAssistantNote = %+v, %v", gotNote, err)
	}
}

func TestStoreSyncLWWAndCursor(t *testing.T) {
	s := openTestStore(t)
	peer, err := s.AddDevice("phone", "android_phone", "hash123")
	if err != nil {
		t.Fatal(err)
	}
	peer2, err := s.AddDevice("tablet", "android_tablet", "hash456")
	if err != nil {
		t.Fatal(err)
	}

	// Local change should be visible to peer
	le, err := s.CreateLifeEntry(model.LifeEntry{
		StartedAt: 1000,
		EndedAt:   2000,
		Category:  model.CatExercise,
		Title:     "跑步",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Peer pushes a new span
	accepted, err := s.ApplySyncChange(peer.ID, SyncChange{
		Table: "activity_spans",
		Row: map[string]any{
			"id":            "span-peer-1",
			"device_id":     peer.ID,
			"started_at":    int64(5000),
			"ended_at":      int64(9000),
			"app":           "com.ss.android.ugc.aweme",
			"title":         "",
			"category":      "leisure",
			"label":         "抖音",
			"project":       "",
			"site":          "抖音",
			"platform":      "android_phone",
			"open":          int64(0),
			"updated_at":    int64(200),
			"deleted":       int64(0),
			"tz_offset_min": int64(480),
		},
	})
	if err != nil || !accepted {
		t.Fatalf("first push = %v, %v", accepted, err)
	}

	// Stale push (older updated_at) must be rejected
	accepted, err = s.ApplySyncChange(peer.ID, SyncChange{
		Table: "activity_spans",
		Row: map[string]any{
			"id":         "span-peer-1",
			"device_id":  peer.ID,
			"started_at": int64(5000),
			"ended_at":   int64(6000),
			"label":      "old",
			"updated_at": int64(150),
		},
	})
	if err != nil || accepted {
		t.Fatalf("stale push should be rejected, got %v, %v", accepted, err)
	}

	// Newer tombstone push wins
	accepted, err = s.ApplySyncChange(peer.ID, SyncChange{
		Table: "activity_spans",
		Row: map[string]any{
			"id":         "span-peer-1",
			"device_id":  peer.ID,
			"started_at": int64(5000),
			"ended_at":   int64(9000),
			"updated_at": int64(300),
			"deleted":    int64(1),
		},
	})
	if err != nil || !accepted {
		t.Fatalf("tombstone push = %v, %v", accepted, err)
	}

	// Pull as peer: must see local life entry, NOT peer's own span
	changes, cursor, more, err := s.PullSyncChanges(peer.ID, 0, 500)
	if err != nil {
		t.Fatal(err)
	}
	if more {
		t.Fatalf("expected more=false")
	}
	if len(changes) != 1 || changes[0].Table != "life_entries" || changes[0].Row["id"] != le.ID {
		t.Fatalf("peer pull unexpected: %+v", changes)
	}

	// Pull as peer2: must see BOTH local life entry and peer's tombstoned span
	changes2, cursor2, _, err := s.PullSyncChanges(peer2.ID, 0, 500)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes2) != 2 {
		t.Fatalf("peer2 expected 2 changes, got %d: %+v", len(changes2), changes2)
	}
	if cursor2 <= cursor {
		t.Fatalf("expected peer2 cursor %d > peer cursor %d", cursor2, cursor)
	}
	// Pulling again from cursor2 returns nothing
	changes3, _, _, err := s.PullSyncChanges(peer2.ID, cursor2, 500)
	if err != nil || len(changes3) != 0 {
		t.Fatalf("expected empty delta after cursor2, got %+v, %v", changes3, err)
	}
}
