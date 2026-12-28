package api

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/akslcw/hourglass/internal/assistant"
	"github.com/akslcw/hourglass/internal/model"
)

const (
	SettingGuardrailDriftMin = "guardrail_drift_limit_min"
	SettingGuardrailBedtime  = "guardrail_bedtime"
	SettingProposalOwner     = "proposal_owner" // "muse_first" | "builtin" | "muse_only"

	GuardrailsSyncNoteID   = "guardrails-config-v1"
	GuardrailsSyncNoteDate = "0000-00-00"
	GuardrailsSyncNoteKind = "guardrails"

	DefaultGuardrailDriftMin = 60
	DefaultGuardrailBedtime  = "00:00"
	DefaultProposalOwner     = "muse_first"
)

var (
	reSayDateNum = regexp.MustCompile(`\d{1,2}\s*[号日]`)
	reSayMinutes = regexp.MustCompile(`(\d{1,3})\s*(?:分钟|分|min|m\b)`)
	reSayHours   = regexp.MustCompile(`(\d(?:\.\d)?)\s*(?:小时|h\b)`)
)

// ClassifySayIntent determines whether a natural-language utterance is a:
// "note" (life log), "change" (schedule rebalance / change board),
// "block" (add a daily block), or "ask" (question to mentor/AI).
func ClassifySayIntent(text string) string {
	t := strings.TrimSpace(text)
	if t == "" {
		return "note"
	}
	lower := strings.ToLower(t)

	// 1. Explicit todo / unscheduled backlog items (for Muse to schedule into free time)
	for _, p := range []string{"待办", "代办", "记得", "别忘了", "todo", "TODO"} {
		if strings.HasPrefix(t, p) {
			return "todo"
		}
	}

	// 2. Explicit add-block commands
	for _, p := range []string{"加一格", "加格", "补一格", "排一格", "新增推进格", "加个任务"} {
		if strings.HasPrefix(t, p) {
			return "block"
		}
	}

	// 2. Questions to mentor / AI
	if strings.Contains(t, "?") || strings.Contains(t, "？") {
		return "ask"
	}
	for _, kw := range []string{"够吗", "怎么样", "怎么办", "怎么排", "帮我分析", "给我建议", "复盘一下", "进度如何", "为什么"} {
		if strings.Contains(t, kw) {
			return "ask"
		}
	}

	// 3. Schedule changes / future dates / rebalance / postpone / cancel requests
	if reSayDateNum.MatchString(t) {
		return "change"
	}
	for _, kw := range []string{
		"明天", "后天", "下周", "跨年",
		"推迟", "顺延", "延期", "延后", "取消", "跳过", "暂停",
		"重排", "重新安排", "匀一下", "挪到", "挪一下", "改计划", "改天", "改期", "调一下", "调整", "换到", "帮我排",
		"缓不过来", "有事", "请假", "报备", "不学了", "不做了", "学不动", "休息", "放假", "没空", "太累", "状态不好",
	} {
		if strings.Contains(t, kw) {
			return "change"
		}
	}
	for _, wd := range []string{"周一", "周二", "周三", "周四", "周五", "周六", "周日", "周天"} {
		if strings.Contains(t, wd) {
			return "change"
		}
	}
	_ = lower
	return "note"
}

func parseBlockFromSay(text, date string) model.DailyBlock {
	clean := strings.TrimSpace(text)
	for _, p := range []string{"加一格", "加格", "补一格", "排一格", "新增推进格", "加个任务"} {
		clean = strings.TrimPrefix(clean, p)
	}
	clean = strings.TrimLeft(clean, "：: ，,")

	slot := model.SlotMorning
	switch {
	case strings.Contains(clean, "下午"):
		slot = model.SlotAfternoon
	case strings.Contains(clean, "晚上") || strings.Contains(clean, "晚间") || strings.Contains(clean, "睡前"):
		slot = model.SlotEvening
	case strings.Contains(clean, "换脑") || strings.Contains(clean, "弹性") || strings.Contains(clean, "论文"):
		slot = model.SlotFlex
	case strings.Contains(clean, "小格") || strings.Contains(clean, "练字") || strings.Contains(clean, "英语") || strings.Contains(clean, "习惯"):
		slot = model.SlotHabit
	}

	targetMin := 45
	if m := reSayMinutes.FindStringSubmatch(clean); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && n <= 300 {
			targetMin = n
		}
	} else if m := reSayHours.FindStringSubmatch(clean); len(m) == 2 {
		if h, err := strconv.ParseFloat(m[1], 64); err == nil && h > 0 && h <= 6 {
			targetMin = int(h * 60)
		}
	}

	if clean == "" {
		clean = strings.TrimSpace(text)
	}
	return model.DailyBlock{
		Date:      date,
		Slot:      slot,
		Title:     clean,
		TargetMin: targetMin,
		Status:    model.BlockTodo,
		Source:    "user",
	}
}

func (srv *Server) loadGuardrails() (driftMin int, bedtime string, proposalOwner string) {
	driftMin = DefaultGuardrailDriftMin
	bedtime = DefaultGuardrailBedtime
	proposalOwner = DefaultProposalOwner

	// 1. Prefer synced guardrails config stored in assistant_notes (bidirectional across all devices)
	if note, err := srv.store.GetAssistantNote(GuardrailsSyncNoteDate, GuardrailsSyncNoteKind); err == nil && strings.TrimSpace(note.Content) != "" {
		var synced struct {
			DriftLimitMin int    `json:"driftLimitMin"`
			Bedtime       string `json:"bedtime"`
			ProposalOwner string `json:"proposalOwner"`
		}
		if json.Unmarshal([]byte(note.Content), &synced) == nil {
			if synced.DriftLimitMin >= 10 && synced.DriftLimitMin <= 480 {
				driftMin = synced.DriftLimitMin
			}
			if strings.TrimSpace(synced.Bedtime) != "" {
				bedtime = strings.TrimSpace(synced.Bedtime)
			}
			switch strings.TrimSpace(synced.ProposalOwner) {
			case "muse_first", "builtin", "muse_only":
				proposalOwner = strings.TrimSpace(synced.ProposalOwner)
			}
			return driftMin, bedtime, proposalOwner
		}
	}

	// 2. Legacy fallback to local settings table
	if v, ok := srv.store.GetSetting(SettingGuardrailDriftMin); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 10 && n <= 480 {
			driftMin = n
		}
	}
	if v, ok := srv.store.GetSetting(SettingGuardrailBedtime); ok && strings.TrimSpace(v) != "" {
		bedtime = strings.TrimSpace(v)
	}
	if v, ok := srv.store.GetSetting(SettingProposalOwner); ok {
		switch strings.TrimSpace(v) {
		case "muse_first", "builtin", "muse_only":
			proposalOwner = strings.TrimSpace(v)
		}
	}
	return driftMin, bedtime, proposalOwner
}

func (srv *Server) handlePutGuardrails(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DriftLimitMin *int    `json:"driftLimitMin"`
		Bedtime       *string `json:"bedtime"`
		ProposalOwner *string `json:"proposalOwner"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	curDrift, curBed, curOwner := srv.loadGuardrails()
	if body.DriftLimitMin != nil && *body.DriftLimitMin >= 10 && *body.DriftLimitMin <= 480 {
		curDrift = *body.DriftLimitMin
	}
	if body.Bedtime != nil && strings.TrimSpace(*body.Bedtime) != "" {
		curBed = strings.TrimSpace(*body.Bedtime)
	}
	if body.ProposalOwner != nil {
		v := strings.TrimSpace(*body.ProposalOwner)
		if v == "muse_first" || v == "builtin" || v == "muse_only" {
			curOwner = v
		}
	}

	_ = srv.store.SetSetting(SettingGuardrailDriftMin, strconv.Itoa(curDrift))
	_ = srv.store.SetSetting(SettingGuardrailBedtime, curBed)
	_ = srv.store.SetSetting(SettingProposalOwner, curOwner)

	payload, _ := json.Marshal(map[string]any{
		"driftLimitMin": curDrift,
		"bedtime":       curBed,
		"proposalOwner": curOwner,
	})
	_, _ = srv.store.SaveAssistantNote(model.AssistantNote{
		ID:      GuardrailsSyncNoteID,
		Date:    GuardrailsSyncNoteDate,
		Kind:    GuardrailsSyncNoteKind,
		Content: string(payload),
		Model:   "sync",
	})
	srv.triggerAsyncSync()

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"driftLimitMin": curDrift,
		"bedtime":       curBed,
		"proposalOwner": curOwner,
	})
}

func (srv *Server) scheduleMuseFallback(note model.ChangeNote, date string, delay time.Duration) {
	if srv.assistant == nil {
		return
	}
	go func() {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		<-timer.C

		// Only generate a fallback draft if Muse has NOT already submitted a proposal
		// and the note is still open.
		notes, err := srv.store.ListChangeNotes(model.ChangeOpen, 50)
		if err != nil {
			return
		}
		stillOpen := false
		for _, n := range notes {
			if n.ID == note.ID {
				stillOpen = true
				break
			}
		}
		if !stillOpen {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		if strings.HasPrefix(note.Content, "[目标]") {
			// Skip offline raw-truncation fallback for goal statements when no built-in LLM key is configured.
			if !assistant.LoadConfig(srv.store).Configured() {
				return
			}
			goalText := strings.TrimSpace(strings.TrimPrefix(note.Content, "[目标]"))
			if _, err := srv.assistant.GenerateGoalBlueprintProposalForNote(ctx, goalText, date, note.ID); err == nil {
				srv.triggerAsyncSync()
			}
			return
		}
		if _, err := srv.assistant.GenerateProposalFromNote(ctx, note, date); err == nil {
			srv.triggerAsyncSync()
		}
	}()
}

// handleSay is the single natural-language entry point ("说一句") across all clients.
func (srv *Server) handleSay(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text          string   `json:"text"`
		Intent        string   `json:"intent"` // "" / "auto" / "note" / "change" / "block" / "ask"
		Date          string   `json:"date"`
		AffectedDates []string `json:"affectedDates"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	text := strings.TrimSpace(body.Text)
	if text == "" {
		writeErr(w, http.StatusBadRequest, "请输入内容")
		return
	}
	date := strings.TrimSpace(body.Date)
	if date == "" {
		date = model.PhysiologicalDate(time.Now())
	}

	intent := strings.TrimSpace(body.Intent)
	if intent == "" || intent == "auto" {
		intent = ClassifySayIntent(text)
	}

	switch intent {
	case "todo":
		clean := text
		for _, p := range []string{"待办", "代办", "记得", "别忘了", "todo", "TODO"} {
			clean = strings.TrimPrefix(clean, p)
		}
		clean = strings.TrimLeft(clean, "：: ，,")
		if clean == "" {
			clean = text
		}
		blk, err := srv.store.UpsertDailyBlock(model.DailyBlock{
			Date:      "",
			Slot:      model.SlotTodo,
			Title:     clean,
			TargetMin: 0,
			Status:    model.BlockTodo,
			Source:    "user",
		})
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		srv.fireAgentWebhook("todo.created", blk)
		srv.triggerAsyncSync()
		writeJSON(w, http.StatusOK, map[string]any{
			"intent":  "todo",
			"block":   blk,
			"message": "已放入待办池（Muse 会帮你排进空闲时间）",
		})

	case "block":
		blk, err := srv.store.UpsertDailyBlock(parseBlockFromSay(text, date))
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		srv.triggerAsyncSync()
		writeJSON(w, http.StatusOK, map[string]any{
			"intent":  "block",
			"block":   blk,
			"message": "已加入今日推进格",
		})

	case "change":
		note, err := srv.store.CreateChangeNote(text, body.AffectedDates)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		srv.fireAgentWebhook("change_note.created", note)
		_, _, owner := srv.loadGuardrails()
		resp := map[string]any{
			"intent":        "change",
			"note":          note,
			"proposalOwner": owner,
		}
		switch owner {
		case "builtin", "muse_first":
			if srv.assistant != nil {
				ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
				defer cancel()
				if prop, err := srv.assistant.GenerateProposalFromNote(ctx, note, date); err == nil {
					resp["proposal"] = prop
					if owner == "muse_first" {
						resp["message"] = "已生成重排草案，点确认立即生效（同步留给 Muse）"
					} else {
						resp["message"] = "已生成重排草案，请确认应用"
					}
				} else {
					resp["message"] = "已记入变动板，等待 Muse 处理"
				}
			} else {
				resp["message"] = "已记入变动板，等待 Muse 处理"
			}
		default:
			resp["message"] = "已记入变动板，等待 Muse 处理"
		}
		srv.triggerAsyncSync()
		writeJSON(w, http.StatusOK, resp)

	case "ask":
		if srv.assistant == nil {
			writeErr(w, http.StatusServiceUnavailable, "assistant unavailable")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()
		reply, err := srv.assistant.Chat(ctx, []assistant.ChatMessage{{Role: "user", Content: text}})
		if err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"intent":  "ask",
			"reply":   reply.Reply,
			"model":   reply.Model,
			"message": "导师已回复",
		})

	default: // "note"
		if srv.assistant == nil {
			writeErr(w, http.StatusServiceUnavailable, "assistant unavailable")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		res, err := srv.assistant.ParseAndCreateNote(ctx, text, 0)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		srv.triggerAsyncSync()
		writeJSON(w, http.StatusOK, map[string]any{
			"intent":  "note",
			"entry":   res.Entry,
			"parsed":  res.Parsed,
			"message": "已记入今日时间轴",
		})
	}
}
