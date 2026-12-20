package timeline

import (
	"sort"
	"strings"
)

// AppSummary aggregates all usage of one canonical app/module across all devices,
// sorted descending by TotalMs so Web and Android render the exact same duration-ranked list.
type AppSummary struct {
	Key          string        `json:"key"`
	Label        string        `json:"label"`
	Category     string        `json:"category"`
	PrimaryApp   string        `json:"primaryApp"`
	TotalMs      int64         `json:"totalMs"`
	SessionCount int           `json:"sessionCount"`
	Devices      []DeviceTotal `json:"devices"`
	Segments     []Segment     `json:"segments"`
}

type canonicalRule struct {
	key     string
	display string
	needles []string
}

var canonicalApps = []canonicalRule{
	{"bilibili", "哔哩哔哩", []string{"bilibili", "tv.danmaku.bili", "哔哩哔哩", "b站"}},
	{"wechat", "微信", []string{"com.tencent.mm", "wechat", "weixin", "微信"}},
	{"weread", "微信读书", []string{"weread", "微信读书"}},
	{"zhihu", "知乎", []string{"zhihu", "知乎"}},
	{"xiaohongshu", "小红书", []string{"xiaohongshu", "xingin.xhs", "小红书"}},
	{"douyin", "抖音", []string{"douyin", "aweme", "抖音"}},
	{"youtube", "YouTube", []string{"youtube"}},
	{"github", "GitHub", []string{"github"}},
	{"telegram", "Telegram", []string{"telegram"}},
	{"discord", "Discord", []string{"discord"}},
	{"x", "X", []string{"twitter", "x.com"}},
	{"vscode", "VS Code", []string{"visual studio code", "vs code", "vscode"}},
	{"netease-music", "网易云音乐", []string{"cloudmusic", "netease", "网易云音乐"}},
	{"spotify", "Spotify", []string{"spotify"}},
	{"obsidian", "Obsidian", []string{"obsidian"}},
	{"notion", "Notion", []string{"notion"}},
	{"qq", "QQ", []string{"mobileqq", "tencent.qq", "linuxqq"}},
	{"feishu", "飞书", []string{"feishu", "lark", "飞书"}},
	{"chrome", "Chrome", []string{"google-chrome", "com.android.chrome", "chromium"}},
	{"firefox", "Firefox", []string{"firefox"}},
}

// CanonicalAppLabel normalizes Linux desktop/browser labels and Android package/app labels
// so usage of the same service across Linux, Phone, and Tablet merges into a single module.
func CanonicalAppLabel(app, label, site string) (key, display string) {
	hay := strings.ToLower(strings.TrimSpace(app + " " + label + " " + site))
	// Check exact "code" for VS Code separately so it doesn't match unrelated words.
	appL := strings.ToLower(strings.TrimSpace(app))
	if appL == "code" || appL == "code-oss" {
		return "vscode", "VS Code"
	}
	for _, r := range canonicalApps {
		for _, n := range r.needles {
			if strings.Contains(hay, n) {
				// Avoid matching "微信" when it's actually "微信读书"
				if r.key == "wechat" && (strings.Contains(hay, "weread") || strings.Contains(hay, "读书")) {
					continue
				}
				return r.key, r.display
			}
		}
	}
	disp := strings.TrimSpace(label)
	if disp == "" {
		disp = strings.TrimSpace(app)
	}
	if disp == "" {
		disp = "未命名应用"
	}
	return strings.ToLower(disp), disp
}

func buildAppSummaries(actSegs []Segment) []AppSummary {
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
		cs, ce := ivs[0].start, ivs[0].end
		for _, iv := range ivs[1:] {
			if iv.start <= ce {
				if iv.end > ce {
					ce = iv.end
				}
			} else {
				total += ce - cs
				cs, ce = iv.start, iv.end
			}
		}
		total += ce - cs
		return total
	}

	type bucket struct {
		key         string
		label       string
		primaryApp  string
		catDur      map[string]int64
		allIvs      []interval
		devIvs      map[string][]interval
		devName     map[string]string
		devPlatform map[string]string
		segs        []Segment
	}

	buckets := map[string]*bucket{}
	for _, seg := range actSegs {
		k, disp := CanonicalAppLabel(seg.App, seg.Label, seg.Site)
		b, ok := buckets[k]
		if !ok {
			b = &bucket{
				key:         k,
				label:       disp,
				primaryApp:  seg.App,
				catDur:      map[string]int64{},
				devIvs:      map[string][]interval{},
				devName:     map[string]string{},
				devPlatform: map[string]string{},
			}
			buckets[k] = b
		}
		// Prefer Android package or non-empty app name if primaryApp is empty
		if b.primaryApp == "" && seg.App != "" {
			b.primaryApp = seg.App
		}
		// Keep Android package name if available so Android can render real app icons!
		if strings.HasPrefix(seg.DevicePlatform, "android") && strings.Contains(seg.App, ".") {
			b.primaryApp = seg.App
		}
		b.catDur[seg.Category] += seg.DurationMs
		b.allIvs = append(b.allIvs, interval{seg.StartedAt, seg.EndedAt})

		devKey := seg.DeviceID
		if devKey == "" {
			devKey = "_local"
		}
		b.devIvs[devKey] = append(b.devIvs[devKey], interval{seg.StartedAt, seg.EndedAt})
		if b.devPlatform[devKey] == "" {
			b.devPlatform[devKey] = seg.DevicePlatform
		}
		if b.devName[devKey] == "" && seg.DeviceName != "" {
			b.devName[devKey] = seg.DeviceName
		}
		b.segs = append(b.segs, seg)
	}

	out := make([]AppSummary, 0, len(buckets))
	for _, b := range buckets {
		total := unionMs(b.allIvs)
		if total <= 0 {
			continue
		}
		bestCat := "other"
		var bestCatDur int64 = -1
		for c, d := range b.catDur {
			if d > bestCatDur || (d == bestCatDur && c < bestCat) {
				bestCat = c
				bestCatDur = d
			}
		}

		devs := make([]DeviceTotal, 0, len(b.devIvs))
		for devKey, ivs := range b.devIvs {
			d := unionMs(ivs)
			if d <= 0 {
				continue
			}
			id := devKey
			if id == "_local" {
				id = ""
			}
			devs = append(devs, DeviceTotal{
				DeviceID:   id,
				DeviceName: b.devName[devKey],
				Platform:   b.devPlatform[devKey],
				DurationMs: d,
			})
		}
		sort.Slice(devs, func(i, j int) bool {
			if devs[i].DurationMs != devs[j].DurationMs {
				return devs[i].DurationMs > devs[j].DurationMs
			}
			return devs[i].DeviceID < devs[j].DeviceID
		})

		sort.Slice(b.segs, func(i, j int) bool {
			if b.segs[i].StartedAt != b.segs[j].StartedAt {
				return b.segs[i].StartedAt < b.segs[j].StartedAt
			}
			return b.segs[i].EndedAt < b.segs[j].EndedAt
		})

		out = append(out, AppSummary{
			Key:          b.key,
			Label:        b.label,
			Category:     bestCat,
			PrimaryApp:   b.primaryApp,
			TotalMs:      total,
			SessionCount: len(b.segs),
			Devices:      devs,
			Segments:     b.segs,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].TotalMs != out[j].TotalMs {
			return out[i].TotalMs > out[j].TotalMs
		}
		return out[i].Label < out[j].Label
	})
	return out
}
