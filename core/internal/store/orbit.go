package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/akslcw/hourglass/internal/model"
)

// ---- anchors ----

// SeedDefaultAnchors inserts the user's initial 3 baseline anchors once when
// the database has never been seeded and currently has no anchors.
func (s *Store) SeedDefaultAnchors() error {
	if v, ok := s.GetSetting("anchors_seeded_v1"); ok && v == "1" {
		return nil
	}
	var cnt int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM anchors WHERE deleted=0`).Scan(&cnt); err != nil {
		return err
	}
	if cnt == 0 {
		defaults := []model.Anchor{
			{
				ID:        "anchor-default-wake",
				Kind:      model.AnchorKindRhythm,
				Title:     "起床目标",
				TimeOfDay: "08:00",
				Weekday:   -1,
				Pinned:    true,
			},
			{
				ID:        "anchor-default-reconcile",
				Kind:      model.AnchorKindRhythm,
				Title:     "晚间对账",
				TimeOfDay: "23:30",
				Weekday:   -1,
				Pinned:    true,
			},
		}
		for _, a := range defaults {
			if _, err := s.UpsertAnchor(a); err != nil {
				return err
			}
		}
	}
	return s.SetSetting("anchors_seeded_v1", "1")
}

// ListAnchors returns all non-deleted anchors ordered by kind (rhythm/event) and time.
func (s *Store) ListAnchors() ([]model.Anchor, error) {
	rows, err := s.db.Query(`
SELECT id, device_id, kind, title, time_of_day, date, weekday, pinned, scores_json, tz_offset_min, updated_at
FROM anchors
WHERE deleted=0
ORDER BY CASE WHEN kind='event' THEN 0 ELSE 1 END, time_of_day ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Anchor{}
	for rows.Next() {
		var a model.Anchor
		var pinned int
		var scoresJSON string
		if err := rows.Scan(&a.ID, &a.DeviceID, &a.Kind, &a.Title, &a.TimeOfDay, &a.Date, &a.Weekday, &pinned, &scoresJSON, &a.TZOffsetMin, &a.UpdatedAt); err != nil {
			return nil, err
		}
		a.Pinned = pinned != 0
		a.Scores = []model.AnchorScore{}
		if strings.TrimSpace(scoresJSON) != "" {
			_ = json.Unmarshal([]byte(scoresJSON), &a.Scores)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// GetAnchor returns a single non-deleted anchor by id.
func (s *Store) GetAnchor(id string) (model.Anchor, error) {
	var a model.Anchor
	var pinned int
	var scoresJSON string
	err := s.db.QueryRow(`
SELECT id, device_id, kind, title, time_of_day, date, weekday, pinned, scores_json, tz_offset_min, updated_at
FROM anchors WHERE id=? AND deleted=0`, id).Scan(
		&a.ID, &a.DeviceID, &a.Kind, &a.Title, &a.TimeOfDay, &a.Date, &a.Weekday, &pinned, &scoresJSON, &a.TZOffsetMin, &a.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Anchor{}, ErrNotFound
	}
	if err != nil {
		return model.Anchor{}, err
	}
	a.Pinned = pinned != 0
	a.Scores = []model.AnchorScore{}
	if strings.TrimSpace(scoresJSON) != "" {
		_ = json.Unmarshal([]byte(scoresJSON), &a.Scores)
	}
	return a, nil
}

// UpsertAnchor creates or updates an anchor and records it in change_log.
func (s *Store) UpsertAnchor(a model.Anchor) (model.Anchor, error) {
	if a.ID == "" {
		a.ID = model.NewID()
	}
	if a.Kind != model.AnchorKindEvent && a.Kind != model.AnchorKindRhythm {
		a.Kind = model.AnchorKindEvent
	}
	a.Title = strings.TrimSpace(a.Title)
	if a.Title == "" {
		return model.Anchor{}, errors.New("anchor title is required")
	}
	if a.DeviceID == "" {
		a.DeviceID = s.SelfID
	}
	if a.Scores == nil {
		a.Scores = []model.AnchorScore{}
	}
	scoresBytes, _ := json.Marshal(a.Scores)
	a.TZOffsetMin = model.TZOffsetMin(time.Now())
	a.UpdatedAt = nowMs()

	tx, err := s.db.Begin()
	if err != nil {
		return model.Anchor{}, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`
INSERT INTO anchors(id, device_id, kind, title, time_of_day, date, weekday, pinned, scores_json, tz_offset_min, updated_at, deleted)
VALUES(?,?,?,?,?,?,?,?,?,?,?,0)
ON CONFLICT(id) DO UPDATE SET
  kind=excluded.kind,
  title=excluded.title,
  time_of_day=excluded.time_of_day,
  date=excluded.date,
  weekday=excluded.weekday,
  pinned=excluded.pinned,
  scores_json=excluded.scores_json,
  tz_offset_min=excluded.tz_offset_min,
  updated_at=excluded.updated_at,
  deleted=0`,
		a.ID, a.DeviceID, a.Kind, a.Title, strings.TrimSpace(a.TimeOfDay), strings.TrimSpace(a.Date),
		a.Weekday, b2i(a.Pinned), string(scoresBytes), a.TZOffsetMin, a.UpdatedAt,
	); err != nil {
		return model.Anchor{}, err
	}
	if err := logChange(tx, "anchors", a.ID, s.SelfID); err != nil {
		return model.Anchor{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Anchor{}, err
	}
	return a, nil
}

// AppendAnchorScore appends (or replaces same-date) score on an anchor.
func (s *Store) AppendAnchorScore(anchorID string, sc model.AnchorScore) (model.Anchor, error) {
	a, err := s.GetAnchor(anchorID)
	if err != nil {
		return model.Anchor{}, err
	}
	if strings.TrimSpace(sc.Date) == "" {
		sc.Date = model.PhysiologicalDate(time.Now())
	}
	if sc.CreatedAt == 0 {
		sc.CreatedAt = nowMs()
	}
	replaced := false
	for i := range a.Scores {
		if a.Scores[i].Date == sc.Date {
			a.Scores[i] = sc
			replaced = true
			break
		}
	}
	if !replaced {
		a.Scores = append(a.Scores, sc)
	}
	return s.UpsertAnchor(a)
}

// DeleteAnchor soft-deletes an anchor.
func (s *Store) DeleteAnchor(id string) error {
	now := nowMs()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE anchors SET deleted=1, updated_at=? WHERE id=? AND deleted=0`, now, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	if err := logChange(tx, "anchors", id, s.SelfID); err != nil {
		return err
	}
	return tx.Commit()
}

// ---- daily_blocks ----

// ListDailyBlocks returns non-deleted daily blocks for a single date (YYYY-MM-DD).
func (s *Store) ListDailyBlocks(date string) ([]model.DailyBlock, error) {
	return s.ListDailyBlocksRange(date, date)
}

// ListDailyBlocksRange returns non-deleted daily blocks between startDate and endDate inclusive.
func (s *Store) ListDailyBlocksRange(startDate, endDate string) ([]model.DailyBlock, error) {
	rows, err := s.db.Query(`
SELECT id, device_id, date, slot, title, target_min, task_id, status, source, note, sort_order, completed_at, tz_offset_min, updated_at
FROM daily_blocks
WHERE deleted=0 AND date >= ? AND date <= ?
ORDER BY date ASC,
  CASE slot
    WHEN 'morning' THEN 0
    WHEN 'afternoon' THEN 1
    WHEN 'evening' THEN 2
    WHEN 'flex' THEN 3
    WHEN 'habit' THEN 4
    ELSE 5
  END,
  sort_order ASC, id ASC`, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.DailyBlock{}
	for rows.Next() {
		var b model.DailyBlock
		if err := rows.Scan(&b.ID, &b.DeviceID, &b.Date, &b.Slot, &b.Title, &b.TargetMin, &b.TaskID, &b.Status, &b.Source, &b.Note, &b.SortOrder, &b.CompletedAt, &b.TZOffsetMin, &b.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// ListUnscheduledTodos returns non-deleted unscheduled todo items (date == "" and slot == "todo")
// waiting for Muse / the user to slot into free time or check off directly.
func (s *Store) ListUnscheduledTodos() ([]model.DailyBlock, error) {
	rows, err := s.db.Query(`
SELECT id, device_id, date, slot, title, target_min, task_id, status, source, note, sort_order, completed_at, tz_offset_min, updated_at
FROM daily_blocks
WHERE deleted=0 AND slot='todo' AND date=''
ORDER BY CASE WHEN status='done' THEN 1 ELSE 0 END, updated_at DESC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.DailyBlock{}
	for rows.Next() {
		var b model.DailyBlock
		if err := rows.Scan(&b.ID, &b.DeviceID, &b.Date, &b.Slot, &b.Title, &b.TargetMin, &b.TaskID, &b.Status, &b.Source, &b.Note, &b.SortOrder, &b.CompletedAt, &b.TZOffsetMin, &b.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// UpsertDailyBlock creates or updates a daily block and logs it for sync.
func (s *Store) UpsertDailyBlock(b model.DailyBlock) (model.DailyBlock, error) {
	if b.ID == "" {
		b.ID = model.NewID()
	}
	if !model.ValidSlot(b.Slot) {
		b.Slot = model.SlotMorning
	}
	b.Date = strings.TrimSpace(b.Date)
	if b.Date == "" && b.Slot != model.SlotTodo {
		b.Date = model.PhysiologicalDate(time.Now())
	}
	b.Title = strings.TrimSpace(b.Title)
	if b.Title == "" {
		return model.DailyBlock{}, errors.New("daily block title is required")
	}
	if b.TargetMin < 0 {
		b.TargetMin = 0
	}
	if !model.ValidBlockStatus(b.Status) {
		b.Status = model.BlockTodo
	}
	if b.Status == model.BlockDone && b.CompletedAt == 0 {
		b.CompletedAt = nowMs()
	} else if b.Status != model.BlockDone {
		b.CompletedAt = 0
	}
	if strings.TrimSpace(b.Source) == "" {
		b.Source = "user"
	}
	if b.DeviceID == "" {
		b.DeviceID = s.SelfID
	}
	b.TZOffsetMin = model.TZOffsetMin(time.Now())
	b.UpdatedAt = nowMs()

	tx, err := s.db.Begin()
	if err != nil {
		return model.DailyBlock{}, err
	}
	defer tx.Rollback()
	if err := upsertDailyBlockTx(tx, s.SelfID, b); err != nil {
		return model.DailyBlock{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.DailyBlock{}, err
	}
	return b, nil
}

func upsertDailyBlockTx(tx *trackedTx, selfID string, b model.DailyBlock) error {
	if _, err := tx.Exec(`
INSERT INTO daily_blocks(id, device_id, date, slot, title, target_min, task_id, status, source, note, sort_order, completed_at, tz_offset_min, updated_at, deleted)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,0)
ON CONFLICT(id) DO UPDATE SET
  date=excluded.date,
  slot=excluded.slot,
  title=excluded.title,
  target_min=excluded.target_min,
  task_id=excluded.task_id,
  status=excluded.status,
  source=excluded.source,
  note=excluded.note,
  sort_order=excluded.sort_order,
  completed_at=excluded.completed_at,
  tz_offset_min=excluded.tz_offset_min,
  updated_at=excluded.updated_at,
  deleted=0`,
		b.ID, b.DeviceID, b.Date, b.Slot, b.Title, b.TargetMin, b.TaskID, b.Status, b.Source, b.Note, b.SortOrder, b.CompletedAt, b.TZOffsetMin, b.UpdatedAt,
	); err != nil {
		return err
	}
	return logChange(tx, "daily_blocks", b.ID, selfID)
}

// UpdateDailyBlock patches an existing daily block.
func (s *Store) UpdateDailyBlock(id string, patch func(*model.DailyBlock)) (model.DailyBlock, error) {
	var b model.DailyBlock
	err := s.db.QueryRow(`
SELECT id, device_id, date, slot, title, target_min, task_id, status, source, note, sort_order, completed_at, tz_offset_min, updated_at
FROM daily_blocks WHERE id=? AND deleted=0`, id).Scan(
		&b.ID, &b.DeviceID, &b.Date, &b.Slot, &b.Title, &b.TargetMin, &b.TaskID, &b.Status, &b.Source, &b.Note, &b.SortOrder, &b.CompletedAt, &b.TZOffsetMin, &b.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return model.DailyBlock{}, ErrNotFound
	}
	if err != nil {
		return model.DailyBlock{}, err
	}
	patch(&b)
	return s.UpsertDailyBlock(b)
}

// DeleteDailyBlock soft-deletes a daily block.
func (s *Store) DeleteDailyBlock(id string) error {
	now := nowMs()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE daily_blocks SET deleted=1, updated_at=? WHERE id=? AND deleted=0`, now, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	if err := logChange(tx, "daily_blocks", id, s.SelfID); err != nil {
		return err
	}
	return tx.Commit()
}

// ---- change_notes ----

// CreateChangeNote saves a natural-language user note on the Change Board.
func (s *Store) CreateChangeNote(content string, affectedDates []string) (model.ChangeNote, error) {
	return s.CreateScopedChangeNote("", content, affectedDates)
}

// CreateScopedChangeNote saves a natural-language user note tagged with its originating scope ("today" | "blueprint").
func (s *Store) CreateScopedChangeNote(scope, content string, affectedDates []string) (model.ChangeNote, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return model.ChangeNote{}, errors.New("change note content is required")
	}
	if affectedDates == nil {
		affectedDates = []string{}
	}
	resolvedScope := model.InferNoteScope(scope, content)
	datesJSON, _ := json.Marshal(affectedDates)
	now := nowMs()
	n := model.ChangeNote{
		ID:            model.NewID(),
		Scope:         resolvedScope,
		Content:       content,
		AffectedDates: affectedDates,
		Status:        model.ChangeOpen,
		CreatedAt:     now,
		DeviceID:      s.SelfID,
		TZOffsetMin:   model.TZOffsetMin(time.Now()),
		UpdatedAt:     now,
	}
	tx, err := s.db.Begin()
	if err != nil {
		return model.ChangeNote{}, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`
INSERT INTO change_notes(id, device_id, scope, content, affected_dates_json, status, created_at, tz_offset_min, updated_at, deleted)
VALUES(?,?,?,?,?,?,?,?,?,0)`,
		n.ID, n.DeviceID, n.Scope, n.Content, string(datesJSON), n.Status, n.CreatedAt, n.TZOffsetMin, n.UpdatedAt,
	); err != nil {
		return model.ChangeNote{}, err
	}
	if err := logChange(tx, "change_notes", n.ID, s.SelfID); err != nil {
		return model.ChangeNote{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.ChangeNote{}, err
	}
	return n, nil
}

// ListChangeNotes lists recent non-deleted change notes (optionally filtered by status).
func (s *Store) ListChangeNotes(status string, limit int) ([]model.ChangeNote, error) {
	if limit <= 0 {
		limit = 30
	}
	query := `
SELECT id, device_id, scope, content, affected_dates_json, status, created_at, tz_offset_min, updated_at
FROM change_notes
WHERE deleted=0`
	args := []any{}
	if strings.TrimSpace(status) != "" {
		query += ` AND status=?`
		args = append(args, strings.TrimSpace(status))
	}
	query += ` ORDER BY created_at DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.ChangeNote{}
	for rows.Next() {
		var n model.ChangeNote
		var rawScope, datesJSON string
		if err := rows.Scan(&n.ID, &n.DeviceID, &rawScope, &n.Content, &datesJSON, &n.Status, &n.CreatedAt, &n.TZOffsetMin, &n.UpdatedAt); err != nil {
			return nil, err
		}
		n.Scope = model.InferNoteScope(rawScope, n.Content)
		n.AffectedDates = []string{}
		if strings.TrimSpace(datesJSON) != "" {
			_ = json.Unmarshal([]byte(datesJSON), &n.AffectedDates)
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// UpdateChangeNoteStatus updates a change note's status.
func (s *Store) UpdateChangeNoteStatus(id, status string) error {
	now := nowMs()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE change_notes SET status=?, updated_at=? WHERE id=? AND deleted=0`, status, now, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	if err := logChange(tx, "change_notes", id, s.SelfID); err != nil {
		return err
	}
	return tx.Commit()
}

// OpenChangeNotesMeta returns strictly non-sensitive metadata (count, latestId, updatedAt)
// for currently open change notes, powering zero-token external agent polling hooks.
func (s *Store) OpenChangeNotesMeta() (count int, latestID string, updatedAt int64, err error) {
	if err = s.db.QueryRow(`SELECT COUNT(*), COALESCE(MAX(updated_at), 0) FROM change_notes WHERE status=? AND deleted=0`, model.ChangeOpen).
		Scan(&count, &updatedAt); err != nil {
		return 0, "", 0, err
	}
	if count > 0 {
		_ = s.db.QueryRow(`SELECT id FROM change_notes WHERE status=? AND deleted=0 ORDER BY created_at DESC LIMIT 1`, model.ChangeOpen).
			Scan(&latestID)
	}
	return count, latestID, updatedAt, nil
}

// AckOpenChangeNotes marks a specific open change note (or all open notes when noteID is empty)
// as applied so external polling hooks do not re-wake on already-handled messages.
// Returns (ackedCount, primaryScope, error) so any accompanying Muse reply routes back to the exact screen.
func (s *Store) AckOpenChangeNotes(noteID string) (int, string, error) {
	now := nowMs()
	tx, err := s.db.Begin()
	if err != nil {
		return 0, model.ScopeToday, err
	}
	defer tx.Rollback()

	var ids []string
	resolvedScope := model.ScopeToday
	noteID = strings.TrimSpace(noteID)
	var rows *sql.Rows
	if noteID != "" {
		rows, err = tx.Query(`SELECT id, scope, content FROM change_notes WHERE id=? AND status=? AND deleted=0`, noteID, model.ChangeOpen)
	} else {
		rows, err = tx.Query(`SELECT id, scope, content FROM change_notes WHERE status=? AND deleted=0 ORDER BY created_at DESC`, model.ChangeOpen)
	}
	if err != nil {
		return 0, model.ScopeToday, err
	}
	for rows.Next() {
		var id, rawScope, content string
		if rows.Scan(&id, &rawScope, &content) == nil {
			if len(ids) == 0 {
				resolvedScope = model.InferNoteScope(rawScope, content)
			} else if model.InferNoteScope(rawScope, content) == model.ScopeBlueprint {
				resolvedScope = model.ScopeBlueprint
			}
			ids = append(ids, id)
		}
	}
	rows.Close()

	for _, id := range ids {
		if _, err := tx.Exec(`UPDATE change_notes SET status=?, updated_at=? WHERE id=?`, model.ChangeApplied, now, id); err != nil {
			return 0, resolvedScope, err
		}
		if err := logChange(tx, "change_notes", id, s.SelfID); err != nil {
			return 0, resolvedScope, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, resolvedScope, err
	}
	return len(ids), resolvedScope, nil
}

// ---- plan_proposals ----

// CreateProposal stores a pending AI schedule/rebalance proposal without mutating live blocks.
func (s *Store) CreateProposal(p model.PlanProposal) (model.PlanProposal, error) {
	if p.ID == "" {
		p.ID = model.NewID()
	}
	p.Summary = strings.TrimSpace(p.Summary)
	if p.Summary == "" {
		return model.PlanProposal{}, errors.New("proposal summary is required")
	}
	if len(p.Ops) == 0 {
		return model.PlanProposal{}, errors.New("proposal must include at least one op")
	}
	if strings.TrimSpace(p.Author) == "" {
		p.Author = "builtin"
	}
	linkedNoteScope := ""
	if nid := strings.TrimSpace(p.NoteID); nid != "" {
		var rawScope, noteContent string
		if s.db.QueryRow(`SELECT scope, content FROM change_notes WHERE id=?`, nid).Scan(&rawScope, &noteContent) == nil {
			linkedNoteScope = model.InferNoteScope(rawScope, noteContent)
		}
	}
	p.Scope = model.InferProposalScope(p.Scope, p.Ops, linkedNoteScope)
	p.Status = model.ProposalPending
	now := nowMs()
	if p.CreatedAt == 0 {
		p.CreatedAt = now
	}
	p.UpdatedAt = now
	if p.DeviceID == "" {
		p.DeviceID = s.SelfID
	}
	p.TZOffsetMin = model.TZOffsetMin(time.Now())
	opsJSON, _ := json.Marshal(p.Ops)

	tx, err := s.db.Begin()
	if err != nil {
		return model.PlanProposal{}, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`
INSERT INTO plan_proposals(id, device_id, note_id, scope, author, summary, ops_json, status, created_at, applied_at, tz_offset_min, updated_at, deleted)
VALUES(?,?,?,?,?,?,?,?,?,0,?,?,0)`,
		p.ID, p.DeviceID, strings.TrimSpace(p.NoteID), p.Scope, p.Author, p.Summary, string(opsJSON), p.Status, p.CreatedAt, p.TZOffsetMin, p.UpdatedAt,
	); err != nil {
		return model.PlanProposal{}, err
	}
	if err := logChange(tx, "plan_proposals", p.ID, s.SelfID); err != nil {
		return model.PlanProposal{}, err
	}
	if strings.TrimSpace(p.NoteID) != "" {
		if res, err := tx.Exec(`UPDATE change_notes SET status=?, updated_at=? WHERE id=? AND deleted=0 AND status=?`,
			model.ChangeProposed, now, strings.TrimSpace(p.NoteID), model.ChangeOpen); err == nil {
			if n, _ := res.RowsAffected(); n > 0 {
				_ = logChange(tx, "change_notes", strings.TrimSpace(p.NoteID), s.SelfID)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return model.PlanProposal{}, err
	}
	return p, nil
}

// ListProposals returns non-deleted proposals (optionally filtered by status).
func (s *Store) ListProposals(status string, limit int) ([]model.PlanProposal, error) {
	if limit <= 0 {
		limit = 20
	}
	query := `
SELECT p.id, p.device_id, p.note_id, p.scope, p.author, p.summary, p.ops_json, p.status, p.created_at, p.applied_at, p.tz_offset_min, p.updated_at,
       COALESCE(cn.scope, ''), COALESCE(cn.content, '')
FROM plan_proposals p
LEFT JOIN change_notes cn ON cn.id = p.note_id
WHERE p.deleted=0`
	args := []any{}
	if strings.TrimSpace(status) != "" {
		query += ` AND p.status=?`
		args = append(args, strings.TrimSpace(status))
	}
	query += ` ORDER BY p.created_at DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.PlanProposal{}
	for rows.Next() {
		var p model.PlanProposal
		var rawScope, opsJSON, cnScope, cnContent string
		if err := rows.Scan(&p.ID, &p.DeviceID, &p.NoteID, &rawScope, &p.Author, &p.Summary, &opsJSON, &p.Status, &p.CreatedAt, &p.AppliedAt, &p.TZOffsetMin, &p.UpdatedAt, &cnScope, &cnContent); err != nil {
			return nil, err
		}
		p.Ops = []model.ProposalOp{}
		if strings.TrimSpace(opsJSON) != "" {
			_ = json.Unmarshal([]byte(opsJSON), &p.Ops)
		}
		linkedScope := ""
		if p.NoteID != "" {
			linkedScope = model.InferNoteScope(cnScope, cnContent)
		}
		p.Scope = model.InferProposalScope(rawScope, p.Ops, linkedScope)
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetProposal returns a single proposal by id.
func (s *Store) GetProposal(id string) (model.PlanProposal, error) {
	var p model.PlanProposal
	var rawScope, opsJSON, cnScope, cnContent string
	err := s.db.QueryRow(`
SELECT p.id, p.device_id, p.note_id, p.scope, p.author, p.summary, p.ops_json, p.status, p.created_at, p.applied_at, p.tz_offset_min, p.updated_at,
       COALESCE(cn.scope, ''), COALESCE(cn.content, '')
FROM plan_proposals p
LEFT JOIN change_notes cn ON cn.id = p.note_id
WHERE p.id=? AND p.deleted=0`, id).Scan(
		&p.ID, &p.DeviceID, &p.NoteID, &rawScope, &p.Author, &p.Summary, &opsJSON, &p.Status, &p.CreatedAt, &p.AppliedAt, &p.TZOffsetMin, &p.UpdatedAt, &cnScope, &cnContent,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return model.PlanProposal{}, ErrNotFound
	}
	if err != nil {
		return model.PlanProposal{}, err
	}
	p.Ops = []model.ProposalOp{}
	if strings.TrimSpace(opsJSON) != "" {
		_ = json.Unmarshal([]byte(opsJSON), &p.Ops)
	}
	linkedScope := ""
	if p.NoteID != "" {
		linkedScope = model.InferNoteScope(cnScope, cnContent)
	}
	p.Scope = model.InferProposalScope(rawScope, p.Ops, linkedScope)
	return p, nil
}

// ApplyProposal atomically applies a pending proposal after explicit user approval.
func (s *Store) ApplyProposal(id string) (model.PlanProposal, error) {
	p, err := s.GetProposal(id)
	if err != nil {
		return model.PlanProposal{}, err
	}
	if p.Status == model.ProposalApplied {
		return p, nil
	}
	if p.Status != model.ProposalPending {
		return model.PlanProposal{}, fmt.Errorf("proposal is already %s", p.Status)
	}

	now := nowMs()
	tz := model.TZOffsetMin(time.Now())

	tx, err := s.db.Begin()
	if err != nil {
		return model.PlanProposal{}, err
	}
	defer tx.Rollback()

	for idx, op := range p.Ops {
		switch op.Op {
		case model.OpUpsertBlock:
			bid := strings.TrimSpace(op.BlockID)
			if bid == "" {
				bid = model.NewID()
			}
			slot := op.Slot
			if !model.ValidSlot(slot) {
				slot = model.SlotMorning
			}
			st := op.Status
			if !model.ValidBlockStatus(st) {
				st = model.BlockTodo
			}
			date := strings.TrimSpace(op.Date)
			if date == "" {
				date = model.PhysiologicalDate(time.Now())
			}
			title := strings.TrimSpace(op.Title)
			if title == "" {
				continue
			}
			b := model.DailyBlock{
				ID:          bid,
				DeviceID:    s.SelfID,
				Date:        date,
				Slot:        slot,
				Title:       title,
				TargetMin:   op.TargetMin,
				TaskID:      strings.TrimSpace(op.TaskID),
				Status:      st,
				Source:      p.Author,
				Note:        strings.TrimSpace(op.Note),
				SortOrder:   idx,
				TZOffsetMin: tz,
				UpdatedAt:   now,
			}
			if b.Status == model.BlockDone {
				b.CompletedAt = now
			}
			if err := upsertDailyBlockTx(tx, s.SelfID, b); err != nil {
				return model.PlanProposal{}, err
			}

		case model.OpMoveBlock:
			bid := strings.TrimSpace(op.BlockID)
			if bid == "" {
				continue
			}
			var curDate, curSlot, curStatus, curNote string
			if err := tx.QueryRow(`SELECT date, slot, status, note FROM daily_blocks WHERE id=? AND deleted=0`, bid).
				Scan(&curDate, &curSlot, &curStatus, &curNote); err != nil {
				continue
			}
			if strings.TrimSpace(op.Date) != "" {
				curDate = strings.TrimSpace(op.Date)
			}
			if model.ValidSlot(op.Slot) {
				curSlot = op.Slot
			}
			if model.ValidBlockStatus(op.Status) {
				curStatus = op.Status
			}
			if strings.TrimSpace(op.Note) != "" {
				curNote = strings.TrimSpace(op.Note)
			}
			if _, err := tx.Exec(`UPDATE daily_blocks SET date=?, slot=?, status=?, note=?, updated_at=? WHERE id=?`,
				curDate, curSlot, curStatus, curNote, now, bid); err != nil {
				return model.PlanProposal{}, err
			}
			if err := logChange(tx, "daily_blocks", bid, s.SelfID); err != nil {
				return model.PlanProposal{}, err
			}

		case model.OpMarkDayReported:
			date := strings.TrimSpace(op.Date)
			if date == "" {
				continue
			}
			title := strings.TrimSpace(op.Title)
			if title == "" {
				title = "已报备变动 / 休整"
			}
			// Mark existing todo blocks on that day as reported_off, and ensure a visible reported marker block exists.
			rows, err := tx.Query(`SELECT id FROM daily_blocks WHERE date=? AND deleted=0 AND status='todo'`, date)
			if err == nil {
				var ids []string
				for rows.Next() {
					var id string
					if rows.Scan(&id) == nil {
						ids = append(ids, id)
					}
				}
				rows.Close()
				for _, bid := range ids {
					_, _ = tx.Exec(`UPDATE daily_blocks SET status='reported_off', note=?, updated_at=? WHERE id=?`,
						title, now, bid)
					_ = logChange(tx, "daily_blocks", bid, s.SelfID)
				}
			}
			marker := model.DailyBlock{
				ID:          "reported-" + date,
				DeviceID:    s.SelfID,
				Date:        date,
				Slot:        model.SlotFlex,
				Title:       title,
				TargetMin:   0,
				Status:      model.BlockReportedOff,
				Source:      p.Author,
				Note:        strings.TrimSpace(op.Note),
				SortOrder:   0,
				TZOffsetMin: tz,
				UpdatedAt:   now,
			}
			if err := upsertDailyBlockTx(tx, s.SelfID, marker); err != nil {
				return model.PlanProposal{}, err
			}

		case model.OpUpsertAnchor:
			aid := strings.TrimSpace(op.AnchorID)
			if aid == "" {
				aid = model.NewID()
			}
			title := strings.TrimSpace(op.Title)
			if title == "" {
				continue
			}
			kind := op.Kind
			if kind != model.AnchorKindEvent && kind != model.AnchorKindRhythm {
				kind = model.AnchorKindEvent
			}
			wd := -1
			if op.Weekday != nil {
				wd = *op.Weekday
			}
			pinned := true
			if op.Pinned != nil {
				pinned = *op.Pinned
			}
			if _, err := tx.Exec(`
INSERT INTO anchors(id, device_id, kind, title, time_of_day, date, weekday, pinned, scores_json, tz_offset_min, updated_at, deleted)
VALUES(?,?,?,?,?,?,?,?,'[]',?,?,0)
ON CONFLICT(id) DO UPDATE SET
  kind=excluded.kind,
  title=excluded.title,
  time_of_day=excluded.time_of_day,
  date=excluded.date,
  weekday=excluded.weekday,
  pinned=excluded.pinned,
  tz_offset_min=excluded.tz_offset_min,
  updated_at=excluded.updated_at,
  deleted=0`,
				aid, s.SelfID, kind, title, strings.TrimSpace(op.TimeOfDay), strings.TrimSpace(op.Date),
				wd, b2i(pinned), tz, now,
			); err != nil {
				return model.PlanProposal{}, err
			}
			if err := logChange(tx, "anchors", aid, s.SelfID); err != nil {
				return model.PlanProposal{}, err
			}

		case model.OpDeleteBlock:
			bid := strings.TrimSpace(op.BlockID)
			if bid == "" {
				continue
			}
			if res, err := tx.Exec(`UPDATE daily_blocks SET deleted=1, updated_at=? WHERE id=? AND deleted=0`, now, bid); err == nil {
				if n, _ := res.RowsAffected(); n > 0 {
					_ = logChange(tx, "daily_blocks", bid, s.SelfID)
				}
			}

		case model.OpUpsertBlueprint:
			if op.Blueprint == nil || strings.TrimSpace(op.Blueprint.Title) == "" {
				continue
			}
			// Find or create active stage_plan
			var planID string
			if err := tx.QueryRow(`SELECT id FROM stage_plans WHERE deleted=0 AND active=1 ORDER BY updated_at DESC LIMIT 1`).Scan(&planID); err != nil {
				planID = model.NewID()
			}
			if _, err := tx.Exec(`
INSERT INTO stage_plans(id, device_id, title, guardrail, active, tz_offset_min, updated_at, deleted)
VALUES(?,?,?,?,1,?,?,0)
ON CONFLICT(id) DO UPDATE SET
  title=excluded.title,
  guardrail=excluded.guardrail,
  active=1,
  tz_offset_min=excluded.tz_offset_min,
  updated_at=excluded.updated_at,
  deleted=0`,
				planID, s.SelfID, strings.TrimSpace(op.Blueprint.Title), strings.TrimSpace(op.Blueprint.Guardrail), tz, now,
			); err != nil {
				return model.PlanProposal{}, err
			}
			if err := logChange(tx, "stage_plans", planID, s.SelfID); err != nil {
				return model.PlanProposal{}, err
			}
			// Soft-delete any other active stage_plans
			if err := tombstoneRowsTx(tx, s.SelfID, "stage_plans", `deleted=0 AND id<>?`, now, planID); err != nil {
				return model.PlanProposal{}, err
			}
			// Soft-delete all existing active plan_tasks (prevents orphaned tasks from other plans)
			if err := tombstoneRowsTx(tx, s.SelfID, "plan_tasks", `deleted=0`, now); err != nil {
				return model.PlanProposal{}, err
			}
			// Soft-delete uncompleted scheduled daily_blocks from today onward (preserve done history & unscheduled todos)
			todayStr := model.PhysiologicalDate(time.Now())
			if err := tombstoneRowsTx(tx, s.SelfID, "daily_blocks", `deleted=0 AND slot<>'todo' AND status<>'done' AND date>=?`, now, todayStr); err != nil {
				return model.PlanProposal{}, err
			}
			// Reject any other pending proposals so stale drafts don't linger
			{
				rows, err := tx.Query(`SELECT id FROM plan_proposals WHERE deleted=0 AND status=? AND id<>?`, model.ProposalPending, p.ID)
				if err != nil {
					return model.PlanProposal{}, err
				}
				var oldPropIDs []string
				for rows.Next() {
					var oid string
					if err := rows.Scan(&oid); err != nil {
						rows.Close()
						return model.PlanProposal{}, err
					}
					oldPropIDs = append(oldPropIDs, oid)
				}
				rows.Close()
				for _, oid := range oldPropIDs {
					if _, err := tx.Exec(`UPDATE plan_proposals SET status=?, updated_at=? WHERE id=?`, model.ProposalRejected, now, oid); err != nil {
						return model.PlanProposal{}, err
					}
					if err := logChange(tx, "plan_proposals", oid, s.SelfID); err != nil {
						return model.PlanProposal{}, err
					}
				}
			}
			// Reset auto_draft_* flags so the new blueprint gets fresh drafts
			if _, err := tx.Exec(`DELETE FROM settings WHERE key LIKE 'auto_draft_%'`); err != nil {
				return model.PlanProposal{}, err
			}
			if len(op.Blueprint.Tasks) > 0 {
				for idx, ts := range op.Blueprint.Tasks {
					title := strings.TrimSpace(ts.Title)
					if title == "" {
						continue
					}
					tid := model.NewID()
					code := strings.TrimSpace(ts.Code)
					if code == "" {
						code = fmt.Sprintf("T%d", idx+1)
					}
					targetMin := ts.TargetDailyMin
					if targetMin <= 0 {
						targetMin = 45
					}
					chkItems := make([]model.ChecklistItem, 0, len(ts.Checklist))
					for _, ct := range ts.Checklist {
						ct = strings.TrimSpace(ct)
						if ct != "" {
							chkItems = append(chkItems, model.ChecklistItem{ID: model.NewID(), Text: ct, Done: false})
						}
					}
					chkBytes, _ := json.Marshal(chkItems)
					if _, err := tx.Exec(`
INSERT INTO plan_tasks(
  id, plan_id, device_id, code, group_name, deadline, title, target_daily_min, match_pattern,
  status, sort_order, checklist_json, tz_offset_min, updated_at, deleted
) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,0)`,
						tid, planID, s.SelfID, code, strings.TrimSpace(ts.GroupName), strings.TrimSpace(ts.Deadline),
						title, targetMin, strings.TrimSpace(ts.MatchPattern), model.TaskStatusActive, idx,
						string(chkBytes), tz, now,
					); err != nil {
						return model.PlanProposal{}, err
					}
					if err := logChange(tx, "plan_tasks", tid, s.SelfID); err != nil {
						return model.PlanProposal{}, err
					}
				}
			}
		}
	}

	if _, err := tx.Exec(`UPDATE plan_proposals SET status=?, applied_at=?, updated_at=? WHERE id=?`,
		model.ProposalApplied, now, now, p.ID); err != nil {
		return model.PlanProposal{}, err
	}
	if err := logChange(tx, "plan_proposals", p.ID, s.SelfID); err != nil {
		return model.PlanProposal{}, err
	}
	if strings.TrimSpace(p.NoteID) != "" {
		if res, err := tx.Exec(`UPDATE change_notes SET status=?, updated_at=? WHERE id=? AND deleted=0`,
			model.ChangeApplied, now, strings.TrimSpace(p.NoteID)); err == nil {
			if n, _ := res.RowsAffected(); n > 0 {
				_ = logChange(tx, "change_notes", strings.TrimSpace(p.NoteID), s.SelfID)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return model.PlanProposal{}, err
	}
	p.Status = model.ProposalApplied
	p.AppliedAt = now
	p.UpdatedAt = now
	return p, nil
}

// RejectProposal marks a pending proposal as rejected without modifying live blocks.
func (s *Store) RejectProposal(id string) (model.PlanProposal, error) {
	p, err := s.GetProposal(id)
	if err != nil {
		return model.PlanProposal{}, err
	}
	now := nowMs()
	tx, err := s.db.Begin()
	if err != nil {
		return model.PlanProposal{}, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE plan_proposals SET status=?, updated_at=? WHERE id=?`,
		model.ProposalRejected, now, id); err != nil {
		return model.PlanProposal{}, err
	}
	if err := logChange(tx, "plan_proposals", id, s.SelfID); err != nil {
		return model.PlanProposal{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.PlanProposal{}, err
	}
	p.Status = model.ProposalRejected
	p.UpdatedAt = now
	return p, nil
}

// ClearGoalsResult reports how many rows were tombstoned by ClearAllGoals.
type ClearGoalsResult struct {
	StagePlans   int `json:"stagePlans"`
	PlanTasks    int `json:"planTasks"`
	DailyBlocks  int `json:"dailyBlocks"`
	Proposals    int `json:"proposals"`
	ChangeNotes  int `json:"changeNotes"`
	EventAnchors int `json:"eventAnchors"`
}

func tombstoneRowsCountTx(tx *trackedTx, selfID, table, whereSQL string, now int64, args ...any) (int, error) {
	rows, err := tx.Query(fmt.Sprintf(`SELECT id FROM %s WHERE %s`, table, whereSQL), args...)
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
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, id := range ids {
		if _, err := tx.Exec(fmt.Sprintf(`UPDATE %s SET deleted=1, updated_at=? WHERE id=?`, table), now, id); err != nil {
			return 0, err
		}
		if err := logChange(tx, table, id, selfID); err != nil {
			return 0, err
		}
	}
	return len(ids), nil
}

func tombstoneRowsTx(tx *trackedTx, selfID, table, whereSQL string, now int64, args ...any) error {
	_, err := tombstoneRowsCountTx(tx, selfID, table, whereSQL, now, args...)
	return err
}

// ClearAllGoals atomically tombstones all goal-related tables and logs every
// tombstone into change_log so deletions replicate cleanly without resurrection.
// Rhythm anchors (wake/reconcile) and historical activity/life records are never touched.
func (s *Store) ClearAllGoals(includeEventAnchors, includeTodos bool) (ClearGoalsResult, error) {
	var res ClearGoalsResult
	now := nowMs()
	tx, err := s.db.Begin()
	if err != nil {
		return res, err
	}
	defer tx.Rollback()

	if res.StagePlans, err = tombstoneRowsCountTx(tx, s.SelfID, "stage_plans", `deleted=0`, now); err != nil {
		return res, err
	}
	if res.PlanTasks, err = tombstoneRowsCountTx(tx, s.SelfID, "plan_tasks", `deleted=0`, now); err != nil {
		return res, err
	}
	blockWhere := `deleted=0 AND slot<>'todo'`
	if includeTodos {
		blockWhere = `deleted=0`
	}
	if res.DailyBlocks, err = tombstoneRowsCountTx(tx, s.SelfID, "daily_blocks", blockWhere, now); err != nil {
		return res, err
	}
	if res.Proposals, err = tombstoneRowsCountTx(tx, s.SelfID, "plan_proposals", `deleted=0`, now); err != nil {
		return res, err
	}
	if res.ChangeNotes, err = tombstoneRowsCountTx(tx, s.SelfID, "change_notes", `deleted=0`, now); err != nil {
		return res, err
	}
	if includeEventAnchors {
		if res.EventAnchors, err = tombstoneRowsCountTx(tx, s.SelfID, "anchors", `deleted=0 AND kind='event'`, now); err != nil {
			return res, err
		}
	}
	if _, err := tx.Exec(`DELETE FROM settings WHERE key LIKE 'auto_draft_%'`); err != nil {
		return res, err
	}
	if err := tx.Commit(); err != nil {
		return res, err
	}
	return res, nil
}

// ReclassifyOtherSpansByApp updates recent activity_spans for `app` that are still
// in category='other' to `newCat`, logging each updated span into change_log for sync.
func (s *Store) ReclassifyOtherSpansByApp(app, newCat string) (int, error) {
	return s.ReclassifySpansByAppSite(app, "", newCat, "", true)
}

// ReclassifySpansByAppSite updates recent (14d) activity_spans matching (app, site)
// to newCat (and optionally binds taskID), logging every modified span into change_log.
// When onlyOther is true, only rows currently in category='other' are updated.
func (s *Store) ReclassifySpansByAppSite(app, site, newCat, taskID string, onlyOther bool) (int, error) {
	app = strings.TrimSpace(app)
	site = strings.TrimSpace(site)
	taskID = strings.TrimSpace(taskID)
	if app == "" || !model.ValidCategory(newCat) || newCat == model.CatOther {
		return 0, nil
	}
	sinceMs := time.Now().AddDate(0, 0, -14).UnixMilli()
	now := nowMs()

	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	query := `SELECT id, category, COALESCE(task_id,'') FROM activity_spans WHERE deleted=0 AND app=? AND COALESCE(site,'')=? AND started_at >= ?`
	args := []any{app, site, sinceMs}
	if onlyOther {
		query += ` AND category='other'`
	}
	rows, err := tx.Query(query, args...)
	if err != nil {
		return 0, err
	}
	var ids []string
	for rows.Next() {
		var id, curCat, curTask string
		if rows.Scan(&id, &curCat, &curTask) == nil {
			if curCat != newCat || (taskID != "" && curTask != taskID) {
				ids = append(ids, id)
			}
		}
	}
	rows.Close()
	if len(ids) == 0 {
		return 0, nil
	}
	for _, id := range ids {
		if taskID != "" {
			if _, err := tx.Exec(`UPDATE activity_spans SET category=?, task_id=?, updated_at=? WHERE id=?`, newCat, taskID, now, id); err != nil {
				return 0, err
			}
		} else {
			if _, err := tx.Exec(`UPDATE activity_spans SET category=?, updated_at=? WHERE id=?`, newCat, now, id); err != nil {
				return 0, err
			}
		}
		if err := logChange(tx, "activity_spans", id, s.SelfID); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(ids), nil
}
