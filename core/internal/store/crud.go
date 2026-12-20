package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/akslcw/hourglass/internal/model"
)

// ---- activity_spans ----

// InsertSpan inserts a new activity span and logs the change for sync.
func (s *Store) InsertSpan(sp *model.Span) error {
	if sp.ID == "" {
		sp.ID = model.NewID()
	}
	if sp.DeviceID == "" {
		sp.DeviceID = s.SelfID
	}
	now := nowMs()
	if sp.UpdatedAt == 0 {
		sp.UpdatedAt = now
	}
	if sp.TZOffsetMin == 0 {
		sp.TZOffsetMin = model.TZOffsetMin(time.UnixMilli(sp.StartedAt))
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
INSERT INTO activity_spans(
  id, device_id, started_at, ended_at, app, title, category, label,
  project, site, platform, task_id, open, updated_at, deleted, tz_offset_min
) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		sp.ID, sp.DeviceID, sp.StartedAt, sp.EndedAt, sp.App, sp.Title,
		sp.Category, sp.Label, sp.Project, sp.Site, sp.Platform, sp.TaskID,
		b2i(sp.Open), sp.UpdatedAt, b2i(sp.Deleted), sp.TZOffsetMin,
	)
	if err != nil {
		return err
	}
	if err := logChange(tx, "activity_spans", sp.ID, sp.DeviceID); err != nil {
		return err
	}
	return tx.Commit()
}

// CheckpointSpan updates the ended_at timestamp of an open span.
func (s *Store) CheckpointSpan(id string, endedAt int64) error {
	now := nowMs()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`UPDATE activity_spans SET ended_at=?, updated_at=? WHERE id=? AND open=1`, endedAt, now, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	if err := logChange(tx, "activity_spans", id, s.SelfID); err != nil {
		return err
	}
	return tx.Commit()
}

// CloseSpan finalises an open span with endedAt and sets open=0.
func (s *Store) CloseSpan(id string, endedAt int64) error {
	now := nowMs()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`UPDATE activity_spans SET ended_at=?, open=0, updated_at=? WHERE id=?`, endedAt, now, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	if err := logChange(tx, "activity_spans", id, s.SelfID); err != nil {
		return err
	}
	return tx.Commit()
}

// CloseStaleOpenSpans closes any spans left open from a previous process crash,
// keeping each span's ended_at at its last checkpointed timestamp.
func (s *Store) CloseStaleOpenSpans() (int, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	rows, err := tx.Query(`SELECT id FROM activity_spans WHERE open=1`)
	if err != nil {
		return 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if len(ids) == 0 {
		return 0, nil
	}

	now := nowMs()
	if _, err := tx.Exec(`UPDATE activity_spans SET open=0, updated_at=? WHERE open=1`, now); err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := logChange(tx, "activity_spans", id, s.SelfID); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(ids), nil
}

// SpansInRange returns non-deleted spans overlapping [startMs, endMs).
func (s *Store) SpansInRange(startMs, endMs int64) ([]model.Span, error) {
	rows, err := s.db.Query(`
SELECT id, device_id, started_at, ended_at, app, title, category, label,
       project, site, platform, task_id, open, updated_at, deleted, tz_offset_min
FROM activity_spans
WHERE deleted=0 AND (ended_at > ? OR open=1) AND started_at < ?
ORDER BY started_at ASC`, startMs, endMs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Span
	for rows.Next() {
		var sp model.Span
		var openI, delI int
		if err := rows.Scan(
			&sp.ID, &sp.DeviceID, &sp.StartedAt, &sp.EndedAt,
			&sp.App, &sp.Title, &sp.Category, &sp.Label,
			&sp.Project, &sp.Site, &sp.Platform, &sp.TaskID,
			&openI, &sp.UpdatedAt, &delI, &sp.TZOffsetMin,
		); err != nil {
			return nil, err
		}
		sp.Open = openI != 0
		sp.Deleted = delI != 0
		out = append(out, sp)
	}
	return out, rows.Err()
}

// ---- life_entries ----

// LifeEntryPatch holds optional partial updates for a life entry.
type LifeEntryPatch struct {
	StartedAt *int64
	EndedAt   *int64
	Category  *string
	Title     *string
	Note      *string
	TaskID    *string
}

// CreateLifeEntry stores a new life entry.
func (s *Store) CreateLifeEntry(e model.LifeEntry) (model.LifeEntry, error) {
	if e.ID == "" {
		e.ID = model.NewID()
	}
	if e.DeviceID == "" {
		e.DeviceID = s.SelfID
	}
	if e.Source == "" {
		e.Source = model.SourceManual
	}
	if e.Category == "" {
		e.Category = model.CatOther
	}
	e.UpdatedAt = nowMs()
	e.TZOffsetMin = model.TZOffsetMin(time.UnixMilli(e.StartedAt))

	tx, err := s.db.Begin()
	if err != nil {
		return e, err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
INSERT INTO life_entries(
  id, device_id, started_at, ended_at, category, title, note, source, task_id,
  updated_at, deleted, tz_offset_min
) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		e.ID, e.DeviceID, e.StartedAt, e.EndedAt, e.Category, e.Title, e.Note,
		e.Source, e.TaskID, e.UpdatedAt, 0, e.TZOffsetMin,
	)
	if err != nil {
		return e, err
	}
	if err := logChange(tx, "life_entries", e.ID, e.DeviceID); err != nil {
		return e, err
	}
	return e, tx.Commit()
}

// GetLifeEntry fetches a non-deleted life entry by id.
func (s *Store) GetLifeEntry(id string) (model.LifeEntry, error) {
	var e model.LifeEntry
	var delI int
	err := s.db.QueryRow(`
SELECT id, device_id, started_at, ended_at, category, title, note, source, task_id,
       updated_at, deleted, tz_offset_min
FROM life_entries WHERE id=? AND deleted=0`, id).Scan(
		&e.ID, &e.DeviceID, &e.StartedAt, &e.EndedAt, &e.Category,
		&e.Title, &e.Note, &e.Source, &e.TaskID, &e.UpdatedAt, &delI, &e.TZOffsetMin,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return e, ErrNotFound
	}
	e.Deleted = delI != 0
	return e, err
}

// UpdateLifeEntry applies a partial patch to an existing life entry.
func (s *Store) UpdateLifeEntry(id string, p LifeEntryPatch) (model.LifeEntry, error) {
	e, err := s.GetLifeEntry(id)
	if err != nil {
		return e, err
	}
	if p.StartedAt != nil {
		e.StartedAt = *p.StartedAt
	}
	if p.EndedAt != nil {
		e.EndedAt = *p.EndedAt
	}
	if p.Category != nil {
		e.Category = *p.Category
	}
	if p.Title != nil {
		e.Title = *p.Title
	}
	if p.Note != nil {
		e.Note = *p.Note
	}
	if p.TaskID != nil {
		e.TaskID = strings.TrimSpace(*p.TaskID)
	}
	e.UpdatedAt = nowMs()
	e.TZOffsetMin = model.TZOffsetMin(time.UnixMilli(e.StartedAt))

	tx, err := s.db.Begin()
	if err != nil {
		return e, err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
UPDATE life_entries
SET started_at=?, ended_at=?, category=?, title=?, note=?, task_id=?, updated_at=?, tz_offset_min=?
WHERE id=? AND deleted=0`,
		e.StartedAt, e.EndedAt, e.Category, e.Title, e.Note, e.TaskID, e.UpdatedAt, e.TZOffsetMin, id,
	)
	if err != nil {
		return e, err
	}
	if err := logChange(tx, "life_entries", id, s.SelfID); err != nil {
		return e, err
	}
	return e, tx.Commit()
}

// DeleteLifeEntry tombstones a life entry.
func (s *Store) DeleteLifeEntry(id string) error {
	now := nowMs()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`UPDATE life_entries SET deleted=1, updated_at=? WHERE id=? AND deleted=0`, now, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	if err := logChange(tx, "life_entries", id, s.SelfID); err != nil {
		return err
	}
	return tx.Commit()
}

// LifeEntriesInRange returns non-deleted life entries overlapping [startMs, endMs).
func (s *Store) LifeEntriesInRange(startMs, endMs int64) ([]model.LifeEntry, error) {
	rows, err := s.db.Query(`
SELECT id, device_id, started_at, ended_at, category, title, note, source, task_id,
       updated_at, deleted, tz_offset_min
FROM life_entries
WHERE deleted=0 AND ended_at > ? AND started_at < ?
ORDER BY started_at ASC`, startMs, endMs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.LifeEntry
	for rows.Next() {
		var e model.LifeEntry
		var delI int
		if err := rows.Scan(
			&e.ID, &e.DeviceID, &e.StartedAt, &e.EndedAt, &e.Category,
			&e.Title, &e.Note, &e.Source, &e.TaskID, &e.UpdatedAt, &delI, &e.TZOffsetMin,
		); err != nil {
			return nil, err
		}
		e.Deleted = delI != 0
		out = append(out, e)
	}
	return out, rows.Err()
}

// ---- rules ----

// ListRules returns all active (non-deleted) user rules.
func (s *Store) ListRules() ([]model.Rule, error) {
	rows, err := s.db.Query(`
SELECT id, device_id, rule_type, match_field, pattern, category, label,
       updated_at, deleted, tz_offset_min
FROM rules WHERE deleted=0 ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.Rule, 0)
	for rows.Next() {
		var r model.Rule
		var delI int
		if err := rows.Scan(
			&r.ID, &r.DeviceID, &r.RuleType, &r.MatchField, &r.Pattern,
			&r.Category, &r.Label, &r.UpdatedAt, &delI, &r.TZOffsetMin,
		); err != nil {
			return nil, err
		}
		r.Deleted = delI != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

// CreateRule inserts a user rule.
func (s *Store) CreateRule(r model.Rule) (model.Rule, error) {
	if r.ID == "" {
		r.ID = model.NewID()
	}
	if r.DeviceID == "" {
		r.DeviceID = s.SelfID
	}
	if r.MatchField == "" {
		r.MatchField = model.MatchAny
	}
	now := time.Now()
	r.UpdatedAt = now.UnixMilli()
	r.TZOffsetMin = model.TZOffsetMin(now)

	tx, err := s.db.Begin()
	if err != nil {
		return r, err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
INSERT INTO rules(
  id, device_id, rule_type, match_field, pattern, category, label,
  updated_at, deleted, tz_offset_min
) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		r.ID, r.DeviceID, r.RuleType, r.MatchField, r.Pattern,
		r.Category, r.Label, r.UpdatedAt, 0, r.TZOffsetMin,
	)
	if err != nil {
		return r, err
	}
	if err := logChange(tx, "rules", r.ID, r.DeviceID); err != nil {
		return r, err
	}
	return r, tx.Commit()
}

// DeleteRule tombstones a user rule.
func (s *Store) DeleteRule(id string) error {
	now := nowMs()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`UPDATE rules SET deleted=1, updated_at=? WHERE id=? AND deleted=0`, now, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	if err := logChange(tx, "rules", id, s.SelfID); err != nil {
		return err
	}
	return tx.Commit()
}

// ---- assistant_notes ----

// GetAssistantNote returns the latest non-deleted note for (date, kind).
func (s *Store) GetAssistantNote(date, kind string) (model.AssistantNote, error) {
	var n model.AssistantNote
	var delI int
	err := s.db.QueryRow(`
SELECT id, device_id, date, kind, content, model, created_at,
       updated_at, deleted, tz_offset_min
FROM assistant_notes
WHERE date=? AND kind=? AND deleted=0
ORDER BY created_at DESC LIMIT 1`, date, kind).Scan(
		&n.ID, &n.DeviceID, &n.Date, &n.Kind, &n.Content, &n.Model,
		&n.CreatedAt, &n.UpdatedAt, &delI, &n.TZOffsetMin,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return n, ErrNotFound
	}
	n.Deleted = delI != 0
	return n, err
}

// SaveAssistantNote creates or updates the note for (date, kind).
func (s *Store) SaveAssistantNote(n model.AssistantNote) (model.AssistantNote, error) {
	now := time.Now()
	nowMillis := now.UnixMilli()
	if n.Kind == "" {
		n.Kind = "review"
	}
	if n.DeviceID == "" {
		n.DeviceID = s.SelfID
	}
	if n.CreatedAt == 0 {
		n.CreatedAt = nowMillis
	}
	n.UpdatedAt = nowMillis
	n.TZOffsetMin = model.TZOffsetMin(now)

	tx, err := s.db.Begin()
	if err != nil {
		return n, err
	}
	defer tx.Rollback()

	var existingID string
	err = tx.QueryRow(`SELECT id FROM assistant_notes WHERE date=? AND kind=? AND deleted=0 ORDER BY created_at DESC LIMIT 1`, n.Date, n.Kind).Scan(&existingID)
	if err == nil && existingID != "" {
		n.ID = existingID
		_, err = tx.Exec(`
UPDATE assistant_notes
SET content=?, model=?, created_at=?, updated_at=?, tz_offset_min=?
WHERE id=?`,
			n.Content, n.Model, n.CreatedAt, n.UpdatedAt, n.TZOffsetMin, n.ID,
		)
	} else if errors.Is(err, sql.ErrNoRows) {
		if n.ID == "" {
			n.ID = model.NewID()
		}
		_, err = tx.Exec(`
INSERT INTO assistant_notes(
  id, device_id, date, kind, content, model, created_at,
  updated_at, deleted, tz_offset_min
) VALUES(?,?,?,?,?,?,?,?,?,?)`,
			n.ID, n.DeviceID, n.Date, n.Kind, n.Content, n.Model,
			n.CreatedAt, n.UpdatedAt, 0, n.TZOffsetMin,
		)
	}
	if err != nil {
		return n, err
	}
	if err := logChange(tx, "assistant_notes", n.ID, s.SelfID); err != nil {
		return n, err
	}
	return n, tx.Commit()
}

// ---- stage_plans & plan_tasks ----

// GetActiveStagePlan returns the current active stage plan, or ErrNotFound if none exists.
func (s *Store) GetActiveStagePlan() (model.StagePlan, error) {
	var p model.StagePlan
	var actI, delI int
	err := s.db.QueryRow(`
SELECT id, device_id, title, guardrail, active, tz_offset_min, updated_at, deleted
FROM stage_plans
WHERE deleted=0 AND active=1
ORDER BY updated_at DESC, id DESC LIMIT 1`).Scan(
		&p.ID, &p.DeviceID, &p.Title, &p.Guardrail, &actI, &p.TZOffsetMin, &p.UpdatedAt, &delI,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	p.Active = actI != 0
	p.Deleted = delI != 0
	return p, err
}

// UpsertActiveStagePlan creates or updates the active stage plan and logs sync change.
func (s *Store) UpsertActiveStagePlan(title, guardrail string) (model.StagePlan, error) {
	now := time.Now()
	nowMillis := now.UnixMilli()
	tz := model.TZOffsetMin(now)

	tx, err := s.db.Begin()
	if err != nil {
		return model.StagePlan{}, err
	}
	defer tx.Rollback()

	var p model.StagePlan
	err = tx.QueryRow(`
SELECT id, device_id FROM stage_plans
WHERE deleted=0 AND active=1
ORDER BY updated_at DESC, id DESC LIMIT 1`).Scan(&p.ID, &p.DeviceID)
	if err == nil && p.ID != "" {
		p.Title = title
		p.Guardrail = guardrail
		p.Active = true
		p.TZOffsetMin = tz
		p.UpdatedAt = nowMillis
		_, err = tx.Exec(`
UPDATE stage_plans
SET title=?, guardrail=?, active=1, tz_offset_min=?, updated_at=?, deleted=0
WHERE id=?`,
			p.Title, p.Guardrail, p.TZOffsetMin, p.UpdatedAt, p.ID,
		)
	} else if errors.Is(err, sql.ErrNoRows) {
		p = model.StagePlan{
			ID:          model.NewID(),
			DeviceID:    s.SelfID,
			Title:       title,
			Guardrail:   guardrail,
			Active:      true,
			TZOffsetMin: tz,
			UpdatedAt:   nowMillis,
		}
		_, err = tx.Exec(`
INSERT INTO stage_plans(id, device_id, title, guardrail, active, tz_offset_min, updated_at, deleted)
VALUES(?,?,?,?,1,?,?,0)`,
			p.ID, p.DeviceID, p.Title, p.Guardrail, p.TZOffsetMin, p.UpdatedAt,
		)
	}
	if err != nil {
		return model.StagePlan{}, err
	}
	if err := logChange(tx, "stage_plans", p.ID, s.SelfID); err != nil {
		return model.StagePlan{}, err
	}
	return p, tx.Commit()
}

func decodeChecklist(raw string) []model.ChecklistItem {
	if strings.TrimSpace(raw) == "" {
		return []model.ChecklistItem{}
	}
	var out []model.ChecklistItem
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return []model.ChecklistItem{}
	}
	return out
}

func encodeChecklist(items []model.ChecklistItem) string {
	if len(items) == 0 {
		return "[]"
	}
	b, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(b)
}

// ListPlanTasks returns non-deleted tasks for planID sorted by sort_order, code, id.
func (s *Store) ListPlanTasks(planID string) ([]model.PlanTask, error) {
	if planID == "" {
		return []model.PlanTask{}, nil
	}
	rows, err := s.db.Query(`
SELECT id, plan_id, device_id, code, group_name, deadline, title, target_daily_min, match_pattern,
       status, sort_order, checklist_json, tz_offset_min, updated_at, deleted
FROM plan_tasks
WHERE plan_id=? AND deleted=0
ORDER BY sort_order ASC, code ASC, id ASC`, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.PlanTask, 0)
	for rows.Next() {
		var t model.PlanTask
		var delI int
		var chkRaw string
		if err := rows.Scan(
			&t.ID, &t.PlanID, &t.DeviceID, &t.Code, &t.GroupName, &t.Deadline, &t.Title, &t.TargetDailyMin,
			&t.MatchPattern, &t.Status, &t.SortOrder, &chkRaw, &t.TZOffsetMin, &t.UpdatedAt, &delI,
		); err != nil {
			return nil, err
		}
		t.Checklist = decodeChecklist(chkRaw)
		t.Deleted = delI != 0
		out = append(out, t)
	}
	return out, rows.Err()
}

// ListActivePlanTasks returns the active stage plan (or nil if none) and its non-deleted tasks.
func (s *Store) ListActivePlanTasks() (*model.StagePlan, []model.PlanTask, error) {
	p, err := s.GetActiveStagePlan()
	if errors.Is(err, ErrNotFound) {
		return nil, []model.PlanTask{}, nil
	}
	if err != nil {
		return nil, nil, err
	}
	tasks, err := s.ListPlanTasks(p.ID)
	if err != nil {
		return nil, nil, err
	}
	return &p, tasks, nil
}

// GetPlanTask fetches a non-deleted plan task by id.
func (s *Store) GetPlanTask(id string) (model.PlanTask, error) {
	var t model.PlanTask
	var delI int
	var chkRaw string
	err := s.db.QueryRow(`
SELECT id, plan_id, device_id, code, group_name, deadline, title, target_daily_min, match_pattern,
       status, sort_order, checklist_json, tz_offset_min, updated_at, deleted
FROM plan_tasks
WHERE id=? AND deleted=0`, id).Scan(
		&t.ID, &t.PlanID, &t.DeviceID, &t.Code, &t.GroupName, &t.Deadline, &t.Title, &t.TargetDailyMin,
		&t.MatchPattern, &t.Status, &t.SortOrder, &chkRaw, &t.TZOffsetMin, &t.UpdatedAt, &delI,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	t.Checklist = decodeChecklist(chkRaw)
	t.Deleted = delI != 0
	return t, err
}

// CreatePlanTask creates a subtask under the active stage plan (auto-creating an
// active stage plan if none exists yet and auto-assigning code T1, T2... if empty).
func (s *Store) CreatePlanTask(t model.PlanTask) (model.PlanTask, error) {
	now := time.Now()
	nowMillis := now.UnixMilli()
	tz := model.TZOffsetMin(now)

	tx, err := s.db.Begin()
	if err != nil {
		return t, err
	}
	defer tx.Rollback()

	if t.PlanID == "" {
		var planID string
		err := tx.QueryRow(`
SELECT id FROM stage_plans
WHERE deleted=0 AND active=1
ORDER BY updated_at DESC, id DESC LIMIT 1`).Scan(&planID)
		if errors.Is(err, sql.ErrNoRows) {
			planID = model.NewID()
			_, err = tx.Exec(`
INSERT INTO stage_plans(id, device_id, title, guardrail, active, tz_offset_min, updated_at, deleted)
VALUES(?,?,?,?,1,?,?,0)`,
				planID, s.SelfID, "当前阶段计划", "", tz, nowMillis,
			)
			if err != nil {
				return t, err
			}
			if err := logChange(tx, "stage_plans", planID, s.SelfID); err != nil {
				return t, err
			}
		} else if err != nil {
			return t, err
		}
		t.PlanID = planID
	}

	// Inspect existing non-deleted tasks for auto-code and auto-sortOrder.
	rows, err := tx.Query(`SELECT code, sort_order FROM plan_tasks WHERE plan_id=? AND deleted=0`, t.PlanID)
	if err != nil {
		return t, err
	}
	usedCodes := map[string]bool{}
	maxCodeNum := 0
	maxSort := 0
	for rows.Next() {
		var c string
		var so int
		if err := rows.Scan(&c, &so); err != nil {
			rows.Close()
			return t, err
		}
		cu := strings.ToUpper(strings.TrimSpace(c))
		usedCodes[cu] = true
		if strings.HasPrefix(cu, "T") {
			if n, err := strconv.Atoi(cu[1:]); err == nil && n > maxCodeNum {
				maxCodeNum = n
			}
		}
		if so > maxSort {
			maxSort = so
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return t, err
	}

	t.Code = strings.TrimSpace(t.Code)
	if t.Code == "" {
		next := maxCodeNum + 1
		for usedCodes[fmt.Sprintf("T%d", next)] {
			next++
		}
		t.Code = fmt.Sprintf("T%d", next)
	}
	if t.SortOrder <= 0 {
		t.SortOrder = maxSort + 1
	}
	if t.ID == "" {
		t.ID = model.NewID()
	}
	if t.DeviceID == "" {
		t.DeviceID = s.SelfID
	}
	if t.TargetDailyMin <= 0 {
		t.TargetDailyMin = 60
	}
	if t.Status == "" {
		t.Status = model.TaskStatusActive
	}
	t.Title = strings.TrimSpace(t.Title)
	t.GroupName = strings.TrimSpace(t.GroupName)
	t.Deadline = strings.TrimSpace(t.Deadline)
	t.MatchPattern = strings.TrimSpace(t.MatchPattern)
	if t.Checklist == nil {
		t.Checklist = []model.ChecklistItem{}
	}
	t.TZOffsetMin = tz
	t.UpdatedAt = nowMillis

	_, err = tx.Exec(`
INSERT INTO plan_tasks(
  id, plan_id, device_id, code, group_name, deadline, title, target_daily_min, match_pattern,
  status, sort_order, checklist_json, tz_offset_min, updated_at, deleted
) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,0)`,
		t.ID, t.PlanID, t.DeviceID, t.Code, t.GroupName, t.Deadline, t.Title, t.TargetDailyMin,
		t.MatchPattern, t.Status, t.SortOrder, encodeChecklist(t.Checklist), t.TZOffsetMin, t.UpdatedAt,
	)
	if err != nil {
		return t, err
	}
	if err := logChange(tx, "plan_tasks", t.ID, s.SelfID); err != nil {
		return t, err
	}
	return t, tx.Commit()
}

// PlanTaskPatch holds optional partial updates for a plan task.
type PlanTaskPatch struct {
	Title          *string
	Code           *string
	GroupName      *string
	Deadline       *string
	TargetDailyMin *int
	MatchPattern   *string
	Status         *string
	SortOrder      *int
	Checklist      *[]model.ChecklistItem
}

// UpdatePlanTask applies a partial patch to an existing plan task.
func (s *Store) UpdatePlanTask(id string, p PlanTaskPatch) (model.PlanTask, error) {
	t, err := s.GetPlanTask(id)
	if err != nil {
		return t, err
	}
	if p.Title != nil {
		t.Title = strings.TrimSpace(*p.Title)
	}
	if p.Code != nil {
		t.Code = strings.TrimSpace(*p.Code)
	}
	if p.GroupName != nil {
		t.GroupName = strings.TrimSpace(*p.GroupName)
	}
	if p.Deadline != nil {
		t.Deadline = strings.TrimSpace(*p.Deadline)
	}
	if p.TargetDailyMin != nil {
		t.TargetDailyMin = *p.TargetDailyMin
	}
	if p.MatchPattern != nil {
		t.MatchPattern = strings.TrimSpace(*p.MatchPattern)
	}
	if p.Status != nil {
		t.Status = strings.TrimSpace(*p.Status)
	}
	if p.SortOrder != nil {
		t.SortOrder = *p.SortOrder
	}
	if p.Checklist != nil {
		t.Checklist = *p.Checklist
		if t.Checklist == nil {
			t.Checklist = []model.ChecklistItem{}
		}
	}
	now := time.Now()
	t.UpdatedAt = now.UnixMilli()
	t.TZOffsetMin = model.TZOffsetMin(now)

	tx, err := s.db.Begin()
	if err != nil {
		return t, err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
UPDATE plan_tasks
SET code=?, group_name=?, deadline=?, title=?, target_daily_min=?, match_pattern=?, status=?, sort_order=?, checklist_json=?, tz_offset_min=?, updated_at=?
WHERE id=? AND deleted=0`,
		t.Code, t.GroupName, t.Deadline, t.Title, t.TargetDailyMin, t.MatchPattern, t.Status, t.SortOrder, encodeChecklist(t.Checklist), t.TZOffsetMin, t.UpdatedAt, id,
	)
	if err != nil {
		return t, err
	}
	if err := logChange(tx, "plan_tasks", id, s.SelfID); err != nil {
		return t, err
	}
	return t, tx.Commit()
}

// DeleteAllPlanTasks tombstones all non-deleted tasks under planID (used by replace-mode import)
// and logs each deletion to change_log so peers remove them on sync.
func (s *Store) DeleteAllPlanTasks(planID string) error {
	if planID == "" {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rows, err := tx.Query(`SELECT id FROM plan_tasks WHERE plan_id=? AND deleted=0`, planID)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if len(ids) == 0 {
		return nil
	}

	now := nowMs()
	if _, err := tx.Exec(`UPDATE plan_tasks SET deleted=1, updated_at=? WHERE plan_id=? AND deleted=0`, now, planID); err != nil {
		return err
	}
	for _, id := range ids {
		if err := logChange(tx, "plan_tasks", id, s.SelfID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeletePlanTask tombstones a plan task.
func (s *Store) DeletePlanTask(id string) error {
	now := nowMs()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`UPDATE plan_tasks SET deleted=1, updated_at=? WHERE id=? AND deleted=0`, now, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	if err := logChange(tx, "plan_tasks", id, s.SelfID); err != nil {
		return err
	}
	return tx.Commit()
}

// BindLifeEntryTask sets task_id on a non-deleted life entry and logs sync change.
func (s *Store) BindLifeEntryTask(id, taskID string) (int, error) {
	now := nowMs()
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`UPDATE life_entries SET task_id=?, updated_at=? WHERE id=? AND deleted=0`, taskID, now, id)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return 0, ErrNotFound
	}
	if err := logChange(tx, "life_entries", id, s.SelfID); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return int(n), nil
}

// BindActivitySpansTask sets task_id on all non-deleted activity spans overlapping
// [startedAt, endedAt] (matching app case-insensitively if non-empty), or by id
// when range is not provided, logging sync changes for every updated span.
func (s *Store) BindActivitySpansTask(startedAt, endedAt int64, app, id, taskID string) ([]string, error) {
	app = strings.TrimSpace(app)
	id = strings.TrimSpace(id)

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var rows *sql.Rows
	if endedAt > startedAt {
		if app != "" {
			rows, err = tx.Query(`
SELECT id FROM activity_spans
WHERE deleted=0
  AND ((ended_at > ? AND started_at < ?) OR (open=1 AND started_at < ?))
  AND LOWER(app)=LOWER(?)`, startedAt, endedAt, endedAt, app)
		} else {
			rows, err = tx.Query(`
SELECT id FROM activity_spans
WHERE deleted=0
  AND ((ended_at > ? AND started_at < ?) OR (open=1 AND started_at < ?))`, startedAt, endedAt, endedAt)
		}
	} else if id != "" {
		if app != "" {
			rows, err = tx.Query(`SELECT id FROM activity_spans WHERE deleted=0 AND id=? AND LOWER(app)=LOWER(?)`, id, app)
		} else {
			rows, err = tx.Query(`SELECT id FROM activity_spans WHERE deleted=0 AND id=?`, id)
		}
	} else {
		return nil, errors.New("valid [startedAt, endedAt] range or span id is required")
	}
	if err != nil {
		return nil, err
	}

	var ids []string
	for rows.Next() {
		var sid string
		if err := rows.Scan(&sid); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, sid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return []string{}, nil
	}

	now := nowMs()
	for _, sid := range ids {
		if _, err := tx.Exec(`UPDATE activity_spans SET task_id=?, updated_at=? WHERE id=?`, taskID, now, sid); err != nil {
			return nil, err
		}
		if err := logChange(tx, "activity_spans", sid, s.SelfID); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return ids, nil
}
