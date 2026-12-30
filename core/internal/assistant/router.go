package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/timeline"
)

// ErrAINotConfigured signals that no LLM key is configured on this node.
var ErrAINotConfigured = errors.New("ai provider is not configured")

// SayTodoAction represents a single unscheduled todo item extracted by the LLM router.
type SayTodoAction struct {
	Title string `json:"title"`
}

// SayLifeEntryAction represents a timeline life note extracted by the LLM router.
type SayLifeEntryAction struct {
	Title       string `json:"title"`
	Category    string `json:"category"`
	DurationMin int    `json:"durationMin"`
	Note        string `json:"note"`
}

// SayProposalDraft represents a pending schedule proposal drafted by the LLM router.
type SayProposalDraft struct {
	Summary string             `json:"summary"`
	Ops     []model.ProposalOp `json:"ops"`
}

// SayRouteResult is the structured output of the unified LLM "说一句" router.
// A single natural-language utterance can trigger a direct reply, todos, life entries,
// and/or a schedule proposal simultaneously.
type SayRouteResult struct {
	Intent      string               `json:"intent"` // ask | change | todo | block | note | mixed
	Model       string               `json:"model"`
	Reply       string               `json:"reply"`
	Todos       []SayTodoAction      `json:"todos"`
	LifeEntries []SayLifeEntryAction `json:"lifeEntries"`
	Proposal    *SayProposalDraft    `json:"proposal"`
}

// RouteSay uses the configured LLM + Muse's synced Playbook + live Hourglass context
// to understand arbitrary natural-language utterances (including compound requests)
// and emit structured actions/proposals in a single fast call.
func (svc *Service) RouteSay(ctx context.Context, text, today string) (*SayRouteResult, error) {
	cfg := LoadConfig(svc.store)
	if !cfg.Configured() {
		return nil, ErrAINotConfigured
	}
	if strings.TrimSpace(today) == "" {
		today = model.PhysiologicalDate(time.Now())
	}
	tToday, err := time.ParseInLocation("2006-01-02", today, time.Local)
	if err != nil {
		tToday = time.Now()
		today = model.PhysiologicalDate(tToday)
	}
	now := time.Now()

	playbook, playbookAuthor, _ := LoadPlaybook(svc.store)
	liveMemory, _, _ := LoadMuseMemory(svc.store)
	museBrief, _, _ := LoadMuseBrief(svc.store)
	anchors, _ := svc.store.ListAnchors()
	pv, _ := timeline.LoadPlan(svc.store, today, now, svc.openSpan(), cfg.OfflineGapMinutes)
	dayView, _ := timeline.LoadDay(svc.store, today, now, svc.openSpan(), cfg.OfflineGapMinutes)
	upcomingBlocks, _ := svc.store.ListDailyBlocksRange(
		tToday.Format("2006-01-02"),
		tToday.AddDate(0, 0, 7).Format("2006-01-02"),
	)
	unscheduledTodos, _ := svc.store.ListUnscheduledTodos()

	var driftMs int64
	for _, ct := range dayView.Totals {
		if ct.Category == model.CatLeisure {
			driftMs += ct.DurationMs
		}
	}

	var sys strings.Builder
	sys.WriteString("你是「沙漏 Hourglass」的内置实时语义调度助手（Muse 的实时执行副官）。\n")
	sys.WriteString("用户刚刚在「说一句」输入框里发了一句话。你需要结合用户的真实数据、Muse 的专属规则与动态记忆，一次性准确理解他的意图（支持复合句，一句话可以同时包含提问、改日程、加待办、补记时间轴），并只输出一个合法 JSON 对象。\n\n")

	if playbook != "" {
		sys.WriteString("【Muse 为该用户定制的专属规则与提示词（Playbook，最高优先级遵守）】\n")
		if playbookAuthor != "" {
			sys.WriteString(fmt.Sprintf("（由 %s 维护）\n", playbookAuthor))
		}
		sys.WriteString(playbook)
		sys.WriteString("\n\n")
	}
	if liveMemory != "" {
		sys.WriteString("【Muse 同步的用户近期动态记忆与状态（Live Memory）】\n")
		sys.WriteString(liveMemory)
		sys.WriteString("\n\n")
	}
	if museBrief != "" {
		sys.WriteString("【Muse 今日主帅批注】\n")
		sys.WriteString(museBrief)
		sys.WriteString("\n\n")
	}

	sys.WriteString("【硬规则】\n")
	sys.WriteString("1. 所有 pinned=true 的硬锚点绝对不能删除或挪走。\n")
	sys.WriteString("2. 任何涉及日程的修改（推迟/顺延/取消/报备休整/移动格子/新增今天或某天格子/删除格子）必须放进 proposal.ops，绝不口头假装改了；用户点确认后才生效。\n")
	sys.WriteString("3. 特别注意区分「被取消/推迟的日子」和「顺延目标日」：例如“推迟到明天”是把今天(" + today + ")标为已报备推迟并把今天未完成格用 move_block 移到明天(" + tToday.AddDate(0, 0, 1).Format("2006-01-02") + ")，千万不要把明天标成 reported_off！且 move_block 必须排在 mark_day_reported 之前。\n")
	sys.WriteString("4. 不确定时间或只需记下来等后续安排的事放 todos；已经发生的生活事件（如“刚睡醒/吃了午饭/去散步了”）放 lifeEntries；纯提问或询问进度只填 reply。\n")
	sys.WriteString("5. slot 只能是 morning | afternoon | evening | flex | habit；op 只能是 move_block | upsert_block | delete_block | mark_day_reported | upsert_anchor。\n")
	sys.WriteString("6. 只输出纯 JSON，不要输出 Markdown 代码块之外的多余文字：\n")
	sys.WriteString(`{"intent":"ask|change|todo|block|note|mixed","reply":"简短克制的中文回复（纯提问时给完整有数据支撑的回答；执行操作时1句交代清楚）","todos":[{"title":"待办标题"}],"lifeEntries":[{"title":"事件","category":"life|work|study|leisure|other","durationMin":30,"note":""}],"proposal":{"summary":"用1-2句大白话说清楚草案要怎么调","ops":[{"op":"move_block|upsert_block|delete_block|mark_day_reported|upsert_anchor","blockId":"移动或删除已有格时必填真实id","date":"YYYY-MM-DD","slot":"morning|afternoon|evening|flex|habit","title":"标题","targetMin":60,"taskId":"可选","status":"todo|carried|reported_off","note":"简短说明"}]}}` + "\n")
	sys.WriteString("（如果不需要某项，todos/lifeEntries 设为空数组 []，proposal 设为 null。）\n\n")

	sys.WriteString("【当前真实上下文】\n")
	sys.WriteString(fmt.Sprintf("- 今天生理日：%s（%s），当前时间：%s\n", today, weekdayCN(today), now.Format("15:04")))
	sys.WriteString(fmt.Sprintf("- 明天：%s（%s），后天：%s（%s）\n",
		tToday.AddDate(0, 0, 1).Format("2006-01-02"), weekdayCN(tToday.AddDate(0, 0, 1).Format("2006-01-02")),
		tToday.AddDate(0, 0, 2).Format("2006-01-02"), weekdayCN(tToday.AddDate(0, 0, 2).Format("2006-01-02"))))
	sys.WriteString(fmt.Sprintf("- 今日已记录总活跃：%s，娱乐刷屏：%dm\n", fmtDur(dayView.ActiveMs), driftMs/60000))

	if len(anchors) > 0 {
		sys.WriteString("- 当前锚点：\n")
		for _, a := range anchors {
			sys.WriteString(fmt.Sprintf("  * [%s] id=%s kind=%s time=%s date=%s weekday=%d pinned=%v\n",
				a.Title, a.ID, a.Kind, a.TimeOfDay, a.Date, a.Weekday, a.Pinned))
		}
	}
	if pv.Plan != nil {
		sys.WriteString(fmt.Sprintf("- 当前阶段蓝图：%s（红线：%s）\n", pv.Plan.Title, pv.Plan.Guardrail))
		for _, t := range pv.Tasks {
			sys.WriteString(fmt.Sprintf("  * taskId=%s code=%s title=%s daily=%dm\n", t.ID, t.Code, t.Title, t.TargetDailyMin))
		}
	}
	if len(upcomingBlocks) > 0 {
		sys.WriteString("- 今明及未来7天已有推进格（move_block/delete_block 请用这里的真实 blockId）：\n")
		for _, blk := range upcomingBlocks {
			sys.WriteString(fmt.Sprintf("  * blockId=%s date=%s slot=%s status=%s title=%s target=%dm\n",
				blk.ID, blk.Date, blk.Slot, blk.Status, blk.Title, blk.TargetMin))
		}
	}
	if len(unscheduledTodos) > 0 {
		sys.WriteString("- 当前待办池：\n")
		for _, td := range unscheduledTodos {
			sys.WriteString(fmt.Sprintf("  * id=%s title=%s\n", td.ID, td.Title))
		}
	}

	raw, err := svc.callChat(ctx, cfg, []ChatMessage{
		{Role: "system", Content: sys.String()},
		{Role: "user", Content: text},
	}, 1400)
	if err != nil {
		return nil, err
	}
	jsonStr := extractJSONObject(raw)
	if jsonStr == "" {
		return nil, fmt.Errorf("llm router returned non-json")
	}

	var parsed SayRouteResult
	if err := json.Unmarshal([]byte(jsonStr), &parsed); err != nil {
		return nil, err
	}
	parsed.Model = cfg.Model
	parsed.Reply = strings.TrimSpace(parsed.Reply)
	if parsed.Proposal != nil {
		parsed.Proposal.Summary = strings.TrimSpace(parsed.Proposal.Summary)
		if len(parsed.Proposal.Ops) == 0 {
			parsed.Proposal = nil
		}
	}

	// Filter blank todos / life entries
	cleanTodos := make([]SayTodoAction, 0, len(parsed.Todos))
	for _, td := range parsed.Todos {
		if t := strings.TrimSpace(td.Title); t != "" {
			cleanTodos = append(cleanTodos, SayTodoAction{Title: t})
		}
	}
	parsed.Todos = cleanTodos

	cleanLife := make([]SayLifeEntryAction, 0, len(parsed.LifeEntries))
	for _, le := range parsed.LifeEntries {
		if t := strings.TrimSpace(le.Title); t != "" {
			if !model.ValidCategory(le.Category) {
				le.Category = model.CatOther
			}
			if le.DurationMin <= 0 || le.DurationMin > 720 {
				le.DurationMin = 30
			}
			le.Title = t
			le.Note = strings.TrimSpace(le.Note)
			cleanLife = append(cleanLife, le)
		}
	}
	parsed.LifeEntries = cleanLife

	if parsed.Reply == "" && len(parsed.Todos) == 0 && len(parsed.LifeEntries) == 0 && parsed.Proposal == nil {
		return nil, fmt.Errorf("llm router returned empty actions")
	}
	if strings.TrimSpace(parsed.Intent) == "" {
		switch {
		case parsed.Proposal != nil && (len(parsed.Todos) > 0 || len(parsed.LifeEntries) > 0):
			parsed.Intent = "mixed"
		case parsed.Proposal != nil:
			parsed.Intent = "change"
		case len(parsed.Todos) > 0:
			parsed.Intent = "todo"
		case len(parsed.LifeEntries) > 0:
			parsed.Intent = "note"
		default:
			parsed.Intent = "ask"
		}
	}
	return &parsed, nil
}
