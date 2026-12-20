// Package model holds the data types shared across Hourglass packages.
package model

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"sync"
	"time"
)

// Version is the engine version reported by /api/status.
const Version = "0.1.0"

// DayRolloverHour is the local clock hour (04:00) at which a physiological day begins.
const DayRolloverHour = 4

// PhysiologicalDate returns the YYYY-MM-DD physiological date for t in local time.
// Timestamps before 04:00 local belong to the previous calendar date.
func PhysiologicalDate(t time.Time) string {
	lt := t.Local()
	if lt.Hour() < DayRolloverHour {
		lt = lt.AddDate(0, 0, -1)
	}
	return lt.Format("2006-01-02")
}

// Category keys (see docs/api.md).
const (
	CatWork     = "work"
	CatStudy    = "study"
	CatLeisure  = "leisure"
	CatSocial   = "social"
	CatTools    = "tools"
	CatSleep    = "sleep"
	CatMeal     = "meal"
	CatExercise = "exercise"
	CatCommute  = "commute"
	CatReading  = "reading"
	CatRest     = "rest"
	CatOther    = "other"
)

// CategoryNames maps category keys to their Chinese display names.
var CategoryNames = map[string]string{
	CatWork:     "工作",
	CatStudy:    "学习",
	CatLeisure:  "娱乐",
	CatSocial:   "社交",
	CatTools:    "工具",
	CatSleep:    "睡眠",
	CatMeal:     "吃饭",
	CatExercise: "运动",
	CatCommute:  "通勤/外出",
	CatReading:  "阅读",
	CatRest:     "休息",
	CatOther:    "其他",
}

// ValidCategory reports whether c is a known category key.
func ValidCategory(c string) bool {
	_, ok := CategoryNames[c]
	return ok
}

// CategoryName returns the Chinese name for a category (or the key itself).
func CategoryName(c string) string {
	if n, ok := CategoryNames[c]; ok {
		return n
	}
	return c
}

// Rule types and match fields.
const (
	RulePrivacySkip    = "privacy_skip"
	RulePrivacyAppOnly = "privacy_app_only"
	RuleCategory       = "category"

	MatchApp   = "app"
	MatchTitle = "title"
	MatchAny   = "any"
)

// Rule is a user or builtin rule.
type Rule struct {
	ID         string `json:"id"`
	RuleType   string `json:"ruleType"`
	MatchField string `json:"matchField"`
	Pattern    string `json:"pattern"`
	Category   string `json:"category"`
	Label      string `json:"label"`
	// Sync bookkeeping (not part of the API shape).
	DeviceID    string `json:"-"`
	UpdatedAt   int64  `json:"-"`
	Deleted     bool   `json:"-"`
	TZOffsetMin int    `json:"-"`
}

// Span is a stretch of time spent in one window (app+title).
type Span struct {
	ID          string
	DeviceID    string
	StartedAt   int64
	EndedAt     int64
	App         string
	Title       string
	Category    string
	Label       string
	Project     string
	Site        string
	Platform    string
	TaskID      string
	Open        bool
	UpdatedAt   int64
	Deleted     bool
	TZOffsetMin int
}

// Life entry sources.
const (
	SourceManual    = "manual"
	SourceAssistant = "assistant"
	SourceInferred  = "inferred"
)

// LifeEntry is a manual/backfilled block of life time.
type LifeEntry struct {
	ID          string `json:"id"`
	StartedAt   int64  `json:"startedAt"`
	EndedAt     int64  `json:"endedAt"`
	Category    string `json:"category"`
	Title       string `json:"title"`
	Note        string `json:"note"`
	Source      string `json:"source"`
	TaskID      string `json:"taskId"`
	DeviceID    string `json:"-"`
	UpdatedAt   int64  `json:"-"`
	Deleted     bool   `json:"-"`
	TZOffsetMin int    `json:"-"`
}

// Plan task statuses.
const (
	TaskStatusActive = "active"
	TaskStatusDone   = "done"
)

// ValidTaskStatus reports whether st is a valid plan task status.
func ValidTaskStatus(st string) bool {
	return st == TaskStatusActive || st == TaskStatusDone
}

// StagePlan represents a user's current stage focus and guardrail.
type StagePlan struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Guardrail   string `json:"guardrail"`
	Active      bool   `json:"-"`
	DeviceID    string `json:"-"`
	TZOffsetMin int    `json:"-"`
	UpdatedAt   int64  `json:"-"`
	Deleted     bool   `json:"-"`
}

// ChecklistItem is a lightweight Keep-style daily todo item attached to a PlanTask.
type ChecklistItem struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// PlanTask is an executable subtask under a StagePlan.
type PlanTask struct {
	ID             string          `json:"id"`
	PlanID         string          `json:"planId"`
	Code           string          `json:"code"`
	GroupName      string          `json:"groupName"`
	Deadline       string          `json:"deadline"`
	Title          string          `json:"title"`
	TargetDailyMin int             `json:"targetDailyMin"`
	MatchPattern   string          `json:"matchPattern"`
	Status         string          `json:"status"`
	SortOrder      int             `json:"sortOrder"`
	Checklist      []ChecklistItem `json:"checklist"`
	DeviceID       string          `json:"-"`
	TZOffsetMin    int             `json:"-"`
	UpdatedAt      int64           `json:"-"`
	Deleted        bool            `json:"-"`
}

// AssistantNote stores generated assistant content (e.g. daily reviews).
type AssistantNote struct {
	ID          string
	DeviceID    string
	Date        string
	Kind        string
	Content     string
	Model       string
	CreatedAt   int64
	UpdatedAt   int64
	Deleted     bool
	TZOffsetMin int
}

// Device is a known device (self or a sync peer).
type Device struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
}

// Ms converts a time to UTC epoch milliseconds.
func Ms(t time.Time) int64 { return t.UnixMilli() }

// FromMs converts epoch milliseconds to a local time.
func FromMs(ms int64) time.Time { return time.UnixMilli(ms).In(time.Local) }

// TZOffsetMin returns the local UTC offset in minutes at time t.
func TZOffsetMin(t time.Time) int {
	_, off := t.In(time.Local).Zone()
	return off / 60
}

var (
	uuidMu   sync.Mutex
	uuidLast int64
	uuidSeq  uint16
)

// NewID returns a new UUIDv7 string (time-ordered, RFC 9562).
func NewID() string {
	uuidMu.Lock()
	ms := time.Now().UnixMilli()
	if ms <= uuidLast {
		uuidSeq++
		if uuidSeq > 0x0fff {
			uuidLast++
			uuidSeq = 0
		}
		ms = uuidLast
	} else {
		uuidLast = ms
		var b [2]byte
		_, _ = rand.Read(b[:])
		uuidSeq = binary.BigEndian.Uint16(b[:]) & 0x03ff
	}
	seq := uuidSeq
	uuidMu.Unlock()

	var u [16]byte
	u[0] = byte(ms >> 40)
	u[1] = byte(ms >> 32)
	u[2] = byte(ms >> 24)
	u[3] = byte(ms >> 16)
	u[4] = byte(ms >> 8)
	u[5] = byte(ms)
	u[6] = 0x70 | byte(seq>>8&0x0f)
	u[7] = byte(seq)
	_, _ = rand.Read(u[8:])
	u[8] = u[8]&0x3f | 0x80
	var s [36]byte
	hex.Encode(s[0:8], u[0:4])
	s[8] = '-'
	hex.Encode(s[9:13], u[4:6])
	s[13] = '-'
	hex.Encode(s[14:18], u[6:8])
	s[18] = '-'
	hex.Encode(s[19:23], u[8:10])
	s[23] = '-'
	hex.Encode(s[24:], u[10:])
	return string(s[:])
}
