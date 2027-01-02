package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/akslcw/hourglass/internal/assistant"
	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/store"
	"github.com/akslcw/hourglass/internal/timeline"
)

const (
	SettingAgentAPIKey     = "agent_api_key"
	SettingAgentWebhookURL = "agent_webhook_url"
)

type anchorView struct {
	model.Anchor
	DaysUntil     *int   `json:"daysUntil,omitempty"`
	NextDate      string `json:"nextDate,omitempty"`
	ActualClock   string `json:"actualClock,omitempty"`
	PassedToday   bool   `json:"passedToday,omitempty"`
	HasTodayScore bool   `json:"hasTodayScore,omitempty"`
}

type dailyBlockView struct {
	model.DailyBlock
	ActualMin int `json:"actualMin"`
}

type weekDayDot struct {
	Date        string `json:"date"`
	Weekday     int    `json:"weekday"`
	DoneCount   int    `json:"doneCount"`
	TotalCount  int    `json:"totalCount"`
	ReportedOff bool   `json:"reportedOff"`
	HasAnchor   bool   `json:"hasAnchor"`
	AnchorTitle string `json:"anchorTitle,omitempty"`
}

func parseClockMinutes(hhmm string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(hhmm), ":")
	if len(parts) != 2 {
		return 0, false
	}
	var h, m int
	if _, err := fmt.Sscanf(parts[0], "%d", &h); err != nil {
		return 0, false
	}
	if _, err := fmt.Sscanf(parts[1], "%d", &m); err != nil {
		return 0, false
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

func computeNextAnchor(a model.Anchor, today time.Time, now time.Time) (*int, string, bool) {
	if a.Kind != model.AnchorKindEvent {
		return nil, "", false
	}
	todayStart := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.Local)
	todayStr := todayStart.Format("2006-01-02")
	isRealToday := todayStr == model.PhysiologicalDate(now)

	if strings.TrimSpace(a.Date) != "" {
		if d, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(a.Date), time.Local); err == nil {
			diff := int(d.Sub(todayStart).Hours() / 24)
			passed := false
			if diff == 0 && isRealToday {
				if anchorMin, ok := parseClockMinutes(a.TimeOfDay); ok {
					nowMin := now.Hour()*60 + now.Minute()
					if nowMin > anchorMin+120 {
						passed = true
					}
				}
			}
			return &diff, d.Format("2006-01-02"), passed
		}
	}
	if a.Weekday >= 0 && a.Weekday <= 6 {
		diff := (a.Weekday - int(todayStart.Weekday()) + 7) % 7
		passedToday := false
		if diff == 0 && isRealToday {
			if anchorMin, ok := parseClockMinutes(a.TimeOfDay); ok {
				nowMin := now.Hour()*60 + now.Minute()
				// Once the scheduled event window has passed (+2h), roll countdown to next week (7 days)
				if nowMin > anchorMin+120 {
					passedToday = true
					diff = 7
				}
			}
		}
		next := todayStart.AddDate(0, 0, diff)
		return &diff, next.Format("2006-01-02"), passedToday
	}
	return nil, "", false
}

func dayWakeAndLastClockIn(day timeline.DayView, loc *time.Location) (wake string, last string) {
	if loc == nil {
		loc = time.Local
	}
	if day.FirstActiveAt != nil && *day.FirstActiveAt > 0 {
		wake = model.FromMs(*day.FirstActiveAt).In(loc).Format("15:04")
	}
	if day.LastActiveAt != nil && *day.LastActiveAt > 0 {
		last = model.FromMs(*day.LastActiveAt).In(loc).Format("15:04")
	}
	return wake, last
}

func dayWakeAndLastClock(day timeline.DayView) (wake string, last string) {
	return dayWakeAndLastClockIn(day, time.Local)
}

func (srv *Server) buildOrbitSnapshot(date string) (map[string]any, error) {
	return srv.buildOrbitSnapshotIn(date, time.Local)
}

func (srv *Server) buildOrbitSnapshotIn(date string, loc *time.Location) (map[string]any, error) {
	if loc == nil {
		loc = time.Local
	}
	now := time.Now().In(loc)
	if strings.TrimSpace(date) == "" {
		date = model.PhysiologicalDate(now)
	}
	todayTime, err := time.ParseInLocation("2006-01-02", date, loc)
	if err != nil {
		todayTime = now
		date = model.PhysiologicalDate(todayTime)
	}

	cfg := assistant.LoadConfig(srv.store)
	dayView, _ := timeline.LoadDay(srv.store, date, now, srv.tracker.OpenSpan(), cfg.OfflineGapMinutes)
	pv, _ := timeline.LoadPlan(srv.store, date, now, srv.tracker.OpenSpan(), cfg.OfflineGapMinutes)
	wakeClock, lastClock := dayWakeAndLastClockIn(dayView, loc)

	// Task actual minutes map (by taskId AND normalized subject title so carried/Muse blocks
	// without taskId still pick up real tracked screen time and auto-verify!)
	taskActualMin := map[string]int{}
	subjActualMin := map[string]int{}
	subjToTaskID := map[string]string{}
	for _, t := range pv.Tasks {
		mins := int(t.TodayMs / 60000)
		taskActualMin[t.ID] = mins
		if k := assistant.NormalizeTaskTitleKey(t.Title); k != "" {
			if mins > subjActualMin[k] {
				subjActualMin[k] = mins
			}
			if subjToTaskID[k] == "" {
				subjToTaskID[k] = t.ID
			}
		}
	}

	rawAnchors, err := srv.store.ListAnchors()
	if err != nil {
		return nil, err
	}
	anchors := make([]anchorView, 0, len(rawAnchors))
	wakeTargetClock := "08:00"
	for _, a := range rawAnchors {
		av := anchorView{Anchor: a}
		if a.Kind == model.AnchorKindEvent {
			days, nextDate, passed := computeNextAnchor(a, todayTime, now)
			av.DaysUntil = days
			av.NextDate = nextDate
			av.PassedToday = passed
			for _, sc := range a.Scores {
				if sc.Date == date {
					av.HasTodayScore = true
					break
				}
			}
		} else {
			if strings.Contains(a.Title, "起") || strings.Contains(strings.ToLower(a.Title), "wake") {
				av.ActualClock = wakeClock
				if strings.TrimSpace(a.TimeOfDay) != "" {
					wakeTargetClock = strings.TrimSpace(a.TimeOfDay)
				}
			} else {
				av.ActualClock = lastClock
			}
		}
		anchors = append(anchors, av)
	}

	isRealToday := date == model.PhysiologicalDate(now)
	rawBlocks, err := srv.store.ListDailyBlocks(date)
	if err != nil {
		return nil, err
	}
	blocks := make([]dailyBlockView, 0, len(rawBlocks))
	autoCompletedAny := false
	for _, b := range rawBlocks {
		actual := 0
		if b.TaskID != "" {
			actual = taskActualMin[b.TaskID]
		}
		if actual == 0 {
			if k := assistant.NormalizeTaskTitleKey(b.Title); k != "" {
				actual = subjActualMin[k]
				if b.TaskID == "" && subjToTaskID[k] != "" {
					b.TaskID = subjToTaskID[k]
				}
			}
		}
		// Automatic screen-time verification: once real tracked study/work time reaches the block's
		// target duration today, automatically mark the block done without requiring manual check-in.
		if isRealToday && b.Status != model.BlockDone && b.Status != model.BlockReportedOff && b.TargetMin >= 10 && actual >= b.TargetMin {
			if updated, uErr := srv.store.UpdateDailyBlock(b.ID, func(db *model.DailyBlock) {
				db.Status = model.BlockDone
				db.CompletedAt = time.Now().UnixMilli()
				if db.TaskID == "" && b.TaskID != "" {
					db.TaskID = b.TaskID
				}
			}); uErr == nil {
				b = updated
				autoCompletedAny = true
			}
		}
		blocks = append(blocks, dailyBlockView{
			DailyBlock: b,
			ActualMin:  actual,
		})
	}
	if autoCompletedAny {
		srv.triggerAsyncSync()
	}

	// Build Monday..Sunday week rhythm dots around `date`
	offsetToMon := (int(todayTime.Weekday()) + 6) % 7
	mon := todayTime.AddDate(0, 0, -offsetToMon)
	sun := mon.AddDate(0, 0, 6)
	weekBlocks, _ := srv.store.ListDailyBlocksRange(mon.Format("2006-01-02"), sun.Format("2006-01-02"))
	byDate := map[string][]model.DailyBlock{}
	for _, wb := range weekBlocks {
		byDate[wb.Date] = append(byDate[wb.Date], wb)
	}
	weekDots := make([]weekDayDot, 0, 7)
	for i := 0; i < 7; i++ {
		d := mon.AddDate(0, 0, i)
		ds := d.Format("2006-01-02")
		dot := weekDayDot{Date: ds, Weekday: int(d.Weekday())}
		for _, wb := range byDate[ds] {
			if wb.Status == model.BlockReportedOff {
				dot.ReportedOff = true
			} else {
				dot.TotalCount++
				if wb.Status == model.BlockDone {
					dot.DoneCount++
				}
			}
		}
		for _, a := range rawAnchors {
			if a.Kind != model.AnchorKindEvent {
				continue
			}
			if a.Date == ds || (a.Date == "" && a.Weekday == int(d.Weekday())) {
				dot.HasAnchor = true
				dot.AnchorTitle = a.Title
				break
			}
		}
		weekDots = append(weekDots, dot)
	}

	notes, _ := srv.store.ListChangeNotes("", 15)
	pendingProposals, _ := srv.store.ListProposals(model.ProposalPending, 10)
	// Dumb background mechanical auto-drafting retired: Muse drives daily grids (or user taps「排今天」explicitly).

	// Guardrails & live drift + wake comparison
	driftLimitMin, bedtime, proposalOwner := srv.loadGuardrails()
	driftMin := int(pv.TodayDriftMs / 60000)
	wakeLateMin := 0
	if actualM, ok1 := parseClockMinutes(wakeClock); ok1 {
		if targetM, ok2 := parseClockMinutes(wakeTargetClock); ok2 {
			// Treat 00:00..03:59 as next-day physiological offset if needed
			if actualM < 4*60 {
				actualM += 24 * 60
			}
			if actualM > targetM {
				wakeLateMin = actualM - targetM
			}
		}
	}

	// Offline gaps for the unified "待你确认" inbox
	type offlineGapLite struct {
		ID         string `json:"id"`
		StartedAt  int64  `json:"startedAt"`
		EndedAt    int64  `json:"endedAt"`
		DurationMs int64  `json:"durationMs"`
		SugCat     string `json:"sugCat,omitempty"`
		SugLabel   string `json:"sugLabel,omitempty"`
	}
	offlineGaps := []offlineGapLite{}
	for _, seg := range dayView.Segments {
		if seg.Kind == "offline" {
			g := offlineGapLite{
				ID:         seg.ID,
				StartedAt:  seg.StartedAt,
				EndedAt:    seg.EndedAt,
				DurationMs: seg.DurationMs,
			}
			if seg.Suggestion != nil {
				g.SugCat = seg.Suggestion.Category
				g.SugLabel = seg.Suggestion.Label
			}
			offlineGaps = append(offlineGaps, g)
		}
	}

	// Latest review for today or yesterday (used by Morning Start & Night Reconcile)
	var todayReview, yesterdayReview map[string]any
	if rv, err := srv.store.GetAssistantNote(date, "review"); err == nil {
		todayReview = map[string]any{"date": rv.Date, "content": rv.Content, "model": rv.Model, "createdAt": rv.CreatedAt}
	}
	yDate := todayTime.AddDate(0, 0, -1).Format("2006-01-02")
	if rv, err := srv.store.GetAssistantNote(yDate, "review"); err == nil {
		yesterdayReview = map[string]any{"date": rv.Date, "content": rv.Content, "model": rv.Model, "createdAt": rv.CreatedAt}
	}

	unscheduledTodos, _ := srv.store.ListUnscheduledTodos()
	briefContent, briefAuthor, briefUpdatedAt := assistant.LoadMuseBrief(srv.store)
	var museBrief map[string]any
	if briefContent != "" {
		museBrief = map[string]any{
			"content":   briefContent,
			"author":    briefAuthor,
			"updatedAt": briefUpdatedAt,
		}
	}

	todayProposals := make([]model.PlanProposal, 0, len(pendingProposals))
	blueprintProposals := make([]model.PlanProposal, 0, len(pendingProposals))
	for _, p := range pendingProposals {
		if p.Scope == model.ScopeBlueprint {
			blueprintProposals = append(blueprintProposals, p)
		} else {
			todayProposals = append(todayProposals, p)
		}
	}

	var todayMuseReply, blueprintMuseReply map[string]any
	if rc, ra, ru := assistant.LoadMuseReply(srv.store, model.ScopeToday); rc != "" {
		todayMuseReply = map[string]any{"content": rc, "author": ra, "updatedAt": ru, "scope": model.ScopeToday}
	}
	if rc, ra, ru := assistant.LoadMuseReply(srv.store, model.ScopeBlueprint); rc != "" {
		blueprintMuseReply = map[string]any{"content": rc, "author": ra, "updatedAt": ru, "scope": model.ScopeBlueprint}
	}

	return map[string]any{
		"date":               date,
		"museBrief":          museBrief,
		"todayMuseReply":     todayMuseReply,
		"blueprintMuseReply": blueprintMuseReply,
		"wakeClock":          wakeClock,
		"lastActiveClock":    lastClock,
		"activeMs":           dayView.ActiveMs,
		"anchors":            anchors,
		"dailyBlocks":        blocks,
		"unscheduledTodos":   unscheduledTodos,
		"weekRhythm":         weekDots,
		"changeNotes":        notes,
		"pendingProposals":   pendingProposals,
		"todayProposals":     todayProposals,
		"blueprintProposals": blueprintProposals,
		"offlineGaps":        offlineGaps,
		"guardrails": map[string]any{
			"driftMin":        driftMin,
			"driftLimitMin":   driftLimitMin,
			"driftExceeded":   driftMin > driftLimitMin,
			"wakeTargetClock": wakeTargetClock,
			"wakeLateMin":     wakeLateMin,
			"wakeExceeded":    wakeLateMin > 15,
			"bedtime":         bedtime,
			"proposalOwner":   proposalOwner,
		},
		"todayReview":     todayReview,
		"yesterdayReview": yesterdayReview,
	}, nil
}

func (srv *Server) orbitETag(date string, loc *time.Location) string {
	if loc == nil {
		loc = time.Local
	}
	now := time.Now().In(loc)
	if strings.TrimSpace(date) == "" {
		date = model.PhysiologicalDate(now)
	}
	openKey := "idle"
	if os := srv.tracker.OpenSpan(); os != nil {
		openKey = fmt.Sprintf("%s:%d", os.ID, now.Unix()/15)
	}
	_, tzOff := now.Zone()
	return fmt.Sprintf(`W/"%d-%s-%s-%d"`, srv.store.Revision(), date, openKey, tzOff)
}

func (srv *Server) handleGetOrbit(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("sync") == "1" && !srv.cloudMode {
		srv.triggerThrottledSync(4*time.Second, 2500*time.Millisecond)
	}
	if srv.assistant != nil {
		srv.assistant.MaybeAutoClassifyAsync()
	}
	date := r.URL.Query().Get("date")
	loc := time.Local
	if tzStr := strings.TrimSpace(r.URL.Query().Get("tzOffsetMin")); tzStr != "" {
		if tzMin, err := strconv.Atoi(tzStr); err == nil && tzMin >= -720 && tzMin <= 840 {
			loc = time.FixedZone("client", tzMin*60)
		}
	}
	etag := srv.orbitETag(date, loc)
	w.Header().Set("ETag", etag)
	if inm := strings.TrimSpace(r.Header.Get("If-None-Match")); inm != "" && inm == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	snap, err := srv.buildOrbitSnapshotIn(date, loc)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Recompute ETag in case buildOrbitSnapshot triggered a one-time seed write.
	w.Header().Set("ETag", srv.orbitETag(date, loc))
	writeJSON(w, http.StatusOK, snap)
}

// handleGetBar serves a tiny (<200B) status + block counter payload for desktop top-bar widgets
// so idle bar polling never serializes full timelines, segments, or 7-day structures.
func (srv *Server) handleGetBar(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	date := model.PhysiologicalDate(now)
	etag := srv.orbitETag(date, time.Local) + fmt.Sprintf(`-%v-%d`, srv.tracker.Presence(), srv.tracker.PausedUntil())
	w.Header().Set("ETag", etag)
	if inm := strings.TrimSpace(r.Header.Get("If-None-Match")); inm != "" && inm == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	cfg := assistant.LoadConfig(srv.store)
	dayView, _ := timeline.LoadDay(srv.store, date, now, srv.tracker.OpenSpan(), cfg.OfflineGapMinutes)
	driftMs := timeline.UnboundDriftMs(dayView)
	driftLimitMin, _, _ := srv.loadGuardrails()
	driftMin := int(driftMs / 60000)

	rawBlocks, _ := srv.store.ListDailyBlocks(date)
	done, total := 0, 0
	for _, b := range rawBlocks {
		if b.Status == model.BlockReportedOff {
			continue
		}
		total++
		if b.Status == model.BlockDone {
			done++
		}
	}

	pausedPtr := srv.tracker.PausedUntil()
	col := srv.tracker.CollectorStatus()

	writeJSON(w, http.StatusOK, map[string]any{
		"online":        true,
		"state":         col.State,
		"presence":      srv.tracker.Presence(),
		"pausedUntil":   pausedPtr,
		"activeMs":      dayView.ActiveMs,
		"blocksDone":    done,
		"blocksTotal":   total,
		"driftMin":      driftMin,
		"driftLimitMin": driftLimitMin,
		"driftExceeded": driftMin > driftLimitMin,
	})
}

func (srv *Server) handlePlanDay(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Date string `json:"date"`
	}
	_ = decodeJSON(w, r, &body)
	date := strings.TrimSpace(body.Date)
	if date == "" {
		date = model.PhysiologicalDate(time.Now())
	}
	if srv.assistant == nil {
		writeErr(w, http.StatusServiceUnavailable, "assistant unavailable")
		return
	}
	prop, err := srv.assistant.GenerateDailyDraft(r.Context(), date, "builtin")
	if err != nil {
		if errors.Is(err, assistant.ErrNoGoalsOrTodos) {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	srv.triggerAsyncSync()
	writeJSON(w, http.StatusOK, prop)
}

func (srv *Server) handleClearGoals(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IncludeEventAnchors *bool `json:"includeEventAnchors"`
		IncludeTodos        *bool `json:"includeTodos"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		_ = decodeJSON(w, r, &body)
	}
	includeEvents := true
	if body.IncludeEventAnchors != nil {
		includeEvents = *body.IncludeEventAnchors
	}
	includeTodos := false
	if body.IncludeTodos != nil {
		includeTodos = *body.IncludeTodos
	}
	res, err := srv.store.ClearAllGoals(includeEvents, includeTodos)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	srv.triggerAsyncSync()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"cleared": res,
	})
}

func (srv *Server) handleGenerateGoalBlueprint(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text      string `json:"text"`
		Immediate bool   `json:"immediate"`
		Date      string `json:"date"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	text := strings.TrimSpace(body.Text)
	if text == "" {
		writeErr(w, http.StatusBadRequest, "请输入你的目标")
		return
	}
	if !body.Immediate {
		_, _ = assistant.SaveMuseReply(srv.store, model.ScopeBlueprint, "", "user")
		note, err := srv.store.CreateScopedChangeNote(model.ScopeBlueprint, "[目标] "+text, nil)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		srv.fireAgentWebhook("goal.created", note)
		srv.scheduleMuseFallback(note, body.Date, 10*time.Minute)
		srv.triggerAsyncSync()
		writeJSON(w, http.StatusOK, map[string]any{
			"note":    note,
			"scope":   model.ScopeBlueprint,
			"message": "已交给 Muse，约 30 秒内将在当前蓝图页返回方案或回复",
		})
		return
	}
	if srv.assistant == nil {
		writeErr(w, http.StatusServiceUnavailable, "assistant unavailable")
		return
	}
	_, _ = assistant.SaveMuseReply(srv.store, model.ScopeBlueprint, "", "user")
	ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
	defer cancel()
	prop, err := srv.assistant.GenerateGoalBlueprintProposal(ctx, text, body.Date)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	srv.triggerAsyncSync()
	writeJSON(w, http.StatusOK, map[string]any{
		"proposal": prop,
		"scope":    model.ScopeBlueprint,
		"message":  "已生成阶段蓝图草案，请在当前页确认应用",
	})
}

func (srv *Server) handleClassifyAI(w http.ResponseWriter, r *http.Request) {
	if srv.assistant == nil {
		writeErr(w, http.StatusServiceUnavailable, "assistant unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	res, err := srv.assistant.ClassifyOtherAppsWithAI(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if res.TotalSpans > 0 {
		srv.triggerAsyncSync()
	}
	writeJSON(w, http.StatusOK, res)
}

func (srv *Server) handleListAnchors(w http.ResponseWriter, r *http.Request) {
	anchors, err := srv.store.ListAnchors()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"anchors": anchors})
}

func (srv *Server) handleUpsertAnchor(w http.ResponseWriter, r *http.Request) {
	var body model.Anchor
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	saved, err := srv.store.UpsertAnchor(body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	srv.triggerAsyncSync()
	writeJSON(w, http.StatusOK, saved)
}

func (srv *Server) handleDeleteAnchor(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := srv.store.DeleteAnchor(id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "anchor not found")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	srv.triggerAsyncSync()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (srv *Server) handleAddAnchorScore(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var sc model.AnchorScore
	if err := decodeJSON(w, r, &sc); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(sc.Score) == "" {
		writeErr(w, http.StatusBadRequest, "score is required")
		return
	}
	updated, err := srv.store.AppendAnchorScore(id, sc)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "anchor not found")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	srv.triggerAsyncSync()
	writeJSON(w, http.StatusOK, updated)
}

func (srv *Server) handleUpsertDailyBlock(w http.ResponseWriter, r *http.Request) {
	var body model.DailyBlock
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	saved, err := srv.store.UpsertDailyBlock(body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	srv.triggerAsyncSync()
	writeJSON(w, http.StatusOK, saved)
}

func (srv *Server) handlePatchDailyBlock(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Date      *string `json:"date"`
		Slot      *string `json:"slot"`
		Title     *string `json:"title"`
		TargetMin *int    `json:"targetMin"`
		TaskID    *string `json:"taskId"`
		Status    *string `json:"status"`
		Note      *string `json:"note"`
		SortOrder *int    `json:"sortOrder"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, err := srv.store.UpdateDailyBlock(id, func(b *model.DailyBlock) {
		if body.Date != nil && strings.TrimSpace(*body.Date) != "" {
			b.Date = strings.TrimSpace(*body.Date)
		}
		if body.Slot != nil && model.ValidSlot(*body.Slot) {
			b.Slot = *body.Slot
		}
		if body.Title != nil && strings.TrimSpace(*body.Title) != "" {
			b.Title = strings.TrimSpace(*body.Title)
		}
		if body.TargetMin != nil && *body.TargetMin >= 0 {
			b.TargetMin = *body.TargetMin
		}
		if body.TaskID != nil {
			b.TaskID = strings.TrimSpace(*body.TaskID)
		}
		if body.Status != nil && model.ValidBlockStatus(*body.Status) {
			b.Status = *body.Status
		}
		if body.Note != nil {
			b.Note = strings.TrimSpace(*body.Note)
		}
		if body.SortOrder != nil {
			b.SortOrder = *body.SortOrder
		}
	})
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "daily block not found")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	srv.triggerAsyncSync()
	writeJSON(w, http.StatusOK, updated)
}

func (srv *Server) handleDeleteDailyBlock(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := srv.store.DeleteDailyBlock(id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "daily block not found")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	srv.triggerAsyncSync()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (srv *Server) handleCreateChangeNote(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Content       string   `json:"content"`
		AffectedDates []string `json:"affectedDates"`
		AutoPropose   bool     `json:"autoPropose"`
		Date          string   `json:"date"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	note, err := srv.store.CreateChangeNote(body.Content, body.AffectedDates)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	srv.fireAgentWebhook("change_note.created", note)

	resp := map[string]any{"note": note}
	if body.AutoPropose && srv.assistant != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
		defer cancel()
		if prop, err := srv.assistant.GenerateProposalFromNote(ctx, note, body.Date); err == nil {
			resp["proposal"] = prop
		}
	}
	srv.triggerAsyncSync()
	writeJSON(w, http.StatusCreated, resp)
}

func (srv *Server) handleProposeForNote(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	notes, err := srv.store.ListChangeNotes("", 50)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var target *model.ChangeNote
	for i := range notes {
		if notes[i].ID == id {
			target = &notes[i]
			break
		}
	}
	if target == nil {
		writeErr(w, http.StatusNotFound, "change note not found")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	prop, err := srv.assistant.GenerateProposalFromNote(ctx, *target, r.URL.Query().Get("date"))
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	srv.triggerAsyncSync()
	writeJSON(w, http.StatusOK, prop)
}

func (srv *Server) handleApplyProposal(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	applied, err := srv.store.ApplyProposal(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "proposal not found")
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	_, _ = assistant.SaveMuseReply(srv.store, applied.Scope, "", "user")
	srv.triggerAsyncSync()
	writeJSON(w, http.StatusOK, applied)
}

func (srv *Server) handleRejectProposal(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rejected, err := srv.store.RejectProposal(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "proposal not found")
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	srv.triggerAsyncSync()
	writeJSON(w, http.StatusOK, rejected)
}

func (srv *Server) fireAgentWebhook(event string, payload any) {
	hookURL, _ := srv.store.GetSetting(SettingAgentWebhookURL)
	hookURL = strings.TrimSpace(hookURL)
	if hookURL == "" {
		return
	}
	go func() {
		body, _ := json.Marshal(map[string]any{
			"event":     event,
			"timestamp": time.Now().UnixMilli(),
			"data":      payload,
		})
		req, err := http.NewRequest(http.MethodPost, hookURL, bytes.NewReader(body))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "application/json")
		if key := srv.effectiveAgentKey(); key != "" {
			req.Header.Set("X-Hourglass-Agent-Key", key)
		}
		client := &http.Client{Timeout: 6 * time.Second}
		if resp, err := client.Do(req); err == nil {
			resp.Body.Close()
		}
	}()
}

func generateAgentKey() string {
	var buf [24]byte
	_, _ = rand.Read(buf[:])
	return "hg_agent_" + hex.EncodeToString(buf[:])
}

func (srv *Server) handleGetAgentConfig(w http.ResponseWriter, r *http.Request) {
	key := srv.effectiveAgentKey()
	hookURL, _ := srv.store.GetSetting(SettingAgentWebhookURL)
	masked := ""
	if len(key) > 12 {
		masked = key[:10] + "…" + key[len(key)-4:]
	} else if key != "" {
		masked = "••••"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"configured": key != "",
		"maskedKey":  masked,
		"webhookUrl": strings.TrimSpace(hookURL),
	})
}

func (srv *Server) handleRotateAgentConfig(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RotateKey  bool    `json:"rotateKey"`
		WebhookURL *string `json:"webhookUrl"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	newKey := ""
	if body.RotateKey {
		newKey = generateAgentKey()
		if err := srv.store.SetSetting(SettingAgentAPIKey, newKey); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		srv.agentKey = newKey
	}
	if body.WebhookURL != nil {
		_ = srv.store.SetSetting(SettingAgentWebhookURL, strings.TrimSpace(*body.WebhookURL))
	}
	hookURL, _ := srv.store.GetSetting(SettingAgentWebhookURL)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"agentKey":   newKey,
		"webhookUrl": strings.TrimSpace(hookURL),
	})
}
