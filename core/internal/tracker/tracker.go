// Package tracker implements the activity span state machine, checkpointing,
// crash recovery, and suspend detection.
package tracker

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/akslcw/hourglass/internal/classify"
	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/privacy"
	"github.com/akslcw/hourglass/internal/store"
)

const (
	PresenceActive = "active"
	PresenceIdle   = "idle"

	CheckpointInterval = 60 * time.Second
	// SuspendDriftThreshold is the minimum wall-clock vs monotonic-clock
	// divergence considered a system suspend/hibernate.
	SuspendDriftThreshold = 30 * time.Second
)

// Observation represents a focused window sample from a collector.
type Observation struct {
	App   string
	Title string
	At    time.Time
}

// CurrentSnapshot matches the "current" object in /api/status.
type CurrentSnapshot struct {
	App       string `json:"app"`
	Title     string `json:"title"`
	Label     string `json:"label"`
	Category  string `json:"category"`
	StartedAt int64  `json:"startedAt"`
}

// CollectorInfo matches the "collector" object in /api/status.
type CollectorInfo struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Detail string `json:"detail"`
}

// Tracker owns the live activity span state machine.
type Tracker struct {
	store    *store.Store
	platform string
	pauser   privacy.Pauser

	mu            sync.Mutex
	rules         []model.Rule
	presence      string
	collector     CollectorInfo
	open          *model.Span
	lastRawApp    string
	lastRawTitle  string
	hasLastRaw    bool
	lastCheckWall int64
	lastCheckMono time.Duration

	bootTime time.Time
	wallNow  func() time.Time
	monoNow  func() time.Duration
}

// New creates a Tracker, closes any stale open spans left by a prior crash,
// and loads user rules from the store.
func New(s *store.Store, platform string) (*Tracker, error) {
	if _, err := s.CloseStaleOpenSpans(); err != nil {
		return nil, err
	}
	boot := time.Now()
	t := &Tracker{
		store:    s,
		platform: platform,
		presence: PresenceActive,
		collector: CollectorInfo{
			Name:  "unknown",
			State: "unavailable",
		},
		bootTime: boot,
		wallNow:  time.Now,
		monoNow:  func() time.Duration { return time.Since(boot) },
	}
	t.lastCheckWall = t.wallNow().UnixMilli()
	t.lastCheckMono = t.monoNow()
	if err := t.ReloadRules(); err != nil {
		return nil, err
	}
	return t, nil
}

// ReloadRules refreshes the cached user rules from SQLite.
func (t *Tracker) ReloadRules() error {
	rules, err := t.store.ListRules()
	if err != nil {
		return err
	}
	t.mu.Lock()
	t.rules = rules
	t.mu.Unlock()
	return nil
}

// SetCollector updates the collector status reported by /api/status.
func (t *Tracker) SetCollector(name, state, detail string) {
	t.mu.Lock()
	t.collector = CollectorInfo{Name: name, State: state, Detail: detail}
	t.mu.Unlock()
}

// CollectorStatus returns the collector info, reflecting paused state when paused.
func (t *Tracker) CollectorStatus() CollectorInfo {
	t.mu.Lock()
	c := t.collector
	now := t.wallNow()
	t.mu.Unlock()
	if c.State == "running" && t.pauser.IsPaused(now) {
		c.State = "paused"
	}
	return c
}

// Presence returns "active" or "idle".
func (t *Tracker) Presence() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.presence
}

// PausedUntil returns nil, -1, or epoch ms.
func (t *Tracker) PausedUntil() *int64 {
	return t.pauser.PausedUntil(t.wallNow())
}

// Pause pauses tracking for minutes (0 = until manual resume) and closes any open span.
func (t *Tracker) Pause(minutes int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.wallNow()
	t.pauser.Pause(minutes, now)
	t.closeOpenLocked(now.UnixMilli())
}

// Resume clears pause and resumes tracking the last known focused window if active.
func (t *Tracker) Resume() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pauser.Resume()
	now := t.wallNow()
	t.checkSuspendLocked(now)
	if t.presence == PresenceActive && t.hasLastRaw {
		t.applyObservationLocked(t.lastRawApp, t.lastRawTitle, now)
	}
}

// Observe handles a window focus/title observation.
func (t *Tracker) Observe(obs Observation) {
	t.mu.Lock()
	defer t.mu.Unlock()

	at := obs.At
	if at.IsZero() {
		at = t.wallNow()
	}
	t.checkSuspendLocked(at)

	app := strings.ToLower(strings.TrimSpace(obs.App))
	title := strings.TrimSpace(obs.Title)

	t.lastRawApp = app
	t.lastRawTitle = title
	t.hasLastRaw = app != ""

	if t.presence == PresenceIdle || t.pauser.IsPaused(at) {
		return
	}
	t.applyObservationLocked(app, title, at)
}

// SetPresence handles active/idle transitions.
func (t *Tracker) SetPresence(state string, at time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if at.IsZero() {
		at = t.wallNow()
	}
	t.checkSuspendLocked(at)

	if state != PresenceActive && state != PresenceIdle {
		return
	}
	if state == t.presence {
		return
	}
	t.presence = state
	if state == PresenceIdle {
		t.closeOpenLocked(at.UnixMilli())
		return
	}
	// Transitioned idle -> active
	if !t.pauser.IsPaused(at) && t.hasLastRaw {
		t.applyObservationLocked(t.lastRawApp, t.lastRawTitle, at)
	}
}

// Checkpoint persists the current open span's ended_at and detects system suspend.
func (t *Tracker) Checkpoint() {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := t.wallNow()
	suspended := t.checkSuspendLocked(now)
	if suspended {
		// Re-open current window fresh after wake if active and not paused.
		if t.presence == PresenceActive && !t.pauser.IsPaused(now) && t.hasLastRaw {
			t.applyObservationLocked(t.lastRawApp, t.lastRawTitle, now)
		}
		return
	}

	if t.pauser.IsPaused(now) {
		t.closeOpenLocked(now.UnixMilli())
		return
	}
	if t.open == nil {
		// Pause might have just expired; resume last window if active.
		if t.presence == PresenceActive && t.hasLastRaw {
			t.applyObservationLocked(t.lastRawApp, t.lastRawTitle, now)
		}
		return
	}

	nowMs := now.UnixMilli()
	if nowMs < t.open.EndedAt {
		return
	}
	t.open.EndedAt = nowMs
	if err := t.store.CheckpointSpan(t.open.ID, nowMs); err != nil {
		slog.Warn("checkpoint span failed", "err", err)
	}
}

// RunCheckpoints runs periodic 60s checkpoints until ctx is cancelled.
func (t *Tracker) RunCheckpoints(ctx context.Context) {
	ticker := time.NewTicker(CheckpointInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			t.Checkpoint()
		}
	}
}

// Close closes any open span on graceful shutdown.
func (t *Tracker) Close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.wallNow()
	if !t.checkSuspendLocked(now) {
		t.closeOpenLocked(now.UnixMilli())
	}
}

// CurrentSnapshot returns the currently active window for /api/status, or nil.
func (t *Tracker) CurrentSnapshot() *CurrentSnapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.wallNow()
	if t.presence != PresenceActive || t.pauser.IsPaused(now) || t.open == nil {
		return nil
	}
	return &CurrentSnapshot{
		App:       t.open.App,
		Title:     t.open.Title,
		Label:     t.open.Label,
		Category:  t.open.Category,
		StartedAt: t.open.StartedAt,
	}
}

// OpenSpan returns a copy of the currently open span with EndedAt = now, or nil.
func (t *Tracker) OpenSpan() *model.Span {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.wallNow()
	if t.presence != PresenceActive || t.pauser.IsPaused(now) || t.open == nil {
		return nil
	}
	cp := *t.open
	nowMs := now.UnixMilli()
	if nowMs > cp.EndedAt {
		cp.EndedAt = nowMs
	}
	return &cp
}

// SetSpanTaskID updates the in-memory open span's TaskID if its ID is in ids.
func (t *Tracker) SetSpanTaskID(ids []string, taskID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.open == nil {
		return
	}
	for _, id := range ids {
		if t.open.ID == id {
			t.open.TaskID = taskID
			return
		}
	}
}

// checkSuspendLocked compares wall-clock elapsed vs monotonic elapsed since the
// last observation/checkpoint. If the wall clock jumped significantly ahead of
// monotonic time, the machine was suspended: close the open span at its last
// checkpointed EndedAt instead of stretching it across sleep.
func (t *Tracker) checkSuspendLocked(now time.Time) bool {
	wallMs := now.UnixMilli()
	mono := t.monoNow()
	wallDelta := time.Duration(wallMs-t.lastCheckWall) * time.Millisecond
	monoDelta := mono - t.lastCheckMono
	t.lastCheckWall = wallMs
	t.lastCheckMono = mono

	if wallDelta-monoDelta > SuspendDriftThreshold {
		if t.open != nil {
			closeAt := t.open.EndedAt
			if closeAt < t.open.StartedAt {
				closeAt = t.open.StartedAt
			}
			slog.Info("suspend detected, closing open span at last checkpoint",
				"wallDelta", wallDelta, "monoDelta", monoDelta, "closeAt", closeAt)
			t.closeOpenLocked(closeAt)
		}
		return true
	}
	return false
}

func (t *Tracker) applyObservationLocked(app, title string, at time.Time) {
	atMs := at.UnixMilli()
	if app == "" {
		t.closeOpenLocked(atMs)
		return
	}

	// Privacy evaluated before categorisation.
	switch privacy.Evaluate(app, title, t.rules) {
	case privacy.ActionSkip:
		t.closeOpenLocked(atMs)
		return
	case privacy.ActionAppOnly:
		title = ""
	}

	// Ignore duplicate observations (same lowercase app + effective title).
	if t.open != nil && t.open.App == app && t.open.Title == title {
		return
	}

	res := classify.Classify(app, title, t.rules)
	t.closeOpenLocked(atMs)

	sp := &model.Span{
		ID:          model.NewID(),
		DeviceID:    t.store.SelfID,
		StartedAt:   atMs,
		EndedAt:     atMs,
		App:         app,
		Title:       title,
		Category:    res.Category,
		Label:       res.Label,
		Project:     res.Project,
		Site:        res.Site,
		Platform:    t.platform,
		Open:        true,
		UpdatedAt:   atMs,
		TZOffsetMin: model.TZOffsetMin(at),
	}
	if err := t.store.InsertSpan(sp); err != nil {
		slog.Warn("insert span failed", "err", err)
		return
	}
	t.open = sp
}

func (t *Tracker) closeOpenLocked(endedAt int64) {
	if t.open == nil {
		return
	}
	if endedAt < t.open.StartedAt {
		endedAt = t.open.StartedAt
	}
	t.open.EndedAt = endedAt
	t.open.Open = false
	if err := t.store.CloseSpan(t.open.ID, endedAt); err != nil {
		slog.Warn("close span failed", "err", err)
	}
	t.open = nil
}
