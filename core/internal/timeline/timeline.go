// Package timeline builds the daily timeline view and multi-day trend summaries.
package timeline

import (
	"fmt"
	"sort"
	"time"

	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/store"
)

const (
	// MergeGapMs is the maximum gap between two consecutive same-label activity
	// spans that will be merged into a single timeline segment (< 2 min).
	MergeGapMs int64 = 2 * 60 * 1000

	DefaultOfflineGapMinutes = 25
)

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
	DevicePlatform string      `json:"devicePlatform"`
	Fragments      int         `json:"fragments"`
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

// DayView matches GET /api/timeline?date=YYYY-MM-DD.
type DayView struct {
	Date          string          `json:"date"`
	Segments      []Segment       `json:"segments"`
	Totals        []CategoryTotal `json:"totals"`
	TopItems      []TopItem       `json:"topItems"`
	FirstActiveAt *int64          `json:"firstActiveAt"`
	LastActiveAt  *int64          `json:"lastActiveAt"`
	ActiveMs      int64           `json:"activeMs"`
	OfflineMs     int64           `json:"offlineMs"`
}

// TrendDay matches one element of GET /api/trends.
type TrendDay struct {
	Date          string          `json:"date"`
	Totals        []CategoryTotal `json:"totals"`
	FirstActiveAt *int64          `json:"firstActiveAt"`
	LastActiveAt  *int64          `json:"lastActiveAt"`
	ActiveMs      int64           `json:"activeMs"`
}

// Trends matches GET /api/trends?days=N.
type Trends struct {
	Days []TrendDay `json:"days"`
}

// DayBounds parses YYYY-MM-DD in loc and returns [start, end) of that calendar day.
func DayBounds(dateStr string, loc *time.Location) (time.Time, time.Time, error) {
	if loc == nil {
		loc = time.Local
	}
	t, err := time.ParseInLocation("2006-01-02", dateStr, loc)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("invalid date %q: %w", dateStr, err)
	}
	return t, t.AddDate(0, 0, 1), nil
}

// LoadDay loads spans and life entries from s and builds a DayView for dateStr.
func LoadDay(s *store.Store, dateStr string, now time.Time, openSpan *model.Span, offlineGapMinutes int) (DayView, error) {
	dayStart, dayEnd, err := DayBounds(dateStr, time.Local)
	if err != nil {
		return DayView{}, err
	}
	startMs := dayStart.UnixMilli()
	endMs := dayEnd.UnixMilli()

	spans, err := s.SpansInRange(startMs, endMs)
	if err != nil {
		return DayView{}, err
	}
	life, err := s.LifeEntriesInRange(startMs, endMs)
	if err != nil {
		return DayView{}, err
	}

	// Merge or append today's live open span with endedAt = now.
	if openSpan != nil {
		nowMs := now.UnixMilli()
		if openSpan.StartedAt < endMs && nowMs > startMs {
			live := *openSpan
			if nowMs > live.EndedAt {
				live.EndedAt = nowMs
			}
			replaced := false
			for i := range spans {
				if spans[i].ID == live.ID {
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

	platforms := s.DevicePlatforms()
	return BuildDay(dateStr, dayStart, dayEnd, now.UnixMilli(), spans, life, platforms, offlineGapMinutes), nil
}

// LoadTrends computes TrendDay entries for the last `days` calendar days ending
// on `now` (oldest first).
func LoadTrends(s *store.Store, days int, now time.Time, openSpan *model.Span, offlineGapMinutes int) (Trends, error) {
	if days <= 0 {
		days = 7
	}
	if days > 90 {
		days = 90
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	out := make([]TrendDay, 0, days)
	for i := days - 1; i >= 0; i-- {
		d := today.AddDate(0, 0, -i)
		dateStr := d.Format("2006-01-02")
		var open *model.Span
		if i == 0 {
			open = openSpan
		}
		dv, err := LoadDay(s, dateStr, now, open, offlineGapMinutes)
		if err != nil {
			return Trends{}, err
		}
		out = append(out, TrendDay{
			Date:          dv.Date,
			Totals:        dv.Totals,
			FirstActiveAt: dv.FirstActiveAt,
			LastActiveAt:  dv.LastActiveAt,
			ActiveMs:      dv.ActiveMs,
		})
	}
	return Trends{Days: out}, nil
}

// BuildDay is a pure builder for DayView given spans and life entries for one day.
func BuildDay(
	dateStr string,
	dayStart, dayEnd time.Time,
	nowMs int64,
	spans []model.Span,
	life []model.LifeEntry,
	devicePlatforms map[string]string,
	offlineGapMinutes int,
) DayView {
	if offlineGapMinutes <= 0 {
		offlineGapMinutes = DefaultOfflineGapMinutes
	}
	startMs := dayStart.UnixMilli()
	endMs := dayEnd.UnixMilli()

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

	// 2. Merge consecutive same-label activity spans with gaps < 2 min.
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
		if n := len(actSegs); n > 0 {
			prev := &actSegs[n-1]
			gap := c.start - prev.EndedAt
			if prev.Label == lbl && prev.Category == cat && gap < MergeGapMs {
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
			DevicePlatform: c.plat,
			Fragments:      1,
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
		cursor := startMs
		emitGap := func(gStart, gEnd int64) {
			if gEnd > horizon {
				gEnd = horizon
			}
			if gEnd-gStart < gapThreshold {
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
				emitGap(cursor, seg.StartedAt)
			}
			if seg.EndedAt > cursor {
				cursor = seg.EndedAt
			}
		}
		if horizon > cursor {
			emitGap(cursor, horizon)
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

	// 6. Totals (excl. offline), topItems (max 8), activeMs, first/lastActiveAt.
	catTotals := map[string]int64{}
	type itemKey struct{ cat, label string }
	itemTotals := map[itemKey]int64{}
	var activeMs int64
	var firstActive, lastActive *int64

	for _, seg := range covered {
		catTotals[seg.Category] += seg.DurationMs
		itemTotals[itemKey{seg.Category, seg.Label}] += seg.DurationMs
		if seg.Kind == "activity" {
			activeMs += seg.DurationMs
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
		Segments:      allSegs,
		Totals:        totals,
		TopItems:      topItems,
		FirstActiveAt: firstActive,
		LastActiveAt:  lastActive,
		ActiveMs:      activeMs,
		OfflineMs:     offlineMs,
	}
}

func suggestForGap(dayStart time.Time, gStart, gEnd int64) *Suggestion {
	dur := time.Duration(gEnd-gStart) * time.Millisecond
	at := func(h, m int) int64 {
		return dayStart.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute).UnixMilli()
	}
	overlaps := func(a1, a2, b1, b2 int64) bool {
		return a1 < b2 && b1 < a2
	}

	// Gap overlapping 00:00–07:00 and >= 3h -> sleep
	if dur >= 3*time.Hour && overlaps(gStart, gEnd, at(0, 0), at(7, 0)) {
		return &Suggestion{
			Category: model.CatSleep,
			Label:    "睡眠",
			Reason:   "夜间长时间离开屏幕",
		}
	}
	// Gap >= 40min around 11:30–13:30 -> lunch
	if dur >= 40*time.Minute && overlaps(gStart, gEnd, at(11, 30), at(13, 30)) {
		return &Suggestion{
			Category: model.CatMeal,
			Label:    "午饭",
			Reason:   "午间离开屏幕",
		}
	}
	// Gap >= 40min around 17:30–19:30 -> dinner
	if dur >= 40*time.Minute && overlaps(gStart, gEnd, at(17, 30), at(19, 30)) {
		return &Suggestion{
			Category: model.CatMeal,
			Label:    "晚饭",
			Reason:   "傍晚离开屏幕",
		}
	}
	return nil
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
