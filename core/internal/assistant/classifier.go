package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/akslcw/hourglass/internal/model"
)

// ClassifiedAppItem summarizes one app reclassified by AI.
type ClassifiedAppItem struct {
	App      string `json:"app"`
	Label    string `json:"label"`
	Category string `json:"category"`
	Updated  int    `json:"updatedSpans"`
}

// ClassifyAIResult is returned by POST /api/classify/ai.
type ClassifyAIResult struct {
	Classified []ClassifiedAppItem `json:"classified"`
	TotalSpans int                 `json:"totalUpdatedSpans"`
	UsedAI     bool                `json:"usedAi"`
}

// builtinAppHints provides fast zero-latency fallback classification for common
// Chinese mobile & Linux desktop apps when AI is unconfigured or offline.
var builtinAppHints = map[string]string{
	"com.ss.android.ugc.aweme":     model.CatLeisure, // 抖音
	"com.ss.android.ugc.aweme.lite": model.CatLeisure,
	"com.xingin.xhs":               model.CatSocial,  // 小红书
	"tv.danmaku.bili":              model.CatLeisure, // B站
	"moe.tsuna.tsukimi":            model.CatLeisure, // Tsukimi Emby
	"com.oplus.aipaper":            model.CatStudy,   // OPPO 笔记
	"org.omarchy.terminal":         model.CatWork,    // Omarchy Terminal
	"clash-verge":                  model.CatTools,
	"com.autonavi.minimap":         model.CatTools,
	"com.fenbi":                    model.CatStudy,
}

// ClassifyOtherAppsWithAI inspects recent activity_spans stuck in category='other',
// sends ONLY their app IDs and display labels (never private window titles) to AI,
// persists learned RuleCategory rules (synced across devices), and backfills existing spans.
func (svc *Service) ClassifyOtherAppsWithAI(ctx context.Context) (ClassifyAIResult, error) {
	sinceMs := time.Now().AddDate(0, 0, -14).UnixMilli()
	rows, err := svc.store.DB().Query(`
SELECT app, MAX(label) AS lbl, SUM(ended_at - started_at) AS dur
FROM activity_spans
WHERE deleted=0 AND category='other' AND started_at >= ? AND app != ''
GROUP BY app
HAVING dur >= 30000
ORDER BY dur DESC
LIMIT 30`, sinceMs)
	if err != nil {
		return ClassifyAIResult{}, err
	}
	type candidate struct {
		app   string
		label string
		durMs int64
	}
	var cands []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.app, &c.label, &c.durMs); err == nil {
			cands = append(cands, c)
		}
	}
	rows.Close()
	if len(cands) == 0 {
		return ClassifyAIResult{Classified: []ClassifiedAppItem{}}, nil
	}

	decisions := map[string]string{}
	usedAI := false

	cfg := LoadConfig(svc.store)
	if cfg.Configured() {
		var b strings.Builder
		b.WriteString("请将以下未分类的应用（app ID 与显示名）判断归入最合适的分类。\n")
		b.WriteString("可选分类只有 6 个：work（开发/办公/终端）、study（刷题/网课/笔记/阅读）、leisure（短视频/影视/动漫/游戏/娱乐，如抖音、B站、Tsukimi）、social（聊天/社区/X/小红书）、tools（系统设置/代理/地图/工具）、other（实在无法判断）。\n")
		b.WriteString("注意：浏览器（firefox/chromium/chrome）如果无法确认用途请保持 other，不要强行归为娱乐；短视频和影视播放器（如抖音、Tsukimi）必须归为 leisure。\n")
		b.WriteString("只返回一个 JSON 对象：{\"items\":[{\"app\":\"原样app字段\",\"category\":\"work|study|leisure|social|tools|other\"}]}\n\n应用列表：\n")
		for _, c := range cands {
			b.WriteString(fmt.Sprintf("- app=%q label=%q (%dm)\n", c.app, c.label, c.durMs/60000))
		}
		if raw, err := svc.callChat(ctx, cfg, []ChatMessage{
			{Role: "system", Content: "你是一个精准的应用分类器，只输出严格 JSON。"},
			{Role: "user", Content: b.String()},
		}, 800); err == nil {
			if js := extractJSONObject(raw); js != "" {
				var parsed struct {
					Items []struct {
						App      string `json:"app"`
						Category string `json:"category"`
					} `json:"items"`
				}
				if json.Unmarshal([]byte(js), &parsed) == nil && len(parsed.Items) > 0 {
					usedAI = true
					for _, it := range parsed.Items {
						cat := strings.TrimSpace(it.Category)
						if cat != "" && cat != model.CatOther && model.ValidCategory(cat) {
							decisions[it.App] = cat
						}
					}
				}
			}
		}
	}

	// Merge deterministic hints for any well-known apps still unmatched
	for _, c := range cands {
		if _, ok := decisions[c.app]; ok {
			continue
		}
		appL := strings.ToLower(c.app)
		lblL := strings.ToLower(c.label)
		if cat, ok := builtinAppHints[appL]; ok {
			decisions[c.app] = cat
			continue
		}
		switch {
		case strings.Contains(appL, "douyin") || strings.Contains(appL, "aweme") || strings.Contains(lblL, "抖音") || strings.Contains(appL, "tsukimi") || strings.Contains(appL, "bili"):
			decisions[c.app] = model.CatLeisure
		case strings.Contains(appL, "chrome-x.com") || strings.Contains(appL, "twitter") || strings.Contains(lblL, "小红书"):
			decisions[c.app] = model.CatSocial
		case strings.Contains(appL, "terminal") || strings.Contains(appL, "vscode") || strings.Contains(appL, "cursor"):
			decisions[c.app] = model.CatWork
		case strings.Contains(appL, "fenbi") || strings.Contains(lblL, "粉笔") || strings.Contains(lblL, "笔记"):
			decisions[c.app] = model.CatStudy
		case strings.Contains(appL, "clash") || strings.Contains(appL, "ota") || strings.Contains(appL, "minimap"):
			decisions[c.app] = model.CatTools
		}
	}

	existingRules, _ := svc.store.ListRules()
	hasRule := map[string]bool{}
	for _, r := range existingRules {
		if r.RuleType == model.RuleCategory && r.MatchField == model.MatchApp {
			hasRule[strings.ToLower(r.Pattern)] = true
		}
	}

	res := ClassifyAIResult{
		Classified: []ClassifiedAppItem{},
		UsedAI:     usedAI,
	}
	for _, c := range cands {
		cat, ok := decisions[c.app]
		if !ok || cat == model.CatOther {
			continue
		}
		// Never override generic browsers at app-level
		appL := strings.ToLower(c.app)
		if appL == "firefox" || appL == "chromium" || appL == "chrome" || appL == "msedge" {
			continue
		}
		if !hasRule[appL] {
			_, _ = svc.store.CreateRule(model.Rule{
				RuleType:   model.RuleCategory,
				MatchField: model.MatchApp,
				Pattern:    c.app,
				Category:   cat,
				Label:      c.label,
			})
			hasRule[appL] = true
		}
		updated, err := svc.store.ReclassifyOtherSpansByApp(c.app, cat)
		if err != nil {
			continue
		}
		res.Classified = append(res.Classified, ClassifiedAppItem{
			App:      c.app,
			Label:    c.label,
			Category: cat,
			Updated:  updated,
		})
		res.TotalSpans += updated
	}
	return res, nil
}
