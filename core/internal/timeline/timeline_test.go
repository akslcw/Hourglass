package timeline

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/store"
)

func TestPhysiologicalDateAndDayBounds(t *testing.T) {
	loc := time.Local
	// 00:15 on Dec 18 belongs to Dec 17's physiological day!
	lateNight := time.Date(2026, 12, 18, 0, 15, 0, 0, loc)
	if got := PhysiologicalDate(lateNight); got != "2026-12-17" {
		t.Fatalf("PhysiologicalDate(00:15 Dec 18) = %q, want 2026-12-17", got)
	}
	justBefore4 := time.Date(2026, 12, 18, 3, 59, 59, 0, loc)
	if got := PhysiologicalDate(justBefore4); got != "2026-12-17" {
		t.Fatalf("PhysiologicalDate(03:59:59 Dec 18) = %q, want 2026-12-17", got)
	}
	at4 := time.Date(2026, 12, 18, 4, 0, 0, 0, loc)
	if got := PhysiologicalDate(at4); got != "2026-12-18" {
		t.Fatalf("PhysiologicalDate(04:00:00 Dec 18) = %q, want 2026-12-18", got)
	}

	start, end, err := DayBounds("2026-12-17", loc)
	if err != nil {
		t.Fatalf("DayBounds: %v", err)
	}
	wantStart := time.Date(2026, 12, 17, 4, 0, 0, 0, loc)
	wantEnd := time.Date(2026, 12, 18, 4, 0, 0, 0, loc)
	if !start.Equal(wantStart) || !end.Equal(wantEnd) {
		t.Fatalf("DayBounds = [%v, %v), want [%v, %v)", start, end, wantStart, wantEnd)
	}
}

func TestBuildDayPhysiologicalRolloverSleepSkipSuggestionsAndTotals(t *testing.T) {
	loc := time.Local
	dayStart, dayEnd, err := DayBounds("2026-12-17", loc)
	if err != nil {
		t.Fatal(err)
	}
	// clockOffset returns timestamp on Dec 17 (+dayOffset) at h:m local.
	clockAt := func(dayOffset, h, m int) int64 {
		return time.Date(2026, 12, 17+dayOffset, h, m, 0, 0, loc).UnixMilli()
	}

	spans := []model.Span{
		// Two consecutive WorkLens spans 1 minute apart -> MUST merge (fragments=2)
		{ID: "s1", StartedAt: clockAt(0, 8, 30), EndedAt: clockAt(0, 9, 30), App: "code", Title: "a.go", Category: model.CatWork, Label: "WorkLens · 开发", Platform: "linux_hyprland"},
		{ID: "s2", StartedAt: clockAt(0, 9, 31), EndedAt: clockAt(0, 11, 45), App: "code", Title: "b.go", Category: model.CatWork, Label: "WorkLens · 开发", Platform: "linux_hyprland"},
		// Lunch gap 11:45 - 13:10 (85m >= 35m, overlaps 11:30-13:45) -> offline with meal suggestion
		{ID: "s3", StartedAt: clockAt(0, 13, 10), EndedAt: clockAt(0, 17, 45), App: "firefox", Title: "GitHub", Category: model.CatWork, Label: "GitHub", Platform: "linux_hyprland"},
		// Dinner gap 17:45 - 19:00 covered by life entry -> NO offline gap!
		{ID: "s4", StartedAt: clockAt(0, 19, 0), EndedAt: clockAt(0, 20, 30), App: "firefox", Title: "抖音", Category: model.CatLeisure, Label: "抖音", Platform: "linux_hyprland"},
		// Late-night phone use at 00:15 - 00:40 next calendar morning (still within Dec 17 physiological day!)
		{ID: "s5", StartedAt: clockAt(1, 0, 15), EndedAt: clockAt(1, 0, 40), App: "com.tencent.mm", Title: "微信", Category: model.CatSocial, Label: "微信", Platform: "android_phone"},
	}
	life := []model.LifeEntry{
		// Morning sleep 04:00 - 07:35 MUST NOT count as firstActiveAt!
		{ID: "l-sleep", StartedAt: clockAt(0, 4, 0), EndedAt: clockAt(0, 7, 35), Category: model.CatSleep, Title: "睡眠", Source: model.SourceManual},
		// Morning run 07:45 - 08:15 (non-sleep life entry -> becomes firstActiveAt!)
		{ID: "l-run", StartedAt: clockAt(0, 7, 45), EndedAt: clockAt(0, 8, 15), Category: model.CatExercise, Title: "晨跑", Source: model.SourceManual},
		{ID: "l1", StartedAt: clockAt(0, 17, 45), EndedAt: clockAt(0, 19, 0), Category: model.CatMeal, Title: "晚饭", Note: "火锅", Source: model.SourceManual},
	}

	// Simulate "now" at 03:50 on Dec 18 -> trailing gap 00:40 - 03:50 (3h10m, overlaps 23:00-08:00) -> sleep suggestion!
	dv := BuildDay("2026-12-17", dayStart, dayEnd, clockAt(1, 3, 50), spans, life, nil, 25)

	if dv.DayStartAt != dayStart.UnixMilli() || dv.DayEndAt != dayEnd.UnixMilli() {
		t.Fatalf("unexpected day bounds: [%d, %d)", dv.DayStartAt, dv.DayEndAt)
	}

	// FirstActiveAt MUST skip 04:00-07:35 sleep and pick 07:45 morning run!
	if dv.FirstActiveAt == nil || *dv.FirstActiveAt != clockAt(0, 7, 45) {
		t.Fatalf("FirstActiveAt should skip morning sleep and equal 07:45, got %v", dv.FirstActiveAt)
	}
	// LastActiveAt MUST include 00:15-00:40 late-night activity!
	if dv.LastActiveAt == nil || *dv.LastActiveAt != clockAt(1, 0, 40) {
		t.Fatalf("LastActiveAt should include 00:40 late-night activity, got %v", dv.LastActiveAt)
	}

	// Verify lifeMs = 3h35m (sleep) + 30m (run) + 1h15m (dinner) = 320m
	wantLifeMs := int64((215 + 30 + 75) * 60_000)
	if dv.LifeMs != wantLifeMs {
		t.Fatalf("LifeMs = %d, want %d", dv.LifeMs, wantLifeMs)
	}

	// Check lunch offline suggestion (吃饭 / 用餐时段离开屏幕) and late-night sleep suggestion (睡眠 / 夜间长时间离开屏幕)
	foundMeal := false
	foundSleep := false
	for _, seg := range dv.Segments {
		if seg.Kind == "offline" && seg.Suggestion != nil {
			if seg.Suggestion.Category == model.CatMeal && seg.Suggestion.Label == "吃饭" && seg.Suggestion.Reason == "用餐时段离开屏幕" {
				foundMeal = true
			}
			if seg.Suggestion.Category == model.CatSleep && seg.Suggestion.Label == "睡眠" && seg.Suggestion.Reason == "夜间长时间离开屏幕" {
				foundSleep = true
			}
		}
	}
	if !foundMeal || !foundSleep {
		t.Fatalf("expected meal (%v) and sleep (%v) offline suggestions in segments: %+v", foundMeal, foundSleep, dv.Segments)
	}

	// Verify 00:15-00:40 does NOT pollute Dec 18's physiological day [Dec 18 04:00, Dec 19 04:00)
	nextStart, nextEnd, _ := DayBounds("2026-12-18", loc)
	nextSpans := append(spans, model.Span{
		ID: "s-next", StartedAt: clockAt(1, 9, 0), EndedAt: clockAt(1, 10, 0),
		App: "code", Category: model.CatWork, Label: "WorkLens · 开发",
	})
	dvNext := BuildDay("2026-12-18", nextStart, nextEnd, clockAt(1, 12, 0), nextSpans, nil, nil, 25)
	if dvNext.FirstActiveAt == nil || *dvNext.FirstActiveAt != clockAt(1, 9, 0) {
		t.Fatalf("Dec 18 FirstActiveAt was polluted by 00:15 activity: got %v, want 09:00", dvNext.FirstActiveAt)
	}
}

func TestTaskResolutionPriorityAndNoMergeAcrossDifferentTasks(t *testing.T) {
	loc := time.Local
	dayStart, dayEnd, _ := DayBounds("2026-12-17", loc)
	clock := func(h, m int) int64 {
		return time.Date(2026, 12, 17, h, m, 0, 0, loc).UnixMilli()
	}

	tasks := []model.PlanTask{
		{ID: "t1", PlanID: "p1", Code: "T1", Title: "引擎升级", MatchPattern: "hourglass", Status: model.TaskStatusActive, SortOrder: 1},
		{ID: "t2", PlanID: "p1", Code: "T2", Title: "前端打磨", MatchPattern: "worklens", Status: model.TaskStatusActive, SortOrder: 2},
		{ID: "t-done", PlanID: "p1", Code: "T3", Title: "旧任务", MatchPattern: "legacy", Status: model.TaskStatusDone, SortOrder: 0},
	}

	spans := []model.Span{
		// Span 1: matches both "hourglass" (in title) and "worklens" (in project) -> sort_order 1 (T1) wins!
		{ID: "s1", StartedAt: clock(9, 0), EndedAt: clock(9, 30), App: "code", Title: "hourglass.go", Project: "WorkLens", Category: model.CatWork, Label: "WorkLens · 开发"},
		// Span 2: 30 seconds later, same label & category, but explicitly bound to T2 -> MUST NOT merge with s1!
		{ID: "s2", StartedAt: clock(9, 30)+30_000, EndedAt: clock(10, 0), App: "code", Title: "hourglass.go", Project: "WorkLens", Category: model.CatWork, Label: "WorkLens · 开发", TaskID: "t2"},
		// Span 3: matches "legacy", whose task is status=done -> MUST NOT auto-match!
		{ID: "s3", StartedAt: clock(10, 10), EndedAt: clock(10, 40), App: "code", Title: "legacy.go", Category: model.CatWork, Label: "Legacy"},
		// Span 4: explicitly bound to t-done (non-deleted) -> explicit binding still resolves!
		{ID: "s4", StartedAt: clock(10, 50), EndedAt: clock(11, 20), App: "code", Title: "archive.go", Category: model.CatWork, Label: "Archive", TaskID: "t-done"},
		// Span 5: dangling/deleted explicit TaskID falls back to matchPattern -> resolves to T2 ("worklens")
		{ID: "s5", StartedAt: clock(11, 30), EndedAt: clock(12, 0), App: "code", Title: "ui.ts", Project: "WorkLens", Category: model.CatWork, Label: "WorkLens · 开发", TaskID: "deleted-task-id"},
	}

	dv := BuildDayWithTasks("2026-12-17", dayStart, dayEnd, clock(12, 30), spans, nil, tasks, nil, 60)

	var acts []Segment
	for _, seg := range dv.Segments {
		if seg.Kind == "activity" {
			acts = append(acts, seg)
		}
	}
	if len(acts) != 5 {
		t.Fatalf("expected 5 unmerged activity segments, got %d: %+v", len(acts), acts)
	}
	if acts[0].TaskID != "t1" || acts[0].TaskCode != "T1" {
		t.Fatalf("s1 expected T1 via sort_order priority, got %+v", acts[0])
	}
	if acts[1].TaskID != "t2" || acts[1].TaskCode != "T2" {
		t.Fatalf("s2 expected explicit T2 override without merging with s1, got %+v", acts[1])
	}
	if acts[2].TaskID != "" {
		t.Fatalf("s3 expected unbound because t-done is not active, got %+v", acts[2])
	}
	if acts[3].TaskID != "t-done" || acts[3].TaskCode != "T3" {
		t.Fatalf("s4 expected explicit binding to non-deleted done task T3, got %+v", acts[3])
	}
	if acts[4].TaskID != "t2" {
		t.Fatalf("s5 expected fallback to T2 matchPattern when explicit taskId is deleted, got %+v", acts[4])
	}
}

func TestLoadPlanDriftWeekMsAndTrendsPhysiological(t *testing.T) {
	s, err := store.OpenFile(filepath.Join(t.TempDir(), "plan.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.EnsureSelfDevice("laptop", "linux_hyprland"); err != nil {
		t.Fatal(err)
	}

	if _, err := s.UpsertActiveStagePlan("冲刺 v1", "23:30 前关屏"); err != nil {
		t.Fatal(err)
	}
	t1, err := s.CreatePlanTask(model.PlanTask{Title: "核心开发", TargetDailyMin: 120, MatchPattern: "worklens"})
	if err != nil {
		t.Fatal(err)
	}
	t2, err := s.CreatePlanTask(model.PlanTask{Title: "阅读论文", TargetDailyMin: 60})
	if err != nil {
		t.Fatal(err)
	}

	loc := time.Local
	// Simulate current time at 2026-12-18 01:00 local -> physiological today is 2026-12-17!
	now := time.Date(2026, 12, 18, 1, 0, 0, 0, loc)

	// 3 days ago (2026-12-14 10:00-11:00): 60m on WorkLens -> counts toward T1 weekMs, NOT todayMs
	_ = s.InsertSpan(&model.Span{
		StartedAt: time.Date(2026, 12, 14, 10, 0, 0, 0, loc).UnixMilli(),
		EndedAt:   time.Date(2026, 12, 14, 11, 0, 0, 0, loc).UnixMilli(),
		App:       "code", Project: "WorkLens", Category: model.CatWork, Label: "WorkLens · 开发",
	})
	// Today (2026-12-17 14:00-15:30): 90m on WorkLens -> auto-matches T1
	_ = s.InsertSpan(&model.Span{
		StartedAt: time.Date(2026, 12, 17, 14, 0, 0, 0, loc).UnixMilli(),
		EndedAt:   time.Date(2026, 12, 17, 15, 30, 0, 0, loc).UnixMilli(),
		App:       "code", Project: "WorkLens", Category: model.CatWork, Label: "WorkLens · 开发",
	})
	// Today late night (2026-12-18 00:10-00:50): 40m unbound Bilibili -> counts toward todayDriftMs!
	_ = s.InsertSpan(&model.Span{
		StartedAt: time.Date(2026, 12, 18, 0, 10, 0, 0, loc).UnixMilli(),
		EndedAt:   time.Date(2026, 12, 18, 0, 50, 0, 0, loc).UnixMilli(),
		App:       "firefox", Site: "哔哩哔哩", Category: model.CatLeisure, Label: "哔哩哔哩",
	})
	// Bound leisure/social segment (e.g. researching social media for T2, 20m) -> MUST count toward todayInvestedMs, NOT todayDriftMs!
	_ = s.InsertSpan(&model.Span{
		StartedAt: time.Date(2026, 12, 17, 16, 0, 0, 0, loc).UnixMilli(),
		EndedAt:   time.Date(2026, 12, 17, 16, 20, 0, 0, loc).UnixMilli(),
		App:       "firefox", Site: "YouTube", Category: model.CatLeisure, Label: "课程视频", TaskID: t2.ID,
	})

	pv, err := LoadPlan(s, "", now, nil, 25)
	if err != nil {
		t.Fatal(err)
	}
	if pv.Date != "2026-12-17" {
		t.Fatalf("expected physiological date 2026-12-17 at 01:00 Dec 18, got %s", pv.Date)
	}
	if pv.TodayPlannedMs != (120+60)*60_000 {
		t.Fatalf("TodayPlannedMs = %d, want %d", pv.TodayPlannedMs, (120+60)*60_000)
	}
	if pv.TodayInvestedMs != (90+20)*60_000 {
		t.Fatalf("TodayInvestedMs = %d, want %d", pv.TodayInvestedMs, (90+20)*60_000)
	}
	if pv.TodayDriftMs != 40*60_000 {
		t.Fatalf("TodayDriftMs = %d, want %d (unbound leisure at 00:10-00:50)", pv.TodayDriftMs, 40*60_000)
	}
	if len(pv.Tasks) != 2 || pv.Tasks[0].ID != t1.ID || pv.Tasks[0].TodayMs != 90*60_000 || pv.Tasks[0].WeekMs != 150*60_000 || pv.Tasks[0].SegmentsToday != 1 {
		t.Fatalf("unexpected T1 stats: %+v", pv.Tasks)
	}
	if pv.Tasks[1].ID != t2.ID || pv.Tasks[1].TodayMs != 20*60_000 || pv.Tasks[1].WeekMs != 20*60_000 {
		t.Fatalf("unexpected T2 stats: %+v", pv.Tasks)
	}

	// Verify LoadTrends at 01:00 Dec 18 ends on 2026-12-17 with isToday=true and dayStartAt=04:00
	tr, err := LoadTrends(s, 7, now, nil, 25)
	if err != nil {
		t.Fatal(err)
	}
	last := tr.Days[len(tr.Days)-1]
	if last.Date != "2026-12-17" || !last.IsToday || last.DayStartAt != time.Date(2026, 12, 17, 4, 0, 0, 0, loc).UnixMilli() {
		t.Fatalf("unexpected last trend day: %+v", last)
	}
}

func TestBuildDayTopItemsMax8(t *testing.T) {
	loc := time.Local
	dayStart, dayEnd, _ := DayBounds("2026-12-17", loc)
	var spans []model.Span
	for i := 0; i < 12; i++ {
		st := dayStart.Add(time.Duration(5*60+i*15) * time.Minute).UnixMilli()
		en := dayStart.Add(time.Duration(5*60+i*15+10) * time.Minute).UnixMilli()
		spans = append(spans, model.Span{
			ID:        model.NewID(),
			StartedAt: st,
			EndedAt:   en,
			Category:  model.CatWork,
			Label:     "Item-" + string(rune('A'+i)),
		})
	}
	dv := BuildDay("2026-12-17", dayStart, dayEnd, dayEnd.UnixMilli(), spans, nil, nil, 25)
	if len(dv.TopItems) != 8 {
		t.Fatalf("expected topItems capped at 8, got %d", len(dv.TopItems))
	}
}

func TestMultiKeywordMatchPatternAndUnboundDrift(t *testing.T) {
	loc := time.Local
	dayStart, dayEnd, _ := DayBounds("2026-12-17", loc)
	t10 := time.Date(2026, 12, 17, 10, 0, 0, 0, loc)
	tasks := []model.PlanTask{
		{ID: "t1", PlanID: "p1", Code: "T1", Title: "资料分析", MatchPattern: "粉笔, 行测，夸克", Status: model.TaskStatusActive, SortOrder: 1},
	}
	spans := []model.Span{
		// Matches second keyword "行测" (Chinese/ASCII comma split) even though category is social -> bound, NOT drift!
		{
			ID:        "s-bound",
			StartedAt: t10.UnixMilli(),
			EndedAt:   t10.Add(30 * time.Minute).UnixMilli(),
			App:       "com.fenbi.social",
			Title:     "行测交流群",
			Category:  model.CatSocial,
			Label:     "行测",
		},
		// Unbound leisure -> counts toward UnboundDriftMs!
		{
			ID:        "s-drift",
			StartedAt: t10.Add(40 * time.Minute).UnixMilli(),
			EndedAt:   t10.Add(65 * time.Minute).UnixMilli(),
			App:       "com.ss.android.ugc.aweme",
			Title:     "抖音",
			Category:  model.CatLeisure,
			Label:     "抖音",
		},
	}
	dv := BuildDayWithTasks("2026-12-17", dayStart, dayEnd, dayEnd.UnixMilli(), spans, nil, tasks, nil, 25)
	if got := UnboundDriftMs(dv); got != 25*60_000 {
		t.Fatalf("UnboundDriftMs = %d, want %d (bound social segment must not count as drift)", got, 25*60_000)
	}
	var boundFound bool
	for _, seg := range dv.Segments {
		if seg.ID == "s-bound" && seg.TaskID == "t1" {
			boundFound = true
		}
	}
	if !boundFound {
		t.Fatalf("expected s-bound to match multi-keyword MatchPattern and bind to t1, got %+v", dv.Segments)
	}
}
