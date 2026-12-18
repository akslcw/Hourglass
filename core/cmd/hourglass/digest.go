package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os/exec"
	"strings"
)

func cmdNotifyDigest(args []string) error {
	fs := flag.NewFlagSet("notify-digest", flag.ContinueOnError)
	addr := fs.String("addr", defaultAddr, "daemon HTTP address")
	if err := fs.Parse(args); err != nil {
		return err
	}

	tlRaw, err := daemonRequest(http.MethodGet, *addr, "/api/timeline", nil)
	if err != nil {
		return err
	}
	var tl struct {
		ActiveMs     int64 `json:"activeMs"`
		DeviceTotals []struct {
			DeviceName string `json:"deviceName"`
			Platform   string `json:"platform"`
			DurationMs int64  `json:"durationMs"`
		} `json:"deviceTotals"`
	}
	if err := json.Unmarshal(tlRaw, &tl); err != nil {
		return err
	}
	if tl.ActiveMs < 60_000 {
		return nil
	}

	var parts []string
	parts = append(parts, "今日屏幕 "+formatDigestDur(tl.ActiveMs))
	if len(tl.DeviceTotals) > 1 {
		var devParts []string
		for _, d := range tl.DeviceTotals {
			name := d.DeviceName
			if name == "" {
				if strings.HasPrefix(d.Platform, "android") {
					name = "手机"
				} else {
					name = "电脑"
				}
			}
			devParts = append(devParts, fmt.Sprintf("%s %s", name, formatDigestShort(d.DurationMs)))
		}
		parts[0] += "（" + strings.Join(devParts, " · ") + "）"
	}

	if plRaw, err := daemonRequest(http.MethodGet, *addr, "/api/plan", nil); err == nil {
		var pl struct {
			TodayPlannedMs  int64 `json:"todayPlannedMs"`
			TodayInvestedMs int64 `json:"todayInvestedMs"`
		}
		if json.Unmarshal(plRaw, &pl) == nil && (pl.TodayPlannedMs > 0 || pl.TodayInvestedMs > 0) {
			if pl.TodayPlannedMs > 0 {
				parts = append(parts, fmt.Sprintf("计划推进 %s / %s", formatDigestShort(pl.TodayInvestedMs), formatDigestShort(pl.TodayPlannedMs)))
			} else {
				parts = append(parts, fmt.Sprintf("计划推进 %s", formatDigestShort(pl.TodayInvestedMs)))
			}
		}
	}

	body := strings.Join(parts, "，") + "。点击顶部栏沙漏可查看今日复盘。"
	if path, err := exec.LookPath("notify-send"); err == nil {
		return exec.Command(path, "-a", "沙漏 Hourglass", "-u", "low", "今日时间小结", body).Run()
	}
	fmt.Println(body)
	return nil
}

func formatDigestDur(ms int64) string {
	totalMin := ms / 60_000
	h := totalMin / 60
	m := totalMin % 60
	if h > 0 && m > 0 {
		return fmt.Sprintf("%d 小时 %d 分", h, m)
	}
	if h > 0 {
		return fmt.Sprintf("%d 小时", h)
	}
	return fmt.Sprintf("%d 分钟", m)
}

func formatDigestShort(ms int64) string {
	totalMin := ms / 60_000
	if totalMin <= 0 {
		return "<1m"
	}
	h := totalMin / 60
	m := totalMin % 60
	if h > 0 && m > 0 {
		return fmt.Sprintf("%dh %dm", h, m)
	}
	if h > 0 {
		return fmt.Sprintf("%dh", h)
	}
	return fmt.Sprintf("%dm", m)
}
