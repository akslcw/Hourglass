package timeline

import (
	"testing"
	"time"

	"github.com/akslcw/hourglass/internal/model"
)

func TestBuildDayMultiDeviceUnionNoDoubleCount(t *testing.T) {
	loc := time.Local
	dayStart := time.Date(2026, 12, 18, DayRolloverHour, 0, 0, 0, loc)
	dayEnd := dayStart.AddDate(0, 0, 1)
	t1400 := time.Date(2026, 12, 18, 14, 0, 0, 0, loc).UnixMilli()
	t1420 := time.Date(2026, 12, 18, 14, 20, 0, 0, loc).UnixMilli()
	t1405 := time.Date(2026, 12, 18, 14, 5, 0, 0, loc).UnixMilli()
	t1425 := time.Date(2026, 12, 18, 14, 25, 0, 0, loc).UnixMilli()

	spans := []model.Span{
		{
			ID:        "pc-1",
			DeviceID:  "dev-pc",
			StartedAt: t1400,
			EndedAt:   t1420,
			App:       "code",
			Label:     "VS Code",
			Category:  model.CatWork,
			Platform:  "linux_hyprland",
		},
		{
			ID:        "phone-1",
			DeviceID:  "dev-android",
			StartedAt: t1405,
			EndedAt:   t1425,
			App:       "com.bilibili.app",
			Label:     "Bilibili",
			Category:  model.CatLeisure,
			Platform:  "android",
		},
	}

	dv := BuildDay("2026-12-18", dayStart, dayEnd, t1425, spans, nil, map[string]string{
		"dev-pc":      "linux_hyprland",
		"dev-android": "android",
	}, 25)

	// Union of [14:00, 14:20] and [14:05, 14:25] is 25 minutes, NOT 40 minutes.
	wantActive := int64(25 * 60 * 1000)
	if dv.ActiveMs != wantActive {
		t.Fatalf("ActiveMs = %d, want %d (union without double-counting)", dv.ActiveMs, wantActive)
	}
	if len(dv.DeviceTotals) != 2 {
		t.Fatalf("DeviceTotals len = %d, want 2", len(dv.DeviceTotals))
	}
	for _, dt := range dv.DeviceTotals {
		if dt.DurationMs != 20*60*1000 {
			t.Fatalf("device %s duration = %d, want 20m", dt.DeviceID, dt.DurationMs)
		}
	}
}
