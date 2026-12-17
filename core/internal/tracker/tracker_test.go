package tracker

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/store"
)

func newTestTracker(t *testing.T, base time.Time) (*Tracker, *store.Store, *time.Time, *time.Duration) {
	t.Helper()
	s, err := store.OpenFile(filepath.Join(t.TempDir(), "tracker.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if _, err := s.EnsureSelfDevice("laptop", "linux_hyprland"); err != nil {
		t.Fatal(err)
	}
	tr, err := New(s, "linux_hyprland")
	if err != nil {
		t.Fatal(err)
	}
	wall := base
	var mono time.Duration
	tr.wallNow = func() time.Time { return wall }
	tr.monoNow = func() time.Duration { return mono }
	tr.lastCheckWall = wall.UnixMilli()
	tr.lastCheckMono = mono
	return tr, s, &wall, &mono
}

func TestTrackerBasicDedupPrivacyAndIdle(t *testing.T) {
	base := time.Date(2026, 12, 17, 9, 0, 0, 0, time.Local)
	tr, s, wall, mono := newTestTracker(t, base)

	advance := func(d time.Duration) {
		*wall = wall.Add(d)
		*mono += d
	}

	// Open VS Code (mixed case app -> lowercased)
	tr.Observe(Observation{App: "Code", Title: "main.go — WorkLens — Visual Studio Code", At: *wall})
	snap := tr.CurrentSnapshot()
	if snap == nil || snap.App != "code" || snap.Category != model.CatWork || snap.Label != "WorkLens · 开发" {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}

	// Duplicate observation ignored (keeps same span)
	advance(2 * time.Minute)
	tr.Observe(Observation{App: "CODE", Title: "main.go — WorkLens — Visual Studio Code", At: *wall})
	if tr.CurrentSnapshot().StartedAt != base.UnixMilli() {
		t.Fatal("duplicate observation should not reopen span")
	}

	// Switch to WeChat -> app-only (title cleared)
	advance(3 * time.Minute)
	tr.Observe(Observation{App: "WeChat", Title: "张三", At: *wall})
	snap = tr.CurrentSnapshot()
	if snap == nil || snap.App != "wechat" || snap.Title != "" || snap.Category != model.CatSocial {
		t.Fatalf("wechat should be app_only with empty title, got %+v", snap)
	}

	// Switch to Private Browsing -> skipped (closes wechat, current is nil)
	advance(2 * time.Minute)
	tr.Observe(Observation{App: "firefox", Title: "Secret — Mozilla Firefox Private Browsing", At: *wall})
	if tr.CurrentSnapshot() != nil {
		t.Fatalf("private browsing must be skipped, got %+v", tr.CurrentSnapshot())
	}

	// Switch back to Firefox normal, then idle -> closes span, resume -> reopens
	advance(1 * time.Minute)
	tr.Observe(Observation{App: "firefox", Title: "抖音-记录美好生活 — Mozilla Firefox", At: *wall})
	if tr.CurrentSnapshot() == nil || tr.CurrentSnapshot().Label != "抖音" {
		t.Fatalf("expected 抖音, got %+v", tr.CurrentSnapshot())
	}
	advance(5 * time.Minute)
	tr.SetPresence(PresenceIdle, *wall)
	if tr.CurrentSnapshot() != nil {
		t.Fatal("expected nil current when idle")
	}

	advance(10 * time.Minute)
	tr.SetPresence(PresenceActive, *wall)
	if tr.CurrentSnapshot() == nil || tr.CurrentSnapshot().Label != "抖音" {
		t.Fatal("expected active window to resume after idle")
	}

	// Pause & Resume
	advance(2 * time.Minute)
	tr.Pause(15)
	if tr.CurrentSnapshot() != nil {
		t.Fatal("expected nil current when paused")
	}
	advance(5 * time.Minute)
	tr.Resume()
	if tr.CurrentSnapshot() == nil {
		t.Fatal("expected span reopened on resume")
	}
	tr.Close()

	spans, err := s.SpansInRange(base.UnixMilli()-1000, wall.UnixMilli()+1000)
	if err != nil {
		t.Fatal(err)
	}
	// Expected stored spans: code, wechat, firefox(before idle), firefox(before pause), firefox(after resume)
	if len(spans) != 5 {
		t.Fatalf("expected 5 stored spans (private browsing skipped), got %d: %+v", len(spans), spans)
	}
}

func TestTrackerSuspendAndCrashRecovery(t *testing.T) {
	base := time.Date(2026, 12, 17, 22, 0, 0, 0, time.Local)
	tr, s, wall, mono := newTestTracker(t, base)

	tr.Observe(Observation{App: "code", Title: "a.go — WorkLens — Visual Studio Code", At: *wall})

	// Normal 1-minute checkpoint
	*wall = wall.Add(1 * time.Minute)
	*mono += 1 * time.Minute
	tr.Checkpoint()
	lastCheckpointMs := wall.UnixMilli()

	// Simulate 8-hour system suspend: wall clock jumps +8h, monotonic only +5s
	*wall = wall.Add(8 * time.Hour)
	*mono += 5 * time.Second
	tr.Checkpoint()

	// Verify the pre-suspend span was closed at lastCheckpointMs, NOT +8h!
	spans, err := s.SpansInRange(base.UnixMilli()-1000, wall.UnixMilli()+1000)
	if err != nil {
		t.Fatal(err)
	}
	if len(spans) < 1 {
		t.Fatalf("expected at least 1 span, got %d", len(spans))
	}
	first := spans[0]
	if first.Open {
		t.Fatal("pre-suspend span should be closed")
	}
	if first.EndedAt != lastCheckpointMs {
		t.Fatalf("pre-suspend span endedAt = %d, want last checkpoint %d", first.EndedAt, lastCheckpointMs)
	}

	// Simulate process crash (leave the newly reopened span open in DB, construct a new Tracker)
	tr2, err := New(s, "linux_hyprland")
	if err != nil {
		t.Fatal(err)
	}
	_ = tr2
	spansAfter, err := s.SpansInRange(base.UnixMilli()-1000, wall.UnixMilli()+1000)
	if err != nil {
		t.Fatal(err)
	}
	for _, sp := range spansAfter {
		if sp.Open {
			t.Fatalf("stale open span %s was not closed on startup recovery", sp.ID)
		}
	}
}
