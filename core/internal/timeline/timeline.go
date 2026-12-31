// Package timeline builds the daily timeline view, stage plan progress, and multi-day trend summaries.
package timeline

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/privacy"
	"github.com/akslcw/hourglass/internal/store"
)

const (
	// DayRolloverHour is the local clock hour (04:00) when a physiological day rolls over.
	DayRolloverHour = model.DayRolloverHour

	// MergeGapMs is the maximum gap between two consecutive same-label, same-task
	// activity spans that will be merged into a single timeline segment (< 2 min).
	MergeGapMs int64 = 2 * 60 * 1000

	DefaultOfflineGapMinutes = 25
)

// PhysiologicalDate returns the YYYY-MM-DD physiological date for t in local time.
func PhysiologicalDate(t time.Time) string {
	return model.PhysiologicalDate(t)
}

// Suggestion is an optional life-entry hint attached to an offline segment.
type Suggestion struct {
	Category string `json:"category"`
	Label    string `json:"label"`
	Reason   string `json:"reason"`
}

// Segment matches one item in /api/timeline's segments array.
type Segment struct {
	ID             string      `json:"id"`
	Kind           string      `json:"kind"` // "activity" | "life" | "offline"
	StartedAt      int64       `json:"startedAt"`
	EndedAt        int64       `json:"endedAt"`
	DurationMs     int64       `json:"durationMs"`
	Category       string      `json:"category"`
	Label          string      `json:"label"`
	App            string      `json:"app"`
	Title          string      `json:"title"`
	Project        string      `json:"project"`
	Site           string      `json:"site"`
	DeviceID       string      `json:"deviceId,omitempty"`
	DeviceName     string      `json:"deviceName,omitempty"`
	DevicePlatform string      `json:"devicePlatform"`
	Fragments      int         `json:"fragments"`
	TaskID         string      `json:"taskId"`
	TaskCode       string      `json:"taskCode"`
	TaskTitle      string      `json:"taskTitle"`
	Suggestion     *Suggestion `json:"suggestion"`
	Note           string      `json:"note,omitempty"`
}

// CategoryTotal aggregates duration for one category.
type CategoryTotal struct {
	Category   string `json:"category"`
	DurationMs int64  `json:"durationMs"`
}

// TopItem aggregates duration for one (label, category) pair.
type TopItem struct {
	Label      string `json:"label"`
	Category   string `json:"category"`
	DurationMs int64  `json:"durationMs"`
}

// DeviceTotal aggregates deduplicated screen duration for one device.
type DeviceTotal struct {
	DeviceID   string `json:"deviceId"`
	DeviceName string `json:"deviceName"`
	Platform   string `json:"platform"`
	DurationMs int64  `json:"durationMs"`
}

// DayView matches GET /api/timeline?date=YYYY-MM-DD.
type DayView struct {
	Date          string          `json:"date"`
	DayStartAt    int64           `json:"dayStartAt"`
	DayEndAt      int64           `json:"dayEndAt"`
	Segments      []Segment       `json:"segments"`
	Totals        []CategoryTotal `json:"totals"`
	TopItems      []TopItem       `json:"topItems"`
	DeviceTotals  []DeviceTotal   `json:"deviceTotals"`
	AppSummaries  []AppSummary    `json:"appSummaries"`
	FirstActiveAt *int64          `json:"firstActiveAt"`
	LastActiveAt  *int64          `json:"lastActiveAt"`
	ActiveMs      int64           `json:"activeMs"`
	LifeMs        int64           `json:"lifeMs"`
	OfflineMs     int64           `json:"offlineMs"`
}

// TrendDay matches one element of GET /api/trends.
type TrendDay struct {
	Date          string          `json:"date"`
	DayStartAt    int64           `json:"dayStartAt"`
	IsToday       bool            `json:"isToday"`
	Totals        []CategoryTotal `json:"totals"`
	FirstActiveAt *int64          `json:"firstActiveAt"`
	LastActiveAt  *int64          `json:"lastActiveAt"`
	ActiveMs      int64           `json:"activeMs"`
}

// Trends matches GET /api/trends?days=N.
type Trends struct {
	Days []TrendDay `json:"days"`
}

// PlanTaskView enriches a PlanTask with today and 7-day execution metrics.
type PlanTaskView struct {
	ID             string                `json:"id"`
	PlanID         string                `json:"planId"`
	Code           string                `json:"code"`
	GroupName      string                `json:"groupName"`
	Deadline       string                `json:"deadline"`
	Title          string                `json:"title"`
	TargetDailyMin int                   `json:"targetDailyMin"`
	MatchPattern   string                `json:"matchPattern"`
	Status         string                `json:"status"`
	SortOrder      int                   `json:"sortOrder"`
	Checklist      []model.ChecklistItem `json:"checklist"`
	TodayMs        int64                 `json:"todayMs"`
	WeekMs         int64                 `json:"weekMs"`
	SegmentsToday  int                   `json:"segmentsToday"`
}

// PlanView matches GET /api/plan?date=YYYY-MM-DD.
type PlanView struct {
	Date            string           `json:"date"`
	Plan            *model.StagePlan `json:"plan"`
	Tasks           []PlanTaskView   `json:"tasks"`
	TodayPlannedMs  int64            `json:"todayPlannedMs"`
	TodayInvestedMs int64            `json:"todayInvestedMs"`
	TodayDriftMs    int64            `json:"todayDriftMs"`
}

// DayBounds parses YYYY-MM-DD in loc and returns [date 04:00:00, date+1 04:00:00)
// representing that physiological day.
func DayBounds(dateStr string, loc *time.Location) (time.Time, time.Time, error) {
	if loc == nil {
		loc = time.Local
	}
	t, err := time.ParseInLocation("2006-01-02", dateStr, loc)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("invalid date %q: %w", dateStr, err)
	}
	start := time.Date(t.Year(), t.Month(), t.Day(), DayRolloverHour, 0, 0, 0, loc)
	return start, start.AddDate(0, 0, 1), nil
}

// LoadDay loads spans, life entries, and active plan tasks from s and builds a DayView for dateStr.
func LoadDay(s *store.Store, dateStr string, now time.Time, openSpan *model.Span, offlineGapMinutes int) (DayView, error) {
	_, tasks, err := s.ListActivePlanTasks()
	if err != nil {
		return DayView{}, err
	}
	platforms := s.DevicePlatforms()
	return loadDayWithContext(s, dateStr, now, openSpan, offlineGapMinutes, tasks, platforms)
}

// UnboundDriftMs returns the total duration (ms) of non-offline leisure/social
// segments in dv that are not bound to any active PlanTask.
func UnboundDriftMs(dv DayView) int64 {
	var total int64
	for _, seg := range dv.Segments {
		if seg.Kind == "offline" || seg.TaskID != "" {
			continue
		}
		if seg.Category == model.CatLeisure || seg.Category == model.CatSocial {
			total += seg.DurationMs
		}
	}
	return total
}

func loadDayWithContext(
	s *store.Store,
	dateStr string,
	now time.Time,
	openSpan *model.Span,
	offlineGapMinutes int,
	tasks []model.PlanTask,
	platforms map[string]string,
) (DayView, error) {
	dayStart, dayEnd, err := DayBounds(dateStr, time.Local)
	if err != nil {
		return DayView{}, err
	}
	startMs := dayStart.UnixMilli()
	endMs := dayEnd.UnixMilli()
	nowMs := now.UnixMilli()

	openID := ""
	var openStart int64
	if openSpan != nil {
		openID = openSpan.ID
		openStart = openSpan.StartedAt
	}
	ck := makeDayCacheKey(s, dateStr, offlineGapMinutes, startMs, endMs, nowMs, openID, openStart)
	if cached, ok := getCachedDay(ck); ok {
		return cached, nil
	}

	spans, err := s.SpansInRange(startMs, endMs)
	if err != nil {
		return DayView{}, err
	}
	life, err := s.LifeEntriesInRange(startMs, endMs)
	if err != nil {
		return DayView{}, err
	}

	// Merge or append the live open span clamped to min(endMs, nowMs).
	if openSpan != nil {
		cappedEnd := minInt64(endMs, nowMs)
		if openSpan.StartedAt < cappedEnd && cappedEnd > startMs {
			live := *openSpan
			live.EndedAt = cappedEnd
			replaced := false
			for i := range spans {
				if spans[i].ID == live.ID {
					if live.TaskID == "" && spans[i].TaskID != "" {
						live.TaskID = spans[i].TaskID
					}
					spans[i] = live
					replaced = true
					break
				}
			}
			if !replaced {
				spans = append(spans, live)
			}
		}
	}

	// Enforce privacy_skip / privacy_app_only and custom category rules dynamically on
	// stored spans so newly added rules take effect immediately across all devices, and
	// deleting/undoing a rule restores existing spans cleanly without data loss.
	if len(spans) > 0 {
		userRules, _ := s.ListRules()
		filtered := spans[:0]
		for _, sp := range spans {
			matchTitle := strings.TrimSpace(sp.Label + " " + sp.Title)
			matchApp := sp.App
			if sp.Label != "" {
				matchApp = sp.App + " " + sp.Label
			}
			switch privacy.Evaluate(matchApp, matchTitle, userRules) {
			case privacy.ActionSkip:
				continue
			case privacy.ActionAppOnly:
				sp.Title = ""
			}
			for _, r := range userRules {
				if r.RuleType != model.RuleCategory {
					continue
				}
				if privacy.MatchRule(r, matchApp, matchTitle) {
					if model.ValidCategory(r.Category) {
						sp.Category = r.Category
					}
					if strings.TrimSpace(r.Label) != "" {
						sp.Label = strings.TrimSpace(r.Label)
					}
					break
				}
			}
			filtered = append(filtered, sp)
		}
		spans = filtered
	}

	dv := BuildDayWithTasks(dateStr, dayStart, dayEnd, nowMs, spans, life, tasks, platforms, offlineGapMinutes)
	if names := s.DeviceNames(); len(names) > 0 {
		for i := range dv.Segments {
			if dv.Segments[i].DeviceID != "" {
				if n := names[dv.Segments[i].DeviceID]; n != "" {
					dv.Segments[i].DeviceName = n
				}
			}
		}
		for i := range dv.DeviceTotals {
			if n := names[dv.DeviceTotals[i].DeviceID]; n != "" {
				dv.DeviceTotals[i].DeviceName = n
			}
		}
		for i := range dv.AppSummaries {
			for j := range dv.AppSummaries[i].Devices {
				if n := names[dv.AppSummaries[i].Devices[j].DeviceID]; n != "" {
					dv.AppSummaries[i].Devices[j].DeviceName = n
				}
			}
			for j := range dv.AppSummaries[i].Segments {
				if n := names[dv.AppSummaries[i].Segments[j].DeviceID]; n != "" {
					dv.AppSummaries[i].Segments[j].DeviceName = n
				}
			}
		}
	}
	putCachedDay(ck, dv)
	return dv, nil
}

// LoadTrends computes TrendDay entries for the last `days` physiological days ending
// on PhysiologicalDate(now) (oldest first).
func LoadTrends(s *store.Store, days int, now time.Time, openSpan *model.Span, offlineGapMinutes int) (Trends, error) {
	if days <= 0 {
		days = 7
	}
	if days > 90 {
		days = 90
	}
	todayStr := PhysiologicalDate(now)
	todayStart, _, err := DayBounds(todayStr, time.Local)
	if err != nil {
		return Trends{}, err
	}
	_, tasks, err := s.ListActivePlanTasks()
	if err != nil {
		return Trends{}, err
	}
	platforms := s.DevicePlatforms()

	out := make([]TrendDay, 0, days)
	for i := days - 1; i >= 0; i-- {
		d := todayStart.AddDate(0, 0, -i)
		dateStr := d.Format("2006-01-02")
		dv, err := loadDayWithContext(s, dateStr, now, openSpan, offlineGapMinutes, tasks, platforms)
		if err != nil {
			return Trends{}, err
		}
		out = append(out, TrendDay{
			Date:          dv.Date,
			DayStartAt:    dv.DayStartAt,
			IsToday:       dateStr == todayStr,
			Totals:        dv.Totals,
			FirstActiveAt: dv.FirstActiveAt,
			LastActiveAt:  dv.LastActiveAt,
			ActiveMs:      dv.ActiveMs,
		})
	}
	return Trends{Days: out}, nil
}

// LoadPlan computes the active StagePlan, subtask progress (todayMs, weekMs, segmentsToday),
// todayPlannedMs, todayInvestedMs, and todayDriftMs for dateStr.
func LoadPlan(s *store.Store, dateStr string, now time.Time, openSpan *model.Span, offlineGapMinutes int) (PlanView, error) {
	if strings.TrimSpace(dateStr) == "" {
		dateStr = PhysiologicalDate(now)
	}
	targetStart, _, err := DayBounds(dateStr, time.Local)
	if err != nil {
		return PlanView{}, err
	}
	plan, tasks, err := s.ListActivePlanTasks()
	if err != nil {
		return PlanView{}, err
	}
	platforms := s.DevicePlatforms()

	todayMsByTask := make(map[string]int64, len(tasks))
	weekMsByTask := make(map[string]int64, len(tasks))
	segsTodayByTask := make(map[string]int, len(tasks))
	var todayInvestedMs, todayDriftMs int64

	for i := 6; i >= 0; i-- {
		dStr := targetStart.AddDate(0, 0, -i).Format("2006-01-02")
		dv, err := loadDayWithContext(s, dStr, now, openSpan, offlineGapMinutes, tasks, platforms)
		if err != nil {
			return PlanView{}, err
		}
		for _, seg := range dv.Segments {
			if seg.Kind == "offline" {
				continue
			}
			if seg.TaskID != "" {
				weekMsByTask[seg.TaskID] += seg.DurationMs
				if i == 0 {
					todayMsByTask[seg.TaskID] += seg.DurationMs
					segsTodayByTask[seg.TaskID]++
					todayInvestedMs += seg.DurationMs
				}
			} else if i == 0 && (seg.Category == model.CatLeisure || seg.Category == model.CatSocial) {
				todayDriftMs += seg.DurationMs
			}
		}
	}

	taskViews := make([]PlanTaskView, 0, len(tasks))
	var todayPlannedMs int64
	for _, t := range tasks {
		if t.Status == model.TaskStatusActive {
			todayPlannedMs += int64(t.TargetDailyMin) * 60_000
		}
		chk := t.Checklist
		if chk == nil {
			chk = []model.ChecklistItem{}
		}
		taskViews = append(taskViews, PlanTaskView{
			ID:             t.ID,
			PlanID:         t.PlanID,
			Code:           t.Code,
			GroupName:      t.GroupName,
			Deadline:       t.Deadline,
			Title:          t.Title,
			TargetDailyMin: t.TargetDailyMin,
			MatchPattern:   t.MatchPattern,
			Status:         t.Status,
			SortOrder:      t.SortOrder,
			Checklist:      chk,
			TodayMs:        todayMsByTask[t.ID],
			WeekMs:         weekMsByTask[t.ID],
			SegmentsToday:  segsTodayByTask[t.ID],
		})
	}

	return PlanView{
		Date:            dateStr,
		Plan:            plan,
		Tasks:           taskViews,
		TodayPlannedMs:  todayPlannedMs,
		TodayInvestedMs: todayInvestedMs,
		TodayDriftMs:    todayDriftMs,
	}, nil
}

// LoadPlanTaskView returns a single PlanTask enriched with todayMs, weekMs, and segmentsToday.
func LoadPlanTaskView(s *store.Store, task model.PlanTask, now time.Time, openSpan *model.Span, offlineGapMinutes int) (PlanTaskView, error) {
	pv, err := LoadPlan(s, PhysiologicalDate(now), now, openSpan, offlineGapMinutes)
	if err != nil {
		return PlanTaskView{}, err
	}
	for _, tv := range pv.Tasks {
		if tv.ID == task.ID {
			return tv, nil
		}
	}
	return PlanTaskView{
		ID:             task.ID,
		PlanID:         task.PlanID,
		Code:           task.Code,
		Title:          task.Title,
		TargetDailyMin: task.TargetDailyMin,
		MatchPattern:   task.MatchPattern,
		Status:         task.Status,
		SortOrder:      task.SortOrder,
	}, nil
}

// BuildDay is a pure builder for DayView without plan tasks.
func BuildDay(
	dateStr string,
	dayStart, dayEnd time.Time,
	nowMs int64,
	spans []model.Span,
	life []model.LifeEntry,
	devicePlatforms map[string]string,
	offlineGapMinutes int,
) DayView {
	return BuildDayWithTasks(dateStr, dayStart, dayEnd, nowMs, spans, life, nil, devicePlatforms, offlineGapMinutes)
}

// BuildDayWithTasks is a pure builder for DayView given spans, life entries, and plan tasks.
func BuildDayWithTasks(
	dateStr string,
	dayStart, dayEnd time.Time,
	nowMs int64,
	spans []model.Span,
	life []model.LifeEntry,
	tasks []model.PlanTask,
	devicePlatforms map[string]string,
	offlineGapMinutes int,
) DayView {
	if offlineGapMinutes <= 0 {
		offlineGapMinutes = DefaultOfflineGapMinutes
	}
	startMs := dayStart.UnixMilli()
	endMs := dayEnd.UnixMilli()

	// Prepare task resolution structures.
	taskByID := make(map[string]model.PlanTask, len(tasks))
	var autoTasks []model.PlanTask
	for _, t := range tasks {
		if t.Deleted {
			continue
		}
		taskByID[t.ID] = t
		if (t.Status == "" || t.Status == model.TaskStatusActive) && strings.TrimSpace(t.MatchPattern) != "" {
			autoTasks = append(autoTasks, t)
		}
	}
	sort.SliceStable(autoTasks, func(i, j int) bool {
		if autoTasks[i].SortOrder != autoTasks[j].SortOrder {
			return autoTasks[i].SortOrder < autoTasks[j].SortOrder
		}
		if autoTasks[i].Code != autoTasks[j].Code {
			return autoTasks[i].Code < autoTasks[j].Code
		}
		return autoTasks[i].ID < autoTasks[j].ID
	})

	resolveTask := func(explicitID, app, title, project, site, label string) (string, string, string) {
		if explicitID != "" {
			if t, ok := taskByID[explicitID]; ok {
				return t.ID, t.Code, t.Title
			}
		}
		for _, t := range autoTasks {
			if model.MatchesKeywordPattern(t.MatchPattern, app, title, project, site, label) {
				return t.ID, t.Code, t.Title
			}
		}
		return "", "", ""
	}

	// 1. Clip & sort activity spans.
	type clippedSpan struct {
		sp      model.Span
		start   int64
		end     int64
		plat    string
		bestDur int64
	}
	var clipped []clippedSpan
	for _, sp := range spans {
		if sp.Deleted {
			continue
		}
		st := maxInt64(sp.StartedAt, startMs)
		en := minInt64(sp.EndedAt, endMs)
		if sp.Open && nowMs < en {
			en = nowMs
		}
		if en <= st {
			continue
		}
		plat := sp.Platform
		if plat == "" && devicePlatforms != nil {
			plat = devicePlatforms[sp.DeviceID]
		}
		clipped = append(clipped, clippedSpan{sp: sp, start: st, end: en, plat: plat, bestDur: en - st})
	}
	sort.Slice(clipped, func(i, j int) bool {
		if clipped[i].start != clipped[j].start {
			return clipped[i].start < clipped[j].start
		}
		return clipped[i].end < clipped[j].end
	})

	// 2. Merge consecutive same-label, same-task activity spans with gaps < 2 min.
	var actSegs []Segment
	var actBestDur []int64
	for _, c := range clipped {
		cat := c.sp.Category
		if cat == "" {
			cat = model.CatOther
		}
		lbl := c.sp.Label
		if lbl == "" {
			lbl = model.CategoryName(cat)
		}
		tID, tCode, tTitle := resolveTask(c.sp.TaskID, c.sp.App, c.sp.Title, c.sp.Project, c.sp.Site, lbl)

		if n := len(actSegs); n > 0 {
			prev := &actSegs[n-1]
			gap := c.start - prev.EndedAt
			if prev.DeviceID == c.sp.DeviceID && prev.Label == lbl && prev.Category == cat && prev.TaskID == tID && gap < MergeGapMs {
				if c.end > prev.EndedAt {
					prev.EndedAt = c.end
				}
				prev.DurationMs = prev.EndedAt - prev.StartedAt
				prev.Fragments++
				if c.bestDur > actBestDur[n-1] {
					actBestDur[n-1] = c.bestDur
					prev.App = c.sp.App
					prev.Title = c.sp.Title
					if c.sp.Project != "" {
						prev.Project = c.sp.Project
					}
					if c.sp.Site != "" {
						prev.Site = c.sp.Site
					}
				}
				continue
			}
		}
		actSegs = append(actSegs, Segment{
			ID:             c.sp.ID,
			Kind:           "activity",
			StartedAt:      c.start,
			EndedAt:        c.end,
			DurationMs:     c.end - c.start,
			Category:       cat,
			Label:          lbl,
			App:            c.sp.App,
			Title:          c.sp.Title,
			Project:        c.sp.Project,
			Site:           c.sp.Site,
			DeviceID:       c.sp.DeviceID,
			DevicePlatform: c.plat,
			Fragments:      1,
			TaskID:         tID,
			TaskCode:       tCode,
			TaskTitle:      tTitle,
			Suggestion:     nil,
		})
		actBestDur = append(actBestDur, c.bestDur)
	}

	// 3. Build life segments clipped to day.
	var lifeSegs []Segment
	for _, e := range life {
		if e.Deleted {
			continue
		}
		st := maxInt64(e.StartedAt, startMs)
		en := minInt64(e.EndedAt, endMs)
		if en <= st {
			continue
		}
		cat := e.Category
		if cat == "" {
			cat = model.CatOther
		}
		lbl := e.Title
		if lbl == "" {
			lbl = model.CategoryName(cat)
		}
		tID, tCode, tTitle := resolveTask(e.TaskID, "", e.Title, "", "", lbl)
		lifeSegs = append(lifeSegs, Segment{
			ID:         e.ID,
			Kind:       "life",
			StartedAt:  st,
			EndedAt:    en,
			DurationMs: en - st,
			Category:   cat,
			Label:      lbl,
			Title:      e.Title,
			Note:       e.Note,
			Fragments:  1,
			TaskID:     tID,
			TaskCode:   tCode,
			TaskTitle:  tTitle,
			Suggestion: nil,
		})
	}

	// 4. Compute offline gaps >= offlineGapMinutes up to horizon = min(dayEnd, nowMs).
	covered := make([]Segment, 0, len(actSegs)+len(lifeSegs))
	covered = append(covered, actSegs...)
	covered = append(covered, lifeSegs...)
	sort.Slice(covered, func(i, j int) bool {
		if covered[i].StartedAt != covered[j].StartedAt {
			return covered[i].StartedAt < covered[j].StartedAt
		}
		return covered[i].EndedAt < covered[j].EndedAt
	})

	horizon := minInt64(endMs, nowMs)
	gapThreshold := int64(offlineGapMinutes) * 60 * 1000
	var offlineSegs []Segment
	var offlineMs int64

	if horizon > startMs && len(covered) > 0 {
		// Start from the first recorded activity/life segment of the day so pre-wake
		// sleep hours (04:00 -> wake-up) are never misreported as daytime offline gaps.
		cursor := covered[0].StartedAt
		emitGap := func(gStart, gEnd int64, minDur int64) {
			if gEnd > horizon {
				gEnd = horizon
			}
			if gEnd-gStart < minDur {
				return
			}
			dur := gEnd - gStart
			offlineMs += dur
			offlineSegs = append(offlineSegs, Segment{
				ID:         fmt.Sprintf("offline-%d", gStart),
				Kind:       "offline",
				StartedAt:  gStart,
				EndedAt:    gEnd,
				DurationMs: dur,
				Category:   model.CatOther,
				Label:      "离开屏幕",
				Fragments:  1,
				Suggestion: suggestForGap(dayStart, gStart, gEnd),
			})
		}

		for _, seg := range covered {
			if seg.StartedAt >= horizon {
				break
			}
			if seg.StartedAt > cursor {
				emitGap(cursor, seg.StartedAt, gapThreshold)
			}
			if seg.EndedAt > cursor {
				cursor = seg.EndedAt
			}
		}
		// Require at least 30 min before flagging a trailing gap up to nowMs so normal
		// background sync intervals on phone/tablet don't create false offline cards.
		trailingMin := gapThreshold
		if trailingMin < 30*60*1000 {
			trailingMin = 30 * 60 * 1000
		}
		if horizon > cursor {
			emitGap(cursor, horizon, trailingMin)
		}
	}

	// 5. Combine & sort all segments by startedAt.
	allSegs := make([]Segment, 0, len(covered)+len(offlineSegs))
	allSegs = append(allSegs, covered...)
	allSegs = append(allSegs, offlineSegs...)
	sort.Slice(allSegs, func(i, j int) bool {
		if allSegs[i].StartedAt != allSegs[j].StartedAt {
			return allSegs[i].StartedAt < allSegs[j].StartedAt
		}
		return allSegs[i].EndedAt < allSegs[j].EndedAt
	})

	// 6. Totals (activity + non-offline life), topItems (max 8), activeMs (union across
	// devices so overlapping PC+phone sessions never double-count), deviceTotals, lifeMs,
	// and first/lastActiveAt (from non-sleep activity and non-sleep life segments).
	catTotals := map[string]int64{}
	type itemKey struct{ cat, label string }
	itemTotals := map[itemKey]int64{}
	var lifeMs int64
	var firstActive, lastActive *int64

	type interval struct{ start, end int64 }
	unionMs := func(ivs []interval) int64 {
		if len(ivs) == 0 {
			return 0
		}
		sort.Slice(ivs, func(i, j int) bool {
			if ivs[i].start != ivs[j].start {
				return ivs[i].start < ivs[j].start
			}
			return ivs[i].end < ivs[j].end
		})
		var total int64
		curStart, curEnd := ivs[0].start, ivs[0].end
		for _, iv := range ivs[1:] {
			if iv.start <= curEnd {
				if iv.end > curEnd {
					curEnd = iv.end
				}
			} else {
				total += curEnd - curStart
				curStart, curEnd = iv.start, iv.end
			}
		}
		total += curEnd - curStart
		return total
	}

	actIntervals := make([]interval, 0, len(actSegs))
	perDeviceIntervals := map[string][]interval{}
	perDevicePlatform := map[string]string{}

	for _, seg := range covered {
		catTotals[seg.Category] += seg.DurationMs
		itemTotals[itemKey{seg.Category, seg.Label}] += seg.DurationMs
		switch seg.Kind {
		case "activity":
			actIntervals = append(actIntervals, interval{seg.StartedAt, seg.EndedAt})
			devKey := seg.DeviceID
			if devKey == "" {
				devKey = "_local"
			}
			perDeviceIntervals[devKey] = append(perDeviceIntervals[devKey], interval{seg.StartedAt, seg.EndedAt})
			if perDevicePlatform[devKey] == "" {
				perDevicePlatform[devKey] = seg.DevicePlatform
			}
		case "life":
			lifeMs += seg.DurationMs
		}
		if seg.Category != model.CatSleep {
			if firstActive == nil || seg.StartedAt < *firstActive {
				v := seg.StartedAt
				firstActive = &v
			}
			if lastActive == nil || seg.EndedAt > *lastActive {
				v := seg.EndedAt
				lastActive = &v
			}
		}
	}

	activeMs := unionMs(actIntervals)

	deviceTotals := make([]DeviceTotal, 0, len(perDeviceIntervals))
	for devID, ivs := range perDeviceIntervals {
		dur := unionMs(ivs)
		if dur <= 0 {
			continue
		}
		id := devID
		if id == "_local" {
			id = ""
		}
		deviceTotals = append(deviceTotals, DeviceTotal{
			DeviceID:   id,
			Platform:   perDevicePlatform[devID],
			DurationMs: dur,
		})
	}
	sort.Slice(deviceTotals, func(i, j int) bool {
		if deviceTotals[i].DurationMs != deviceTotals[j].DurationMs {
			return deviceTotals[i].DurationMs > deviceTotals[j].DurationMs
		}
		return deviceTotals[i].DeviceID < deviceTotals[j].DeviceID
	})

	totals := make([]CategoryTotal, 0, len(catTotals))
	for cat, dur := range catTotals {
		totals = append(totals, CategoryTotal{Category: cat, DurationMs: dur})
	}
	sort.Slice(totals, func(i, j int) bool {
		if totals[i].DurationMs != totals[j].DurationMs {
			return totals[i].DurationMs > totals[j].DurationMs
		}
		return totals[i].Category < totals[j].Category
	})

	topItems := make([]TopItem, 0, len(itemTotals))
	for k, dur := range itemTotals {
		topItems = append(topItems, TopItem{Label: k.label, Category: k.cat, DurationMs: dur})
	}
	sort.Slice(topItems, func(i, j int) bool {
		if topItems[i].DurationMs != topItems[j].DurationMs {
			return topItems[i].DurationMs > topItems[j].DurationMs
		}
		return topItems[i].Label < topItems[j].Label
	})
	if len(topItems) > 8 {
		topItems = topItems[:8]
	}

	return DayView{
		Date:          dateStr,
		DayStartAt:    startMs,
		DayEndAt:      endMs,
		Segments:      allSegs,
		Totals:        totals,
		TopItems:      topItems,
		DeviceTotals:  deviceTotals,
		AppSummaries:  buildAppSummaries(actSegs),
		FirstActiveAt: firstActive,
		LastActiveAt:  lastActive,
		ActiveMs:      activeMs,
		LifeMs:        lifeMs,
		OfflineMs:     offlineMs,
	}
}

func suggestForGap(dayStart time.Time, gStart, gEnd int64) *Suggestion {
	dur := time.Duration(gEnd-gStart) * time.Millisecond
	mid := (gStart + gEnd) / 2
	loc := dayStart.Location()
	y, m, d := dayStart.Year(), dayStart.Month(), dayStart.Day()
	clockAt := func(dayOffset, hour, minute int) int64 {
		return time.Date(y, m, d+dayOffset, hour, minute, 0, 0, loc).UnixMilli()
	}
	overlaps := func(a1, a2, b1, b2 int64) bool {
		return a1 < b2 && b1 < a2
	}
	midIn := func(h1, m1, h2, m2 int) bool {
		return mid >= clockAt(0, h1, m1) && mid <= clockAt(0, h2, m2)
	}

	// 1. Overnight long gap (>= 3h overlapping 23:00–08:00) -> 睡眠
	if dur >= 3*time.Hour && (overlaps(gStart, gEnd, clockAt(-1, 23, 0), clockAt(0, 8, 0)) ||
		overlaps(gStart, gEnd, clockAt(0, 23, 0), clockAt(1, 8, 0))) {
		return &Suggestion{
			Category: model.CatSleep,
			Label:    "睡眠",
			Reason:   "夜间长时间离开屏幕",
		}
	}
	// 2. Meal window by midpoint (15m–95m) -> 吃饭
	if dur >= 15*time.Minute && dur <= 95*time.Minute &&
		(midIn(7, 0, 9, 0) || midIn(11, 30, 13, 20) || midIn(17, 30, 19, 45)) {
		return &Suggestion{
			Category: model.CatMeal,
			Label:    "吃饭",
			Reason:   "用餐时段离开屏幕",
		}
	}
	// 3. Midday nap window (25m–150m, midpoint 12:30–15:15) -> 午休
	if dur >= 25*time.Minute && dur <= 150*time.Minute && midIn(12, 30, 15, 15) {
		return &Suggestion{
			Category: model.CatSleep,
			Label:    "午休",
			Reason:   "午间休息时段",
		}
	}
	// 4. Daytime focused offline block (30m–210m, 08:30–22:30) -> 纸质自习/刷题
	if dur >= 30*time.Minute && dur <= 210*time.Minute && midIn(8, 30, 22, 30) {
		return &Suggestion{
			Category: model.CatStudy,
			Label:    "纸质自习",
			Reason:   "白天专注离屏，适合记录刷题或看讲义",
		}
	}
	return &Suggestion{
		Category: model.CatOther,
		Label:    "外出/休息",
		Reason:   "离屏空白时段",
	}
}

func containsFold(s, lowerSubstr string) bool {
	if s == "" || lowerSubstr == "" {
		return false
	}
	return strings.Contains(strings.ToLower(s), lowerSubstr)
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
