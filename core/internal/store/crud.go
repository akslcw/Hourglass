package store

import (
	"database/sql"
	"errors"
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
  project, site, platform, open, updated_at, deleted, tz_offset_min
) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		sp.ID, sp.DeviceID, sp.StartedAt, sp.EndedAt, sp.App, sp.Title,
		sp.Category, sp.Label, sp.Project, sp.Site, sp.Platform,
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
       project, site, platform, open, updated_at, deleted, tz_offset_min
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
			&sp.Project, &sp.Site, &sp.Platform,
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
  id, device_id, started_at, ended_at, category, title, note, source,
  updated_at, deleted, tz_offset_min
) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		e.ID, e.DeviceID, e.StartedAt, e.EndedAt, e.Category, e.Title, e.Note,
		e.Source, e.UpdatedAt, 0, e.TZOffsetMin,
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
SELECT id, device_id, started_at, ended_at, category, title, note, source,
       updated_at, deleted, tz_offset_min
FROM life_entries WHERE id=? AND deleted=0`, id).Scan(
		&e.ID, &e.DeviceID, &e.StartedAt, &e.EndedAt, &e.Category,
		&e.Title, &e.Note, &e.Source, &e.UpdatedAt, &delI, &e.TZOffsetMin,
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
	e.UpdatedAt = nowMs()
	e.TZOffsetMin = model.TZOffsetMin(time.UnixMilli(e.StartedAt))

	tx, err := s.db.Begin()
	if err != nil {
		return e, err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
UPDATE life_entries
SET started_at=?, ended_at=?, category=?, title=?, note=?, updated_at=?, tz_offset_min=?
WHERE id=? AND deleted=0`,
		e.StartedAt, e.EndedAt, e.Category, e.Title, e.Note, e.UpdatedAt, e.TZOffsetMin, id,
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
SELECT id, device_id, started_at, ended_at, category, title, note, source,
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
			&e.Title, &e.Note, &e.Source, &e.UpdatedAt, &delI, &e.TZOffsetMin,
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
