// Package store persists Hourglass data in SQLite (pure Go, WAL, single writer).
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite"

	"github.com/akslcw/hourglass/internal/model"
)

// ErrNotFound is returned when a row does not exist (or is tombstoned).
var ErrNotFound = errors.New("not found")

// trackedTx wraps *sql.Tx so Store's revision counter increments atomically
// right after Commit succeeds.
type trackedTx struct {
	*sql.Tx
	rev *atomic.Uint64
}

func (t *trackedTx) Commit() error {
	if err := t.Tx.Commit(); err != nil {
		return err
	}
	t.rev.Add(1)
	return nil
}

// rwDB routes read queries (Query/QueryRow) to a concurrent read-only WAL pool
// and serializes writes (Exec/Begin) through a single writer connection, preventing
// UI read requests from ever blocking behind background sync writes.
type rwDB struct {
	wdb *sql.DB
	rdb *sql.DB
	rev *atomic.Uint64
}

func (d *rwDB) Query(query string, args ...any) (*sql.Rows, error) {
	return d.rdb.Query(query, args...)
}

func (d *rwDB) QueryRow(query string, args ...any) *sql.Row {
	return d.rdb.QueryRow(query, args...)
}

func (d *rwDB) Exec(query string, args ...any) (sql.Result, error) {
	res, err := d.wdb.Exec(query, args...)
	if err == nil {
		d.rev.Add(1)
	}
	return res, err
}

func (d *rwDB) Begin() (*trackedTx, error) {
	tx, err := d.wdb.Begin()
	if err != nil {
		return nil, err
	}
	return &trackedTx{Tx: tx, rev: d.rev}, nil
}

func (d *rwDB) Close() error {
	errR := d.rdb.Close()
	errW := d.wdb.Close()
	if errW != nil {
		return errW
	}
	return errR
}

// Store wraps the SQLite database.
type Store struct {
	db         *rwDB
	dir        string
	rev        atomic.Uint64
	stopMaint  chan struct{}
	maintClosed atomic.Bool
	// SelfID is the id of this device (set by EnsureSelfDevice).
	SelfID string
}

// Revision returns a monotonically increasing data revision counter bumped after every write.
func (s *Store) Revision() uint64 {
	return s.rev.Load()
}

var migrations = []string{
	// v1
	`
CREATE TABLE devices (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL DEFAULT '',
  platform TEXT NOT NULL DEFAULT '',
  token_hash TEXT NOT NULL DEFAULT '',
  is_self INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL DEFAULT 0,
  last_seen_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX devices_token ON devices(token_hash);

CREATE TABLE activity_spans (
  id TEXT PRIMARY KEY,
  device_id TEXT NOT NULL DEFAULT '',
  started_at INTEGER NOT NULL,
  ended_at INTEGER NOT NULL,
  app TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL DEFAULT '',
  category TEXT NOT NULL DEFAULT '',
  label TEXT NOT NULL DEFAULT '',
  project TEXT NOT NULL DEFAULT '',
  site TEXT NOT NULL DEFAULT '',
  platform TEXT NOT NULL DEFAULT '',
  open INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL,
  deleted INTEGER NOT NULL DEFAULT 0,
  tz_offset_min INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX activity_spans_time ON activity_spans(started_at, ended_at);

CREATE TABLE life_entries (
  id TEXT PRIMARY KEY,
  device_id TEXT NOT NULL DEFAULT '',
  started_at INTEGER NOT NULL,
  ended_at INTEGER NOT NULL,
  category TEXT NOT NULL DEFAULT 'other',
  title TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT '',
  source TEXT NOT NULL DEFAULT 'manual',
  updated_at INTEGER NOT NULL,
  deleted INTEGER NOT NULL DEFAULT 0,
  tz_offset_min INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX life_entries_time ON life_entries(started_at, ended_at);

CREATE TABLE rules (
  id TEXT PRIMARY KEY,
  device_id TEXT NOT NULL DEFAULT '',
  rule_type TEXT NOT NULL,
  match_field TEXT NOT NULL DEFAULT 'any',
  pattern TEXT NOT NULL,
  category TEXT NOT NULL DEFAULT '',
  label TEXT NOT NULL DEFAULT '',
  updated_at INTEGER NOT NULL,
  deleted INTEGER NOT NULL DEFAULT 0,
  tz_offset_min INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE assistant_notes (
  id TEXT PRIMARY KEY,
  device_id TEXT NOT NULL DEFAULT '',
  date TEXT NOT NULL DEFAULT '',
  kind TEXT NOT NULL DEFAULT 'review',
  content TEXT NOT NULL DEFAULT '',
  model TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL,
  deleted INTEGER NOT NULL DEFAULT 0,
  tz_offset_min INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX assistant_notes_date ON assistant_notes(date, kind);

CREATE TABLE settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

CREATE TABLE change_log (
  seq INTEGER PRIMARY KEY AUTOINCREMENT,
  tbl TEXT NOT NULL,
  row_id TEXT NOT NULL,
  origin_device TEXT NOT NULL DEFAULT '',
  at INTEGER NOT NULL
);
CREATE UNIQUE INDEX change_log_row ON change_log(tbl, row_id);
`,
	// v2: stage_plans, plan_tasks (idempotent), plus task_id columns added in ensureColumns
	`
CREATE TABLE IF NOT EXISTS stage_plans (
  id TEXT PRIMARY KEY,
  device_id TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL DEFAULT '',
  guardrail TEXT NOT NULL DEFAULT '',
  active INTEGER NOT NULL DEFAULT 1,
  tz_offset_min INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL DEFAULT 0,
  deleted INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS plan_tasks (
  id TEXT PRIMARY KEY,
  plan_id TEXT NOT NULL DEFAULT '',
  device_id TEXT NOT NULL DEFAULT '',
  code TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL DEFAULT '',
  target_daily_min INTEGER NOT NULL DEFAULT 60,
  match_pattern TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'active',
  sort_order INTEGER NOT NULL DEFAULT 0,
  tz_offset_min INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL DEFAULT 0,
  deleted INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS plan_tasks_plan ON plan_tasks(plan_id, sort_order);
`,
	// v3: anchors, daily_blocks, change_notes, plan_proposals (Hourglass v0.6 Orbit)
	`
CREATE TABLE IF NOT EXISTS anchors (
  id TEXT PRIMARY KEY,
  device_id TEXT NOT NULL DEFAULT '',
  kind TEXT NOT NULL DEFAULT 'event',
  title TEXT NOT NULL DEFAULT '',
  time_of_day TEXT NOT NULL DEFAULT '',
  date TEXT NOT NULL DEFAULT '',
  weekday INTEGER NOT NULL DEFAULT -1,
  pinned INTEGER NOT NULL DEFAULT 1,
  scores_json TEXT NOT NULL DEFAULT '[]',
  tz_offset_min INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL DEFAULT 0,
  deleted INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS daily_blocks (
  id TEXT PRIMARY KEY,
  device_id TEXT NOT NULL DEFAULT '',
  date TEXT NOT NULL DEFAULT '',
  slot TEXT NOT NULL DEFAULT 'morning',
  title TEXT NOT NULL DEFAULT '',
  target_min INTEGER NOT NULL DEFAULT 30,
  task_id TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'todo',
  source TEXT NOT NULL DEFAULT 'auto',
  note TEXT NOT NULL DEFAULT '',
  sort_order INTEGER NOT NULL DEFAULT 0,
  completed_at INTEGER NOT NULL DEFAULT 0,
  tz_offset_min INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL DEFAULT 0,
  deleted INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS daily_blocks_date ON daily_blocks(date, sort_order);

CREATE TABLE IF NOT EXISTS change_notes (
  id TEXT PRIMARY KEY,
  device_id TEXT NOT NULL DEFAULT '',
  content TEXT NOT NULL DEFAULT '',
  affected_dates_json TEXT NOT NULL DEFAULT '[]',
  status TEXT NOT NULL DEFAULT 'open',
  created_at INTEGER NOT NULL DEFAULT 0,
  tz_offset_min INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL DEFAULT 0,
  deleted INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS change_notes_status ON change_notes(status, created_at);

CREATE TABLE IF NOT EXISTS plan_proposals (
  id TEXT PRIMARY KEY,
  device_id TEXT NOT NULL DEFAULT '',
  note_id TEXT NOT NULL DEFAULT '',
  author TEXT NOT NULL DEFAULT 'builtin',
  summary TEXT NOT NULL DEFAULT '',
  ops_json TEXT NOT NULL DEFAULT '[]',
  status TEXT NOT NULL DEFAULT 'pending',
  created_at INTEGER NOT NULL DEFAULT 0,
  applied_at INTEGER NOT NULL DEFAULT 0,
  tz_offset_min INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL DEFAULT 0,
  deleted INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS plan_proposals_status ON plan_proposals(status, created_at);
`,
}

// DefaultDataDir returns $XDG_DATA_HOME/hourglass or ~/.local/share/hourglass.
func DefaultDataDir() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "hourglass")
	}
	if runtime.GOOS == "windows" {
		// Portable mode: if a "portable" marker file sits beside hourglass.exe,
		// store data alongside the binary in ./data.
		if exe, err := os.Executable(); err == nil && exe != "" {
			dir := filepath.Dir(exe)
			if _, err := os.Stat(filepath.Join(dir, "portable")); err == nil {
				return filepath.Join(dir, "data")
			}
		}
		if cfg, err := os.UserConfigDir(); err == nil && cfg != "" {
			return filepath.Join(cfg, "Hourglass")
		}
	}
	if h, err := os.UserHomeDir(); err == nil {
		return filepath.Join(h, ".local", "share", "hourglass")
	}
	return "hourglass-data"
}

// Open opens (creating if needed) the database in dir and runs migrations.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return OpenFile(filepath.Join(dir, "hourglass.db"))
}

// OpenFile opens the database at an explicit path with a split 1-writer + N-reader WAL pool.
func OpenFile(path string) (*Store, error) {
	wq := url.Values{}
	wq.Add("_txlock", "immediate")
	wq.Add("_pragma", "journal_mode(WAL)")
	wq.Add("_pragma", "busy_timeout(5000)")
	wq.Add("_pragma", "synchronous(NORMAL)")
	wq.Add("_pragma", "foreign_keys(1)")
	wq.Add("_pragma", "cache_size(-3000)")
	wq.Add("_pragma", "temp_store(MEMORY)")
	wq.Add("_pragma", "wal_autocheckpoint(400)")
	wdb, err := sql.Open("sqlite", "file:"+path+"?"+wq.Encode())
	if err != nil {
		return nil, err
	}
	wdb.SetMaxOpenConns(1)
	wdb.SetMaxIdleConns(1)
	wdb.SetConnMaxIdleTime(0)

	s := &Store{
		dir:       filepath.Dir(path),
		stopMaint: make(chan struct{}),
	}
	s.rev.Store(1)
	// Temporarily wire rdb = wdb while running schema migrations on startup.
	s.db = &rwDB{wdb: wdb, rdb: wdb, rev: &s.rev}
	if err := s.migrate(); err != nil {
		wdb.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}

	rq := url.Values{}
	rq.Add("_pragma", "busy_timeout(5000)")
	rq.Add("_pragma", "query_only(1)")
	rq.Add("_pragma", "cache_size(-3000)")
	rq.Add("_pragma", "temp_store(MEMORY)")
	rdb, err := sql.Open("sqlite", "file:"+path+"?"+rq.Encode())
	if err != nil {
		wdb.Close()
		return nil, err
	}
	rdb.SetMaxOpenConns(4)
	rdb.SetMaxIdleConns(2)
	rdb.SetConnMaxIdleTime(2 * time.Minute)
	s.db = &rwDB{wdb: wdb, rdb: rdb, rev: &s.rev}

	// Truncate bloated WAL & prune stale tombstones/change_log on startup, then every 30m.
	s.Compact()
	go s.maintenanceLoop()
	return s, nil
}

func (s *Store) maintenanceLoop() {
	ticker := time.NewTicker(30 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopMaint:
			return
		case <-ticker.C:
			s.Compact()
		}
	}
}

// Compact trims old change_log entries (>30 days), runs PRAGMA optimize, and checkpoints WAL.
func (s *Store) Compact() {
	if s == nil || s.db == nil {
		return
	}
	cutoff := nowMs() - 30*24*60*60*1000
	_, _ = s.db.wdb.Exec(`DELETE FROM change_log WHERE at > 0 AND at < ?`, cutoff)
	_, _ = s.db.wdb.Exec(`PRAGMA optimize`)
	_, _ = s.db.wdb.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
}

// DataDir returns the directory containing the SQLite database.
func (s *Store) DataDir() string { return s.dir }

// Close stops background maintenance, checkpoints WAL, and closes both reader and writer pools.
func (s *Store) Close() error {
	if s.maintClosed.CompareAndSwap(false, true) && s.stopMaint != nil {
		close(s.stopMaint)
	}
	_, _ = s.db.wdb.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	return s.db.Close()
}

// DB exposes the underlying writer handle (tests).
func (s *Store) DB() *sql.DB { return s.db.wdb }

func (s *Store) migrate() error {
	var v int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		return err
	}
	for i := v; i < len(migrations); i++ {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[i]); err != nil {
			tx.Rollback()
			return err
		}
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, i+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	// Idempotent schema guard for existing DBs and partial upgrades.
	if _, err := s.db.Exec(migrations[1]); err != nil {
		return err
	}
	if _, err := s.db.Exec(migrations[2]); err != nil {
		return err
	}
	if err := s.ensureColumn("activity_spans", "task_id", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := s.ensureColumn("life_entries", "task_id", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := s.ensureColumn("plan_tasks", "group_name", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := s.ensureColumn("plan_tasks", "deadline", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := s.ensureColumn("plan_tasks", "checklist_json", "TEXT NOT NULL DEFAULT '[]'"); err != nil {
		return err
	}
	if err := s.ensureColumn("change_notes", "scope", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := s.ensureColumn("plan_proposals", "scope", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	return nil
}

func (s *Store) ensureColumn(table, column, colDef string) error {
	rows, err := s.db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return err
	}
	found := false
	for rows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		if name == column {
			found = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if found {
		return nil
	}
	_, err = s.db.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, colDef))
	return err
}

func nowMs() int64 { return time.Now().UnixMilli() }

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// logChange records that a syncable row changed, keeping one entry per row
// with a strictly increasing seq allocated by AUTOINCREMENT.
func logChange(ex execer, tbl, id, origin string) error {
	if _, err := ex.ExecContext(context.Background(),
		`DELETE FROM change_log WHERE tbl=? AND row_id=?`, tbl, id); err != nil {
		return err
	}
	_, err := ex.ExecContext(context.Background(),
		`INSERT INTO change_log(tbl,row_id,origin_device,at) VALUES(?,?,?,?)`,
		tbl, id, origin, nowMs())
	return err
}

// ---- settings ----

// GetSetting returns a setting value, or "" and false.
func (s *Store) GetSetting(key string) (string, bool) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	if err != nil {
		return "", false
	}
	return v, true
}

// SetSetting stores a setting value.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// DeleteSetting removes a setting.
func (s *Store) DeleteSetting(key string) error {
	_, err := s.db.Exec(`DELETE FROM settings WHERE key=?`, key)
	return err
}

// ---- devices ----

// EnsureSelfDevice returns this device's record, creating it on first run.
func (s *Store) EnsureSelfDevice(name, platform string) (model.Device, error) {
	var d model.Device
	err := s.db.QueryRow(`SELECT id,name,platform FROM devices WHERE is_self=1 LIMIT 1`).Scan(&d.ID, &d.Name, &d.Platform)
	if err == nil {
		if d.Platform != platform {
			d.Platform = platform
			_, _ = s.db.Exec(`UPDATE devices SET platform=? WHERE id=?`, platform, d.ID)
		}
		s.SelfID = d.ID
		return d, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return d, err
	}
	d = model.Device{ID: model.NewID(), Name: name, Platform: platform}
	_, err = s.db.Exec(`INSERT INTO devices(id,name,platform,is_self,created_at) VALUES(?,?,?,1,?)`, d.ID, d.Name, d.Platform, nowMs())
	if err != nil {
		return d, err
	}
	s.SelfID = d.ID
	return d, nil
}

// SetDeviceName renames a device.
func (s *Store) SetDeviceName(id, name string) error {
	_, err := s.db.Exec(`UPDATE devices SET name=? WHERE id=?`, name, id)
	return err
}

// SelfDevice returns the current self device record.
func (s *Store) SelfDevice() (model.Device, error) {
	var d model.Device
	err := s.db.QueryRow(`SELECT id,name,platform FROM devices WHERE is_self=1 LIMIT 1`).Scan(&d.ID, &d.Name, &d.Platform)
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	return d, err
}

// AddDevice registers a sync peer with a hashed token.
func (s *Store) AddDevice(name, platform, tokenHash string) (model.Device, error) {
	d := model.Device{ID: model.NewID(), Name: name, Platform: platform}
	_, err := s.db.Exec(`INSERT INTO devices(id,name,platform,token_hash,created_at) VALUES(?,?,?,?,?)`, d.ID, name, platform, tokenHash, nowMs())
	return d, err
}

// UpsertPairedDevice registers or refreshes a sync peer using its stable client device ID,
// preventing duplicate device rows when the same device logs in again with the same account password.
func (s *Store) UpsertPairedDevice(id, name, platform, tokenHash string) (model.Device, error) {
	id = strings.TrimSpace(id)
	if id == "" || id == s.SelfID {
		id = model.NewID()
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Device"
	}
	platform = strings.TrimSpace(platform)
	if platform == "" {
		platform = "android"
	}
	now := nowMs()
	_, err := s.db.Exec(`
INSERT INTO devices(id, name, platform, is_self, token_hash, created_at, last_seen_at)
VALUES(?, ?, ?, 0, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  name = excluded.name,
  platform = excluded.platform,
  token_hash = excluded.token_hash,
  last_seen_at = excluded.last_seen_at
WHERE devices.is_self = 0`,
		id, name, platform, tokenHash, now, now,
	)
	return model.Device{ID: id, Name: name, Platform: platform}, err
}

// DeviceByTokenHash looks up a sync peer by its token hash.
func (s *Store) DeviceByTokenHash(hash string) (model.Device, error) {
	var d model.Device
	if hash == "" {
		return d, ErrNotFound
	}
	err := s.db.QueryRow(`SELECT id,name,platform FROM devices WHERE token_hash=? AND is_self=0`, hash).Scan(&d.ID, &d.Name, &d.Platform)
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	if err == nil {
		_, _ = s.db.Exec(`UPDATE devices SET last_seen_at=? WHERE id=?`, nowMs(), d.ID)
	}
	return d, err
}

// DeviceInfo is the full device record returned by ListDevices (never includes token_hash).
type DeviceInfo struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Platform   string `json:"platform"`
	IsSelf     bool   `json:"isSelf"`
	CreatedAt  int64  `json:"createdAt"`
	LastSeenAt *int64 `json:"lastSeenAt"`
}

// ListDevices returns self and paired peer devices (excluding passive synced-only metadata rows)
// ordered with self first.
func (s *Store) ListDevices() ([]DeviceInfo, error) {
	rows, err := s.db.Query(`SELECT id,name,platform,is_self,created_at,last_seen_at FROM devices WHERE is_self=1 OR (token_hash IS NOT NULL AND token_hash != '') ORDER BY is_self DESC, created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]DeviceInfo, 0, 4)
	for rows.Next() {
		var d DeviceInfo
		var selfI int
		var lastSeen sql.NullInt64
		if err := rows.Scan(&d.ID, &d.Name, &d.Platform, &selfI, &d.CreatedAt, &lastSeen); err != nil {
			return nil, err
		}
		d.IsSelf = selfI == 1
		if lastSeen.Valid {
			v := lastSeen.Int64
			d.LastSeenAt = &v
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// DeleteDevice revokes and removes a paired peer device (refuses to delete self).
func (s *Store) DeleteDevice(id string) error {
	res, err := s.db.Exec(`DELETE FROM devices WHERE id=? AND is_self=0`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// DevicePlatforms maps device id → platform for all known devices.
func (s *Store) DevicePlatforms() map[string]string {
	m := map[string]string{}
	rows, err := s.db.Query(`SELECT id,platform FROM devices`)
	if err != nil {
		return m
	}
	defer rows.Close()
	for rows.Next() {
		var id, p string
		if rows.Scan(&id, &p) == nil {
			m[id] = p
		}
	}
	return m
}

// DeviceNames maps device id → display name for all known devices.
func (s *Store) DeviceNames() map[string]string {
	m := map[string]string{}
	rows, err := s.db.Query(`SELECT id,name FROM devices`)
	if err != nil {
		return m
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		if rows.Scan(&id, &name) == nil {
			m[id] = name
		}
	}
	return m
}

// ListDeviceMetas returns safe public metadata (id, name, platform) for all known devices.
func (s *Store) ListDeviceMetas() []model.Device {
	rows, err := s.db.Query(`SELECT id,name,platform FROM devices ORDER BY is_self DESC, created_at ASC`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []model.Device
	for rows.Next() {
		var d model.Device
		if rows.Scan(&d.ID, &d.Name, &d.Platform) == nil && d.ID != "" {
			out = append(out, d)
		}
	}
	return out
}

// UpsertDeviceMeta records or updates a remote device's display name and platform
// without touching is_self or token_hash, so synced spans always resolve to human-readable names.
func (s *Store) UpsertDeviceMeta(id, name, platform string) error {
	id = strings.TrimSpace(id)
	name = strings.TrimSpace(name)
	platform = strings.TrimSpace(platform)
	if id == "" || id == s.SelfID {
		return nil
	}
	if name == "" && platform == "" {
		return nil
	}
	_, err := s.db.Exec(`
INSERT INTO devices(id, name, platform, is_self, created_at)
VALUES(?, ?, ?, 0, ?)
ON CONFLICT(id) DO UPDATE SET
  name = CASE WHEN excluded.name != '' THEN excluded.name ELSE devices.name END,
  platform = CASE WHEN excluded.platform != '' THEN excluded.platform ELSE devices.platform END
WHERE devices.is_self = 0`,
		id, name, platform, nowMs(),
	)
	return err
}
