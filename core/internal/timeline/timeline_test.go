package timeline

import (
	"testing"
	"time"

	"github.com/akslcw/hourglass/internal/model"
)

func TestBuildDayMergeOfflineSuggestionsAndTotals(t *testing.T) {
	loc := time.Local
	dayStart := time.Date(2026, 12, 17, 0, 0, 0, 0, loc)
	dayEnd := dayStart.AddDate(0, 0, 1)
	clock := func(h, m int) int64 {
		return dayStart.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute).UnixMilli()
	}

	spans := []model.Span{
		// Two consecutive WorkLens spans 1 minute apart -> MUST merge (fragments=2)
		{ID: "s1", StartedAt: clock(8, 30), EndedAt: clock(9, 30), App: "code", Title: "a.go", Category: model.CatWork, Label: "WorkLens · 开发", Platform: "linux_hyprland"},
		{ID: "s2", StartedAt: clock(9, 31), EndedAt: clock(11, 45), App: "code", Title: "b.go", Category: model.CatWork, Label: "WorkLens · 开发", Platform: "linux_hyprland"},
		// Lunch gap 11:45 - 13:10 (85m, overlaps 11:30-13:30) -> offline with meal suggestion
		{ID: "s3", StartedAt: clock(13, 10), EndedAt: clock(17, 45), App: "firefox", Title: "GitHub", Category: model.CatWork, Label: "GitHub", Platform: "linux_hyprland"},
		// Dinner gap 17:45 - 19:00 covered by life entry -> NO offline gap!
		{ID: "s4", StartedAt: clock(19, 0), EndedAt: clock(20, 30), App: "firefox", Title: "抖音", Category: model.CatLeisure, Label: "抖音", Platform: "linux_hyprland"},
	}
	life := []model.LifeEntry{
		{ID: "l1", StartedAt: clock(17, 45), EndedAt: clock(19, 0), Category: model.CatMeal, Title: "晚饭", Note: "火锅", Source: model.SourceManual},
	}

	// Simulate "now" at 21:30 (leaves 60m trailing offline gap 20:30-21:30, no meal/sleep suggestion)
	dv := BuildDay("2026-12-17", dayStart, dayEnd, clock(21, 30), spans, life, nil, 25)

	// Expect:
	// 0: offline 00:00-08:30 (sleep suggestion)
	// 1: activity 08:30-11:45 (merged WorkLens, fragments=2)
	// 2: offline 11:45-13:10 (meal suggestion)
	// 3: activity 13:10-17:45 (GitHub)
	// 4: life 17:45-19:00 (晚饭)
	// 5: activity 19:00-20:30 (抖音)
	// 6: offline 20:30-21:30 (suggestion=nil)
	if len(dv.Segments) != 7 {
		t.Fatalf("expected 7 segments, got %d: %+v", len(dv.Segments), dv.Segments)
	}

	if dv.Segments[0].Kind != "offline" || dv.Segments[0].Suggestion == nil || dv.Segments[0].Suggestion.Category != model.CatSleep {
		t.Fatalf("seg 0 expected sleep suggestion, got %+v", dv.Segments[0])
	}
	if dv.Segments[1].Kind != "activity" || dv.Segments[1].Fragments != 2 || dv.Segments[1].Title != "b.go" {
		t.Fatalf("seg 1 expected merged 2 fragments (longest title b.go), got %+v", dv.Segments[1])
	}
	if dv.Segments[2].Kind != "offline" || dv.Segments[2].Suggestion == nil || dv.Segments[2].Suggestion.Category != model.CatMeal {
		t.Fatalf("seg 2 expected lunch meal suggestion, got %+v", dv.Segments[2])
	}
	if dv.Segments[4].Kind != "life" || dv.Segments[4].Note != "火锅" {
		t.Fatalf("seg 4 expected life entry with note, got %+v", dv.Segments[4])
	}
	if dv.Segments[6].Kind != "offline" || dv.Segments[6].Suggestion != nil {
		t.Fatalf("seg 6 expected trailing offline with nil suggestion, got %+v", dv.Segments[6])
	}

	// Totals exclude offline and sorted descending: work > leisure > meal
	if len(dv.Totals) != 3 || dv.Totals[0].Category != model.CatWork || dv.Totals[1].Category != model.CatLeisure || dv.Totals[2].Category != model.CatMeal {
		t.Fatalf("unexpected totals: %+v", dv.Totals)
	}
	if dv.FirstActiveAt == nil || *dv.FirstActiveAt != clock(8, 30) {
		t.Fatalf("unexpected firstActiveAt: %v", dv.FirstActiveAt)
	}
	if dv.LastActiveAt == nil || *dv.LastActiveAt != clock(20, 30) {
		t.Fatalf("unexpected lastActiveAt: %v", dv.LastActiveAt)
	}
}

func TestBuildDayTopItemsMax8(t *testing.T) {
	loc := time.Local
	dayStart := time.Date(2026, 12, 17, 0, 0, 0, 0, loc)
	dayEnd := dayStart.AddDate(0, 0, 1)
	var spans []model.Span
	for i := 0; i < 12; i++ {
		st := dayStart.Add(time.Duration(9*60+i*15) * time.Minute).UnixMilli()
		en := dayStart.Add(time.Duration(9*60+i*15+10) * time.Minute).UnixMilli()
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
