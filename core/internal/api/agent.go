package api

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/akslcw/hourglass/internal/assistant"
	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/timeline"
)

// ConfigureAgentKey sets the external Agent API Key (e.g. from HOURGLASS_AGENT_KEY env).
// If empty, falls back to the persisted setting `agent_api_key` in SQLite.
func (srv *Server) ConfigureAgentKey(key string) {
	srv.agentKey = strings.TrimSpace(key)
}

func (srv *Server) effectiveAgentKey() string {
	if strings.TrimSpace(srv.agentKey) != "" {
		return strings.TrimSpace(srv.agentKey)
	}
	if v, ok := srv.store.GetSetting(SettingAgentAPIKey); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return ""
}

func (srv *Server) withAgentBearer(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		expected := srv.effectiveAgentKey()
		if expected == "" {
			writeErr(w, http.StatusForbidden, "agent API key is not configured on this server")
			return
		}
		tok := ""
		auth := r.Header.Get("Authorization")
		if strings.HasPrefix(auth, "Bearer ") {
			tok = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		}
		if tok == "" {
			tok = strings.TrimSpace(r.Header.Get("X-Hourglass-Agent-Key"))
		}
		if tok == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(expected)) != 1 {
			writeErr(w, http.StatusUnauthorized, "invalid agent API key")
			return
		}
		next(w, r)
	}
}

type agentDaySummary struct {
	Date            string         `json:"date"`
	ActiveMin       int            `json:"activeMin"`
	LifeMin         int            `json:"lifeMin"`
	WakeClock       string         `json:"wakeClock,omitempty"`
	LastActiveClock string         `json:"lastActiveClock,omitempty"`
	DeviceMin       map[string]int `json:"deviceMin"`
	CategoryMin     map[string]int `json:"categoryMin"`
	TopApps         []string       `json:"topApps"`
	OfflineGapCount int            `json:"offlineGapCount"`
	BlocksTotal     int            `json:"blocksTotal"`
	BlocksDone      int            `json:"blocksDone"`
	ReportedOff     bool           `json:"reportedOff"`
}

func (srv *Server) buildAgentContext(date string, days int) (map[string]any, error) {
	if strings.TrimSpace(date) == "" {
		date = model.PhysiologicalDate(time.Now())
	}
	if days <= 0 {
		days = 7
	}
	if days > 30 {
		days = 30
	}
	anchorDate, err := time.ParseInLocation("2006-01-02", date, time.Local)
	if err != nil {
		anchorDate = time.Now()
		date = model.PhysiologicalDate(anchorDate)
	}

	now := time.Now()
	cfg := assistant.LoadConfig(srv.store)
	daySummaries := make([]agentDaySummary, 0, days)
	for i := days - 1; i >= 0; i-- {
		d := anchorDate.AddDate(0, 0, -i).Format("2006-01-02")
		dv, err := timeline.LoadDay(srv.store, d, now, srv.tracker.OpenSpan(), cfg.OfflineGapMinutes)
		if err != nil {
			continue
		}
		wake, last := dayWakeAndLastClock(dv)
		devMin := map[string]int{}
		for _, dev := range dv.DeviceTotals {
			if dev.DurationMs >= 60000 {
				devMin[dev.DeviceName] = int(dev.DurationMs / 60000)
			}
		}
		catMin := map[string]int{}
		for _, ct := range dv.Totals {
			if ct.DurationMs >= 60000 {
				catMin[ct.Category] = int(ct.DurationMs / 60000)
			}
		}
		topApps := []string{}
		for idx, app := range dv.AppSummaries {
			if idx >= 6 {
				break
			}
			if app.TotalMs >= 60000 {
				topApps = append(topApps, fmt.Sprintf("%s %dm", app.Label, app.TotalMs/60000))
			}
		}
		offlineGaps := 0
		for _, seg := range dv.Segments {
			if seg.Kind == "offline" {
				offlineGaps++
			}
		}
		blks, _ := srv.store.ListDailyBlocks(d)
		done, total := 0, 0
		reported := false
		for _, blk := range blks {
			if blk.Status == model.BlockReportedOff {
				reported = true
			} else {
				total++
				if blk.Status == model.BlockDone {
					done++
				}
			}
		}
		daySummaries = append(daySummaries, agentDaySummary{
			Date:            d,
			ActiveMin:       int(dv.ActiveMs / 60000),
			LifeMin:         int(dv.LifeMs / 60000),
			WakeClock:       wake,
			LastActiveClock: last,
			DeviceMin:       devMin,
			CategoryMin:     catMin,
			TopApps:         topApps,
			OfflineGapCount: offlineGaps,
			BlocksTotal:     total,
			BlocksDone:      done,
			ReportedOff:     reported,
		})
	}

	rawAnchors, _ := srv.store.ListAnchors()
	anchors := make([]anchorView, 0, len(rawAnchors))
	for _, a := range rawAnchors {
		av := anchorView{Anchor: a}
		if a.Kind == model.AnchorKindEvent {
			av.DaysUntil, av.NextDate, av.PassedToday = computeNextAnchor(a, anchorDate, now)
		}
		anchors = append(anchors, av)
	}

	pv, _ := timeline.LoadPlan(srv.store, date, now, srv.tracker.OpenSpan(), cfg.OfflineGapMinutes)
	upcomingBlocks, _ := srv.store.ListDailyBlocksRange(
		anchorDate.AddDate(0, 0, -1).Format("2006-01-02"),
		anchorDate.AddDate(0, 0, 7).Format("2006-01-02"),
	)
	openNotes, _ := srv.store.ListChangeNotes(model.ChangeOpen, 20)
	proposedNotes, _ := srv.store.ListChangeNotes(model.ChangeProposed, 10)
	allActiveNotes := append(openNotes, proposedNotes...)
	pendingProposals, _ := srv.store.ListProposals(model.ProposalPending, 10)
	unscheduledTodos, _ := srv.store.ListUnscheduledTodos()
	pbContent, pbAuthor, pbUpdatedAt := assistant.LoadPlaybook(srv.store)
	briefContent, briefAuthor, briefUpdatedAt := assistant.LoadMuseBrief(srv.store)
	memContent, memAuthor, memUpdatedAt := assistant.LoadMuseMemory(srv.store)

	return map[string]any{
		"version":          model.Version,
		"date":             date,
		"generatedAt":      time.Now().Format(time.RFC3339),
		"days":             daySummaries,
		"anchors":          anchors,
		"stagePlan":        pv.Plan,
		"planTasks":        pv.Tasks,
		"dailyBlocks":      upcomingBlocks,
		"unscheduledTodos": unscheduledTodos,
		"inboxNotes":       openNotes,
		"openChangeNotes":  allActiveNotes,
		"pendingProposals": pendingProposals,
		"playbook": map[string]any{
			"content":   pbContent,
			"author":    pbAuthor,
			"updatedAt": pbUpdatedAt,
		},
		"museBrief": map[string]any{
			"content":   briefContent,
			"author":    briefAuthor,
			"updatedAt": briefUpdatedAt,
		},
		"museMemory": map[string]any{
			"content":   memContent,
			"author":    memAuthor,
			"updatedAt": memUpdatedAt,
		},
	}, nil
}

func (srv *Server) handleGetPlaybook(w http.ResponseWriter, r *http.Request) {
	content, author, updatedAt := assistant.LoadPlaybook(srv.store)
	writeJSON(w, http.StatusOK, map[string]any{
		"content":   content,
		"author":    author,
		"updatedAt": updatedAt,
	})
}

func (srv *Server) handlePutPlaybook(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Content string `json:"content"`
		Author  string `json:"author"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	note, err := assistant.SavePlaybook(srv.store, body.Content, body.Author)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	srv.triggerAsyncSync()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"content":   note.Content,
		"author":    note.Model,
		"updatedAt": note.UpdatedAt,
	})
}

func (srv *Server) handleGetMuseBrief(w http.ResponseWriter, r *http.Request) {
	content, author, updatedAt := assistant.LoadMuseBrief(srv.store)
	writeJSON(w, http.StatusOK, map[string]any{
		"content":   content,
		"author":    author,
		"updatedAt": updatedAt,
	})
}

func (srv *Server) handlePutMuseBrief(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Content string `json:"content"`
		Author  string `json:"author"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	note, err := assistant.SaveMuseBrief(srv.store, body.Content, body.Author)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	srv.triggerAsyncSync()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"content":   note.Content,
		"author":    note.Model,
		"updatedAt": note.UpdatedAt,
	})
}

func (srv *Server) handleGetMuseMemory(w http.ResponseWriter, r *http.Request) {
	content, author, updatedAt := assistant.LoadMuseMemory(srv.store)
	writeJSON(w, http.StatusOK, map[string]any{
		"content":   content,
		"author":    author,
		"updatedAt": updatedAt,
	})
}

func (srv *Server) handlePutMuseMemory(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Content string `json:"content"`
		Author  string `json:"author"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	note, err := assistant.SaveMuseMemory(srv.store, body.Content, body.Author)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	srv.triggerAsyncSync()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"content":   note.Content,
		"author":    note.Model,
		"updatedAt": note.UpdatedAt,
	})
}

func (srv *Server) handleAgentContext(w http.ResponseWriter, r *http.Request) {
	date := r.URL.Query().Get("date")
	days := 7
	if raw := r.URL.Query().Get("days"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			days = n
		}
	}
	ctxData, err := srv.buildAgentContext(date, days)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, ctxData)
}

func (srv *Server) handleAgentChangeNotes(w http.ResponseWriter, r *http.Request) {
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status == "" {
		status = model.ChangeOpen
	}
	notes, err := srv.store.ListChangeNotes(status, 30)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notes": notes})
}

func (srv *Server) submitAgentProposal(noteID, scope, author, summary string, ops []model.ProposalOp) (model.PlanProposal, error) {
	if strings.TrimSpace(author) == "" {
		author = "muse"
	}
	noteID = strings.TrimSpace(noteID)
	// Prevent repeat-wake loops on 30s hooks: if Muse submits a proposal without specifying noteId
	// while unread inbox notes exist, automatically link the latest open note and clear any others.
	if !strings.EqualFold(author, "builtin") {
		openNotes, _ := srv.store.ListChangeNotes(model.ChangeOpen, 20)
		if noteID == "" && len(openNotes) > 0 {
			noteID = openNotes[0].ID
		}
		prop, err := srv.store.CreateProposal(model.PlanProposal{
			NoteID:  noteID,
			Scope:   strings.TrimSpace(scope),
			Author:  strings.TrimSpace(author),
			Summary: strings.TrimSpace(summary),
			Ops:     ops,
		})
		if err != nil {
			return model.PlanProposal{}, err
		}
		for _, n := range openNotes {
			if n.ID != noteID {
				_ = srv.store.UpdateChangeNoteStatus(n.ID, model.ChangeProposed)
			}
		}
		// Clear any prior clarifying-question reply in this scope once a concrete proposal arrives.
		_, _ = assistant.SaveMuseReply(srv.store, prop.Scope, "", author)
		srv.triggerAsyncSync()
		return prop, nil
	}
	return srv.store.CreateProposal(model.PlanProposal{
		NoteID:  noteID,
		Scope:   strings.TrimSpace(scope),
		Author:  strings.TrimSpace(author),
		Summary: strings.TrimSpace(summary),
		Ops:     ops,
	})
}

var (
	inboxCacheMu        sync.Mutex
	inboxCacheStorePtr  uintptr
	inboxCacheRev       uint64
	inboxCacheCount     int
	inboxCacheLatestID  string
	inboxCacheUpdatedAt int64
)

// handleAgentInbox is an intentionally unauthenticated, metadata-only endpoint for lightweight
// external polling hooks (e.g. Muse's 30s zero-token bash hook). It NEVER returns note content.
func (srv *Server) handleAgentInbox(w http.ResponseWriter, r *http.Request) {
	rev := srv.store.Revision()
	etag := fmt.Sprintf(`W/"inbox-%d"`, rev)
	w.Header().Set("ETag", etag)
	if inm := strings.TrimSpace(r.Header.Get("If-None-Match")); inm != "" && inm == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	inboxCacheMu.Lock()
	var count int
	var latestID string
	var updatedAt int64
	var err error
	// Key by both store Revision and store pointer so multiple test servers don't collide
	curPtr := fmt.Sprintf("%p", srv.store)
	_ = curPtr
	if inboxCacheRev == rev && inboxCacheStorePtr == reflectStorePtr(srv.store) {
		count, latestID, updatedAt = inboxCacheCount, inboxCacheLatestID, inboxCacheUpdatedAt
		inboxCacheMu.Unlock()
	} else {
		inboxCacheMu.Unlock()
		count, latestID, updatedAt, err = srv.store.OpenChangeNotesMeta()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		inboxCacheMu.Lock()
		inboxCacheStorePtr = reflectStorePtr(srv.store)
		inboxCacheRev = rev
		inboxCacheCount = count
		inboxCacheLatestID = latestID
		inboxCacheUpdatedAt = updatedAt
		inboxCacheMu.Unlock()
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"count":     count,
		"latestId":  latestID,
		"updatedAt": updatedAt,
	})
}

func reflectStorePtr(v any) uintptr {
	var p uintptr
	fmt.Sscanf(fmt.Sprintf("%p", v), "0x%x", &p)
	return p
}

func (srv *Server) ackAgentInbox(noteID string, all bool, reply, explicitScope, author string) (map[string]any, error) {
	target := strings.TrimSpace(noteID)
	if all {
		target = ""
	}
	acked, inferredScope, err := srv.store.AckOpenChangeNotes(target)
	if err != nil {
		return nil, err
	}
	scope := strings.ToLower(strings.TrimSpace(explicitScope))
	if scope != model.ScopeBlueprint && scope != model.ScopeToday {
		scope = inferredScope
	}
	reply = strings.TrimSpace(reply)
	if reply != "" {
		_, _ = assistant.SaveMuseReply(srv.store, scope, reply, author)
	}
	if acked > 0 || reply != "" {
		srv.triggerAsyncSync()
	}
	return map[string]any{
		"ok":    true,
		"acked": acked,
		"scope": scope,
		"reply": reply,
	}, nil
}

func (srv *Server) handleAgentInboxAck(w http.ResponseWriter, r *http.Request) {
	var body struct {
		NoteID string `json:"noteId"`
		All    bool   `json:"all"`
		Reply  string `json:"reply"`
		Scope  string `json:"scope"`
		Author string `json:"author"`
	}
	_ = decodeJSON(w, r, &body)
	res, err := srv.ackAgentInbox(body.NoteID, body.All, body.Reply, body.Scope, body.Author)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (srv *Server) handleDismissMuseReply(w http.ResponseWriter, r *http.Request) {
	scope := r.URL.Query().Get("scope")
	if _, err := assistant.SaveMuseReply(srv.store, scope, "", "user"); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	srv.triggerAsyncSync()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (srv *Server) handleAgentSubmitProposal(w http.ResponseWriter, r *http.Request) {
	var body struct {
		NoteID  string             `json:"noteId"`
		Scope   string             `json:"scope"`
		Author  string             `json:"author"`
		Summary string             `json:"summary"`
		Ops     []model.ProposalOp `json:"ops"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	prop, err := srv.submitAgentProposal(body.NoteID, body.Scope, body.Author, body.Summary, body.Ops)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, prop)
}

func (srv *Server) writeAgentReconcile(date, content, author string) (model.AssistantNote, error) {
	if strings.TrimSpace(date) == "" {
		date = model.PhysiologicalDate(time.Now())
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return model.AssistantNote{}, errors.New("reconcile content is required")
	}
	if strings.TrimSpace(author) == "" {
		author = "muse"
	}
	now := model.Ms(time.Now())
	note := model.AssistantNote{
		Date:      date,
		Kind:      "review",
		Content:   content,
		Model:     author,
		CreatedAt: now,
	}
	return srv.store.SaveAssistantNote(note)
}

func (srv *Server) handleAgentReconcile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Date    string `json:"date"`
		Content string `json:"content"`
		Author  string `json:"author"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	saved, err := srv.writeAgentReconcile(body.Date, body.Content, body.Author)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"id":        saved.ID,
		"date":      saved.Date,
		"author":    saved.Model,
		"createdAt": saved.CreatedAt,
	})
}

func (srv *Server) recordAgentAnchorScore(anchorID, anchorTitle, date, score, detail string) (model.Anchor, error) {
	score = strings.TrimSpace(score)
	if score == "" {
		return model.Anchor{}, errors.New("score is required")
	}
	id := strings.TrimSpace(anchorID)
	if id == "" {
		anchors, err := srv.store.ListAnchors()
		if err != nil {
			return model.Anchor{}, err
		}
		needle := strings.ToLower(strings.TrimSpace(anchorTitle))
		for _, a := range anchors {
			if a.Kind == model.AnchorKindEvent && (needle == "" || strings.Contains(strings.ToLower(a.Title), needle)) {
				id = a.ID
				break
			}
		}
	}
	if id == "" {
		return model.Anchor{}, errors.New("matching event anchor not found")
	}
	return srv.store.AppendAnchorScore(id, model.AnchorScore{
		Date:   strings.TrimSpace(date),
		Score:  score,
		Detail: strings.TrimSpace(detail),
	})
}

func (srv *Server) handleAgentAnchorScore(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AnchorID    string `json:"anchorId"`
		AnchorTitle string `json:"anchorTitle"`
		Date        string `json:"date"`
		Score       string `json:"score"`
		Detail      string `json:"detail"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, err := srv.recordAgentAnchorScore(body.AnchorID, body.AnchorTitle, body.Date, body.Score, body.Detail)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

// ---- Built-in Streamable HTTP MCP Endpoint (/agent/v1/mcp) ----

type mcpRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

func (srv *Server) handleAgentMCP(w http.ResponseWriter, r *http.Request) {
	var req mcpRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"jsonrpc": "2.0",
			"id":      nil,
			"error":   map[string]any{"code": -32700, "message": err.Error()},
		})
		return
	}
	if req.Method == "notifications/initialized" {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	reply := func(result any) {
		writeJSON(w, http.StatusOK, map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result":  result,
		})
	}
	replyErr := func(code int, msg string) {
		writeJSON(w, http.StatusOK, map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"error":   map[string]any{"code": code, "message": msg},
		})
	}

	switch req.Method {
	case "initialize":
		reply(map[string]any{
			"protocolVersion": "2025-03-26",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]any{
				"name":    "hourglass",
				"version": model.Version,
			},
		})
	case "ping":
		reply(map[string]any{})
	case "tools/list":
		reply(map[string]any{"tools": mcpToolDefinitions()})
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			replyErr(-32602, "invalid params: "+err.Error())
			return
		}
		out, err := srv.callMCPTool(p.Name, p.Arguments)
		if err != nil {
			reply(map[string]any{
				"isError": true,
				"content": []map[string]any{{"type": "text", "text": err.Error()}},
			})
			return
		}
		raw, _ := json.MarshalIndent(out, "", "  ")
		reply(map[string]any{
			"content": []map[string]any{{"type": "text", "text": string(raw)}},
		})
	default:
		replyErr(-32601, "method not found: "+req.Method)
	}
}

func (srv *Server) callMCPTool(name string, rawArgs json.RawMessage) (any, error) {
	switch name {
	case "hourglass_get_context":
		var a struct {
			Date string `json:"date"`
			Days int    `json:"days"`
		}
		_ = json.Unmarshal(rawArgs, &a)
		return srv.buildAgentContext(a.Date, a.Days)

	case "hourglass_list_change_notes":
		var a struct {
			Status string `json:"status"`
		}
		_ = json.Unmarshal(rawArgs, &a)
		if a.Status == "" {
			a.Status = model.ChangeOpen
		}
		notes, err := srv.store.ListChangeNotes(a.Status, 30)
		return map[string]any{"notes": notes}, err

	case "hourglass_submit_proposal":
		var a struct {
			NoteID  string             `json:"noteId"`
			Scope   string             `json:"scope"`
			Author  string             `json:"author"`
			Summary string             `json:"summary"`
			Ops     []model.ProposalOp `json:"ops"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil {
			return nil, err
		}
		return srv.submitAgentProposal(a.NoteID, a.Scope, a.Author, a.Summary, a.Ops)

	case "hourglass_write_reconcile":
		var a struct {
			Date    string `json:"date"`
			Content string `json:"content"`
			Author  string `json:"author"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil {
			return nil, err
		}
		return srv.writeAgentReconcile(a.Date, a.Content, a.Author)

	case "hourglass_record_anchor_score":
		var a struct {
			AnchorID    string `json:"anchorId"`
			AnchorTitle string `json:"anchorTitle"`
			Date        string `json:"date"`
			Score       string `json:"score"`
			Detail      string `json:"detail"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil {
			return nil, err
		}
		return srv.recordAgentAnchorScore(a.AnchorID, a.AnchorTitle, a.Date, a.Score, a.Detail)

	case "hourglass_update_playbook":
		var a struct {
			Content string `json:"content"`
			Author  string `json:"author"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil {
			return nil, err
		}
		note, err := assistant.SavePlaybook(srv.store, a.Content, a.Author)
		if err != nil {
			return nil, err
		}
		srv.triggerAsyncSync()
		return map[string]any{
			"ok":        true,
			"content":   note.Content,
			"author":    note.Model,
			"updatedAt": note.UpdatedAt,
		}, nil

	case "hourglass_update_brief":
		var a struct {
			Content string `json:"content"`
			Author  string `json:"author"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil {
			return nil, err
		}
		note, err := assistant.SaveMuseBrief(srv.store, a.Content, a.Author)
		if err != nil {
			return nil, err
		}
		srv.triggerAsyncSync()
		return map[string]any{
			"ok":        true,
			"content":   note.Content,
			"author":    note.Model,
			"updatedAt": note.UpdatedAt,
		}, nil

	case "hourglass_update_memory":
		var a struct {
			Content string `json:"content"`
			Author  string `json:"author"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil {
			return nil, err
		}
		note, err := assistant.SaveMuseMemory(srv.store, a.Content, a.Author)
		if err != nil {
			return nil, err
		}
		srv.triggerAsyncSync()
		return map[string]any{
			"ok":        true,
			"content":   note.Content,
			"author":    note.Model,
			"updatedAt": note.UpdatedAt,
		}, nil

	case "hourglass_ack_inbox":
		var a struct {
			NoteID string `json:"noteId"`
			All    bool   `json:"all"`
			Reply  string `json:"reply"`
			Scope  string `json:"scope"`
			Author string `json:"author"`
		}
		_ = json.Unmarshal(rawArgs, &a)
		return srv.ackAgentInbox(a.NoteID, a.All, a.Reply, a.Scope, a.Author)

	default:
		return nil, fmt.Errorf("unknown tool %q", name)
	}
}

func mcpToolDefinitions() []map[string]any {
	return []map[string]any{
		{
			"name":        "hourglass_get_context",
			"description": "Read the user's real cross-device Hourglass snapshot: recent days' merged screen time, actual wake/last-active clock, daily blocks progress, immovable anchors & exam scores, stage plan, and open change-board notes.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"date": map[string]any{"type": "string", "description": "Anchor physiological date YYYY-MM-DD (defaults to today)"},
					"days": map[string]any{"type": "integer", "description": "Number of recent days to include (1-30, default 7)"},
				},
			},
		},
		{
			"name":        "hourglass_list_change_notes",
			"description": "List natural-language notes submitted by the user on the Hourglass Change Board (defaults to open/unprocessed notes).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"status": map[string]any{"type": "string", "enum": []string{"open", "proposed", "applied", "dismissed"}},
				},
			},
		},
		{
			"name":        "hourglass_submit_proposal",
			"description": "Submit a pending schedule, blueprint, or rebalance proposal (daily blocks / reported-off days / anchors / full stage blueprint). Never mutates live blocks directly — waits for the user to tap Confirm in Hourglass. When using upsert_blueprint, fill deadline (YYYY-MM-DD when known), matchPattern (comma-separated app/site/window keywords for automatic time tracking attribution), and checklist items; if the plan references any event anchor missing from context.anchors, include an upsert_anchor op in the same proposal.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"summary", "ops"},
				"properties": map[string]any{
					"noteId":  map[string]any{"type": "string", "description": "Optional change note ID this proposal responds to"},
					"author":  map[string]any{"type": "string", "description": "Agent name (default: muse)"},
					"summary": map[string]any{"type": "string", "description": "Plain-language explanation of the proposed changes"},
					"ops": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type":     "object",
							"required": []string{"op"},
							"properties": map[string]any{
								"op":        map[string]any{"type": "string", "enum": []string{"upsert_block", "move_block", "mark_day_reported", "upsert_anchor", "delete_block", "upsert_blueprint"}},
								"blockId":   map[string]any{"type": "string"},
								"anchorId":  map[string]any{"type": "string"},
								"date":      map[string]any{"type": "string"},
								"slot":      map[string]any{"type": "string", "enum": []string{"morning", "afternoon", "evening", "flex", "habit"}},
								"title":     map[string]any{"type": "string"},
								"targetMin": map[string]any{"type": "integer"},
								"taskId":    map[string]any{"type": "string"},
								"status":    map[string]any{"type": "string", "enum": []string{"todo", "done", "carried", "reported_off"}},
								"note":      map[string]any{"type": "string"},
								"kind":      map[string]any{"type": "string", "enum": []string{"event", "rhythm"}},
								"timeOfDay": map[string]any{"type": "string"},
								"weekday":   map[string]any{"type": "integer"},
								"pinned":    map[string]any{"type": "boolean"},
								"blueprint": map[string]any{
									"type":        "object",
									"description": "Required for upsert_blueprint. Replaces the active stage plan and tasks when confirmed.",
									"properties": map[string]any{
										"title":     map[string]any{"type": "string"},
										"guardrail": map[string]any{"type": "string"},
										"tasks": map[string]any{
											"type": "array",
											"items": map[string]any{
												"type":     "object",
												"required": []string{"title"},
												"properties": map[string]any{
													"code":           map[string]any{"type": "string", "description": "Short task code, e.g. T1"},
													"groupName":      map[string]any{"type": "string", "description": "Track/goal group name"},
													"deadline":       map[string]any{"type": "string", "description": "Optional YYYY-MM-DD deadline so UI shows countdown"},
													"title":          map[string]any{"type": "string"},
													"targetDailyMin": map[string]any{"type": "integer"},
													"matchPattern":   map[string]any{"type": "string", "description": "Comma-separated app/site/window keywords for automatic duration attribution"},
													"checklist": map[string]any{
														"type":  "array",
														"items": map[string]any{"type": "string"},
													},
												},
											},
										},
									},
								},
							},
						},
					},
				},
			},
		},
		{
			"name":        "hourglass_write_reconcile",
			"description": "Write the 23:30 daily reconciliation / review back into Hourglass so all user devices display it.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"content"},
				"properties": map[string]any{
					"date":    map[string]any{"type": "string", "description": "YYYY-MM-DD (defaults to today)"},
					"content": map[string]any{"type": "string", "description": "Markdown reconciliation review"},
					"author":  map[string]any{"type": "string", "description": "Agent name (default: muse)"},
				},
			},
		},
		{
			"name":        "hourglass_record_anchor_score",
			"description": "Record a mock-exam or milestone score onto an event anchor (e.g. Sunday Fenbi Mock Exam).",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"score"},
				"properties": map[string]any{
					"anchorId":    map[string]any{"type": "string"},
					"anchorTitle": map[string]any{"type": "string"},
					"date":        map[string]any{"type": "string"},
					"score":       map[string]any{"type": "string", "description": "Score headline, e.g. 72.5"},
					"detail":      map[string]any{"type": "string", "description": "Module accuracy/time breakdown"},
				},
			},
		},
		{
			"name":        "hourglass_update_playbook",
			"description": "Write or update the user's personalized AI scheduling playbook / prompt rules. Hourglass's built-in real-time LLM router injects this playbook into every '说一句' request so real-time actions obey your rules and style, synced across all devices.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"content"},
				"properties": map[string]any{
					"content": map[string]any{"type": "string", "description": "Markdown/plain-text scheduling rules, priorities, guardrails, postpone policy, and tone for the built-in AI"},
					"author":  map[string]any{"type": "string", "description": "Agent name (default: muse)"},
				},
			},
		},
		{
			"name":        "hourglass_update_brief",
			"description": "Pin a concise 1–3 sentence commander directive ('Muse 今日指令') to the very top of the user's Today screen across phone, tablet, and desktop (e.g. today's single highest-leverage focus, morning nudge, or evening focus adjustment).",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"content"},
				"properties": map[string]any{
					"content": map[string]any{"type": "string", "description": "Concise 1–3 sentence directive shown at top of Today"},
					"author":  map[string]any{"type": "string", "description": "Agent name (default: muse)"},
				},
			},
		},
		{
			"name":        "hourglass_update_memory",
			"description": "Write or update rolling dynamic life/mood/project memory (what the user recently discussed with Muse, current blockers, energy state, recent exam weaknesses) so Hourglass's real-time built-in LLM shares Muse's live context.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"content"},
				"properties": map[string]any{
					"content": map[string]any{"type": "string", "description": "Concise rolling context digest of user's current situation"},
					"author":  map[string]any{"type": "string", "description": "Agent name (default: muse)"},
				},
			},
		},
		{
			"name":        "hourglass_ack_inbox",
			"description": "Acknowledge / clear unread @Muse inbox notes when no schedule proposal was needed (or when asking the user a clarifying question). Pass `reply` to display your message directly in-place on the exact screen where the user sent the note ('today' or 'blueprint') so they never have to leave Hourglass.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"noteId": map[string]any{"type": "string", "description": "Specific change note ID to mark handled (omit or set all=true to clear all open inbox notes)"},
					"all":    map[string]any{"type": "boolean", "description": "Clear all currently open inbox notes"},
					"reply":  map[string]any{"type": "string", "description": "Optional in-app reply or clarifying question shown directly on the user's Today or Blueprint screen"},
					"scope":  map[string]any{"type": "string", "enum": []string{"today", "blueprint"}, "description": "Optional override for where reply renders (defaults to the acked note's scope)"},
					"author": map[string]any{"type": "string", "description": "Agent name (default: muse)"},
				},
			},
		},
	}
}
