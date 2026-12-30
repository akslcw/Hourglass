package timeline

import (
	"fmt"
	"sync"
	"unsafe"

	"github.com/akslcw/hourglass/internal/store"
)

type dayCacheKey struct {
	storePtr   uintptr
	rev        uint64
	dateStr    string
	offlineGap int
	liveKey    string
}

var (
	dayCacheMu sync.RWMutex
	dayCache   = make(map[dayCacheKey]DayView, 32)
)

const maxDayCacheEntries = 32

func makeDayCacheKey(s *store.Store, dateStr string, offlineGap int, startMs, endMs, nowMs int64, openSpanID string, openStartedAt int64) dayCacheKey {
	liveKey := ""
	if openSpanID != "" {
		cappedEnd := minInt64(endMs, nowMs)
		if openStartedAt < cappedEnd && cappedEnd > startMs {
			// Bucket active open-span end timestamp into 15-second windows so high-frequency
			// UI polls within 15s reuse the exact computed DayView with 0 SQL and 0 allocations.
			liveKey = fmt.Sprintf("%s:%d", openSpanID, cappedEnd/15_000)
		}
	}
	return dayCacheKey{
		storePtr:   uintptr(unsafe.Pointer(s)),
		rev:        s.Revision(),
		dateStr:    dateStr,
		offlineGap: offlineGap,
		liveKey:    liveKey,
	}
}

func getCachedDay(k dayCacheKey) (DayView, bool) {
	dayCacheMu.RLock()
	dv, ok := dayCache[k]
	dayCacheMu.RUnlock()
	return dv, ok
}

func putCachedDay(k dayCacheKey, dv DayView) {
	dayCacheMu.Lock()
	if len(dayCache) >= maxDayCacheEntries {
		// Simple bounded reset when full (32 entries easily holds 7 days x 4 views).
		clear(dayCache)
	}
	dayCache[k] = dv
	dayCacheMu.Unlock()
}
