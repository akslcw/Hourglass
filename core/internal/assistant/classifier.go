package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/timeline"
)

// ClassifiedAppItem summarizes one app/site reclassified by the task-aware AI classifier.
type ClassifiedAppItem struct {
	App      string `json:"app"`
	Site     string `json:"site,omitempty"`
	Label    string `json:"label"`
	Category string `json:"category"`
	TaskCode string `json:"taskCode,omitempty"`
	Reason   string `json:"reason,omitempty"`
	Updated  int    `json:"updatedSpans"`
}

// ClassifyAIResult is returned by POST /api/classify/ai.
type ClassifyAIResult struct {
	Classified []ClassifiedAppItem `json:"classified"`
	TotalSpans int                 `json:"totalUpdatedSpans"`
	UsedAI     bool                `json:"usedAi"`
}

// builtinAppHints provides fast zero-latency fallback classification for common
// Chinese mobile, Windows, and Linux apps when AI is unconfigured or offline.
var builtinAppHints = map[string]string{
	"com.ss.android.ugc.aweme":      model.CatLeisure, // 抖音
	"com.ss.android.ugc.aweme.lite": model.CatLeisure,
	"com.phoenix.read":              model.CatLeisure, // 红果免费短剧 (package name contains .read!)
	"tslgame":                       model.CatLeisure, // PUBG / 绝地求生
	"narakabladepoint":              model.CatLeisure, // 永劫无间
	"com.max.xiaoheihe":             model.CatSocial,  // 小黑盒游戏社区
	"com.xingin.xhs":                model.CatSocial,  // 小红书
	"tv.danmaku.bili":               model.CatLeisure, // B站
	"moe.tsuna.tsukimi":             model.CatLeisure, // Tsukimi Emby
	"com.oplus.aipaper":             model.CatStudy,   // OPPO 笔记
	"org.omarchy.terminal":          model.CatWork,    // Omarchy Terminal
	"folio":                         model.CatStudy,   // Folio PDF/e-book reader
	"clash-verge":                   model.CatTools,
	"com.autonavi.minimap":          model.CatTools,
	"explorer":                      model.CatTools,
	"com.fenbi":                     model.CatStudy,
}

func isGenericBrowser(appL string) bool {
	switch appL {
	case "firefox", "chromium", "chrome", "msedge", "brave", "safari",
		"com.microsoft.emmx", "com.android.chrome", "org.mozilla.firefox":
		return true
	default:
		return false
	}
}

func isWorkTask(t model.PlanTask) bool {
	combined := strings.ToLower(t.GroupName + " " + t.Title)
	for _, kw := range []string{"开发", "软件", "代码", "编程", "工程", "项目", "工作", "code", "dev", "work"} {
		if strings.Contains(combined, kw) {
			return true
		}
	}
	return false
}

// ClassifyOtherAppsWithAI inspects recent activity_spans (both category='other' and
// top active apps/sites) in the context of the user's active StagePlan, PlanTasks, and
// today's DailyBlocks. It asks AI (with a task-aware deterministic fallback) whether each
// app/site serves the user's goals (work/study) or is distraction/entertainment (leisure/social)
// or utility (tools), persists learned category rules, and reclassifies recent spans.
func (svc *Service) ClassifyOtherAppsWithAI(ctx context.Context) (ClassifyAIResult, error) {
	sinceMs := time.Now().AddDate(0, 0, -14).UnixMilli()
	rows, err := svc.store.DB().Query(`
SELECT app, site, lbl, category, dur FROM (
  SELECT app, COALESCE(site, '') AS site, MAX(label) AS lbl, category, SUM(ended_at - started_at) AS dur
  FROM activity_spans
  WHERE deleted=0 AND category='other' AND started_at >= ? AND app != ''
  GROUP BY app, COALESCE(site, ''), category
  HAVING dur >= 60000
  ORDER BY dur DESC
  LIMIT 25
)
UNION ALL
SELECT app, site, lbl, category, dur FROM (
  SELECT app, COALESCE(site, '') AS site, MAX(label) AS lbl, category, SUM(ended_at - started_at) AS dur
  FROM activity_spans
  WHERE deleted=0 AND category!='other' AND started_at >= ? AND app != ''
  GROUP BY app, COALESCE(site, ''), category
  HAVING dur >= 60000
  ORDER BY dur DESC
  LIMIT 20
)`, sinceMs, sinceMs)
	if err != nil {
		return ClassifyAIResult{}, err
	}
	type candidate struct {
		key      string
		app      string
		site     string
		label    string
		curCat   string
		durMs    int64
	}
	seenKey := map[string]int{}
	var cands []candidate
	for rows.Next() {
		var app, site, lbl, curCat string
		var durMs int64
		if err := rows.Scan(&app, &site, &lbl, &curCat, &durMs); err != nil {
			continue
		}
		appL := strings.ToLower(strings.TrimSpace(app))
		siteT := strings.TrimSpace(site)
		// Never classify a bare generic browser at app level; only classify specific browser sites.
		if isGenericBrowser(appL) && siteT == "" {
			continue
		}
		// Skip generic browser tab titles that are just the browser's own name.
		if isGenericBrowser(appL) && (strings.EqualFold(siteT, "Firefox") || strings.Contains(strings.ToLower(siteT), "microsoft") && strings.Contains(strings.ToLower(siteT), "edge")) {
			continue
		}
		key := appL + "|" + strings.ToLower(siteT)
		if idx, exists := seenKey[key]; exists {
			cands[idx].durMs += durMs
			if cands[idx].curCat != model.CatOther && curCat == model.CatOther {
				cands[idx].curCat = model.CatOther
			}
			continue
		}
		seenKey[key] = len(cands)
		cands = append(cands, candidate{
			key:    key,
			app:    app,
			site:   siteT,
			label:  strings.TrimSpace(lbl),
			curCat: curCat,
			durMs:  durMs,
		})
	}
	rows.Close()
	if len(cands) == 0 {
		return ClassifyAIResult{Classified: []ClassifiedAppItem{}}, nil
	}

	// Load active StagePlan, PlanTasks, and today's DailyBlocks for task-aware judgment
	activePlan, activeTasks, _ := svc.store.ListActivePlanTasks()
	todayStr := model.PhysiologicalDate(time.Now())
	todayBlocks, _ := svc.store.ListDailyBlocks(todayStr)

	taskByCode := map[string]model.PlanTask{}
	for _, t := range activeTasks {
		if t.Status == model.TaskStatusActive && strings.TrimSpace(t.Code) != "" {
			taskByCode[strings.ToUpper(strings.TrimSpace(t.Code))] = t
		}
	}

	type decision struct {
		category string
		taskCode string
		taskID   string
		reason   string
	}
	decisions := map[string]decision{}
	usedAI := false

	cfg := LoadConfig(svc.store)
	if cfg.Configured() {
		var b strings.Builder
		b.WriteString("请【严格结合用户当前的目标与任务】判断下列软件/站点属于工作学习还是娱乐分心。\n\n")
		if activePlan != nil {
			b.WriteString(fmt.Sprintf("【当前阶段目标】%s\n", activePlan.Title))
			if strings.TrimSpace(activePlan.Guardrail) != "" {
				b.WriteString(fmt.Sprintf("【防偏航红线】%s\n", activePlan.Guardrail))
			}
		}
		if len(activeTasks) > 0 {
			b.WriteString("【当前活跃任务列表】\n")
			for _, t := range activeTasks {
				if t.Status != model.TaskStatusActive {
					continue
				}
				b.WriteString(fmt.Sprintf("- %s [%s] %s（关键词：%s）\n", t.Code, t.GroupName, t.Title, t.MatchPattern))
			}
		}
		if len(todayBlocks) > 0 {
			b.WriteString("【今日推进格】\n")
			for _, blk := range todayBlocks {
				if blk.Status == model.BlockReportedOff {
					continue
				}
				b.WriteString(fmt.Sprintf("- [%s] %s (%dm)\n", blk.Slot, blk.Title, blk.TargetMin))
			}
		}
		b.WriteString("\n【分类规则】\n")
		b.WriteString("1. 可选分类只有 6 个：work（开发/办公/做软件项目）、study（备考/刷题/网课/论文/英语/阅读/学习用AI助手）、leisure（游戏/短视频/短剧/影视/动漫/娱乐，如绝地求生tslgame、永劫无间narakabladepoint、抖音、红果免费短剧、Tsukimi）、social（聊天/社区/游戏社区/X/小红书/小黑盒）、tools（系统文件管理/代理/地图/工具/行情盯盘）、other（无法判断）。\n")
		b.WriteString("2. 核心原则：同一类软件在不同目标下属性不同！如果某软件/站点直接服务于上述某个活跃任务，请判为 work 或 study，并在 taskCode 填入对应编号（如 T1、T5、T10）；如果明显是游戏、短剧、短视频、无关娱乐或被错误标成了 study（例如红果免费短剧），必须纠正为 leisure/social，绝不放水！\n")
		b.WriteString("3. 只输出一个合法 JSON 对象，不要附加多余解释：\n")
		b.WriteString(`{"items":[{"app":"原样app","site":"原样site(无则留空)","category":"work|study|leisure|social|tools|other","taskCode":"可选如T1","reason":"15字内理由"}]}` + "\n\n【待判断的软件与站点】\n")
		for _, c := range cands {
			if c.site != "" {
				b.WriteString(fmt.Sprintf("- app=%q site=%q label=%q current=%s (%dm)\n", c.app, c.site, c.label, c.curCat, c.durMs/60000))
			} else {
				b.WriteString(fmt.Sprintf("- app=%q label=%q current=%s (%dm)\n", c.app, c.label, c.curCat, c.durMs/60000))
			}
		}
		if raw, err := svc.callChat(ctx, cfg, []ChatMessage{
			{Role: "system", Content: "你是一个结合用户目标的任务感知型软件分类器，只输出严格 JSON。"},
			{Role: "user", Content: b.String()},
		}, 1400); err == nil {
			if js := extractJSONObject(raw); js != "" {
				var parsed struct {
					Items []struct {
						App      string `json:"app"`
						Site     string `json:"site"`
						Category string `json:"category"`
						TaskCode string `json:"taskCode"`
						Reason   string `json:"reason"`
					} `json:"items"`
				}
				if json.Unmarshal([]byte(js), &parsed) == nil && len(parsed.Items) > 0 {
					usedAI = true
					for _, it := range parsed.Items {
						cat := strings.TrimSpace(it.Category)
						if cat == "" || cat == model.CatOther || !model.ValidCategory(cat) {
							continue
						}
						key := strings.ToLower(strings.TrimSpace(it.App)) + "|" + strings.ToLower(strings.TrimSpace(it.Site))
						dec := decision{
							category: cat,
							reason:   truncateRunes(strings.TrimSpace(it.Reason), 24),
						}
						if code := strings.ToUpper(strings.TrimSpace(it.TaskCode)); code != "" {
							if tk, ok := taskByCode[code]; ok {
								dec.taskCode = tk.Code
								dec.taskID = tk.ID
							}
						}
						decisions[key] = dec
					}
				}
			}
		}
	}

	// Deterministic task-aware + well-known hints fallback for any unmatched candidates
	for _, c := range cands {
		if _, ok := decisions[c.key]; ok {
			continue
		}
		appL := strings.ToLower(strings.TrimSpace(c.app))
		siteL := strings.ToLower(strings.TrimSpace(c.site))
		lblL := strings.ToLower(strings.TrimSpace(c.label))
		haystack := appL + " " + siteL + " " + lblL

		// 1. Hard entertainment / short-drama / game guard (beats generic .read package false positives!)
		if strings.Contains(lblL, "短剧") || strings.Contains(lblL, "红果") ||
			strings.Contains(appL, "tslgame") || strings.Contains(appL, "narakabladepoint") ||
			strings.Contains(appL, "douyin") || strings.Contains(appL, "aweme") || strings.Contains(lblL, "抖音") ||
			strings.Contains(appL, "tsukimi") || strings.Contains(appL, "steam") {
			decisions[c.key] = decision{category: model.CatLeisure, reason: "游戏/短视频/影视娱乐"}
			continue
		}
		if strings.Contains(appL, "xiaoheihe") || strings.Contains(lblL, "小黑盒") ||
			strings.Contains(appL, "chrome-x.com") || strings.Contains(appL, "twitter") || strings.Contains(lblL, "小红书") {
			decisions[c.key] = decision{category: model.CatSocial, reason: "社区/社交平台"}
			continue
		}

		// 2. Match against active PlanTasks' matchPattern keywords
		matchedTask := false
		for _, t := range activeTasks {
			if t.Status != model.TaskStatusActive || strings.TrimSpace(t.MatchPattern) == "" {
				continue
			}
			for _, kw := range model.SplitMatchKeywords(t.MatchPattern) {
				if strings.Contains(haystack, kw) {
					cat := model.CatStudy
					if isWorkTask(t) {
						cat = model.CatWork
					}
					decisions[c.key] = decision{
						category: cat,
						taskCode: t.Code,
						taskID:   t.ID,
						reason:   "匹配任务 " + t.Code,
					}
					matchedTask = true
					break
				}
			}
			if matchedTask {
				break
			}
		}
		if matchedTask {
			continue
		}

		// 3. Built-in app & site hints
		if c.site == "" {
			if cat, ok := builtinAppHints[appL]; ok {
				decisions[c.key] = decision{category: cat, reason: "内置应用规则"}
				continue
			}
		}
		switch {
		case strings.Contains(haystack, "muse") || strings.Contains(haystack, "豆包") || strings.Contains(haystack, "gemini") || strings.Contains(haystack, "chatgpt") || strings.Contains(haystack, "claude"):
			decisions[c.key] = decision{category: model.CatStudy, reason: "AI 规划与学习助手"}
		case strings.Contains(haystack, "bybit") || strings.Contains(haystack, "binance") || strings.Contains(haystack, "okx"):
			decisions[c.key] = decision{category: model.CatTools, reason: "交易行情工具"}
		case strings.Contains(appL, "terminal") || strings.Contains(appL, "vscode") || strings.Contains(appL, "cursor") || strings.Contains(appL, "antigravity"):
			decisions[c.key] = decision{category: model.CatWork, reason: "开发与终端"}
		case strings.Contains(appL, "fenbi") || strings.Contains(lblL, "粉笔") || strings.Contains(lblL, "笔记") || strings.Contains(appL, "folio"):
			decisions[c.key] = decision{category: model.CatStudy, reason: "学习与阅读"}
		case strings.Contains(appL, "clash") || strings.Contains(appL, "ota") || strings.Contains(appL, "minimap") || appL == "explorer":
			decisions[c.key] = decision{category: model.CatTools, reason: "系统与实用工具"}
		}
	}

	existingRules, _ := svc.store.ListRules()
	existingRuleByKey := map[string]model.Rule{}
	for _, r := range existingRules {
		if r.RuleType == model.RuleCategory {
			existingRuleByKey[r.MatchField+"|"+strings.ToLower(strings.TrimSpace(r.Pattern))] = r
		}
	}

	res := ClassifyAIResult{
		Classified: []ClassifiedAppItem{},
		UsedAI:     usedAI,
	}
	rulesChanged := false
	for _, c := range cands {
		dec, ok := decisions[c.key]
		if !ok || dec.category == "" || dec.category == model.CatOther {
			continue
		}
		// Skip no-op when category already matches and no new task binding is needed
		if c.curCat == dec.category && dec.taskID == "" {
			continue
		}

		// Persist learned RuleCategory so future spans are classified accurately at capture time
		matchField := model.MatchApp
		pattern := c.app
		ruleLabel := c.label
		if c.site != "" {
			matchField = model.MatchTitle
			pattern = c.site
			ruleLabel = c.site
		}
		ruleKey := matchField + "|" + strings.ToLower(strings.TrimSpace(pattern))
		if existing, exists := existingRuleByKey[ruleKey]; !exists {
			if created, err := svc.store.CreateRule(model.Rule{
				RuleType:   model.RuleCategory,
				MatchField: matchField,
				Pattern:    pattern,
				Category:   dec.category,
				Label:      ruleLabel,
			}); err == nil {
				existingRuleByKey[ruleKey] = created
				rulesChanged = true
			}
		} else if existing.Category != dec.category {
			// Replace stale misclassified rule with the new task-aware decision
			_ = svc.store.DeleteRule(existing.ID)
			if created, err := svc.store.CreateRule(model.Rule{
				RuleType:   model.RuleCategory,
				MatchField: matchField,
				Pattern:    pattern,
				Category:   dec.category,
				Label:      ruleLabel,
			}); err == nil {
				existingRuleByKey[ruleKey] = created
				rulesChanged = true
			}
		}

		updated, err := svc.store.ReclassifySpansByAppSite(c.app, c.site, dec.category, dec.taskID, false)
		if err != nil {
			continue
		}
		if updated == 0 && c.curCat == dec.category {
			continue
		}
		res.Classified = append(res.Classified, ClassifiedAppItem{
			App:      c.app,
			Site:     c.site,
			Label:    c.label,
			Category: dec.category,
			TaskCode: dec.taskCode,
			Reason:   dec.reason,
			Updated:  updated,
		})
		res.TotalSpans += updated
	}
	if rulesChanged || res.TotalSpans > 0 {
		svc.autoMu.Lock()
		cb := svc.onRulesChanged
		svc.autoMu.Unlock()
		if cb != nil {
			cb()
		}
	}
	return res, nil
}

const (
	autoClassifyMinDurMs  int64 = 180_000 // 3 minutes of unseen 'other' activity today
	autoClassifyCheckGap        = 2 * time.Minute
	autoClassifyRunGap          = 10 * time.Minute
	autoClassifySeenTTL         = 12 * time.Hour
)

// MaybeAutoClassifyAsync checks (with debouncing and deduplication) whether today
// has any unseen category='other' app/site accumulating >= 3 minutes, and if so runs
// ClassifyOtherAppsWithAI asynchronously so new apps are routed into rules automatically
// without blocking HTTP requests or wasting repeated LLM calls.
func (svc *Service) MaybeAutoClassifyAsync() {
	if svc == nil || svc.store == nil {
		return
	}
	now := time.Now()
	svc.autoMu.Lock()
	if svc.autoRunning ||
		(!svc.lastAutoCheck.IsZero() && now.Sub(svc.lastAutoCheck) < autoClassifyCheckGap) ||
		(!svc.lastAutoRun.IsZero() && now.Sub(svc.lastAutoRun) < autoClassifyRunGap) {
		svc.autoMu.Unlock()
		return
	}
	svc.autoRunning = true
	svc.lastAutoCheck = now
	svc.autoMu.Unlock()

	go func() {
		defer func() {
			svc.autoMu.Lock()
			svc.autoRunning = false
			svc.autoMu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		_, _, _ = svc.AutoClassifyIfNeeded(ctx)
	}()
}

// AutoClassifyIfNeeded inspects today's 'other' spans >= 3 minutes for unseen apps/sites.
// Returns (result, triggered, err). Safe for direct synchronous testing.
func (svc *Service) AutoClassifyIfNeeded(ctx context.Context) (ClassifyAIResult, bool, error) {
	if svc == nil || svc.store == nil {
		return ClassifyAIResult{}, false, nil
	}
	now := time.Now()
	todayStr := model.PhysiologicalDate(now)
	dayStart, _, err := timeline.DayBounds(todayStr, time.Local)
	if err != nil {
		return ClassifyAIResult{}, false, err
	}

	rows, err := svc.store.DB().Query(`
SELECT app, COALESCE(site, '') AS site, SUM(ended_at - started_at) AS dur
FROM activity_spans
WHERE deleted=0 AND category='other' AND started_at >= ? AND app != ''
GROUP BY app, COALESCE(site, '')
HAVING dur >= ?
ORDER BY dur DESC
LIMIT 20`, dayStart.UnixMilli(), autoClassifyMinDurMs)
	if err != nil {
		return ClassifyAIResult{}, false, err
	}
	var unseenKeys []string
	svc.autoMu.Lock()
	if svc.autoSeen == nil {
		svc.autoSeen = make(map[string]time.Time)
	}
	for k, ts := range svc.autoSeen {
		if now.Sub(ts) > 24*time.Hour {
			delete(svc.autoSeen, k)
		}
	}
	for rows.Next() {
		var app, site string
		var durMs int64
		if err := rows.Scan(&app, &site, &durMs); err != nil {
			continue
		}
		appL := strings.ToLower(strings.TrimSpace(app))
		siteT := strings.TrimSpace(site)
		if isGenericBrowser(appL) && siteT == "" {
			continue
		}
		if isGenericBrowser(appL) && (strings.EqualFold(siteT, "Firefox") || (strings.Contains(strings.ToLower(siteT), "microsoft") && strings.Contains(strings.ToLower(siteT), "edge"))) {
			continue
		}
		key := appL + "|" + strings.ToLower(siteT)
		if ts, seen := svc.autoSeen[key]; seen && now.Sub(ts) < autoClassifySeenTTL {
			continue
		}
		unseenKeys = append(unseenKeys, key)
	}
	rows.Close()

	if len(unseenKeys) == 0 {
		svc.autoMu.Unlock()
		return ClassifyAIResult{}, false, nil
	}
	for _, k := range unseenKeys {
		svc.autoSeen[k] = now
	}
	svc.lastAutoRun = now
	svc.autoMu.Unlock()

	res, err := svc.ClassifyOtherAppsWithAI(ctx)
	return res, true, err
}
