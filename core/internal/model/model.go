// Package model holds the data types shared across Hourglass packages.
package model

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"strings"
	"sync"
	"time"
)

// Version is the engine version reported by /api/status.
const Version = "0.9.3"

// SplitMatchKeywords splits a PlanTask.MatchPattern by ASCII/Chinese delimiters
// (",", "，", ";", "；", "|") into normalized lowercase tokens of length >= 2 bytes.
func SplitMatchKeywords(pattern string) []string {
	if strings.TrimSpace(pattern) == "" {
		return nil
	}
	parts := strings.FieldsFunc(pattern, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == '；' || r == '|'
	})
	out := make([]string, 0, len(parts))
	for _, raw := range parts {
		kw := strings.ToLower(strings.TrimSpace(raw))
		if len(kw) < 2 {
			continue
		}
		out = append(out, kw)
	}
	return out
}

// MatchesKeywordPattern reports whether any non-empty field contains any keyword
// from pattern (case-insensitive substring match).
func MatchesKeywordPattern(pattern string, fields ...string) bool {
	kws := SplitMatchKeywords(pattern)
	if len(kws) == 0 {
		return false
	}
	for _, f := range fields {
		if f == "" {
			continue
		}
		fl := strings.ToLower(f)
		for _, kw := range kws {
			if strings.Contains(fl, kw) {
				return true
			}
		}
	}
	return false
}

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

// Anchor kinds.
const (
	AnchorKindEvent  = "event"
	AnchorKindRhythm = "rhythm"
)

// AnchorScore records one exam/milestone score attached to an Anchor.
type AnchorScore struct {
	Date      string `json:"date"`
	Score     string `json:"score"`
	Detail    string `json:"detail,omitempty"`
	CreatedAt int64  `json:"createdAt"`
}

// Anchor is an immovable schedule event (e.g. Sunday 09:00 mock exam)
// or a daily rhythm target (e.g. 08:00 wake-up, 23:30 reconcile).
type Anchor struct {
	ID          string        `json:"id"`
	Kind        string        `json:"kind"`
	Title       string        `json:"title"`
	TimeOfDay   string        `json:"timeOfDay"`
	Date        string        `json:"date,omitempty"`
	Weekday     int           `json:"weekday"` // -1 = none, 0 = Sunday .. 6 = Saturday
	Pinned      bool          `json:"pinned"`
	Scores      []AnchorScore `json:"scores"`
	DeviceID    string        `json:"-"`
	TZOffsetMin int           `json:"-"`
	UpdatedAt   int64         `json:"updatedAt"`
	Deleted     bool          `json:"-"`
}

// DailyBlock slots & statuses.
const (
	SlotMorning   = "morning"
	SlotAfternoon = "afternoon"
	SlotEvening   = "evening"
	SlotFlex      = "flex"
	SlotHabit     = "habit"
	SlotTodo      = "todo"

	BlockTodo        = "todo"
	BlockDone        = "done"
	BlockCarried     = "carried"
	BlockReportedOff = "reported_off"
)

// ValidSlot reports whether s is a valid daily block time slot.
func ValidSlot(s string) bool {
	switch s {
	case SlotMorning, SlotAfternoon, SlotEvening, SlotFlex, SlotHabit, SlotTodo:
		return true
	}
	return false
}

// ValidBlockStatus reports whether st is a valid daily block status.
func ValidBlockStatus(st string) bool {
	switch st {
	case BlockTodo, BlockDone, BlockCarried, BlockReportedOff:
		return true
	}
	return false
}

// DailyBlock is one elastic actionable block for a physiological date (YYYY-MM-DD).
type DailyBlock struct {
	ID          string `json:"id"`
	Date        string `json:"date"`
	Slot        string `json:"slot"`
	Title       string `json:"title"`
	TargetMin   int    `json:"targetMin"`
	TaskID      string `json:"taskId,omitempty"`
	Status      string `json:"status"`
	Source      string `json:"source"`
	Note        string `json:"note,omitempty"`
	SortOrder   int    `json:"sortOrder"`
	CompletedAt int64  `json:"completedAt,omitempty"`
	DeviceID    string `json:"-"`
	TZOffsetMin int    `json:"-"`
	UpdatedAt   int64  `json:"updatedAt"`
	Deleted     bool   `json:"-"`
}

// ChangeNote statuses and scopes.
const (
	ChangeOpen      = "open"
	ChangeProposed  = "proposed"
	ChangeApplied   = "applied"
	ChangeDismissed = "dismissed"

	ScopeToday     = "today"
	ScopeBlueprint = "blueprint"
)

// InferNoteScope resolves whether a ChangeNote belongs to the Today schedule or the Stage Blueprint.
func InferNoteScope(rawScope, content string) string {
	s := strings.ToLower(strings.TrimSpace(rawScope))
	if s == ScopeBlueprint {
		return ScopeBlueprint
	}
	if s == ScopeToday {
		return ScopeToday
	}
	c := strings.TrimSpace(content)
	if strings.HasPrefix(c, "[目标]") || strings.HasPrefix(c, "[蓝图]") || strings.HasPrefix(c, "[Muse·蓝图]") {
		return ScopeBlueprint
	}
	return ScopeToday
}

// ChangeNote is a natural-language note submitted by the user on the Change Board.
type ChangeNote struct {
	ID            string   `json:"id"`
	Scope         string   `json:"scope"` // "today" | "blueprint"
	Content       string   `json:"content"`
	AffectedDates []string `json:"affectedDates"`
	Status        string   `json:"status"`
	CreatedAt     int64    `json:"createdAt"`
	DeviceID      string   `json:"-"`
	TZOffsetMin   int      `json:"-"`
	UpdatedAt     int64    `json:"updatedAt"`
	Deleted       bool     `json:"-"`
}

// Proposal statuses and operation types.
const (
	ProposalPending  = "pending"
	ProposalApplied  = "applied"
	ProposalRejected = "rejected"

	OpUpsertBlock     = "upsert_block"
	OpMoveBlock       = "move_block"
	OpMarkDayReported = "mark_day_reported"
	OpUpsertAnchor    = "upsert_anchor"
	OpDeleteBlock     = "delete_block"
	OpUpsertBlueprint = "upsert_blueprint"
)

// BlueprintTaskSpec defines one generated module in a StagePlan blueprint proposal.
type BlueprintTaskSpec struct {
	Code           string   `json:"code"`
	GroupName      string   `json:"groupName"`
	Deadline       string   `json:"deadline,omitempty"`
	Title          string   `json:"title"`
	TargetDailyMin int      `json:"targetDailyMin"`
	MatchPattern   string   `json:"matchPattern,omitempty"`
	Checklist      []string `json:"checklist,omitempty"`
}

// BlueprintSpec replaces/updates the active StagePlan and its PlanTasks atomically on approval.
type BlueprintSpec struct {
	Title     string              `json:"title"`
	Guardrail string              `json:"guardrail"`
	Tasks     []BlueprintTaskSpec `json:"tasks"`
}

// ProposalOp is a single structured change inside a PlanProposal.
type ProposalOp struct {
	Op        string `json:"op"`
	BlockID   string `json:"blockId,omitempty"`
	AnchorID  string `json:"anchorId,omitempty"`
	Date      string `json:"date,omitempty"`
	Slot      string `json:"slot,omitempty"`
	Title     string `json:"title,omitempty"`
	TargetMin int    `json:"targetMin,omitempty"`
	TaskID    string `json:"taskId,omitempty"`
	Status    string `json:"status,omitempty"`
	Note      string `json:"note,omitempty"`
	Kind      string `json:"kind,omitempty"`
	TimeOfDay string `json:"timeOfDay,omitempty"`
	Weekday   *int           `json:"weekday,omitempty"`
	Pinned    *bool          `json:"pinned,omitempty"`
	Blueprint *BlueprintSpec `json:"blueprint,omitempty"`
}

// InferProposalScope determines whether a PlanProposal belongs to "blueprint" (Goals page) or "today" (Today page).
func InferProposalScope(rawScope string, ops []ProposalOp, linkedNoteScope string) string {
	s := strings.ToLower(strings.TrimSpace(rawScope))
	if s == ScopeBlueprint {
		return ScopeBlueprint
	}
	for _, op := range ops {
		if op.Op == OpUpsertBlueprint {
			return ScopeBlueprint
		}
	}
	if strings.ToLower(strings.TrimSpace(linkedNoteScope)) == ScopeBlueprint {
		return ScopeBlueprint
	}
	if s == ScopeToday {
		return ScopeToday
	}
	return ScopeToday
}

// PlanProposal is an AI-generated schedule/rebalance draft awaiting user confirmation.
type PlanProposal struct {
	ID          string       `json:"id"`
	NoteID      string       `json:"noteId,omitempty"`
	Scope       string       `json:"scope"`  // "today" | "blueprint"
	Author      string       `json:"author"` // "builtin" | "muse" | custom agent name
	Summary     string       `json:"summary"`
	Ops         []ProposalOp `json:"ops"`
	Status      string       `json:"status"`
	CreatedAt   int64        `json:"createdAt"`
	AppliedAt   int64        `json:"appliedAt,omitempty"`
	DeviceID    string       `json:"-"`
	TZOffsetMin int          `json:"-"`
	UpdatedAt   int64        `json:"updatedAt"`
	Deleted     bool         `json:"-"`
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
