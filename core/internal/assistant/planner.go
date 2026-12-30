package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/timeline"
)

// ErrNoGoalsOrTodos is returned when generating a daily draft with no active plan tasks and no uncompleted todos.
var ErrNoGoalsOrTodos = errors.New("还没有设定目标或待办，请先到「目标」页用一句话定目标")

// GenerateProposalFromNote reads the user's real context (anchors, stage plan,
// upcoming daily blocks, and today's actual activity) and produces a pending
// PlanProposal for a natural-language ChangeNote without modifying live data.
func (svc *Service) GenerateProposalFromNote(ctx context.Context, note model.ChangeNote, today string) (model.PlanProposal, error) {
	if strings.TrimSpace(today) == "" {
		today = model.PhysiologicalDate(time.Now())
	}
	cfg := LoadConfig(svc.store)

	now := time.Now()
	anchors, _ := svc.store.ListAnchors()
	pv, _ := timeline.LoadPlan(svc.store, today, now, svc.openSpan(), cfg.OfflineGapMinutes)
	dayView, _ := timeline.LoadDay(svc.store, today, now, svc.openSpan(), cfg.OfflineGapMinutes)

	tToday, err := time.ParseInLocation("2006-01-02", today, time.Local)
	if err != nil {
		tToday = time.Now()
		today = model.PhysiologicalDate(tToday)
	}
	startRange := tToday.AddDate(0, 0, -1).Format("2006-01-02")
	endRange := tToday.AddDate(0, 0, 7).Format("2006-01-02")
	blocks, _ := svc.store.ListDailyBlocksRange(startRange, endRange)

	if cfg.Configured() {
		if prop, err := svc.generateProposalWithAI(ctx, cfg, note, today, anchors, pv, dayView, blocks); err == nil {
			return svc.store.CreateProposal(prop)
		}
	}

	// Deterministic offline fallback when AI key is absent or upstream times out.
	prop := buildFallbackProposal(note, today, pv, blocks)
	return svc.store.CreateProposal(prop)
}

func (svc *Service) generateProposalWithAI(
	ctx context.Context,
	cfg Config,
	note model.ChangeNote,
	today string,
	anchors []model.Anchor,
	pv timeline.PlanView,
	day timeline.DayView,
	blocks []model.DailyBlock,
) (model.PlanProposal, error) {
	var b strings.Builder
	b.WriteString("你是用户的个人节奏与日程调度员（Hourglass 内置助手）。\n")
	b.WriteString("用户刚刚在「变动板」写了一句自然语言，请你结合他的真实状态，给出一份清晰、克制、可执行的日程草案。\n\n")
	if pb, author, _ := LoadPlaybook(svc.store); pb != "" {
		b.WriteString("【Muse 为该用户定制的专属规则（Playbook，优先遵守）】\n")
		if author != "" {
			b.WriteString(fmt.Sprintf("（维护者：%s）\n", author))
		}
		b.WriteString(pb)
		b.WriteString("\n\n")
	}
	if mem, _, _ := LoadMuseMemory(svc.store); mem != "" {
		b.WriteString("【Muse 同步的用户近期动态记忆（Live Memory）】\n")
		b.WriteString(mem)
		b.WriteString("\n\n")
	}
	b.WriteString("【硬规则】\n")
	b.WriteString("1. 所有带 pinned=true 的硬锚点（例如周测/阶段验收）绝对不能被删除或挪走。\n")
	b.WriteString("2. 不要按小时死排，只用 5 个弹性时段槽：morning（上午）、afternoon（下午）、evening（晚间）、flex（弹性换脑）、habit（每日小格20-30分）。\n")
	b.WriteString("3. 如果用户报备某天跨年/外出/有事/状态差，用 mark_day_reported 标记该日为报备变动日，并把重要主线提前匀到前几天或顺延到后面，不要把单日塞爆。\n")
	b.WriteString("4. 只输出一个合法 JSON 对象，不要包含 Markdown 代码块之外的多余解释：\n")
	b.WriteString(`{"summary":"用2-3句大白话说清楚怎么调、为什么这么调","ops":[{"op":"upsert_block|move_block|mark_day_reported|upsert_anchor|delete_block","blockId":"(仅修改/移动/删除已有格时填)","date":"YYYY-MM-DD","slot":"morning|afternoon|evening|flex|habit","title":"标题","targetMin":60,"taskId":"(可选关联阶段模块id)","status":"todo|carried|reported_off","note":"简短说明","kind":"event|rhythm","timeOfDay":"HH:MM","weekday":-1,"pinned":true}]}` + "\n\n")

	b.WriteString(fmt.Sprintf("今天生理日：%s（%s）\n", today, weekdayCN(today)))
	b.WriteString(fmt.Sprintf("今日已记录活跃：%s\n", fmtDur(day.ActiveMs)))
	if len(anchors) > 0 {
		b.WriteString("当前锚点：\n")
		for _, a := range anchors {
			b.WriteString(fmt.Sprintf("- [%s] id=%s kind=%s time=%s date=%s weekday=%d pinned=%v\n",
				a.Title, a.ID, a.Kind, a.TimeOfDay, a.Date, a.Weekday, a.Pinned))
		}
	}
	if pv.Plan != nil {
		b.WriteString(fmt.Sprintf("阶段总目标：%s（红线：%s）\n", pv.Plan.Title, pv.Plan.Guardrail))
		for _, t := range pv.Tasks {
			b.WriteString(fmt.Sprintf("- taskId=%s code=%s title=%s daily=%dm\n", t.ID, t.Code, t.Title, t.TargetDailyMin))
		}
	}
	if len(blocks) > 0 {
		b.WriteString("近期已有推进格：\n")
		for _, blk := range blocks {
			b.WriteString(fmt.Sprintf("- id=%s date=%s slot=%s title=%s target=%dm status=%s\n",
				blk.ID, blk.Date, blk.Slot, blk.Title, blk.TargetMin, blk.Status))
		}
	}

	userMsg := fmt.Sprintf("用户变动板原文：%s", note.Content)
	if len(note.AffectedDates) > 0 {
		userMsg += fmt.Sprintf("\n用户标注涉及日期：%s", strings.Join(note.AffectedDates, ", "))
	}

	raw, err := svc.callChat(ctx, cfg, []ChatMessage{
		{Role: "system", Content: b.String()},
		{Role: "user", Content: userMsg},
	}, 1200)
	if err != nil {
		return model.PlanProposal{}, err
	}
	jsonStr := extractJSONObject(raw)
	if jsonStr == "" {
		return model.PlanProposal{}, fmt.Errorf("AI returned non-JSON proposal")
	}
	var parsed struct {
		Summary string             `json:"summary"`
		Ops     []model.ProposalOp `json:"ops"`
	}
	if err := json.Unmarshal([]byte(jsonStr), &parsed); err != nil {
		return model.PlanProposal{}, err
	}
	if strings.TrimSpace(parsed.Summary) == "" || len(parsed.Ops) == 0 {
		return model.PlanProposal{}, fmt.Errorf("AI proposal missing summary or ops")
	}
	return model.PlanProposal{
		NoteID:  note.ID,
		Author:  "builtin",
		Summary: strings.TrimSpace(parsed.Summary),
		Ops:     parsed.Ops,
	}, nil
}

// NormalizeTaskTitleKey strips parenthetical targets like "（冲28min/80%+）" so carried blocks
// and plan tasks of the same subject match cleanly and never double up ("顺延不翻倍").
func NormalizeTaskTitleKey(title string) string {
	s := strings.TrimSpace(title)
	for _, sep := range []string{"（", "(", "·", " - "} {
		if idx := strings.Index(s, sep); idx > 0 {
			s = strings.TrimSpace(s[:idx])
		}
	}
	return strings.ToLower(s)
}

var reDayNum = regexp.MustCompile(`(\d{1,2})\s*[号日]`)

func buildFallbackProposal(note model.ChangeNote, today string, pv timeline.PlanView, blocks []model.DailyBlock) model.PlanProposal {
	tNow, err := time.ParseInLocation("2006-01-02", today, time.Local)
	if err != nil {
		tNow = time.Now()
	}
	explicitTargetDate := ""
	switch {
	case strings.Contains(note.Content, "到明天") || strings.Contains(note.Content, "至明天") ||
		strings.Contains(note.Content, "到明日") || strings.Contains(note.Content, "至明日"):
		explicitTargetDate = tNow.AddDate(0, 0, 1).Format("2006-01-02")
	case strings.Contains(note.Content, "到后天") || strings.Contains(note.Content, "至后天"):
		explicitTargetDate = tNow.AddDate(0, 0, 2).Format("2006-01-02")
	}

	dates := append([]string(nil), note.AffectedDates...)
	if len(dates) == 0 {
		matches := reDayNum.FindAllStringSubmatch(note.Content, 4)
		for _, m := range matches {
			var d int
			if _, err := fmt.Sscanf(m[1], "%d", &d); err == nil && d >= 1 && d <= 31 {
				cand := time.Date(tNow.Year(), tNow.Month(), d, 12, 0, 0, 0, time.Local)
				if cand.Before(tNow.AddDate(0, 0, -1)) {
					cand = cand.AddDate(0, 1, 0)
				}
				dates = append(dates, cand.Format("2006-01-02"))
			}
		}
		if len(dates) == 0 {
			addDate := func(d string) {
				for _, exist := range dates {
					if exist == d {
						return
					}
				}
				dates = append(dates, d)
			}
			isOffOrPostpone := false
			for _, kw := range []string{"推迟", "顺延", "延期", "延后", "取消", "跳过", "暂停", "不学", "不做", "休息", "放假", "有事", "请假", "报备", "太累", "学不动", "没空", "状态不好"} {
				if strings.Contains(note.Content, kw) {
					isOffOrPostpone = true
					break
				}
			}
			// Strip target phrases like "到明天"/"到后天" before detecting which day is being cancelled/postponed.
			srcContent := note.Content
			for _, targetPhrase := range []string{"到明天", "至明天", "到明日", "至明日", "到后天", "至后天"} {
				srcContent = strings.ReplaceAll(srcContent, targetPhrase, "")
			}
			if isOffOrPostpone && (strings.Contains(srcContent, "今天") || strings.Contains(srcContent, "今日")) {
				addDate(tNow.Format("2006-01-02"))
			}
			if isOffOrPostpone && (strings.Contains(srcContent, "明天") || strings.Contains(srcContent, "明日")) {
				addDate(tNow.AddDate(0, 0, 1).Format("2006-01-02"))
			}
			if isOffOrPostpone && strings.Contains(srcContent, "后天") {
				addDate(tNow.AddDate(0, 0, 2).Format("2006-01-02"))
			}
			if len(dates) == 0 && isOffOrPostpone {
				addDate(tNow.Format("2006-01-02"))
			}
		}
	}

	ops := []model.ProposalOp{}
	if len(dates) > 0 {
		offSet := make(map[string]bool, len(dates))
		for _, d := range dates {
			offSet[d] = true
		}
		isPostpone := false
		for _, kw := range []string{"推迟", "顺延", "延期", "延后", "挪到", "挪一下", "改天", "改期"} {
			if strings.Contains(note.Content, kw) {
				isPostpone = true
				break
			}
		}
		movedCount := 0
		nextTargetDate := explicitTargetDate
		if isPostpone {
			// Find the first non-off day after the affected dates to carry uncompleted blocks into.
			if nextTargetDate == "" {
				lastOff := dates[len(dates)-1]
				if tLast, err := time.ParseInLocation("2006-01-02", lastOff, time.Local); err == nil {
					cand := tLast.AddDate(0, 0, 1)
					for i := 0; i < 7 && offSet[cand.Format("2006-01-02")]; i++ {
						cand = cand.AddDate(0, 0, 1)
					}
					nextTargetDate = cand.Format("2006-01-02")
				}
			}
			if nextTargetDate != "" {
				// Enforce "顺延不翻倍": do not stack a duplicate subject onto nextTargetDate if it already has one.
				targetHasSubject := map[string]bool{}
				for _, blk := range blocks {
					if blk.Date == nextTargetDate && blk.Status != model.BlockReportedOff {
						if k := NormalizeTaskTitleKey(blk.Title); k != "" {
							targetHasSubject[k] = true
						}
					}
				}
				for _, blk := range blocks {
					if !offSet[blk.Date] {
						continue
					}
					if blk.Status != model.BlockTodo && blk.Status != model.BlockCarried {
						continue
					}
					subjKey := NormalizeTaskTitleKey(blk.Title)
					if subjKey != "" && targetHasSubject[subjKey] {
						continue
					}
					if subjKey != "" {
						targetHasSubject[subjKey] = true
					}
					ops = append(ops, model.ProposalOp{
						Op:        model.OpMoveBlock,
						BlockID:   blk.ID,
						Date:      nextTargetDate,
						Slot:      blk.Slot,
						Title:     blk.Title,
						TargetMin: blk.TargetMin,
						Status:    model.BlockCarried,
						Note:      fmt.Sprintf("由 %s 顺延", blk.Date),
					})
					movedCount++
				}
			}
		}
		for _, d := range dates {
			markerTitle := "已报备变动"
			if isPostpone {
				markerTitle = "已报备推迟"
			}
			ops = append(ops, model.ProposalOp{
				Op:    model.OpMarkDayReported,
				Date:  d,
				Title: markerTitle,
				Note:  note.Content,
			})
		}
		summary := fmt.Sprintf("已将 %s 标记为「已报备变动日」（硬锚点保持不动），确认后生效，并会同步给 Muse。", strings.Join(dates, "、"))
		if movedCount > 0 && nextTargetDate != "" {
			summary = fmt.Sprintf("已将 %s 标为「已报备推迟」，并将 %d 个未完成任务顺延至 %s（硬锚点不动），确认后立即生效。", strings.Join(dates, "、"), movedCount, nextTargetDate)
		}
		return model.PlanProposal{
			NoteID:  note.ID,
			Author:  "builtin",
			Summary: summary,
			Ops:     ops,
		}
	}

	// Otherwise generate today's elastic blocks from active PlanTasks or the note itself.
	if len(pv.Tasks) > 0 {
		slots := []string{model.SlotMorning, model.SlotAfternoon, model.SlotEvening, model.SlotFlex}
		for i, t := range pv.Tasks {
			if i >= 4 {
				break
			}
			ops = append(ops, model.ProposalOp{
				Op:        model.OpUpsertBlock,
				Date:      today,
				Slot:      slots[i],
				Title:     t.Title,
				TargetMin: t.TargetDailyMin,
				TaskID:    t.ID,
				Status:    model.BlockTodo,
				Note:      "根据当前阶段主线生成的弹性推进格",
			})
		}
	} else {
		ops = append(ops, model.ProposalOp{
			Op:        model.OpUpsertBlock,
			Date:      today,
			Slot:      model.SlotFlex,
			Title:     truncateRunes(note.Content, 36),
			TargetMin: 30,
			Status:    model.BlockTodo,
		})
	}
	return model.PlanProposal{
		NoteID:  note.ID,
		Author:  "builtin",
		Summary: "已为你生成今日弹性推进格草案（确认后生效，后续可随时由内置 AI 或 Muse 微调）。",
		Ops:     ops,
	}
}

func weekdayCN(date string) string {
	t, err := time.ParseInLocation("2006-01-02", date, time.Local)
	if err != nil {
		return ""
	}
	names := []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}
	return names[t.Weekday()]
}

// GenerateDailyDraft slices the user's active StagePlan (T1-T6 + unchecked checklist items)
// into time-aware elastic daily blocks as a pending PlanProposal awaiting 1-tap confirmation.
// When called late in the evening (>= 21:00) for today, it automatically plans TOMORROW instead
// of stuffing morning/afternoon blocks into a day that is almost over.
func (svc *Service) GenerateDailyDraft(ctx context.Context, date string, author string) (model.PlanProposal, error) {
	now := time.Now()
	realToday := model.PhysiologicalDate(now)
	if strings.TrimSpace(date) == "" {
		date = realToday
	}
	if strings.TrimSpace(author) == "" {
		author = "builtin"
	}

	targetDate := date
	allowedSlots := []string{model.SlotMorning, model.SlotMorning, model.SlotAfternoon, model.SlotEvening}
	dayHint := "今日"
	if targetDate > realToday {
		dayHint = "明天"
	} else if targetDate == realToday {
		clockMin := now.Hour()*60 + now.Minute()
		switch {
		case clockMin >= 21*60 || clockMin < 4*60:
			// Late night: plan TOMORROW's full day instead of today
			if t, err := time.ParseInLocation("2006-01-02", realToday, time.Local); err == nil {
				targetDate = t.AddDate(0, 0, 1).Format("2006-01-02")
			}
			dayHint = "明天"
		case clockMin >= 18*60+30:
			// Evening: only 1-2 light evening/flex blocks left tonight
			allowedSlots = []string{model.SlotEvening, model.SlotFlex}
			dayHint = "今晚"
		case clockMin >= 13*60:
			// Afternoon: skip morning, only afternoon + evening
			allowedSlots = []string{model.SlotAfternoon, model.SlotAfternoon, model.SlotEvening}
			dayHint = "今天剩余时段"
		}
	}

	cfg := LoadConfig(svc.store)
	pv, err := timeline.LoadPlan(svc.store, realToday, now, svc.openSpan(), cfg.OfflineGapMinutes)
	if err != nil {
		return model.PlanProposal{}, err
	}

	firstUncheckedNote := func(t timeline.PlanTaskView) string {
		for _, item := range t.Checklist {
			if !item.Done && strings.TrimSpace(item.Text) != "" {
				return truncateRunes(strings.TrimSpace(item.Text), 42)
			}
		}
		return ""
	}
	makeBlockOp := func(t timeline.PlanTaskView, slot string) model.ProposalOp {
		target := t.TargetDailyMin
		if target <= 0 {
			target = 45
		}
		if dayHint == "今晚" && target > 45 {
			target = 45
		}
		return model.ProposalOp{
			Op:        model.OpUpsertBlock,
			Date:      targetDate,
			Slot:      slot,
			Title:     t.Title,
			TargetMin: target,
			TaskID:    t.ID,
			Status:    model.BlockTodo,
			Note:      firstUncheckedNote(t),
		}
	}
	containsAny := func(s string, kws ...string) bool {
		for _, kw := range kws {
			if strings.Contains(s, kw) {
				return true
			}
		}
		return false
	}

	var mainTasks, flexTasks, habitTasks []timeline.PlanTaskView
	// Deduplicate against blocks already scheduled/carried onto targetDate ("顺延不翻倍")
	existingBlocks, _ := svc.store.ListDailyBlocks(targetDate)
	existingTaskIDs := map[string]bool{}
	existingSubjKeys := map[string]bool{}
	existingTotalMin := 0
	for _, eb := range existingBlocks {
		if eb.Status == model.BlockReportedOff {
			continue
		}
		if eb.TaskID != "" {
			existingTaskIDs[eb.TaskID] = true
		}
		if k := NormalizeTaskTitleKey(eb.Title); k != "" {
			existingSubjKeys[k] = true
		}
		existingTotalMin += eb.TargetMin
	}

	for _, t := range pv.Tasks {
		if t.Status != model.TaskStatusActive {
			continue
		}
		if existingTaskIDs[t.ID] || existingSubjKeys[NormalizeTaskTitleKey(t.Title)] {
			continue
		}
		combined := t.GroupName + " " + t.Title
		switch {
		case containsAny(combined, "论文", "换脑", "弹性", "毕业"):
			flexTasks = append(flexTasks, t)
		case containsAny(combined, "长期", "成长", "习惯", "英语", "练字", "写字", "读书", "身体", "运动") ||
			(t.TargetDailyMin > 0 && t.TargetDailyMin <= 30 && !containsAny(combined, "复盘", "常识")):
			habitTasks = append(habitTasks, t)
		default:
			mainTasks = append(mainTasks, t)
		}
	}

	ops := []model.ProposalOp{}
	totalActive := len(mainTasks) + len(flexTasks) + len(habitTasks)
	if totalActive > 0 {
		dayIdx := 0
		if td, err := time.ParseInLocation("2006-01-02", targetDate, time.Local); err == nil {
			dayIdx = td.YearDay()
		}
		if len(allowedSlots) >= 4 {
			if len(flexTasks) == 0 && len(habitTasks) == 0 {
				for i, t := range mainTasks {
					if i >= len(allowedSlots) {
						break
					}
					slot := allowedSlots[i]
					if containsAny(t.Title, "复盘", "常识") {
						slot = model.SlotEvening
					}
					ops = append(ops, makeBlockOp(t, slot))
				}
			} else {
				mainSlots := []string{model.SlotMorning, model.SlotAfternoon, model.SlotEvening}
				mainCap := 3
				if len(flexTasks) == 0 && len(habitTasks) == 0 {
					mainCap = len(allowedSlots)
				}
				for i, t := range mainTasks {
					if i >= mainCap {
						break
					}
					slot := mainSlots[i%len(mainSlots)]
					if containsAny(t.Title, "复盘", "常识") {
						slot = model.SlotEvening
					}
					ops = append(ops, makeBlockOp(t, slot))
				}
				if len(flexTasks) > 0 {
					ops = append(ops, makeBlockOp(flexTasks[dayIdx%len(flexTasks)], model.SlotFlex))
				}
				if len(habitTasks) > 0 {
					ops = append(ops, makeBlockOp(habitTasks[dayIdx%len(habitTasks)], model.SlotHabit))
				}
			}
		} else {
			// Afternoon-only (3) or evening-only (2): prioritize main tasks, optionally 1 flex/habit block.
			limit := len(allowedSlots)
			mainReserve := limit
			if (len(flexTasks) > 0 || len(habitTasks) > 0) && limit >= 2 {
				mainReserve = limit - 1
			}
			for i, t := range mainTasks {
				if i >= mainReserve || len(ops) >= limit {
					break
				}
				ops = append(ops, makeBlockOp(t, allowedSlots[len(ops)]))
			}
			if len(ops) < limit && len(flexTasks) > 0 {
				ops = append(ops, makeBlockOp(flexTasks[dayIdx%len(flexTasks)], model.SlotFlex))
			} else if len(ops) < limit && len(habitTasks) > 0 {
				ops = append(ops, makeBlockOp(habitTasks[dayIdx%len(habitTasks)], model.SlotHabit))
			}
			// Fill any leftover slot from remaining tasks
			for _, t := range append(append([]timeline.PlanTaskView{}, flexTasks...), habitTasks...) {
				if len(ops) >= limit {
					break
				}
				dup := false
				for _, op := range ops {
					if op.TaskID == t.ID {
						dup = true
						break
					}
				}
				if !dup {
					slot := model.SlotFlex
					if containsAny(t.GroupName+" "+t.Title, "长期", "成长", "习惯", "英语", "练字", "写字", "读书", "身体", "运动") {
						slot = model.SlotHabit
					}
					ops = append(ops, makeBlockOp(t, slot))
				}
			}
		}
	}
	if len(ops) == 0 {
		todos, _ := svc.store.ListUnscheduledTodos()
		for _, td := range todos {
			if td.Status == model.BlockDone || strings.TrimSpace(td.Title) == "" {
				continue
			}
			if len(ops) >= len(allowedSlots) {
				break
			}
			ops = append(ops, model.ProposalOp{
				Op:      model.OpMoveBlock,
				BlockID: td.ID,
				Date:    targetDate,
				Slot:    allowedSlots[len(ops)],
				Title:   td.Title,
				Status:  model.BlockTodo,
				Note:    "从待办池排入",
			})
		}
		if len(ops) == 0 {
			return model.PlanProposal{}, ErrNoGoalsOrTodos
		}
		summary := fmt.Sprintf("已从待办池为你排入%s（%s %s）的 %d 项待办，确认后生效。", dayHint, targetDate, weekdayCN(targetDate), len(ops))
		return svc.store.CreateProposal(model.PlanProposal{
			Author:  author,
			Summary: summary,
			Ops:     ops,
		})
	}

	planLabel := "当前阶段计划"
	if pv.Plan != nil && strings.TrimSpace(pv.Plan.Title) != "" {
		planLabel = pv.Plan.Title
	}
	summary := fmt.Sprintf("已从「%s」为你切出%s（%s %s）的 %d 个弹性推进格，确认后生效。", planLabel, dayHint, targetDate, weekdayCN(targetDate), len(ops))
	return svc.store.CreateProposal(model.PlanProposal{
		Author:  author,
		Summary: summary,
		Ops:     ops,
	})
}

// GenerateGoalBlueprintProposal turns a user's one-sentence goal description into a pending
// PlanProposal containing a complete StagePlan blueprint (upsert_blueprint) + anchors + next-day blocks.
func (svc *Service) GenerateGoalBlueprintProposal(ctx context.Context, goalText string, today string) (model.PlanProposal, error) {
	return svc.GenerateGoalBlueprintProposalForNote(ctx, goalText, today, "")
}

// GenerateGoalBlueprintProposalForNote is like GenerateGoalBlueprintProposal and links the resulting proposal to noteID.
func (svc *Service) GenerateGoalBlueprintProposalForNote(ctx context.Context, goalText string, today string, noteID string) (model.PlanProposal, error) {
	goalText = strings.TrimSpace(goalText)
	if goalText == "" {
		return model.PlanProposal{}, fmt.Errorf("goal text is required")
	}
	now := time.Now()
	realToday := model.PhysiologicalDate(now)
	if strings.TrimSpace(today) == "" {
		today = realToday
	}
	targetDate := today
	if targetDate == realToday && (now.Hour() >= 21 || now.Hour() < 4) {
		if t, err := time.ParseInLocation("2006-01-02", realToday, time.Local); err == nil {
			targetDate = t.AddDate(0, 0, 1).Format("2006-01-02")
		}
	}

	cfg := LoadConfig(svc.store)
	if cfg.Configured() {
		sys := fmt.Sprintf(`你是用户的个人规划与日程助理。用户用一句话描述了他的目标，请你帮他梳理成清晰的「阶段蓝图 + 硬锚点 + 首个完整日的弹性推进格」。
今天是 %s（%s），首个完整推进日设为 %s（%s）。
请严格只输出一个 JSON 对象，格式如下：
{
  "summary": "2-3句大白话说明蓝图怎么拆、每天大约投入多少、怎么防偏航",
  "blueprint": {
    "title": "简短阶段主题（20字内）",
    "guardrail": "一句话防偏航红线",
    "tasks": [
      {
        "code": "T1",
        "groupName": "大目标分组名",
        "deadline": "YYYY-MM-DD（无明确截止可留空）",
        "title": "可执行模块名",
        "targetDailyMin": 60,
        "matchPattern": "逗号分隔的常用App或网站关键词",
        "checklist": ["具体子任务1", "具体子任务2"]
      }
    ]
  },
  "anchors": [
    {"kind":"event","title":"如阶段验收","timeOfDay":"09:00","date":"","weekday":0,"pinned":true}
  ],
  "blocks": [
    {"date":"%s","slot":"morning|afternoon|evening|flex|habit","title":"具体推进格标题","targetMin":60,"note":"简短提示"}
  ]
}`, realToday, weekdayCN(realToday), targetDate, weekdayCN(targetDate), targetDate)

		if raw, err := svc.callChat(ctx, cfg, []ChatMessage{
			{Role: "system", Content: sys},
			{Role: "user", Content: goalText},
		}, 1600); err == nil {
			if js := extractJSONObject(raw); js != "" {
				var parsed struct {
					Summary   string              `json:"summary"`
					Blueprint model.BlueprintSpec `json:"blueprint"`
					Anchors   []struct {
						Kind      string `json:"kind"`
						Title     string `json:"title"`
						TimeOfDay string `json:"timeOfDay"`
						Date      string `json:"date"`
						Weekday   int    `json:"weekday"`
						Pinned    bool   `json:"pinned"`
					} `json:"anchors"`
					Blocks []struct {
						Date      string `json:"date"`
						Slot      string `json:"slot"`
						Title     string `json:"title"`
						TargetMin int    `json:"targetMin"`
						Note      string `json:"note"`
					} `json:"blocks"`
				}
				if err := json.Unmarshal([]byte(js), &parsed); err == nil && strings.TrimSpace(parsed.Blueprint.Title) != "" {
					ops := []model.ProposalOp{
						{
							Op:        model.OpUpsertBlueprint,
							Title:     parsed.Blueprint.Title,
							Blueprint: &parsed.Blueprint,
						},
					}
					for _, a := range parsed.Anchors {
						if strings.TrimSpace(a.Title) == "" {
							continue
						}
						wd := a.Weekday
						pin := a.Pinned
						ops = append(ops, model.ProposalOp{
							Op:        model.OpUpsertAnchor,
							Kind:      a.Kind,
							Title:     a.Title,
							TimeOfDay: a.TimeOfDay,
							Date:      a.Date,
							Weekday:   &wd,
							Pinned:    &pin,
						})
					}
					for _, b := range parsed.Blocks {
						if strings.TrimSpace(b.Title) == "" {
							continue
						}
						d := strings.TrimSpace(b.Date)
						if d == "" {
							d = targetDate
						}
						ops = append(ops, model.ProposalOp{
							Op:        model.OpUpsertBlock,
							Date:      d,
							Slot:      b.Slot,
							Title:     b.Title,
							TargetMin: b.TargetMin,
							Status:    model.BlockTodo,
							Note:      b.Note,
						})
					}
					sum := strings.TrimSpace(parsed.Summary)
					if sum == "" {
						sum = fmt.Sprintf("已按你的目标生成「%s」阶段蓝图（%d 个模块）及 %s 推进格草案。", parsed.Blueprint.Title, len(parsed.Blueprint.Tasks), targetDate)
					}
					return svc.store.CreateProposal(model.PlanProposal{
						NoteID:  noteID,
						Author:  "builtin",
						Summary: sum,
						Ops:     ops,
					})
				}
			}
		}
	}

	// Offline fallback: create a clean single-module blueprint + tomorrow block
	bp := model.BlueprintSpec{
		Title:     truncateRunes(goalText, 24),
		Guardrail: "减少短视频刷屏，按时作息，先完成每日核心格",
		Tasks: []model.BlueprintTaskSpec{
			{
				Code:           "T1",
				GroupName:      "核心目标",
				Title:          truncateRunes(goalText, 30),
				TargetDailyMin: 60,
				Checklist:      []string{"拆解第一周核心动作", "每日按格推进并复盘"},
			},
		},
	}
	return svc.store.CreateProposal(model.PlanProposal{
		NoteID:  noteID,
		Author:  "builtin",
		Summary: fmt.Sprintf("已按你的目标生成基础阶段蓝图「%s」与 %s 推进格草案（确认后生效）。", bp.Title, targetDate),
		Ops: []model.ProposalOp{
			{Op: model.OpUpsertBlueprint, Title: bp.Title, Blueprint: &bp},
			{Op: model.OpUpsertBlock, Date: targetDate, Slot: model.SlotMorning, Title: bp.Tasks[0].Title, TargetMin: 60, Status: model.BlockTodo},
		},
	})
}
