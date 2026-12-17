package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// SyncChange represents one table row in the sync protocol.
type SyncChange struct {
	Table string         `json:"table"`
	Row   map[string]any `json:"row"`
}

var syncTableCols = map[string][]string{
	"activity_spans": {
		"id", "device_id", "started_at", "ended_at", "app", "title",
		"category", "label", "project", "site", "platform", "open",
		"updated_at", "deleted", "tz_offset_min",
	},
	"life_entries": {
		"id", "device_id", "started_at", "ended_at", "category", "title",
		"note", "source", "updated_at", "deleted", "tz_offset_min",
	},
	"rules": {
		"id", "device_id", "rule_type", "match_field", "pattern",
		"category", "label", "updated_at", "deleted", "tz_offset_min",
	},
	"assistant_notes": {
		"id", "device_id", "date", "kind", "content", "model",
		"created_at", "updated_at", "deleted", "tz_offset_min",
	},
}

func asString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return ""
	default:
		return fmt.Sprint(x)
	}
}

func asInt64(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case float64:
		return int64(x)
	case json.Number:
		n, _ := x.Int64()
		return n
	case bool:
		if x {
			return 1
		}
		return 0
	default:
		return 0
	}
}

// ApplySyncChange applies a single incoming change using last-writer-wins on
// updated_at. Returns accepted=true when the row was inserted or updated.
func (s *Store) ApplySyncChange(originDevice string, ch SyncChange) (bool, error) {
	cols, ok := syncTableCols[ch.Table]
	if !ok {
		return false, fmt.Errorf("unknown sync table %q", ch.Table)
	}
	id := asString(ch.Row["id"])
	if id == "" {
		return false, errors.New("sync row missing id")
	}
	incomingUpdatedAt := asInt64(ch.Row["updated_at"])

	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	var existingUpdatedAt int64
	err = tx.QueryRow("SELECT updated_at FROM "+ch.Table+" WHERE id=?", id).Scan(&existingUpdatedAt)
	if err == nil {
		if existingUpdatedAt >= incomingUpdatedAt {
			return false, nil
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}

	switch ch.Table {
	case "activity_spans":
		_, err = tx.Exec(`
INSERT INTO activity_spans(
  id, device_id, started_at, ended_at, app, title, category, label,
  project, site, platform, open, updated_at, deleted, tz_offset_min
) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET
  device_id=excluded.device_id,
  started_at=excluded.started_at,
  ended_at=excluded.ended_at,
  app=excluded.app,
  title=excluded.title,
  category=excluded.category,
  label=excluded.label,
  project=excluded.project,
  site=excluded.site,
  platform=excluded.platform,
  open=excluded.open,
  updated_at=excluded.updated_at,
  deleted=excluded.deleted,
  tz_offset_min=excluded.tz_offset_min`,
			id,
			asString(ch.Row["device_id"]),
			asInt64(ch.Row["started_at"]),
			asInt64(ch.Row["ended_at"]),
			asString(ch.Row["app"]),
			asString(ch.Row["title"]),
			asString(ch.Row["category"]),
			asString(ch.Row["label"]),
			asString(ch.Row["project"]),
			asString(ch.Row["site"]),
			asString(ch.Row["platform"]),
			asInt64(ch.Row["open"]),
			incomingUpdatedAt,
			asInt64(ch.Row["deleted"]),
			asInt64(ch.Row["tz_offset_min"]),
		)
	case "life_entries":
		_, err = tx.Exec(`
INSERT INTO life_entries(
  id, device_id, started_at, ended_at, category, title, note, source,
  updated_at, deleted, tz_offset_min
) VALUES(?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET
  device_id=excluded.device_id,
  started_at=excluded.started_at,
  ended_at=excluded.ended_at,
  category=excluded.category,
  title=excluded.title,
  note=excluded.note,
  source=excluded.source,
  updated_at=excluded.updated_at,
  deleted=excluded.deleted,
  tz_offset_min=excluded.tz_offset_min`,
			id,
			asString(ch.Row["device_id"]),
			asInt64(ch.Row["started_at"]),
			asInt64(ch.Row["ended_at"]),
			asString(ch.Row["category"]),
			asString(ch.Row["title"]),
			asString(ch.Row["note"]),
			asString(ch.Row["source"]),
			incomingUpdatedAt,
			asInt64(ch.Row["deleted"]),
			asInt64(ch.Row["tz_offset_min"]),
		)
	case "rules":
		_, err = tx.Exec(`
INSERT INTO rules(
  id, device_id, rule_type, match_field, pattern, category, label,
  updated_at, deleted, tz_offset_min
) VALUES(?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET
  device_id=excluded.device_id,
  rule_type=excluded.rule_type,
  match_field=excluded.match_field,
  pattern=excluded.pattern,
  category=excluded.category,
  label=excluded.label,
  updated_at=excluded.updated_at,
  deleted=excluded.deleted,
  tz_offset_min=excluded.tz_offset_min`,
			id,
			asString(ch.Row["device_id"]),
			asString(ch.Row["rule_type"]),
			asString(ch.Row["match_field"]),
			asString(ch.Row["pattern"]),
			asString(ch.Row["category"]),
			asString(ch.Row["label"]),
			incomingUpdatedAt,
			asInt64(ch.Row["deleted"]),
			asInt64(ch.Row["tz_offset_min"]),
		)
	case "assistant_notes":
		_, err = tx.Exec(`
INSERT INTO assistant_notes(
  id, device_id, date, kind, content, model, created_at,
  updated_at, deleted, tz_offset_min
) VALUES(?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET
  device_id=excluded.device_id,
  date=excluded.date,
  kind=excluded.kind,
  content=excluded.content,
  model=excluded.model,
  created_at=excluded.created_at,
  updated_at=excluded.updated_at,
  deleted=excluded.deleted,
  tz_offset_min=excluded.tz_offset_min`,
			id,
			asString(ch.Row["device_id"]),
			asString(ch.Row["date"]),
			asString(ch.Row["kind"]),
			asString(ch.Row["content"]),
			asString(ch.Row["model"]),
			asInt64(ch.Row["created_at"]),
			incomingUpdatedAt,
			asInt64(ch.Row["deleted"]),
			asInt64(ch.Row["tz_offset_min"]),
		)
	default:
		_ = cols
		return false, fmt.Errorf("unsupported table %q", ch.Table)
	}
	if err != nil {
		return false, err
	}
	if err := logChange(tx, ch.Table, id, originDevice); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// PullSyncChanges returns up to limit changes after cursor `since` whose origin
// is not callerDevice.
func (s *Store) PullSyncChanges(callerDevice string, since int64, limit int) ([]SyncChange, int64, bool, error) {
	if limit <= 0 {
		limit = 500
	}
	if limit > 2000 {
		limit = 2000
	}

	type logEntry struct {
		seq   int64
		tbl   string
		rowID string
	}
	rows, err := s.db.Query(`
SELECT seq, tbl, row_id
FROM change_log
WHERE seq > ? AND origin_device != ?
ORDER BY seq ASC
LIMIT ?`, since, callerDevice, limit+1)
	if err != nil {
		return nil, since, false, err
	}
	var entries []logEntry
	for rows.Next() {
		var e logEntry
		if err := rows.Scan(&e.seq, &e.tbl, &e.rowID); err != nil {
			rows.Close()
			return nil, since, false, err
		}
		entries = append(entries, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, since, false, err
	}

	more := false
	if len(entries) > limit {
		more = true
		entries = entries[:limit]
	}

	changes := make([]SyncChange, 0, len(entries))
	cursor := since
	for _, e := range entries {
		row, err := s.readSyncRow(e.tbl, e.rowID)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				cursor = e.seq
				continue
			}
			return nil, since, false, err
		}
		changes = append(changes, SyncChange{Table: e.tbl, Row: row})
		cursor = e.seq
	}
	return changes, cursor, more, nil
}

func (s *Store) readSyncRow(tbl, id string) (map[string]any, error) {
	cols, ok := syncTableCols[tbl]
	if !ok {
		return nil, fmt.Errorf("unknown table %q", tbl)
	}
	query := "SELECT "
	for i, c := range cols {
		if i > 0 {
			query += ", "
		}
		query += c
	}
	query += " FROM " + tbl + " WHERE id=?"

	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if err := s.db.QueryRow(query, id).Scan(ptrs...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	out := make(map[string]any, len(cols))
	for i, c := range cols {
		switch v := vals[i].(type) {
		case []byte:
			out[c] = string(v)
		default:
			out[c] = v
		}
	}
	return out, nil
}
