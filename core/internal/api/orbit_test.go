package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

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

	// 1. Default 3 anchors seeded
	anchors, err := st.ListAnchors()
	if err != nil || len(anchors) != 3 {
		t.Fatalf("expected 3 default anchors, got %d (err=%v)", len(anchors), err)
	}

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
	peerMock, err := peer.GetAnchor("anchor-default-mock")
	if err != nil || len(peerMock.Scores) != 1 || peerMock.Scores[0].Score != "71.5" {
		t.Fatalf("peer missing synced anchor score: %+v err=%v", peerMock, err)
	}
}
