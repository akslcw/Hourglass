package api

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/akslcw/hourglass/internal/assistant"
	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/timeline"
)

// ParsedPlan holds the structured result of parsing a Markdown / Google Keep plan text.
type ParsedPlan struct {
	Title     string
	Guardrail string
	Tasks     []model.PlanTask
}

var (
	reMinutes = regexp.MustCompile(`(\d+)\s*(?:分钟|分|min\b|m\b)`)
	reHours   = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*(?:小时|时|hr\b|h\b)`)
	reDateISO = regexp.MustCompile(`\b(20\d{2}-\d{1,2}-\d{1,2})\b`)
	reChkLine = regexp.MustCompile(`^(?:[-*•·]\s*)?\[([ xX✓✔])\]\s*(.+)$`)
	reBullet  = regexp.MustCompile(`^(?:[-*•·]|\d+[.)、])\s+(.+)$`)
)

func stripPrefixLabel(s string, prefixes ...string) string {
	trimmed := strings.TrimSpace(s)
	for _, p := range prefixes {
		for _, sep := range []string{"：", ":"} {
			full := p + sep
			if strings.HasPrefix(trimmed, full) {
				return strings.TrimSpace(strings.TrimPrefix(trimmed, full))
			}
		}
	}
	return trimmed
}

func splitPipeParts(line string) []string {
	norm := strings.ReplaceAll(line, "｜", "|")
	raw := strings.Split(norm, "|")
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func parseDurationMinutes(s string) int {
	if m := reMinutes.FindStringSubmatch(strings.ToLower(s)); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return n
		}
	}
	if m := reHours.FindStringSubmatch(strings.ToLower(s)); len(m) == 2 {
		if f, err := strconv.ParseFloat(m[1], 64); err == nil && f > 0 {
			return int(f * 60)
		}
	}
	return 0
}

func normalizeISODate(raw string) string {
	m := reDateISO.FindStringSubmatch(raw)
	if len(m) != 2 {
		return ""
	}
	parts := strings.Split(m[1], "-")
	if len(parts) != 3 {
		return ""
	}
	y, _ := strconv.Atoi(parts[0])
	mo, _ := strconv.Atoi(parts[1])
	d, _ := strconv.Atoi(parts[2])
	if y < 2020 || mo < 1 || mo > 12 || d < 1 || d > 31 {
		return ""
	}
	return time.Date(y, time.Month(mo), d, 0, 0, 0, 0, time.Local).Format("2006-01-02")
}

// ParsePlanMarkdown parses Gemini-formatted Markdown or Google Keep checklists into a StagePlan + PlanTasks.
func ParsePlanMarkdown(input string) ParsedPlan {
	var out ParsedPlan
	var curGroup, curDeadline string
	var curTaskIdx = -1

	lines := strings.Split(strings.ReplaceAll(input, "\r\n", "\n"), "\n")
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || line == "---" || strings.HasPrefix(line, "```") {
			continue
		}

		// # 阶段主题：...
		if strings.HasPrefix(line, "# ") {
			t := stripPrefixLabel(strings.TrimPrefix(line, "# "), "阶段主题", "阶段计划", "主题", "计划")
			if t != "" {
				out.Title = t
			}
			continue
		}

		// > 红线：...
		if strings.HasPrefix(line, ">") {
			g := stripPrefixLabel(strings.TrimPrefix(line, ">"), "红线", "底线", "原则", "约束")
			if g != "" {
				if out.Guardrail != "" {
					out.Guardrail += "；" + g
				} else {
					out.Guardrail = g
				}
			}
			continue
		}

		// ## 目标：3月省考 | 截止：2027-03-15
		if strings.HasPrefix(line, "## ") {
			parts := splitPipeParts(strings.TrimPrefix(line, "## "))
			curGroup = ""
			curDeadline = ""
			for i, p := range parts {
				if i == 0 {
					curGroup = stripPrefixLabel(p, "目标", "大目标", "里程碑", "方向", "分组")
				} else if dt := normalizeISODate(p); dt != "" {
					curDeadline = dt
				}
			}
			curTaskIdx = -1
			continue
		}

		// ### 行测刷题 | 每日：120分钟 | 关键词：粉笔,行测
		if strings.HasPrefix(line, "### ") {
			parts := splitPipeParts(strings.TrimPrefix(line, "### "))
			if len(parts) == 0 {
				continue
			}
			title := stripPrefixLabel(parts[0], "任务", "模块", "子任务")
			targetMin := 60
			matchPattern := ""
			deadline := curDeadline
			for _, p := range parts[1:] {
				pl := strings.ToLower(p)
				switch {
				case strings.Contains(p, "关键词") || strings.Contains(p, "匹配") || strings.HasPrefix(pl, "match"):
					kw := stripPrefixLabel(p, "关键词", "自动匹配", "匹配词", "匹配", "match")
					kw = strings.ReplaceAll(kw, "，", ",")
					kw = strings.ReplaceAll(kw, "、", ",")
					matchPattern = strings.TrimSpace(kw)
				case strings.Contains(p, "截止") || normalizeISODate(p) != "":
					if dt := normalizeISODate(p); dt != "" {
						deadline = dt
					}
				default:
					if mins := parseDurationMinutes(p); mins > 0 {
						targetMin = mins
					}
				}
			}
			if title != "" {
				out.Tasks = append(out.Tasks, model.PlanTask{
					GroupName:      curGroup,
					Deadline:       deadline,
					Title:          title,
					TargetDailyMin: targetMin,
					MatchPattern:   matchPattern,
					Status:         model.TaskStatusActive,
					Checklist:      []model.ChecklistItem{},
				})
				curTaskIdx = len(out.Tasks) - 1
			}
			continue
		}

		// Checklist item (- [ ] ..., - [x] ...)
		if m := reChkLine.FindStringSubmatch(line); len(m) == 3 {
			done := strings.TrimSpace(m[1]) != ""
			text := strings.TrimSpace(m[2])
			if text == "" {
				continue
			}
			if curTaskIdx < 0 {
				// Fallback for plain Google Keep checklists without ### headers: treat each top item as a task
				out.Tasks = append(out.Tasks, model.PlanTask{
					GroupName:      curGroup,
					Deadline:       curDeadline,
					Title:          text,
					TargetDailyMin: 45,
					Status:         model.TaskStatusActive,
					Checklist:      []model.ChecklistItem{},
				})
			} else {
				out.Tasks[curTaskIdx].Checklist = append(out.Tasks[curTaskIdx].Checklist, model.ChecklistItem{
					ID:   model.NewID(),
					Text: text,
					Done: done,
				})
			}
			continue
		}

		// Plain bullet item (- ..., • ..., 1. ...)
		if m := reBullet.FindStringSubmatch(line); len(m) == 2 {
			text := strings.TrimSpace(m[1])
			if text == "" {
				continue
			}
			if curTaskIdx >= 0 {
				out.Tasks[curTaskIdx].Checklist = append(out.Tasks[curTaskIdx].Checklist, model.ChecklistItem{
					ID:   model.NewID(),
					Text: text,
					Done: false,
				})
			} else {
				out.Tasks = append(out.Tasks, model.PlanTask{
					GroupName:      curGroup,
					Deadline:       curDeadline,
					Title:          text,
					TargetDailyMin: 45,
					Status:         model.TaskStatusActive,
					Checklist:      []model.ChecklistItem{},
				})
			}
		}
	}
	return out
}

func (srv *Server) handleImportPlan(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text string `json:"text"`
		Mode string `json:"mode"` // "replace" (default) | "append"
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	parsed := ParsePlanMarkdown(body.Text)
	if len(parsed.Tasks) == 0 && parsed.Title == "" {
		writeErr(w, http.StatusBadRequest, "未能从文本中识别出任何计划或任务，请检查格式")
		return
	}

	mode := strings.ToLower(strings.TrimSpace(body.Mode))
	if mode == "" {
		mode = "replace"
	}

	// Ensure active stage plan exists and update title/guardrail if provided.
	existingPlan, existingTasks, _ := srv.store.ListActivePlanTasks()
	planTitle := parsed.Title
	planGuardrail := parsed.Guardrail
	if existingPlan != nil {
		if planTitle == "" {
			planTitle = existingPlan.Title
		}
		if planGuardrail == "" {
			planGuardrail = existingPlan.Guardrail
		}
	}
	if planTitle == "" {
		planTitle = "当前阶段计划"
	}
	plan, err := srv.store.UpsertActiveStagePlan(planTitle, planGuardrail)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	if mode == "replace" && len(parsed.Tasks) > 0 && len(existingTasks) > 0 {
		if err := srv.store.DeleteAllPlanTasks(plan.ID); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	for _, t := range parsed.Tasks {
		t.PlanID = plan.ID
		if _, err := srv.store.CreatePlanTask(t); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	srv.triggerAsyncSync()
	now := time.Now()
	cfg := assistant.LoadConfig(srv.store)
	pv, err := timeline.LoadPlan(srv.store, model.PhysiologicalDate(now), now, srv.tracker.OpenSpan(), cfg.OfflineGapMinutes)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, pv)
}
