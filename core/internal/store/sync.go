package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/akslcw/hourglass/internal/model"
)

// SyncChange represents one table row in the sync protocol.
type SyncChange struct {
	Table string         `json:"table"`
	Row   map[string]any `json:"row"`
}

var syncTableCols = map[string][]string{
	"activity_spans": {
		"id", "device_id", "started_at", "ended_at", "app", "title",
		"category", "label", "project", "site", "platform", "task_id", "open",
		"updated_at", "deleted", "tz_offset_min",
	},
	"life_entries": {
		"id", "device_id", "started_at", "ended_at", "category", "title",
		"note", "source", "task_id", "updated_at", "deleted", "tz_offset_min",
	},
	"rules": {
		"id", "device_id", "rule_type", "match_field", "pattern",
		"category", "label", "updated_at", "deleted", "tz_offset_min",
	},
	"assistant_notes": {
		"id", "device_id", "date", "kind", "content", "model",
		"created_at", "updated_at", "deleted", "tz_offset_min",
	},
	"stage_plans": {
		"id", "device_id", "title", "guardrail", "active",
		"tz_offset_min", "updated_at", "deleted",
	},
	"plan_tasks": {
		"id", "plan_id", "device_id", "code", "group_name", "deadline",
		"title", "target_daily_min", "match_pattern", "status", "sort_order",
		"checklist_json", "tz_offset_min", "updated_at", "deleted",
	},
	"anchors": {
		"id", "device_id", "kind", "title", "time_of_day", "date",
		"weekday", "pinned", "scores_json", "tz_offset_min", "updated_at", "deleted",
	},
	"daily_blocks": {
		"id", "device_id", "date", "slot", "title", "target_min",
		"task_id", "status", "source", "note", "sort_order", "completed_at",
		"tz_offset_min", "updated_at", "deleted",
	},
	"change_notes": {
		"id", "device_id", "scope", "content", "affected_dates_json", "status",
		"created_at", "tz_offset_min", "updated_at", "deleted",
	},
	"plan_proposals": {
		"id", "device_id", "note_id", "scope", "author", "summary", "ops_json",
		"status", "created_at", "applied_at", "tz_offset_min", "updated_at", "deleted",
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
  project, site, platform, task_id, open, updated_at, deleted, tz_offset_min
) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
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
  task_id=excluded.task_id,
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
			asString(ch.Row["task_id"]),
			asInt64(ch.Row["open"]),
			incomingUpdatedAt,
			asInt64(ch.Row["deleted"]),
			asInt64(ch.Row["tz_offset_min"]),
		)
	case "life_entries":
		_, err = tx.Exec(`
INSERT INTO life_entries(
  id, device_id, started_at, ended_at, category, title, note, source, task_id,
  updated_at, deleted, tz_offset_min
) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET
  device_id=excluded.device_id,
  started_at=excluded.started_at,
  ended_at=excluded.ended_at,
  category=excluded.category,
  title=excluded.title,
  note=excluded.note,
  source=excluded.source,
  task_id=excluded.task_id,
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
			asString(ch.Row["task_id"]),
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
	case "stage_plans":
		activeVal := int64(1)
		if v, ok := ch.Row["active"]; ok {
			activeVal = asInt64(v)
		}
		_, err = tx.Exec(`
INSERT INTO stage_plans(
  id, device_id, title, guardrail, active, tz_offset_min, updated_at, deleted
) VALUES(?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET
  device_id=excluded.device_id,
  title=excluded.title,
  guardrail=excluded.guardrail,
  active=excluded.active,
  tz_offset_min=excluded.tz_offset_min,
  updated_at=excluded.updated_at,
  deleted=excluded.deleted`,
			id,
			asString(ch.Row["device_id"]),
			asString(ch.Row["title"]),
			asString(ch.Row["guardrail"]),
			activeVal,
			asInt64(ch.Row["tz_offset_min"]),
			incomingUpdatedAt,
			asInt64(ch.Row["deleted"]),
		)
	case "plan_tasks":
		targetMin := int64(60)
		if v, ok := ch.Row["target_daily_min"]; ok {
			targetMin = asInt64(v)
		}
		statusVal := asString(ch.Row["status"])
		if statusVal == "" {
			statusVal = "active"
		}
		chkJSON := asString(ch.Row["checklist_json"])
		if chkJSON == "" {
			chkJSON = "[]"
		}
		_, err = tx.Exec(`
INSERT INTO plan_tasks(
  id, plan_id, device_id, code, group_name, deadline, title, target_daily_min, match_pattern,
  status, sort_order, checklist_json, tz_offset_min, updated_at, deleted
) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET
  plan_id=excluded.plan_id,
  device_id=excluded.device_id,
  code=excluded.code,
  group_name=excluded.group_name,
  deadline=excluded.deadline,
  title=excluded.title,
  target_daily_min=excluded.target_daily_min,
  match_pattern=excluded.match_pattern,
  status=excluded.status,
  sort_order=excluded.sort_order,
  checklist_json=excluded.checklist_json,
  tz_offset_min=excluded.tz_offset_min,
  updated_at=excluded.updated_at,
  deleted=excluded.deleted`,
			id,
			asString(ch.Row["plan_id"]),
			asString(ch.Row["device_id"]),
			asString(ch.Row["code"]),
			asString(ch.Row["group_name"]),
			asString(ch.Row["deadline"]),
			asString(ch.Row["title"]),
			targetMin,
			asString(ch.Row["match_pattern"]),
			statusVal,
			asInt64(ch.Row["sort_order"]),
			chkJSON,
			asInt64(ch.Row["tz_offset_min"]),
			incomingUpdatedAt,
			asInt64(ch.Row["deleted"]),
		)
	case "anchors":
		kind := asString(ch.Row["kind"])
		if kind == "" {
			kind = "event"
		}
		wd := int64(-1)
		if v, ok := ch.Row["weekday"]; ok {
			wd = asInt64(v)
		}
		pinned := int64(1)
		if v, ok := ch.Row["pinned"]; ok {
			pinned = asInt64(v)
		}
		scoresJSON := asString(ch.Row["scores_json"])
		if scoresJSON == "" {
			scoresJSON = "[]"
		}
		_, err = tx.Exec(`
INSERT INTO anchors(
  id, device_id, kind, title, time_of_day, date, weekday, pinned, scores_json,
  tz_offset_min, updated_at, deleted
) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET
  device_id=excluded.device_id,
  kind=excluded.kind,
  title=excluded.title,
  time_of_day=excluded.time_of_day,
  date=excluded.date,
  weekday=excluded.weekday,
  pinned=excluded.pinned,
  scores_json=excluded.scores_json,
  tz_offset_min=excluded.tz_offset_min,
  updated_at=excluded.updated_at,
  deleted=excluded.deleted`,
			id,
			asString(ch.Row["device_id"]),
			kind,
			asString(ch.Row["title"]),
			asString(ch.Row["time_of_day"]),
			asString(ch.Row["date"]),
			wd,
			pinned,
			scoresJSON,
			asInt64(ch.Row["tz_offset_min"]),
			incomingUpdatedAt,
			asInt64(ch.Row["deleted"]),
		)
	case "daily_blocks":
		slot := asString(ch.Row["slot"])
		if slot == "" {
			slot = "morning"
		}
		statusVal := asString(ch.Row["status"])
		if statusVal == "" {
			statusVal = "todo"
		}
		sourceVal := asString(ch.Row["source"])
		if sourceVal == "" {
			sourceVal = "auto"
		}
		_, err = tx.Exec(`
INSERT INTO daily_blocks(
  id, device_id, date, slot, title, target_min, task_id, status, source, note,
  sort_order, completed_at, tz_offset_min, updated_at, deleted
) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET
  device_id=excluded.device_id,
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
  deleted=excluded.deleted`,
			id,
			asString(ch.Row["device_id"]),
			asString(ch.Row["date"]),
			slot,
			asString(ch.Row["title"]),
			asInt64(ch.Row["target_min"]),
			asString(ch.Row["task_id"]),
			statusVal,
			sourceVal,
			asString(ch.Row["note"]),
			asInt64(ch.Row["sort_order"]),
			asInt64(ch.Row["completed_at"]),
			asInt64(ch.Row["tz_offset_min"]),
			incomingUpdatedAt,
			asInt64(ch.Row["deleted"]),
		)
	case "change_notes":
		datesJSON := asString(ch.Row["affected_dates_json"])
		if datesJSON == "" {
			datesJSON = "[]"
		}
		statusVal := asString(ch.Row["status"])
		if statusVal == "" {
			statusVal = "open"
		}
		contentVal := asString(ch.Row["content"])
		scopeVal := model.InferNoteScope(asString(ch.Row["scope"]), contentVal)
		_, err = tx.Exec(`
INSERT INTO change_notes(
  id, device_id, scope, content, affected_dates_json, status, created_at,
  tz_offset_min, updated_at, deleted
) VALUES(?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET
  device_id=excluded.device_id,
  scope=excluded.scope,
  content=excluded.content,
  affected_dates_json=excluded.affected_dates_json,
  status=excluded.status,
  created_at=excluded.created_at,
  tz_offset_min=excluded.tz_offset_min,
  updated_at=excluded.updated_at,
  deleted=excluded.deleted`,
			id,
			asString(ch.Row["device_id"]),
			scopeVal,
			contentVal,
			datesJSON,
			statusVal,
			asInt64(ch.Row["created_at"]),
			asInt64(ch.Row["tz_offset_min"]),
			incomingUpdatedAt,
			asInt64(ch.Row["deleted"]),
		)
	case "plan_proposals":
		opsJSON := asString(ch.Row["ops_json"])
		if opsJSON == "" {
			opsJSON = "[]"
		}
		statusVal := asString(ch.Row["status"])
		if statusVal == "" {
			statusVal = "pending"
		}
		author := asString(ch.Row["author"])
		if author == "" {
			author = "builtin"
		}
		var parsedOps []model.ProposalOp
		_ = json.Unmarshal([]byte(opsJSON), &parsedOps)
		scopeVal := model.InferProposalScope(asString(ch.Row["scope"]), parsedOps, "")
		_, err = tx.Exec(`
INSERT INTO plan_proposals(
  id, device_id, note_id, scope, author, summary, ops_json, status,
  created_at, applied_at, tz_offset_min, updated_at, deleted
) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET
  device_id=excluded.device_id,
  note_id=excluded.note_id,
  scope=excluded.scope,
  author=excluded.author,
  summary=excluded.summary,
  ops_json=excluded.ops_json,
  status=excluded.status,
  created_at=excluded.created_at,
  applied_at=excluded.applied_at,
  tz_offset_min=excluded.tz_offset_min,
  updated_at=excluded.updated_at,
  deleted=excluded.deleted`,
			id,
			asString(ch.Row["device_id"]),
			asString(ch.Row["note_id"]),
			scopeVal,
			author,
			asString(ch.Row["summary"]),
			opsJSON,
			statusVal,
			asInt64(ch.Row["created_at"]),
			asInt64(ch.Row["applied_at"]),
			asInt64(ch.Row["tz_offset_min"]),
			incomingUpdatedAt,
			asInt64(ch.Row["deleted"]),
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
