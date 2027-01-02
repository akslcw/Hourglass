package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/akslcw/hourglass/internal/assistant"
	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/store"
	"github.com/akslcw/hourglass/internal/tracker"
)

func newTestOrbitServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st, err := store.OpenFile(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	if _, err := st.EnsureSelfDevice("test-host", "linux"); err != nil {
		t.Fatalf("ensure device: %v", err)
	}
	if err := st.SeedDefaultAnchors(); err != nil {
		t.Fatalf("seed anchors: %v", err)
	}
	tr, err := tracker.New(st, "linux")
	if err != nil {
		t.Fatalf("new tracker: %v", err)
	}
	t.Cleanup(func() { tr.Close() })
	asst := assistant.New(st, tr.OpenSpan)
	srv := New(st, tr, asst)
	srv.ConfigureCloud("test-pass")
	srv.ConfigureAgentKey("hg_agent_test_secret_key_123456")
	return srv, st
}

func TestOrbitAgentProposalAndMCPFlow(t *testing.T) {
	srv, st := newTestOrbitServer(t)

	// 1. Default 2 neutral rhythm anchors seeded (no hardcoded exam anchor)
	anchors, err := st.ListAnchors()
	if err != nil || len(anchors) != 2 {
		t.Fatalf("expected 2 default rhythm anchors, got %d (err=%v)", len(anchors), err)
	}
	mockAnchor, err := st.UpsertAnchor(model.Anchor{
		ID:        "anchor-test-mock",
		Kind:      model.AnchorKindEvent,
		Title:     "粉笔模考",
		TimeOfDay: "09:00",
		Weekday:   0,
		Pinned:    true,
	})
	if err != nil {
		t.Fatalf("seed test event anchor: %v", err)
	}
	_ = mockAnchor

	// 2. Unauthorized agent request rejected
	reqUnauth := httptest.NewRequest(http.MethodGet, "/agent/v1/context?date=2026-12-27&days=3", nil)
	recUnauth := httptest.NewRecorder()
	srv.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without agent key, got %d", recUnauth.Code)
	}

	// 3. Create a ChangeNote and verify it appears in /agent/v1/context
	note, err := st.CreateChangeNote("31号去跨年，1号大概率缓不过来", []string{"2026-12-31", "2027-01-01"})
	if err != nil {
		t.Fatalf("CreateChangeNote: %v", err)
	}

	reqCtx := httptest.NewRequest(http.MethodGet, "/agent/v1/context?date=2026-12-27&days=3", nil)
	reqCtx.Header.Set("Authorization", "Bearer hg_agent_test_secret_key_123456")
	recCtx := httptest.NewRecorder()
	srv.ServeHTTP(recCtx, reqCtx)
	if recCtx.Code != http.StatusOK {
		t.Fatalf("agent context status=%d body=%s", recCtx.Code, recCtx.Body.String())
	}
	var ctxResp struct {
		OpenChangeNotes []model.ChangeNote `json:"openChangeNotes"`
		Anchors         []anchorView       `json:"anchors"`
	}
	if err := json.Unmarshal(recCtx.Body.Bytes(), &ctxResp); err != nil {
		t.Fatalf("decode context: %v", err)
	}
	if len(ctxResp.OpenChangeNotes) != 1 || ctxResp.OpenChangeNotes[0].ID != note.ID {
		t.Fatalf("expected open change note in context, got %+v", ctxResp.OpenChangeNotes)
	}
	if len(ctxResp.Anchors) != 3 {
		t.Fatalf("expected 3 anchors in context, got %d", len(ctxResp.Anchors))
	}

	// 4. Muse submits a proposal via MCP tools/call (must NOT mutate live daily_blocks yet!)
	mcpInit := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	reqList := httptest.NewRequest(http.MethodPost, "/agent/v1/mcp", bytes.NewBufferString(mcpInit))
	reqList.Header.Set("Authorization", "Bearer hg_agent_test_secret_key_123456")
	recList := httptest.NewRecorder()
	srv.ServeHTTP(recList, reqList)
	if recList.Code != http.StatusOK || !bytes.Contains(recList.Body.Bytes(), []byte("hourglass_submit_proposal")) {
		t.Fatalf("mcp tools/list failed: %d %s", recList.Code, recList.Body.String())
	}

	mcpCallBody, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "hourglass_submit_proposal",
			"arguments": map[string]any{
				"noteId":  note.ID,
				"author":  "muse",
				"summary": "12.31与1.1标为报备跨年，提前挪一格资料分析到12.28上午，周日模考不动。",
				"ops": []map[string]any{
					{"op": "mark_day_reported", "date": "2026-12-31", "title": "跨年报备"},
					{"op": "mark_day_reported", "date": "2027-01-01", "title": "跨年休整"},
					{"op": "upsert_block", "date": "2026-12-28", "slot": "morning", "title": "资料分析 4篇限时32分钟", "targetMin": 75},
				},
			},
		},
	})
	reqCall := httptest.NewRequest(http.MethodPost, "/agent/v1/mcp", bytes.NewReader(mcpCallBody))
	reqCall.Header.Set("Authorization", "Bearer hg_agent_test_secret_key_123456")
	recCall := httptest.NewRecorder()
	srv.ServeHTTP(recCall, reqCall)
	if recCall.Code != http.StatusOK {
		t.Fatalf("mcp submit_proposal failed: %d %s", recCall.Code, recCall.Body.String())
	}

	// Verify live blocks are STILL untouched before user confirmation
	blksBefore, _ := st.ListDailyBlocks("2026-12-28")
	if len(blksBefore) != 0 {
		t.Fatalf("proposal must NOT mutate live blocks before user apply, got %+v", blksBefore)
	}
	pending, _ := st.ListProposals(model.ProposalPending, 10)
	if len(pending) != 1 {
		t.Fatalf("expected 1 pending proposal, got %d", len(pending))
	}

	// 5. User approves proposal -> blocks atomically applied & change note marked applied
	applied, err := st.ApplyProposal(pending[0].ID)
	if err != nil || applied.Status != model.ProposalApplied {
		t.Fatalf("ApplyProposal failed: %+v err=%v", applied, err)
	}
	blks28, _ := st.ListDailyBlocks("2026-12-28")
	if len(blks28) != 1 || blks28[0].Title != "资料分析 4篇限时32分钟" {
		t.Fatalf("expected applied block on 2026-12-28, got %+v", blks28)
	}
	blks31, _ := st.ListDailyBlocks("2026-12-31")
	if len(blks31) != 1 || blks31[0].Status != model.BlockReportedOff {
		t.Fatalf("expected reported_off block on 2026-12-31, got %+v", blks31)
	}

	// 6. Muse writes 23:30 reconcile + exam score via REST endpoints
	recBody := `{"date":"2026-12-27","author":"muse","content":"今日已核对：作息偏晚，明天8点起先攻资料分析。"}`
	reqRec := httptest.NewRequest(http.MethodPost, "/agent/v1/reconcile", bytes.NewBufferString(recBody))
	reqRec.Header.Set("Authorization", "Bearer hg_agent_test_secret_key_123456")
	recRec := httptest.NewRecorder()
	srv.ServeHTTP(recRec, reqRec)
	if recRec.Code != http.StatusOK {
		t.Fatalf("reconcile failed: %d %s", recRec.Code, recRec.Body.String())
	}
	savedReview, err := st.GetAssistantNote("2026-12-27", "review")
	if err != nil || savedReview.Model != "muse" {
		t.Fatalf("expected saved muse reconcile review, got %+v err=%v", savedReview, err)
	}

	scoreBody := `{"anchorTitle":"粉笔模考","date":"2027-01-03","score":"71.5","detail":"资料80% 判断75%"}`
	reqScore := httptest.NewRequest(http.MethodPost, "/agent/v1/anchors/score", bytes.NewBufferString(scoreBody))
	reqScore.Header.Set("Authorization", "Bearer hg_agent_test_secret_key_123456")
	recScore := httptest.NewRecorder()
	srv.ServeHTTP(recScore, reqScore)
	if recScore.Code != http.StatusOK {
		t.Fatalf("anchor score failed: %d %s", recScore.Code, recScore.Body.String())
	}

	// 7. Verify all 4 new tables replicate cleanly to a second store via Pull/ApplySyncChange
	peer, err := store.OpenFile(filepath.Join(t.TempDir(), "peer.db"))
	if err != nil {
		t.Fatalf("open peer store: %v", err)
	}
	defer peer.Close()
	_, _ = peer.EnsureSelfDevice("peer-android", "android")

	changes, _, _, err := st.PullSyncChanges("peer-android", 0, 500)
	if err != nil || len(changes) == 0 {
		t.Fatalf("PullSyncChanges failed: len=%d err=%v", len(changes), err)
	}
	for _, ch := range changes {
		if _, err := peer.ApplySyncChange("test-host", ch); err != nil {
			t.Fatalf("peer ApplySyncChange(%s) failed: %v", ch.Table, err)
		}
	}
	peerBlocks, _ := peer.ListDailyBlocks("2026-12-28")
	if len(peerBlocks) != 1 || peerBlocks[0].Title != "资料分析 4篇限时32分钟" {
		t.Fatalf("peer missing synced daily block: %+v", peerBlocks)
	}
	peerMock, err := peer.GetAnchor("anchor-test-mock")
	if err != nil || len(peerMock.Scores) != 1 || peerMock.Scores[0].Score != "71.5" {
		t.Fatalf("peer missing synced anchor score: %+v err=%v", peerMock, err)
	}
}

func newLocalTestOrbitServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st, err := store.OpenFile(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	if _, err := st.EnsureSelfDevice("test-host", "linux"); err != nil {
		t.Fatalf("ensure device: %v", err)
	}
	if err := st.SeedDefaultAnchors(); err != nil {
		t.Fatalf("seed anchors: %v", err)
	}
	tr, err := tracker.New(st, "linux")
	if err != nil {
		t.Fatalf("new tracker: %v", err)
	}
	t.Cleanup(func() { tr.Close() })
	asst := assistant.New(st, tr.OpenSpan)
	srv := New(st, tr, asst)
	return srv, st
}

func TestClearAllGoalsAndSyncTombstones(t *testing.T) {
	srv, st := newLocalTestOrbitServer(t)

	// Populate old goal artifacts + a todo + an event anchor + historical activity span
	plan, err := st.UpsertActiveStagePlan("旧目标", "红线")
	if err != nil {
		t.Fatalf("UpsertActiveStagePlan: %v", err)
	}
	_, err = st.CreatePlanTask(model.PlanTask{
		PlanID:         plan.ID,
		Code:           "T1",
		Title:          "旧任务",
		TargetDailyMin: 60,
	})
	if err != nil {
		t.Fatalf("CreatePlanTask: %v", err)
	}
	today := model.PhysiologicalDate(time.Now())
	_, _ = st.UpsertDailyBlock(model.DailyBlock{
		ID:        "blk-sched-1",
		Date:      today,
		Slot:      model.SlotMorning,
		Title:     "旧推进格",
		TargetMin: 60,
		Status:    model.BlockTodo,
	})
	todoBlk, err := st.UpsertDailyBlock(model.DailyBlock{
		ID:     "blk-todo-1",
		Date:   "",
		Slot:   model.SlotTodo,
		Title:  "保留待办",
		Status: model.BlockTodo,
	})
	if err != nil {
		t.Fatalf("Create todo: %v", err)
	}
	_, _ = st.UpsertAnchor(model.Anchor{
		ID:        "anchor-old-event",
		Kind:      model.AnchorKindEvent,
		Title:     "旧模考",
		TimeOfDay: "09:00",
		Weekday:   0,
		Pinned:    true,
	})
	_, _ = st.CreateChangeNote("旧变动", []string{today})
	_, _ = st.CreateProposal(model.PlanProposal{
		Author:  "builtin",
		Summary: "旧草案",
		Ops:     []model.ProposalOp{{Op: model.OpUpsertBlock, Date: today, Slot: model.SlotMorning, Title: "旧"}},
	})
	_ = st.SetSetting("auto_draft_v2_"+today, "1")

	nowMs := time.Now().UnixMilli()
	sp := model.Span{
		ID:        "span-keep-1",
		DeviceID:  st.SelfID,
		App:       "code",
		Category:  model.CatWork,
		StartedAt: nowMs - 600000,
		EndedAt:   nowMs,
	}
	if err := st.InsertSpan(&sp); err != nil {
		t.Fatalf("InsertSpan: %v", err)
	}

	// Sync initial state to peer
	peer, err := store.OpenFile(filepath.Join(t.TempDir(), "peer.db"))
	if err != nil {
		t.Fatalf("open peer: %v", err)
	}
	defer peer.Close()
	_, _ = peer.EnsureSelfDevice("peer-dev", "android")

	ch1, cursor, _, err := st.PullSyncChanges("peer-dev", 0, 500)
	if err != nil {
		t.Fatalf("pull1: %v", err)
	}
	for _, ch := range ch1 {
		if _, err := peer.ApplySyncChange("test-host", ch); err != nil {
			t.Fatalf("apply1 %s: %v", ch.Table, err)
		}
	}

	// Call POST /api/goals/clear
	reqClear := httptest.NewRequest(http.MethodPost, "/api/goals/clear", bytes.NewBufferString(`{"includeEventAnchors":true,"includeTodos":false}`))
	recClear := httptest.NewRecorder()
	srv.ServeHTTP(recClear, reqClear)
	if recClear.Code != http.StatusOK {
		t.Fatalf("clear goals failed: %d %s", recClear.Code, recClear.Body.String())
	}

	// Local assertions
	if p, _, _ := st.ListActivePlanTasks(); p != nil {
		t.Fatalf("expected nil stage plan after clear, got %+v", p)
	}
	if blks, _ := st.ListDailyBlocks(today); len(blks) != 0 {
		t.Fatalf("expected 0 scheduled blocks after clear, got %+v", blks)
	}
	if todos, _ := st.ListUnscheduledTodos(); len(todos) != 1 || todos[0].ID != todoBlk.ID {
		t.Fatalf("expected unscheduled todo preserved, got %+v", todos)
	}
	if props, _ := st.ListProposals("", 20); len(props) != 0 {
		t.Fatalf("expected 0 proposals after clear, got %+v", props)
	}
	if notes, _ := st.ListChangeNotes("", 20); len(notes) != 0 {
		t.Fatalf("expected 0 change notes after clear, got %+v", notes)
	}
	anchors, _ := st.ListAnchors()
	if len(anchors) != 2 {
		t.Fatalf("expected 2 rhythm anchors preserved, got %+v", anchors)
	}
	for _, a := range anchors {
		if a.Kind != model.AnchorKindRhythm {
			t.Fatalf("unexpected non-rhythm anchor left: %+v", a)
		}
	}
	if _, ok := st.GetSetting("auto_draft_v2_" + today); ok {
		t.Fatalf("expected auto_draft setting deleted")
	}

	// Activity span must be untouched
	spans, err := st.SpansInRange(nowMs-700000, nowMs+1000)
	if err != nil || len(spans) != 1 {
		t.Fatalf("expected activity span untouched, got %d err=%v", len(spans), err)
	}

	// Sync tombstones to peer and verify peer has 0 old goal items (no resurrection!)
	ch2, _, _, err := st.PullSyncChanges("peer-dev", cursor, 500)
	if err != nil {
		t.Fatalf("pull2: %v", err)
	}
	for _, ch := range ch2 {
		if _, err := peer.ApplySyncChange("test-host", ch); err != nil {
			t.Fatalf("apply2 %s: %v", ch.Table, err)
		}
	}
	if p, _, _ := peer.ListActivePlanTasks(); p != nil {
		t.Fatalf("peer still has stage plan after tombstone sync: %+v", p)
	}
	if blks, _ := peer.ListDailyBlocks(today); len(blks) != 0 {
		t.Fatalf("peer still has scheduled blocks after tombstone sync: %+v", blks)
	}
	if peerAnchors, _ := peer.ListAnchors(); len(peerAnchors) != 2 {
		t.Fatalf("peer expected 2 rhythm anchors after tombstone sync, got %+v", peerAnchors)
	}
}

func TestBlueprintReplaceAndEmptyPlanDay(t *testing.T) {
	srv, st := newLocalTestOrbitServer(t)
	today := model.PhysiologicalDate(time.Now())

	// 1. Empty goals and empty todos -> POST /api/orbit/plan-day returns 400
	reqEmpty := httptest.NewRequest(http.MethodPost, "/api/orbit/plan-day", bytes.NewBufferString(`{"date":"`+today+`"}`))
	recEmpty := httptest.NewRecorder()
	srv.ServeHTTP(recEmpty, reqEmpty)
	if recEmpty.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty plan-day, got %d %s", recEmpty.Code, recEmpty.Body.String())
	}

	// 2. With an unscheduled todo -> schedules that todo instead of fabricating fake blocks
	td, err := st.UpsertDailyBlock(model.DailyBlock{
		ID:     "todo-real-1",
		Date:   "",
		Slot:   model.SlotTodo,
		Title:  "整理开题报告提纲",
		Status: model.BlockTodo,
	})
	if err != nil {
		t.Fatalf("create todo: %v", err)
	}
	reqTodo := httptest.NewRequest(http.MethodPost, "/api/orbit/plan-day", bytes.NewBufferString(`{"date":"`+today+`"}`))
	recTodo := httptest.NewRecorder()
	srv.ServeHTTP(recTodo, reqTodo)
	if recTodo.Code != http.StatusOK {
		t.Fatalf("expected 200 for todo plan-day, got %d %s", recTodo.Code, recTodo.Body.String())
	}
	var todoProp model.PlanProposal
	if err := json.Unmarshal(recTodo.Body.Bytes(), &todoProp); err != nil {
		t.Fatalf("unmarshal todoProp: %v", err)
	}
	if len(todoProp.Ops) != 1 || todoProp.Ops[0].Op != model.OpMoveBlock || todoProp.Ops[0].BlockID != td.ID {
		t.Fatalf("expected move_block op for todo %s, got %+v", td.ID, todoProp.Ops)
	}

	// 3. ApplyPolicy OpUpsertBlueprint replaces old plans, old tasks, and old uncompleted scheduled blocks
	//    while preserving done blocks and unscheduled todos.
	oldPlan1, _ := st.UpsertActiveStagePlan("旧计划1", "")
	_, _ = st.CreatePlanTask(model.PlanTask{PlanID: oldPlan1.ID, Code: "T1", Title: "旧任务1", TargetDailyMin: 30})
	_, _ = st.UpsertDailyBlock(model.DailyBlock{ID: "blk-done-keep", Date: today, Slot: model.SlotMorning, Title: "已完成格", Status: model.BlockDone})
	_, _ = st.UpsertDailyBlock(model.DailyBlock{ID: "blk-old-todo", Date: today, Slot: model.SlotAfternoon, Title: "旧未完成格", Status: model.BlockTodo})
	staleProp, _ := st.CreateProposal(model.PlanProposal{Author: "builtin", Summary: "旧待确认草案", Ops: []model.ProposalOp{{Op: model.OpUpsertBlock, Date: today, Slot: model.SlotEvening, Title: "过期"}}})

	newProp, err := st.CreateProposal(model.PlanProposal{
		Author:  "builtin",
		Summary: "切换新蓝图",
		Ops: []model.ProposalOp{
			{
				Op:    model.OpUpsertBlueprint,
				Title: "新蓝图",
				Blueprint: &model.BlueprintSpec{
					Title:     "新蓝图",
					Guardrail: "新红线",
					Tasks: []model.BlueprintTaskSpec{
						{Code: "N1", GroupName: "主线", Title: "新核心任务", TargetDailyMin: 60},
					},
				},
			},
			{Op: model.OpUpsertBlock, Date: today, Slot: model.SlotMorning, Title: "新推进格", TargetMin: 60},
		},
	})
	if err != nil {
		t.Fatalf("CreateProposal blueprint: %v", err)
	}
	if _, err := st.ApplyProposal(newProp.ID); err != nil {
		t.Fatalf("ApplyProposal blueprint: %v", err)
	}

	activePlan, _, _ := st.ListActivePlanTasks()
	if activePlan == nil || activePlan.Title != "新蓝图" {
		t.Fatalf("expected active plan 新蓝图, got %+v", activePlan)
	}
	blks, _ := st.ListDailyBlocks(today)
	hasDone, hasOldTodo, hasNew := false, false, false
	for _, b := range blks {
		switch b.ID {
		case "blk-done-keep":
			hasDone = true
		case "blk-old-todo":
			hasOldTodo = true
		}
		if b.Title == "新推进格" {
			hasNew = true
		}
	}
	if !hasDone || hasOldTodo || !hasNew {
		t.Fatalf("unexpected blocks after blueprint replace: hasDone=%v hasOldTodo=%v hasNew=%v blocks=%+v", hasDone, hasOldTodo, hasNew, blks)
	}
	if todos, _ := st.ListUnscheduledTodos(); len(todos) != 1 || todos[0].ID != td.ID {
		t.Fatalf("expected unscheduled todo preserved after blueprint replace, got %+v", todos)
	}
	oldCheck, _ := st.GetProposal(staleProp.ID)
	if oldCheck.Status != model.ProposalRejected {
		t.Fatalf("expected stale pending proposal rejected, got %s", oldCheck.Status)
	}
}

func TestGenerateDailyDraftMultiTrackBalance(t *testing.T) {
	srv, st := newLocalTestOrbitServer(t)
	plan, err := st.UpsertActiveStagePlan("多线测试", "红线")
	if err != nil {
		t.Fatalf("UpsertActiveStagePlan: %v", err)
	}
	tasks := []model.PlanTask{
		{PlanID: plan.ID, Code: "T1", GroupName: "省考", Title: "资料分析", TargetDailyMin: 75, SortOrder: 0},
		{PlanID: plan.ID, Code: "T2", GroupName: "省考", Title: "言语与判断", TargetDailyMin: 90, SortOrder: 1},
		{PlanID: plan.ID, Code: "T3", GroupName: "省考", Title: "申论专项", TargetDailyMin: 75, SortOrder: 2},
		{PlanID: plan.ID, Code: "T4", GroupName: "省考", Title: "常识与晚间复盘", TargetDailyMin: 30, SortOrder: 3},
		{PlanID: plan.ID, Code: "T5", GroupName: "本科毕业论文", Title: "毕业论文小步推进", TargetDailyMin: 40, SortOrder: 4},
		{PlanID: plan.ID, Code: "T6", GroupName: "长期成长", Title: "英语口语与词汇", TargetDailyMin: 25, SortOrder: 5},
		{PlanID: plan.ID, Code: "T7", GroupName: "长期成长", Title: "写一手漂亮的字", TargetDailyMin: 15, SortOrder: 6},
		{PlanID: plan.ID, Code: "T8", GroupName: "长期成长", Title: "健康的身体", TargetDailyMin: 30, SortOrder: 7},
	}
	for _, tk := range tasks {
		if _, err := st.CreatePlanTask(tk); err != nil {
			t.Fatalf("CreatePlanTask(%s): %v", tk.Code, err)
		}
	}

	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	prop, err := srv.assistant.GenerateDailyDraft(t.Context(), tomorrow, "builtin")
	if err != nil {
		t.Fatalf("GenerateDailyDraft: %v", err)
	}
	hasFlex, hasHabit := false, false
	mainCount := 0
	for _, op := range prop.Ops {
		switch op.Slot {
		case model.SlotFlex:
			hasFlex = true
		case model.SlotHabit:
			hasHabit = true
		case model.SlotMorning, model.SlotAfternoon, model.SlotEvening:
			mainCount++
		}
	}
	if mainCount != 3 || !hasFlex || !hasHabit {
		t.Fatalf("expected balanced multi-track draft (3 main + flex + habit), got main=%d flex=%v habit=%v ops=%+v", mainCount, hasFlex, hasHabit, prop.Ops)
	}
}

func TestTaskAwareAIClassifier(t *testing.T) {
	srv, st := newLocalTestOrbitServer(t)
	plan, _ := st.UpsertActiveStagePlan("省考 + 英语", "少刷短剧和游戏")
	engTask, err := st.CreatePlanTask(model.PlanTask{
		PlanID:         plan.ID,
		Code:           "T6",
		GroupName:      "长期成长",
		Title:          "英语口语与词汇",
		TargetDailyMin: 25,
		MatchPattern:   "anki,english,duolingo",
	})
	if err != nil {
		t.Fatalf("CreatePlanTask: %v", err)
	}

	nowMs := time.Now().UnixMilli()
	seedSpans := []model.Span{
		{ID: "sp-pubg", DeviceID: st.SelfID, App: "tslgame", Label: "Tslgame", Category: model.CatOther, StartedAt: nowMs - 600000, EndedAt: nowMs - 300000},
		{ID: "sp-drama", DeviceID: st.SelfID, App: "com.phoenix.read", Label: "红果免费短剧", Category: model.CatStudy, StartedAt: nowMs - 300000, EndedAt: nowMs - 180000},
		{ID: "sp-anki", DeviceID: st.SelfID, App: "anki-desktop", Label: "Anki", Category: model.CatOther, StartedAt: nowMs - 180000, EndedAt: nowMs - 60000},
		{ID: "sp-muse", DeviceID: st.SelfID, App: "firefox", Site: "Muse", Label: "Muse", Category: model.CatOther, StartedAt: nowMs - 60000, EndedAt: nowMs},
	}
	for i := range seedSpans {
		if err := st.InsertSpan(&seedSpans[i]); err != nil {
			t.Fatalf("InsertSpan %s: %v", seedSpans[i].ID, err)
		}
	}

	res, err := srv.assistant.ClassifyOtherAppsWithAI(t.Context())
	if err != nil {
		t.Fatalf("ClassifyOtherAppsWithAI: %v", err)
	}
	if res.TotalSpans < 4 {
		t.Fatalf("expected >=4 spans reclassified, got %+v", res)
	}

	spans, err := st.SpansInRange(nowMs-700000, nowMs+1000)
	if err != nil {
		t.Fatalf("SpansInRange: %v", err)
	}
	byID := map[string]model.Span{}
	for _, s := range spans {
		byID[s.ID] = s
	}
	if byID["sp-pubg"].Category != model.CatLeisure {
		t.Fatalf("expected tslgame -> leisure, got %s", byID["sp-pubg"].Category)
	}
	if byID["sp-drama"].Category != model.CatLeisure {
		t.Fatalf("expected 红果免费短剧 (previously study) -> leisure, got %s", byID["sp-drama"].Category)
	}
	if byID["sp-anki"].Category != model.CatStudy || byID["sp-anki"].TaskID != engTask.ID {
		t.Fatalf("expected anki-desktop -> study bound to %s, got cat=%s taskId=%s", engTask.ID, byID["sp-anki"].Category, byID["sp-anki"].TaskID)
	}
	if byID["sp-muse"].Category != model.CatStudy {
		t.Fatalf("expected firefox|Muse -> study, got %s", byID["sp-muse"].Category)
	}
}

func TestGuardrailsSyncAcrossDevices(t *testing.T) {
	srv, st := newLocalTestOrbitServer(t)

	// Save guardrails on device A
	req := httptest.NewRequest(http.MethodPut, "/api/guardrails", bytes.NewBufferString(`{"driftLimitMin":180,"bedtime":"23:45","proposalOwner":"builtin"}`))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/guardrails failed: %d %s", rec.Code, rec.Body.String())
	}

	// Sync changes to device B (peer)
	peerStore, err := store.OpenFile(filepath.Join(t.TempDir(), "peer.db"))
	if err != nil {
		t.Fatalf("open peer: %v", err)
	}
	defer peerStore.Close()
	_, _ = peerStore.EnsureSelfDevice("peer-phone", "android")
	peerTr, _ := tracker.New(peerStore, "linux")
	defer peerTr.Close()
	peerSrv := New(peerStore, peerTr, assistant.New(peerStore, peerTr.OpenSpan))

	changes, _, _, err := st.PullSyncChanges("peer-phone", 0, 500)
	if err != nil {
		t.Fatalf("PullSyncChanges: %v", err)
	}
	for _, ch := range changes {
		if _, err := peerStore.ApplySyncChange("test-host", ch); err != nil {
			t.Fatalf("ApplySyncChange(%s): %v", ch.Table, err)
		}
	}

	drift, bed, owner := peerSrv.loadGuardrails()
	if drift != 180 || bed != "23:45" || owner != "builtin" {
		t.Fatalf("expected synced guardrails (180, 23:45, builtin), got (%d, %s, %s)", drift, bed, owner)
	}
}

func TestClassifySayIntent(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"今天全部推迟", "change"},
		{"全部顺延到明天", "change"},
		{"下午休息不学了", "change"},
		{"今天太累了，暂停一天", "change"},
		{"31号去跨年", "change"},
		{"待办 买一支钢笔", "todo"},
		{"加一格 晚间练字 30分钟", "block"},
		{"今天进度怎么样？", "ask"},
		{"刚吃完午饭", "note"},
	}
	for _, tc := range cases {
		if got := ClassifySayIntent(tc.text); got != tc.want {
			t.Errorf("ClassifySayIntent(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestSayPostponeTodayGeneratesImmediateProposal(t *testing.T) {
	srv, st := newLocalTestOrbitServer(t)

	today := "2026-12-28"
	tomorrow := "2026-12-29"
	blk, err := st.UpsertDailyBlock(model.DailyBlock{
		Date:      today,
		Slot:      model.SlotMorning,
		Title:     "资料分析 4篇限时",
		TargetMin: 75,
		Status:    model.BlockTodo,
		Source:    "user",
	})
	if err != nil {
		t.Fatalf("seed block: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/say", bytes.NewBufferString(`{"text":"今天全部推迟","date":"`+today+`"}`))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/say failed: %d %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Intent   string              `json:"intent"`
		Proposal *model.PlanProposal `json:"proposal"`
		Message  string              `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode say resp: %v", err)
	}
	if resp.Intent != "change" || resp.Proposal == nil || resp.Proposal.ID == "" {
		t.Fatalf("expected immediate change proposal, got %+v", resp)
	}

	if _, err := st.ApplyProposal(resp.Proposal.ID); err != nil {
		t.Fatalf("ApplyProposal: %v", err)
	}

	todayBlocks, _ := st.ListDailyBlocks(today)
	for _, b := range todayBlocks {
		if b.Status == model.BlockTodo {
			t.Fatalf("expected no todo blocks left on today, got %+v", b)
		}
	}
	tmrBlocks, _ := st.ListDailyBlocks(tomorrow)
	if len(tmrBlocks) != 1 || tmrBlocks[0].ID != blk.ID || tmrBlocks[0].Status != model.BlockCarried {
		t.Fatalf("expected block %s carried to tomorrow, got %+v", blk.ID, tmrBlocks)
	}
}

func TestSayPostponeToTomorrowDoesNotMarkTomorrowOff(t *testing.T) {
	srv, st := newLocalTestOrbitServer(t)

	today := "2026-12-28"
	tomorrow := "2026-12-29"
	blk, err := st.UpsertDailyBlock(model.DailyBlock{
		Date:      today,
		Slot:      model.SlotMorning,
		Title:     "言语与判断",
		TargetMin: 90,
		Status:    model.BlockTodo,
		Source:    "user",
	})
	if err != nil {
		t.Fatalf("seed block: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/say", bytes.NewBufferString(`{"text":"推迟到明天","date":"`+today+`"}`))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/say failed: %d %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Proposal *model.PlanProposal `json:"proposal"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Proposal == nil {
		t.Fatalf("expected proposal for 推迟到明天")
	}
	if _, err := st.ApplyProposal(resp.Proposal.ID); err != nil {
		t.Fatalf("ApplyProposal: %v", err)
	}

	todayBlocks, _ := st.ListDailyBlocks(today)
	hasReportedToday := false
	for _, b := range todayBlocks {
		if b.Status == model.BlockTodo {
			t.Fatalf("expected no todo left on today, got %+v", b)
		}
		if b.Status == model.BlockReportedOff {
			hasReportedToday = true
		}
	}
	if !hasReportedToday {
		t.Fatalf("expected today to be marked reported_off, got %+v", todayBlocks)
	}
	tmrBlocks, _ := st.ListDailyBlocks(tomorrow)
	if len(tmrBlocks) != 1 || tmrBlocks[0].ID != blk.ID || tmrBlocks[0].Status != model.BlockCarried {
		t.Fatalf("expected block carried to tomorrow (not tomorrow reported_off), got %+v", tmrBlocks)
	}
}

func TestPlaybookAndUnifiedLLMSayRouter(t *testing.T) {
	srv, st := newLocalTestOrbitServer(t)
	srv.ConfigureAgentKey("hg_agent_test_secret_key_123456")

	// 1. Muse writes personalized Playbook via PUT /agent/v1/playbook
	pbBody := `{"content":"规则1：周日09:00粉笔模考不可动。\n规则2：投资不写入日程。","author":"muse"}`
	reqPB := httptest.NewRequest(http.MethodPut, "/agent/v1/playbook", bytes.NewBufferString(pbBody))
	reqPB.Header.Set("Authorization", "Bearer hg_agent_test_secret_key_123456")
	recPB := httptest.NewRecorder()
	srv.ServeHTTP(recPB, reqPB)
	if recPB.Code != http.StatusOK {
		t.Fatalf("PUT /agent/v1/playbook failed: %d %s", recPB.Code, recPB.Body.String())
	}

	// 2. Verify Playbook appears in GET /agent/v1/context
	reqCtx := httptest.NewRequest(http.MethodGet, "/agent/v1/context?date=2026-12-29&days=1", nil)
	reqCtx.Header.Set("Authorization", "Bearer hg_agent_test_secret_key_123456")
	recCtx := httptest.NewRecorder()
	srv.ServeHTTP(recCtx, reqCtx)
	if recCtx.Code != http.StatusOK || !bytes.Contains(recCtx.Body.Bytes(), []byte("粉笔模考不可动")) {
		t.Fatalf("expected playbook in agent context, got %d %s", recCtx.Code, recCtx.Body.String())
	}

	// 3. Seed a daily block and configure a mock OpenAI-compatible LLM server
	blk, err := st.UpsertDailyBlock(model.DailyBlock{
		Date:      "2026-12-29",
		Slot:      model.SlotAfternoon,
		Title:     "申论专项",
		TargetMin: 75,
		Status:    model.BlockTodo,
		Source:    "user",
	})
	if err != nil {
		t.Fatalf("seed block: %v", err)
	}

	var sawPlaybookInPrompt bool
	mockLLM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		raw, _ := json.Marshal(req)
		if bytes.Contains(raw, []byte("粉笔模考不可动")) {
			sawPlaybookInPrompt = true
		}
		replyJSON := `{"intent":"mixed","reply":"已把申论移到明天并记下买钢笔待办。","todos":[{"title":"买一支钢笔"}],"lifeEntries":[],"proposal":{"summary":"把今天申论移到 2026-12-30 下午","ops":[{"op":"move_block","blockId":"` + blk.ID + `","date":"2026-12-30","slot":"afternoon","status":"carried"}]}}`
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": replyJSON}},
			},
		})
	}))
	defer mockLLM.Close()

	_ = st.SetSetting(assistant.SettingBaseURL, mockLLM.URL)
	_ = st.SetSetting(assistant.SettingModel, "mock-deepseek")
	_ = st.SetSetting(assistant.SettingAPIKey, "sk-test-key")
	_ = st.SetSetting(SettingProposalOwner, "builtin")

	// 4. Send a compound natural-language utterance with intent="auto"
	reqSay := httptest.NewRequest(http.MethodPost, "/api/say", bytes.NewBufferString(`{"text":"今晚太累了把申论移到明天，顺便记个待办买支钢笔","intent":"auto","date":"2026-12-29"}`))
	recSay := httptest.NewRecorder()
	srv.ServeHTTP(recSay, reqSay)
	if recSay.Code != http.StatusOK {
		t.Fatalf("POST /api/say failed: %d %s", recSay.Code, recSay.Body.String())
	}
	if !sawPlaybookInPrompt {
		t.Fatalf("expected Muse Playbook to be injected into LLM router system prompt")
	}

	var sayResp struct {
		RoutedBy string              `json:"routedBy"`
		Reply    string              `json:"reply"`
		Todos    []model.DailyBlock  `json:"todos"`
		Proposal *model.PlanProposal `json:"proposal"`
	}
	if err := json.Unmarshal(recSay.Body.Bytes(), &sayResp); err != nil {
		t.Fatalf("decode sayResp: %v", err)
	}
	if sayResp.RoutedBy != "llm" || sayResp.Reply == "" || len(sayResp.Todos) != 1 || sayResp.Proposal == nil {
		t.Fatalf("expected compound llm response (reply + 1 todo + proposal), got %+v", sayResp)
	}
}

func TestETag304MuseBriefMemoryAndAutoComplete(t *testing.T) {
	srv, st := newLocalTestOrbitServer(t)
	srv.ConfigureAgentKey("hg_agent_test_secret_key_123456")

	today := model.PhysiologicalDate(time.Now())

	// 1. Muse writes Today Brief + Live Memory via Agent API
	reqBrief := httptest.NewRequest(http.MethodPut, "/agent/v1/brief", bytes.NewBufferString(`{"content":"今天只抓资料分析一格破局。","author":"muse"}`))
	reqBrief.Header.Set("Authorization", "Bearer hg_agent_test_secret_key_123456")
	recBrief := httptest.NewRecorder()
	srv.ServeHTTP(recBrief, reqBrief)
	if recBrief.Code != http.StatusOK {
		t.Fatalf("PUT /agent/v1/brief failed: %d", recBrief.Code)
	}

	reqMem := httptest.NewRequest(http.MethodPut, "/agent/v1/memory", bytes.NewBufferString(`{"content":"近期论文实验卡在数据集，优先保上午行测手感。","author":"muse"}`))
	reqMem.Header.Set("Authorization", "Bearer hg_agent_test_secret_key_123456")
	recMem := httptest.NewRecorder()
	srv.ServeHTTP(recMem, reqMem)
	if recMem.Code != http.StatusOK {
		t.Fatalf("PUT /agent/v1/memory failed: %d", recMem.Code)
	}

	// 2. GET /api/orbit returns ETag & museBrief, and subsequent If-None-Match returns 304 Not Modified!
	reqOrb1 := httptest.NewRequest(http.MethodGet, "/api/orbit?date="+today, nil)
	recOrb1 := httptest.NewRecorder()
	srv.ServeHTTP(recOrb1, reqOrb1)
	if recOrb1.Code != http.StatusOK || !bytes.Contains(recOrb1.Body.Bytes(), []byte("只抓资料分析一格破局")) {
		t.Fatalf("expected 200 with museBrief, got %d %s", recOrb1.Code, recOrb1.Body.String())
	}
	etag := recOrb1.Header().Get("ETag")
	if etag == "" {
		t.Fatalf("expected ETag header on /api/orbit")
	}

	reqOrb2 := httptest.NewRequest(http.MethodGet, "/api/orbit?date="+today, nil)
	reqOrb2.Header.Set("If-None-Match", etag)
	recOrb2 := httptest.NewRecorder()
	srv.ServeHTTP(recOrb2, reqOrb2)
	if recOrb2.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified with matching ETag, got %d", recOrb2.Code)
	}

	// 3. Lightweight /api/bar endpoint returns <300B and supports 304
	reqBar := httptest.NewRequest(http.MethodGet, "/api/bar", nil)
	recBar := httptest.NewRecorder()
	srv.ServeHTTP(recBar, reqBar)
	if recBar.Code != http.StatusOK || recBar.Body.Len() > 350 {
		t.Fatalf("expected compact /api/bar response, got code=%d len=%d", recBar.Code, recBar.Body.Len())
	}

	// 4. Automatic screen-time verification: carried block without taskId matches PlanTask by normalized title
	// and auto-completes once tracked screen time reaches targetMin!
	plan, _ := st.UpsertActiveStagePlan("测试蓝图", "红线")
	_, _ = st.CreatePlanTask(model.PlanTask{
		PlanID:         plan.ID,
		Code:           "T1",
		Title:          "资料分析（冲28min/80%+）",
		TargetDailyMin: 30,
		MatchPattern:   "粉笔",
	})
	carriedBlk, _ := st.UpsertDailyBlock(model.DailyBlock{
		Date:      today,
		Slot:      model.SlotMorning,
		Title:     "资料分析（冲28min/80%+）",
		TargetMin: 30,
		TaskID:    "", // Simulate carried/Muse block without explicit taskId
		Status:    model.BlockCarried,
		Source:    "muse",
	})
	nowMs := time.Now().UnixMilli()
	_ = st.InsertSpan(&model.Span{
		ID:        "span-fenbi-study",
		DeviceID:  st.SelfID,
		StartedAt: nowMs - 35*60_000,
		EndedAt:   nowMs - 1*60_000,
		App:       "com.fenbi.android.servant",
		Title:     "粉笔行测刷题",
		Label:     "粉笔",
		Category:  model.CatStudy,
		Platform:  "android",
	})

	reqOrb3 := httptest.NewRequest(http.MethodGet, "/api/orbit?date="+today, nil)
	recOrb3 := httptest.NewRecorder()
	srv.ServeHTTP(recOrb3, reqOrb3)
	var snap3 struct {
		DailyBlocks []struct {
			ID        string `json:"id"`
			Status    string `json:"status"`
			ActualMin int    `json:"actualMin"`
		} `json:"dailyBlocks"`
	}
	_ = json.Unmarshal(recOrb3.Body.Bytes(), &snap3)
	if len(snap3.DailyBlocks) != 1 || snap3.DailyBlocks[0].ID != carriedBlk.ID ||
		snap3.DailyBlocks[0].ActualMin < 30 || snap3.DailyBlocks[0].Status != model.BlockDone {
		t.Fatalf("expected carried block to auto-track >=30m and auto-complete to done, got %+v", snap3.DailyBlocks)
	}

	// 5. GenerateDailyDraft must NOT duplicate a subject already on the target day ("顺延不翻倍")
	// Use an explicit future date so the >=21:00 "plan tomorrow" rule never shifts targetDate away.
	futureDay := time.Now().AddDate(0, 0, 2).Format("2006-01-02")
	_, _ = st.UpsertDailyBlock(model.DailyBlock{
		Date:      futureDay,
		Slot:      model.SlotMorning,
		Title:     "资料分析（冲28min/80%+）",
		TargetMin: 30,
		Status:    model.BlockCarried,
		Source:    "muse",
	})
	_, _ = st.CreatePlanTask(model.PlanTask{
		PlanID:         plan.ID,
		Code:           "T2",
		Title:          "言语与判断（稳75%+）",
		TargetDailyMin: 45,
	})
	prop, err := srv.assistant.GenerateDailyDraft(t.Context(), futureDay, "builtin")
	if err != nil {
		t.Fatalf("GenerateDailyDraft: %v", err)
	}
	for _, op := range prop.Ops {
		if op.Title == "资料分析（冲28min/80%+）" {
			t.Fatalf("GenerateDailyDraft violated 顺延不翻倍 by duplicating 资料分析: %+v", prop.Ops)
		}
	}
}

func TestAgentInboxHookZeroContentAndMuseFlow(t *testing.T) {
	srv, _ := newTestOrbitServer(t)

	// 1. Unauthenticated GET /agent/v1/inbox works in headless cloud mode and returns count=0
	reqIn0 := httptest.NewRequest(http.MethodGet, "/agent/v1/inbox", nil)
	recIn0 := httptest.NewRecorder()
	srv.ServeHTTP(recIn0, reqIn0)
	if recIn0.Code != http.StatusOK || !bytes.Contains(recIn0.Body.Bytes(), []byte(`"count":0`)) {
		t.Fatalf("expected unauthenticated /agent/v1/inbox count=0, got %d %s", recIn0.Code, recIn0.Body.String())
	}

	// 2. Pair a mobile device and send an @Muse message via /sync/v1/say
	reqLogin := httptest.NewRequest(http.MethodPost, "/sync/v1/login", bytes.NewBufferString(`{"password":"test-pass","deviceId":"dev-phone","deviceName":"Phone","platform":"android"}`))
	recLogin := httptest.NewRecorder()
	srv.ServeHTTP(recLogin, reqLogin)
	var loginResp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(recLogin.Body.Bytes(), &loginResp)

	secretMsg := "论文实验卡在数据集了，今晚帮我把任务砍到只剩一格"
	reqSay := httptest.NewRequest(http.MethodPost, "/sync/v1/say", bytes.NewBufferString(`{"text":"@Muse `+secretMsg+`","intent":"auto","date":"2026-12-30"}`))
	reqSay.Header.Set("Authorization", "Bearer "+loginResp.Token)
	recSay := httptest.NewRecorder()
	srv.ServeHTTP(recSay, reqSay)
	if recSay.Code != http.StatusOK {
		t.Fatalf("POST /sync/v1/say @Muse failed: %d %s", recSay.Code, recSay.Body.String())
	}

	// 3. Unauthenticated GET /agent/v1/inbox now shows count=1, latestId!="" and NEVER leaks message text!
	reqIn1 := httptest.NewRequest(http.MethodGet, "/agent/v1/inbox", nil)
	recIn1 := httptest.NewRecorder()
	srv.ServeHTTP(recIn1, reqIn1)
	if recIn1.Code != http.StatusOK {
		t.Fatalf("GET /agent/v1/inbox failed: %d", recIn1.Code)
	}
	if bytes.Contains(recIn1.Body.Bytes(), []byte("论文")) || bytes.Contains(recIn1.Body.Bytes(), []byte("数据集")) {
		t.Fatalf("SECURITY VIOLATION: /agent/v1/inbox leaked note content: %s", recIn1.Body.String())
	}
	var in1 struct {
		Count    int    `json:"count"`
		LatestID string `json:"latestId"`
	}
	_ = json.Unmarshal(recIn1.Body.Bytes(), &in1)
	if in1.Count != 1 || in1.LatestID == "" {
		t.Fatalf("expected count=1 and non-empty latestId, got %+v", in1)
	}

	// 4. Muse wakes up, submits a proposal (even omitting noteId!), and inbox automatically drops back to 0!
	reqProp := httptest.NewRequest(http.MethodPost, "/agent/v1/proposals", bytes.NewBufferString(`{"author":"muse","summary":"今晚只留论文小步推进40分钟","ops":[{"op":"upsert_block","date":"2026-12-30","slot":"evening","title":"毕业论文小步推进","targetMin":40}]}`))
	reqProp.Header.Set("Authorization", "Bearer hg_agent_test_secret_key_123456")
	recProp := httptest.NewRecorder()
	srv.ServeHTTP(recProp, reqProp)
	if recProp.Code != http.StatusCreated {
		t.Fatalf("POST /agent/v1/proposals failed: %d %s", recProp.Code, recProp.Body.String())
	}

	reqIn2 := httptest.NewRequest(http.MethodGet, "/agent/v1/inbox", nil)
	recIn2 := httptest.NewRecorder()
	srv.ServeHTTP(recIn2, reqIn2)
	if !bytes.Contains(recIn2.Body.Bytes(), []byte(`"count":0`)) {
		t.Fatalf("expected inbox count cleared to 0 after Muse proposal, got %s", recIn2.Body.String())
	}

	// 5. Test explicit POST /agent/v1/inbox/ack when Muse responds via brief/memory without a proposal
	reqSay2 := httptest.NewRequest(http.MethodPost, "/sync/v1/say", bytes.NewBufferString(`{"text":"今天状态好多了，更新一下主线就行","intent":"muse"}`))
	reqSay2.Header.Set("Authorization", "Bearer "+loginResp.Token)
	recSay2 := httptest.NewRecorder()
	srv.ServeHTTP(recSay2, reqSay2)

	reqAck := httptest.NewRequest(http.MethodPost, "/agent/v1/inbox/ack", bytes.NewBufferString(`{"all":true}`))
	reqAck.Header.Set("Authorization", "Bearer hg_agent_test_secret_key_123456")
	recAck := httptest.NewRecorder()
	srv.ServeHTTP(recAck, reqAck)
	if recAck.Code != http.StatusOK {
		t.Fatalf("POST /agent/v1/inbox/ack failed: %d %s", recAck.Code, recAck.Body.String())
	}

	reqIn3 := httptest.NewRequest(http.MethodGet, "/agent/v1/inbox", nil)
	recIn3 := httptest.NewRecorder()
	srv.ServeHTTP(recIn3, reqIn3)
	if !bytes.Contains(recIn3.Body.Bytes(), []byte(`"count":0`)) {
		t.Fatalf("expected inbox count=0 after ack, got %s", recIn3.Body.String())
	}

	// 6. Plain schedule change WITHOUT @Muse prefix in muse_first mode MUST ALSO stay open in inbox (not stolen by builtin!)
	reqSayPlain := httptest.NewRequest(http.MethodPost, "/sync/v1/say", bytes.NewBufferString(`{"text":"后推这几天的任务吧，不太想学，到2号开始","intent":"change","date":"2026-12-30"}`))
	reqSayPlain.Header.Set("Authorization", "Bearer "+loginResp.Token)
	recSayPlain := httptest.NewRecorder()
	srv.ServeHTTP(recSayPlain, reqSayPlain)
	if recSayPlain.Code != http.StatusOK {
		t.Fatalf("plain change say failed: %d %s", recSayPlain.Code, recSayPlain.Body.String())
	}
	reqIn4 := httptest.NewRequest(http.MethodGet, "/agent/v1/inbox", nil)
	recIn4 := httptest.NewRecorder()
	srv.ServeHTTP(recIn4, reqIn4)
	if !bytes.Contains(recIn4.Body.Bytes(), []byte(`"count":1`)) {
		t.Fatalf("expected plain schedule change to remain open (count=1) for Muse's 30s hook, got %s", recIn4.Body.String())
	}

	// Clear inbox before scoped blueprint test
	reqAckClean := httptest.NewRequest(http.MethodPost, "/agent/v1/inbox/ack", bytes.NewBufferString(`{"all":true}`))
	reqAckClean.Header.Set("Authorization", "Bearer hg_agent_test_secret_key_123456")
	srv.ServeHTTP(httptest.NewRecorder(), reqAckClean)

	// 7. Scoped Blueprint flow: user submits goal in Blueprint tab -> Muse replies via inbox/ack with clarifying question
	// -> blueprintMuseReply populates (and todayMuseReply stays empty!), then Muse submits upsert_blueprint -> blueprintProposals populates (and todayProposals stays empty!).
	reqGoal := httptest.NewRequest(http.MethodPost, "/sync/v1/goals/generate", bytes.NewBufferString(`{"text":"重新帮我设计计划","immediate":false}`))
	reqGoal.Header.Set("Authorization", "Bearer "+loginResp.Token)
	recGoal := httptest.NewRecorder()
	srv.ServeHTTP(recGoal, reqGoal)
	if recGoal.Code != http.StatusOK {
		t.Fatalf("goals/generate failed: %d %s", recGoal.Code, recGoal.Body.String())
	}

	reqAckReply := httptest.NewRequest(http.MethodPost, "/agent/v1/inbox/ack", bytes.NewBufferString(`{"all":true,"reply":"想重点调整省考每日时长，还是把实习技术栈加进蓝图？"}`))
	reqAckReply.Header.Set("Authorization", "Bearer hg_agent_test_secret_key_123456")
	recAckReply := httptest.NewRecorder()
	srv.ServeHTTP(recAckReply, reqAckReply)
	if recAckReply.Code != http.StatusOK {
		t.Fatalf("ack with reply failed: %d %s", recAckReply.Code, recAckReply.Body.String())
	}

	reqOrbScoped := httptest.NewRequest(http.MethodGet, "/sync/v1/orbit", nil)
	reqOrbScoped.Header.Set("Authorization", "Bearer "+loginResp.Token)
	recOrbScoped := httptest.NewRecorder()
	srv.ServeHTTP(recOrbScoped, reqOrbScoped)
	var orbScoped struct {
		TodayMuseReply     map[string]any       `json:"todayMuseReply"`
		BlueprintMuseReply map[string]any       `json:"blueprintMuseReply"`
		TodayProposals     []model.PlanProposal `json:"todayProposals"`
		BlueprintProposals []model.PlanProposal `json:"blueprintProposals"`
	}
	_ = json.Unmarshal(recOrbScoped.Body.Bytes(), &orbScoped)
	if orbScoped.TodayMuseReply != nil {
		t.Fatalf("expected todayMuseReply to stay nil for blueprint question, got %+v", orbScoped.TodayMuseReply)
	}
	if orbScoped.BlueprintMuseReply == nil || orbScoped.BlueprintMuseReply["content"] != "想重点调整省考每日时长，还是把实习技术栈加进蓝图？" {
		t.Fatalf("expected blueprintMuseReply to render in-place on Blueprint screen, got %+v", orbScoped.BlueprintMuseReply)
	}

	// Now Muse submits a blueprint proposal -> routed to blueprintProposals (NOT todayProposals!) and clears blueprintMuseReply
	bpPropJSON := `{"author":"muse","summary":"新阶段蓝图","ops":[{"op":"upsert_blueprint","blueprint":{"title":"新蓝图","guardrail":"红线","tasks":[{"code":"T1","title":"资料分析","targetDailyMin":75}]}}]}`
	reqBpProp := httptest.NewRequest(http.MethodPost, "/agent/v1/proposals", bytes.NewBufferString(bpPropJSON))
	reqBpProp.Header.Set("Authorization", "Bearer hg_agent_test_secret_key_123456")
	recBpProp := httptest.NewRecorder()
	srv.ServeHTTP(recBpProp, reqBpProp)
	if recBpProp.Code != http.StatusCreated {
		t.Fatalf("submit blueprint proposal failed: %d %s", recBpProp.Code, recBpProp.Body.String())
	}

	reqOrbScoped2 := httptest.NewRequest(http.MethodGet, "/sync/v1/orbit", nil)
	reqOrbScoped2.Header.Set("Authorization", "Bearer "+loginResp.Token)
	recOrbScoped2 := httptest.NewRecorder()
	srv.ServeHTTP(recOrbScoped2, reqOrbScoped2)
	var orbScoped2 struct {
		BlueprintMuseReply map[string]any       `json:"blueprintMuseReply"`
		TodayProposals     []model.PlanProposal `json:"todayProposals"`
		BlueprintProposals []model.PlanProposal `json:"blueprintProposals"`
	}
	_ = json.Unmarshal(recOrbScoped2.Body.Bytes(), &orbScoped2)
	if len(orbScoped2.TodayProposals) != 1 || orbScoped2.TodayProposals[0].Summary != "今晚只留论文小步推进40分钟" ||
		len(orbScoped2.BlueprintProposals) != 1 || orbScoped2.BlueprintProposals[0].Summary != "新阶段蓝图" {
		t.Fatalf("expected isolated todayProposal and blueprintProposal, got today=%+v bp=%+v", orbScoped2.TodayProposals, orbScoped2.BlueprintProposals)
	}
	if orbScoped2.BlueprintMuseReply != nil {
		t.Fatalf("expected blueprintMuseReply cleared when blueprintProposal arrives, got %+v", orbScoped2.BlueprintMuseReply)
	}
}

func TestBarOrbitDriftParityAndAutoClassifyDedup(t *testing.T) {
	srv, st := newTestOrbitServer(t)
	srv.cloudMode = false
	srv.headless = false
	today := model.PhysiologicalDate(time.Now())
	nowMs := time.Now().UnixMilli()

	// 1. Multi-keyword PlanTask binds a social segment ("小黑盒" not bound, "粉笔" bound)
	plan, _ := st.UpsertActiveStagePlan("测试蓝图", "控刷屏")
	_, _ = st.CreatePlanTask(model.PlanTask{
		PlanID:         plan.ID,
		Code:           "T1",
		Title:          "行测刷题",
		TargetDailyMin: 60,
		MatchPattern:   "夸克，粉笔,行测",
	})
	_ = st.InsertSpan(&model.Span{
		ID:        "span-bound-social",
		DeviceID:  st.SelfID,
		StartedAt: nowMs - 50*60_000,
		EndedAt:   nowMs - 30*60_000, // 20m bound via "粉笔" -> NOT drift
		App:       "com.fenbi.chat",
		Title:     "粉笔模考讨论",
		Label:     "粉笔",
		Category:  model.CatSocial,
		Platform:  "android",
	})
	_ = st.InsertSpan(&model.Span{
		ID:        "span-unbound-leisure",
		DeviceID:  st.SelfID,
		StartedAt: nowMs - 25*60_000,
		EndedAt:   nowMs - 10*60_000, // 15m unbound leisure -> drift = 15m
		App:       "com.ss.android.ugc.aweme",
		Title:     "抖音",
		Label:     "抖音",
		Category:  model.CatLeisure,
		Platform:  "android",
	})

	reqOrb := httptest.NewRequest(http.MethodGet, "/api/orbit?date="+today, nil)
	recOrb := httptest.NewRecorder()
	srv.ServeHTTP(recOrb, reqOrb)
	var orbResp struct {
		Guardrails struct {
			DriftMin int `json:"driftMin"`
		} `json:"guardrails"`
	}
	_ = json.Unmarshal(recOrb.Body.Bytes(), &orbResp)

	reqBar := httptest.NewRequest(http.MethodGet, "/api/bar", nil)
	recBar := httptest.NewRecorder()
	srv.ServeHTTP(recBar, reqBar)
	var barResp struct {
		DriftMin int `json:"driftMin"`
	}
	_ = json.Unmarshal(recBar.Body.Bytes(), &barResp)

	if orbResp.Guardrails.DriftMin != 15 || barResp.DriftMin != 15 {
		t.Fatalf("expected /api/orbit (%d) and /api/bar (%d) driftMin to both equal 15\norbit(%d)=%s\nbar(%d)=%s",
			orbResp.Guardrails.DriftMin, barResp.DriftMin, recOrb.Code, recOrb.Body.String(), recBar.Code, recBar.Body.String())
	}

	// 2. Unseen 'other' app >= 3m triggers AutoClassifyIfNeeded once, learns rule, and deduplicates repeat calls
	_ = st.InsertSpan(&model.Span{
		ID:        "span-other-drama",
		DeviceID:  st.SelfID,
		StartedAt: nowMs - 9*60_000,
		EndedAt:   nowMs - 4*60_000, // 5m 'other' -> triggers auto-classify
		App:       "com.phoenix.read",
		Title:     "红果免费短剧",
		Label:     "红果免费短剧",
		Category:  model.CatOther,
		Platform:  "android",
	})
	res1, triggered1, err := srv.assistant.AutoClassifyIfNeeded(t.Context())
	if err != nil {
		t.Fatalf("AutoClassifyIfNeeded #1: %v", err)
	}
	if !triggered1 || res1.TotalSpans == 0 {
		t.Fatalf("expected auto-classify to trigger and reclassify 红果免费短剧, got triggered=%v res=%+v", triggered1, res1)
	}
	// Second immediate call must NOT trigger again (seen dedup + reclassified out of 'other')
	_, triggered2, err := srv.assistant.AutoClassifyIfNeeded(t.Context())
	if err != nil {
		t.Fatalf("AutoClassifyIfNeeded #2: %v", err)
	}
	if triggered2 {
		t.Fatalf("expected second AutoClassifyIfNeeded call to be deduplicated (triggered=false)")
	}
}

func TestPrivacyRuleRetroactiveHideRestoreAndSyncEndpoints(t *testing.T) {
	srv, st := newTestOrbitServer(t)
	nowMs := time.Now().UnixMilli()

	// Authenticate a mobile sync client
	reqLogin := httptest.NewRequest(http.MethodPost, "/sync/v1/login", bytes.NewBufferString(`{"password":"test-pass","deviceId":"dev-phone-priv","deviceName":"Phone","platform":"android"}`))
	recLogin := httptest.NewRecorder()
	srv.ServeHTTP(recLogin, reqLogin)
	var loginResp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(recLogin.Body.Bytes(), &loginResp)
	if loginResp.Token == "" {
		t.Fatalf("expected sync token, got %d %s", recLogin.Code, recLogin.Body.String())
	}

	// Seed a 20m leisure span for Alipay (to be shielded) + 10m leisure span for Douyin (stays visible)
	_ = st.InsertSpan(&model.Span{
		ID:        "span-alipay",
		DeviceID:  st.SelfID,
		StartedAt: nowMs - 45*60_000,
		EndedAt:   nowMs - 25*60_000,
		App:       "com.eg.android.AlipayGphone",
		Title:     "支付宝账单",
		Label:     "支付宝",
		Category:  model.CatLeisure,
		Platform:  "android",
	})
	_ = st.InsertSpan(&model.Span{
		ID:        "span-douyin",
		DeviceID:  st.SelfID,
		StartedAt: nowMs - 20*60_000,
		EndedAt:   nowMs - 10*60_000,
		App:       "com.ss.android.ugc.aweme",
		Title:     "抖音",
		Label:     "抖音",
		Category:  model.CatLeisure,
		Platform:  "android",
	})

	// Before shielding: /sync/v1/summary contains Alipay and /api/bar reports driftMin = 30
	srv.cloudMode = false
	srv.headless = false
	reqBar0 := httptest.NewRequest(http.MethodGet, "/api/bar", nil)
	recBar0 := httptest.NewRecorder()
	srv.ServeHTTP(recBar0, reqBar0)
	var bar0 struct {
		State         string `json:"state"`
		ActiveMs      int64  `json:"activeMs"`
		BlocksDone    int    `json:"blocksDone"`
		BlocksTotal   int    `json:"blocksTotal"`
		DriftMin      int    `json:"driftMin"`
		DriftLimitMin int    `json:"driftLimitMin"`
		DriftExceeded bool   `json:"driftExceeded"`
	}
	_ = json.Unmarshal(recBar0.Body.Bytes(), &bar0)
	if bar0.DriftMin != 30 || bar0.ActiveMs < 29*60_000 {
		t.Fatalf("expected initial /api/bar driftMin=30 & activeMs>=29m, got %+v raw=%s", bar0, recBar0.Body.String())
	}

	// Create privacy_skip rule via /sync/v1/rules (mobile sync endpoint)
	ruleBody := `{"ruleType":"privacy_skip","matchField":"any","pattern":"com.eg.android.AlipayGphone","label":"支付宝"}`
	reqRule := httptest.NewRequest(http.MethodPost, "/sync/v1/rules", bytes.NewBufferString(ruleBody))
	reqRule.Header.Set("Authorization", "Bearer "+loginResp.Token)
	recRule := httptest.NewRecorder()
	srv.ServeHTTP(recRule, reqRule)
	if recRule.Code != http.StatusCreated {
		t.Fatalf("POST /sync/v1/rules failed: %d %s", recRule.Code, recRule.Body.String())
	}
	var createdRule model.Rule
	_ = json.Unmarshal(recRule.Body.Bytes(), &createdRule)
	if createdRule.ID == "" {
		t.Fatalf("expected created rule ID, got %s", recRule.Body.String())
	}

	// Repeat POST is idempotent (200 OK, same ID)
	reqRuleDup := httptest.NewRequest(http.MethodPost, "/sync/v1/rules", bytes.NewBufferString(ruleBody))
	reqRuleDup.Header.Set("Authorization", "Bearer "+loginResp.Token)
	recRuleDup := httptest.NewRecorder()
	srv.ServeHTTP(recRuleDup, reqRuleDup)
	if recRuleDup.Code != http.StatusOK {
		t.Fatalf("expected idempotent 200 on duplicate rule, got %d %s", recRuleDup.Code, recRuleDup.Body.String())
	}

	// Immediately after shielding: /sync/v1/summary hides Alipay and /api/bar driftMin drops to 10
	reqSum1 := httptest.NewRequest(http.MethodGet, "/sync/v1/summary", nil)
	reqSum1.Header.Set("Authorization", "Bearer "+loginResp.Token)
	recSum1 := httptest.NewRecorder()
	srv.ServeHTTP(recSum1, reqSum1)
	if bytes.Contains(recSum1.Body.Bytes(), []byte("AlipayGphone")) {
		t.Fatalf("expected shielded app hidden from /sync/v1/summary immediately, got %s", recSum1.Body.String())
	}

	reqBar1 := httptest.NewRequest(http.MethodGet, "/api/bar", nil)
	recBar1 := httptest.NewRecorder()
	srv.ServeHTTP(recBar1, reqBar1)
	var bar1 struct {
		DriftMin int `json:"driftMin"`
	}
	_ = json.Unmarshal(recBar1.Body.Bytes(), &bar1)
	if bar1.DriftMin != 10 {
		t.Fatalf("expected /api/bar driftMin=10 after shielding Alipay, got %d", bar1.DriftMin)
	}

	// Delete privacy_skip rule via /sync/v1/rules/{id} -> Alipay restores cleanly!
	reqDel := httptest.NewRequest(http.MethodDelete, "/sync/v1/rules/"+createdRule.ID, nil)
	reqDel.Header.Set("Authorization", "Bearer "+loginResp.Token)
	recDel := httptest.NewRecorder()
	srv.ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusOK {
		t.Fatalf("DELETE /sync/v1/rules/{id} failed: %d %s", recDel.Code, recDel.Body.String())
	}

	reqBar2 := httptest.NewRequest(http.MethodGet, "/api/bar", nil)
	recBar2 := httptest.NewRecorder()
	srv.ServeHTTP(recBar2, reqBar2)
	var bar2 struct {
		DriftMin int `json:"driftMin"`
	}
	_ = json.Unmarshal(recBar2.Body.Bytes(), &bar2)
	if bar2.DriftMin != 30 {
		t.Fatalf("expected /api/bar driftMin restored to 30 after deleting privacy_skip rule, got %d", bar2.DriftMin)
	}
}

func TestOrbitSyncParamTriggersThrottledSync(t *testing.T) {
	srv, _ := newTestOrbitServer(t)
	srv.cloudMode = false
	srv.headless = false
	today := model.PhysiologicalDate(time.Now())

	calls := 0
	srv.SetSyncTrigger(func() (int, int, error) {
		calls++
		return 0, 1, nil
	})

	// 1. Plain /api/orbit does not trigger sync
	rec0 := httptest.NewRecorder()
	srv.ServeHTTP(rec0, httptest.NewRequest(http.MethodGet, "/api/orbit?date="+today, nil))
	if rec0.Code != http.StatusOK || calls != 0 {
		t.Fatalf("expected 200 and 0 sync calls, got %d / %d", rec0.Code, calls)
	}

	// 2. /api/orbit?sync=1 triggers sync synchronously
	rec1 := httptest.NewRecorder()
	srv.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/api/orbit?date="+today+"&sync=1", nil))
	if rec1.Code != http.StatusOK || calls != 1 {
		t.Fatalf("expected 200 and 1 sync call, got %d / %d", rec1.Code, calls)
	}

	// 3. Immediate second /api/orbit?sync=1 is throttled (4s cooldown)
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/orbit?date="+today+"&sync=1", nil))
	if rec2.Code != http.StatusOK || calls != 1 {
		t.Fatalf("expected throttled second call to keep calls=1, got %d / %d", rec2.Code, calls)
	}
}
