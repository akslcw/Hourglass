package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/timeline"
)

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
	prop := buildFallbackProposal(note, today, pv)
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
	b.WriteString("【硬规则】\n")
	b.WriteString("1. 所有带 pinned=true 的硬锚点（例如周日09:00粉笔模考）绝对不能被删除或挪走。\n")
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

var reDayNum = regexp.MustCompile(`(\d{1,2})\s*[号日]`)

func buildFallbackProposal(note model.ChangeNote, today string, pv timeline.PlanView) model.PlanProposal {
	dates := append([]string(nil), note.AffectedDates...)
	if len(dates) == 0 {
		tNow, err := time.ParseInLocation("2006-01-02", today, time.Local)
		if err != nil {
			tNow = time.Now()
		}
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
	}

	ops := []model.ProposalOp{}
	if len(dates) > 0 {
		for _, d := range dates {
			ops = append(ops, model.ProposalOp{
				Op:    model.OpMarkDayReported,
				Date:  d,
				Title: "已报备变动",
				Note:  note.Content,
			})
		}
		return model.PlanProposal{
			NoteID:  note.ID,
			Author:  "builtin",
			Summary: fmt.Sprintf("已先按你的留言将 %s 标记为「已报备变动日」（硬锚点保持不动），确认后生效，你也可以让 Muse 进一步帮你细匀任务。", strings.Join(dates, "、")),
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
// into 3-5 elastic daily blocks as a pending PlanProposal awaiting 1-tap confirmation.
func (svc *Service) GenerateDailyDraft(ctx context.Context, date string, author string) (model.PlanProposal, error) {
	now := time.Now()
	if strings.TrimSpace(date) == "" {
		date = model.PhysiologicalDate(now)
	}
	if strings.TrimSpace(author) == "" {
		author = "builtin"
	}
	cfg := LoadConfig(svc.store)
	pv, err := timeline.LoadPlan(svc.store, date, now, svc.openSpan(), cfg.OfflineGapMinutes)
	if err != nil {
		return model.PlanProposal{}, err
	}

	// Build a crisp 3-5 block elastic schedule from active tasks & their next unchecked checklist item.
	slots := []string{model.SlotMorning, model.SlotMorning, model.SlotAfternoon, model.SlotEvening, model.SlotFlex}
	ops := []model.ProposalOp{}
	for _, t := range pv.Tasks {
		if t.Status != model.TaskStatusActive {
			continue
		}
		if len(ops) >= 4 {
			break
		}
		title := t.Title
		note := ""
		for _, item := range t.Checklist {
			if !item.Done && strings.TrimSpace(item.Text) != "" {
				note = truncateRunes(strings.TrimSpace(item.Text), 42)
				break
			}
		}
		slot := slots[len(ops)]
		if strings.Contains(t.Title, "论文") || strings.Contains(t.GroupName, "论文") {
			slot = model.SlotFlex
		} else if strings.Contains(t.Title, "复盘") || strings.Contains(t.Title, "常识") {
			slot = model.SlotEvening
		}
		target := t.TargetDailyMin
		if target <= 0 {
			target = 45
		}
		ops = append(ops, model.ProposalOp{
			Op:        model.OpUpsertBlock,
			Date:      date,
			Slot:      slot,
			Title:     title,
			TargetMin: target,
			TaskID:    t.ID,
			Status:    model.BlockTodo,
			Note:      note,
		})
	}
	if len(ops) == 0 {
		ops = append(ops,
			model.ProposalOp{Op: model.OpUpsertBlock, Date: date, Slot: model.SlotMorning, Title: "核心主线推进（第 1 格）", TargetMin: 60, Status: model.BlockTodo},
			model.ProposalOp{Op: model.OpUpsertBlock, Date: date, Slot: model.SlotAfternoon, Title: "核心主线推进（第 2 格）", TargetMin: 60, Status: model.BlockTodo},
			model.ProposalOp{Op: model.OpUpsertBlock, Date: date, Slot: model.SlotHabit, Title: "每日小格（英语 / 练字 / 运动）", TargetMin: 25, Status: model.BlockTodo},
		)
	}

	planLabel := "当前阶段计划"
	if pv.Plan != nil && strings.TrimSpace(pv.Plan.Title) != "" {
		planLabel = pv.Plan.Title
	}
	summary := fmt.Sprintf("已从「%s」为你切出 %s（%s）的 %d 个弹性推进格，确认后立即开始。", planLabel, date, weekdayCN(date), len(ops))
	return svc.store.CreateProposal(model.PlanProposal{
		Author:  author,
		Summary: summary,
		Ops:     ops,
	})
}
