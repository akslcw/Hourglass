package store

import (
	"fmt"
	"math"
	"time"

	"github.com/akslcw/hourglass/internal/model"
)

// ExportSnapshot is a portable, human-readable JSON backup of all Hourglass data.
type ExportSnapshot struct {
	Version       string           `json:"version"`
	ExportedAt    int64            `json:"exportedAt"`
	Devices       []DeviceInfo     `json:"devices"`
	StagePlan     *model.StagePlan `json:"stagePlan"`
	PlanTasks     []model.PlanTask `json:"planTasks"`
	Rules         []model.Rule     `json:"rules"`
	ActivitySpans []model.Span     `json:"activitySpans"`
	LifeEntries   []model.LifeEntry `json:"lifeEntries"`
}

// ExportSnapshot loads all user data for JSON backup export.
func (s *Store) ExportSnapshot() (ExportSnapshot, error) {
	devs, err := s.ListDevices()
	if err != nil {
		return ExportSnapshot{}, err
	}
	plan, tasks, err := s.ListActivePlanTasks()
	if err != nil {
		return ExportSnapshot{}, err
	}
	rules, err := s.ListRules()
	if err != nil {
		return ExportSnapshot{}, err
	}
	spans, err := s.SpansInRange(0, math.MaxInt64/2)
	if err != nil {
		return ExportSnapshot{}, err
	}
	life, err := s.LifeEntriesInRange(0, math.MaxInt64/2)
	if err != nil {
		return ExportSnapshot{}, err
	}
	return ExportSnapshot{
		Version:       model.Version,
		ExportedAt:    time.Now().UnixMilli(),
		Devices:       devs,
		StagePlan:     plan,
		PlanTasks:     tasks,
		Rules:         rules,
		ActivitySpans: spans,
		LifeEntries:   life,
	}, nil
}

// BackupSQLite writes a consistent, compacted copy of the SQLite database to destPath
// using SQLite's VACUUM INTO (safe while WAL writes are active).
func (s *Store) BackupSQLite(destPath string) error {
	if destPath == "" {
		return fmt.Errorf("backup destination path is empty")
	}
	_, err := s.db.Exec(`VACUUM INTO ?`, destPath)
	return err
}
