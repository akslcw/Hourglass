// Package assistant implements mentor-grade daily reviews, contextual chat,
// natural-language life note parsing, and AI connection diagnostics.
package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/store"
	"github.com/akslcw/hourglass/internal/timeline"
)

const (
	SettingBaseURL       = "ai_base_url"
	SettingModel         = "ai_model"
	SettingAPIKey        = "ai_api_key"
	SettingSendRawTitles = "ai_send_raw_titles"
	SettingOfflineGapMin = "offline_gap_minutes"

	DefaultBaseURL = "https://api.deepseek.com/v1"
	DefaultModel   = "deepseek-chat"

	PlaybookNoteID   = "ai-playbook-v1"
	PlaybookNoteDate = "0000-00-00"
	PlaybookNoteKind = "playbook"

	MuseBriefNoteID   = "muse-brief-v1"
	MuseBriefNoteDate = "0000-00-00"
	MuseBriefNoteKind = "muse_brief"

	MuseMemoryNoteID   = "muse-memory-v1"
	MuseMemoryNoteDate = "0000-00-00"
	MuseMemoryNoteKind = "muse_memory"

	MuseReplyTodayNoteID       = "muse-reply-today-v1"
	MuseReplyTodayNoteKind     = "muse_reply_today"
	MuseReplyBlueprintNoteID   = "muse-reply-blueprint-v1"
	MuseReplyBlueprintNoteKind = "muse_reply_blueprint"
	MuseReplyNoteDate          = "0000-00-00"
)

// Config holds the AI and timeline settings loaded from the store.
type Config struct {
	BaseURL           string
	Model             string
	APIKey            string
	SendRawTitles     bool
	OfflineGapMinutes int
}

// Configured reports whether an API key, base URL, and model are present.
func (c Config) Configured() bool {
	return strings.TrimSpace(c.APIKey) != "" &&
		strings.TrimSpace(c.BaseURL) != "" &&
		strings.TrimSpace(c.Model) != ""
}

// LoadConfig reads current AI/offline settings from s with env fallbacks and defaults.
// Priority: SQLite setting > HOURGLASS_AI_* env var > built-in default.
func LoadConfig(s *store.Store) Config {
	cfg := Config{
		BaseURL:           DefaultBaseURL,
		Model:             DefaultModel,
		OfflineGapMinutes: timeline.DefaultOfflineGapMinutes,
	}
	if v := strings.TrimSpace(os.Getenv("HOURGLASS_AI_BASE_URL")); v != "" {
		cfg.BaseURL = v
	}
	if v := strings.TrimSpace(os.Getenv("HOURGLASS_AI_MODEL")); v != "" {
		cfg.Model = v
	}
	if v := strings.TrimSpace(os.Getenv("HOURGLASS_AI_KEY")); v != "" {
		cfg.APIKey = v
	}
	if v, ok := s.GetSetting(SettingBaseURL); ok && strings.TrimSpace(v) != "" {
		cfg.BaseURL = strings.TrimSpace(v)
	}
	if v, ok := s.GetSetting(SettingModel); ok && strings.TrimSpace(v) != "" {
		cfg.Model = strings.TrimSpace(v)
	}
	if v, ok := s.GetSetting(SettingAPIKey); ok && strings.TrimSpace(v) != "" {
		cfg.APIKey = strings.TrimSpace(v)
	}
	if v, ok := s.GetSetting(SettingSendRawTitles); ok {
		cfg.SendRawTitles = v == "true" || v == "1"
	}
	if v, ok := s.GetSetting(SettingOfflineGapMin); ok {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.OfflineGapMinutes = n
		}
	}
	return cfg
}

// LoadPlaybook loads the synced Muse-authored AI scheduling playbook / rules prompt.
func LoadPlaybook(s *store.Store) (content string, author string, updatedAt int64) {
	if s == nil {
		return "", "", 0
	}
	note, err := s.GetAssistantNote(PlaybookNoteDate, PlaybookNoteKind)
	if err != nil {
		return "", "", 0
	}
	return strings.TrimSpace(note.Content), strings.TrimSpace(note.Model), note.UpdatedAt
}

// SavePlaybook persists the AI scheduling playbook into assistant_notes so it syncs across all devices.
func SavePlaybook(s *store.Store, content, author string) (model.AssistantNote, error) {
	if s == nil {
		return model.AssistantNote{}, errors.New("store is nil")
	}
	author = strings.TrimSpace(author)
	if author == "" {
		author = "muse"
	}
	return s.SaveAssistantNote(model.AssistantNote{
		ID:      PlaybookNoteID,
		Date:    PlaybookNoteDate,
		Kind:    PlaybookNoteKind,
		Content: strings.TrimSpace(content),
		Model:   author,
	})
}

// LoadMuseBrief loads Muse's pinned commander directive shown at the top of Today across all devices.
func LoadMuseBrief(s *store.Store) (content string, author string, updatedAt int64) {
	if s == nil {
		return "", "", 0
	}
	note, err := s.GetAssistantNote(MuseBriefNoteDate, MuseBriefNoteKind)
	if err != nil {
		return "", "", 0
	}
	return strings.TrimSpace(note.Content), strings.TrimSpace(note.Model), note.UpdatedAt
}

// SaveMuseBrief persists Muse's Today directive into assistant_notes so all devices sync it immediately.
func SaveMuseBrief(s *store.Store, content, author string) (model.AssistantNote, error) {
	if s == nil {
		return model.AssistantNote{}, errors.New("store is nil")
	}
	author = strings.TrimSpace(author)
	if author == "" {
		author = "muse"
	}
	return s.SaveAssistantNote(model.AssistantNote{
		ID:      MuseBriefNoteID,
		Date:    MuseBriefNoteDate,
		Kind:    MuseBriefNoteKind,
		Content: strings.TrimSpace(content),
		Model:   author,
	})
}

// LoadMuseMemory loads Muse's rolling dynamic life/mood/project memory shared with the built-in LLM.
func LoadMuseMemory(s *store.Store) (content string, author string, updatedAt int64) {
	if s == nil {
		return "", "", 0
	}
	note, err := s.GetAssistantNote(MuseMemoryNoteDate, MuseMemoryNoteKind)
	if err != nil {
		return "", "", 0
	}
	return strings.TrimSpace(note.Content), strings.TrimSpace(note.Model), note.UpdatedAt
}

// SaveMuseMemory persists Muse's rolling live memory so the built-in LLM shares Muse's latest context.
func SaveMuseMemory(s *store.Store, content, author string) (model.AssistantNote, error) {
	if s == nil {
		return model.AssistantNote{}, errors.New("store is nil")
	}
	author = strings.TrimSpace(author)
	if author == "" {
		author = "muse"
	}
	return s.SaveAssistantNote(model.AssistantNote{
		ID:      MuseMemoryNoteID,
		Date:    MuseMemoryNoteDate,
		Kind:    MuseMemoryNoteKind,
		Content: strings.TrimSpace(content),
		Model:   author,
	})
}

func museReplyNoteKey(scope string) (id string, kind string) {
	if strings.ToLower(strings.TrimSpace(scope)) == model.ScopeBlueprint {
		return MuseReplyBlueprintNoteID, MuseReplyBlueprintNoteKind
	}
	return MuseReplyTodayNoteID, MuseReplyTodayNoteKind
}

// LoadMuseReply loads Muse's in-place reply / clarifying question for the given scope ("today" | "blueprint").
func LoadMuseReply(s *store.Store, scope string) (content string, author string, updatedAt int64) {
	if s == nil {
		return "", "", 0
	}
	_, kind := museReplyNoteKey(scope)
	note, err := s.GetAssistantNote(MuseReplyNoteDate, kind)
	if err != nil {
		return "", "", 0
	}
	return strings.TrimSpace(note.Content), strings.TrimSpace(note.Model), note.UpdatedAt
}

// SaveMuseReply persists (or clears when content == "") Muse's scoped reply so it renders in-place on Today or Blueprint.
func SaveMuseReply(s *store.Store, scope, content, author string) (model.AssistantNote, error) {
	if s == nil {
		return model.AssistantNote{}, errors.New("store is nil")
	}
	id, kind := museReplyNoteKey(scope)
	author = strings.TrimSpace(author)
	if author == "" {
		author = "muse"
	}
	return s.SaveAssistantNote(model.AssistantNote{
		ID:      id,
		Date:    MuseReplyNoteDate,
		Kind:    kind,
		Content: strings.TrimSpace(content),
		Model:   author,
	})
}

// ChatMessage matches the OpenAI and /api/assistant/chat message format.
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ReviewResult matches GET/POST /api/assistant/review.
type ReviewResult struct {
	Content   string `json:"content"`
	Model     string `json:"model"`
	CreatedAt int64  `json:"createdAt"`
}

// ChatResult matches POST /api/assistant/chat.
type ChatResult struct {
	Reply string `json:"reply"`
	Model string `json:"model"`
}

// NoteResult matches POST /api/assistant/note.
type NoteResult struct {
	Entry  model.LifeEntry `json:"entry"`
	Parsed bool            `json:"parsed"`
}

// TestOverride carries optional unsaved form inputs for POST /api/assistant/test.
type TestOverride struct {
	BaseURL *string `json:"baseUrl"`
	Model   *string `json:"model"`
	APIKey  *string `json:"apiKey"`
}

// TestResult matches POST /api/assistant/test.
type TestResult struct {
	OK        bool   `json:"ok"`
	Model     string `json:"model"`
	LatencyMs int64  `json:"latencyMs"`
	Reply     string `json:"reply"`
}

// Service orchestrates assistant endpoints.
type Service struct {
	store          *store.Store
	httpClient     *http.Client
	openSpanFn     func() *model.Span
	onRulesChanged func()

	autoMu        sync.Mutex
	autoRunning   bool
	lastAutoCheck time.Time
	lastAutoRun   time.Time
	autoSeen      map[string]time.Time
}

// SetOnRulesChanged registers an optional hook invoked whenever AI classification
// updates category rules or reclassifies spans (e.g., to reload live tracker rules).
func (svc *Service) SetOnRulesChanged(fn func()) {
	svc.autoMu.Lock()
	svc.onRulesChanged = fn
	svc.autoMu.Unlock()
}

// New creates an assistant Service.
func New(s *store.Store, openSpanFn func() *model.Span) *Service {
	return &Service{
		store:      s,
		httpClient: &http.Client{Timeout: 45 * time.Second},
		openSpanFn: openSpanFn,
	}
}

func (svc *Service) openSpan() *model.Span {
	if svc.openSpanFn == nil {
		return nil
	}
	return svc.openSpanFn()
}

// GetReview returns a previously stored review for date, or store.ErrNotFound.
func (svc *Service) GetReview(date string) (ReviewResult, error) {
	note, err := svc.store.GetAssistantNote(date, "review")
	if err != nil {
		return ReviewResult{}, err
	}
	return ReviewResult{
		Content:   note.Content,
		Model:     note.Model,
		CreatedAt: note.CreatedAt,
	}, nil
}

const mentorReviewSystemPrompt = `你是「沙漏（Hourglass）」里的个人时间与备考搭子。
人设与原则：
1. 像一个清醒、克制、不居高临下的朋友，用自然大白话说话；严禁职场黑话、考评八股（如“漂移审计”“精力账本”“赋能抓手”）和廉价鸡汤。
2. 尊重离线学习事实：用户的大量学习（看纸质讲义、刷题、手写申论、写提纲）发生在屏幕之外，屏幕未记录到学习时长不代表没学，绝不要凭空指责“今天没学习”。
3. 紧扣真实数据：结合三端设备（电脑/手机/平板）合并后的屏幕使用流向、阶段目标与子清单进度、以及用户设定的个人红线（如控制短视频、不熬夜）给出客观观察。
4. 篇幅克制（150–260 字，30 秒扫完），用紧凑的中文 Markdown 分三段输出：
   - **今天的时间去哪了**：2–3 句平实概括三端屏幕流向，如实指出明显的短视频/娱乐超时或 23:30 后熬夜（没有就别硬挑刺）。
   - **阶段进度看一眼**：对照当前目标分组、倒计时和子清单勾选进度，给出一句客观节奏判断。
   - **明天一个小调整**：只给 1–2 条低摩擦、具体可立刻执行的动作。`

// GenerateReview generates (via AI or deterministic mentor template) and persists a daily review.
func (svc *Service) GenerateReview(ctx context.Context, date string) (ReviewResult, error) {
	cfg := LoadConfig(svc.store)
	now := time.Now()
	if strings.TrimSpace(date) == "" {
		date = model.PhysiologicalDate(now)
	}
	open := svc.openSpan()
	day, err := timeline.LoadDay(svc.store, date, now, open, cfg.OfflineGapMinutes)
	if err != nil {
		return ReviewResult{}, err
	}
	planView, err := timeline.LoadPlan(svc.store, date, now, open, cfg.OfflineGapMinutes)
	if err != nil {
		return ReviewResult{}, err
	}

	var content, usedModel string
	if cfg.Configured() {
		prompt := buildReviewPrompt(day, planView, cfg.SendRawTitles)
		reply, err := svc.callChat(ctx, cfg, []ChatMessage{
			{Role: "system", Content: mentorReviewSystemPrompt},
			{Role: "user", Content: prompt},
		}, 0)
		if err != nil {
			return ReviewResult{}, err
		}
		content = reply
		usedModel = cfg.Model
	} else {
		content = renderTemplateReview(day, planView)
		usedModel = "template"
	}

	saved, err := svc.store.SaveAssistantNote(model.AssistantNote{
		Date:      date,
		Kind:      "review",
		Content:   content,
		Model:     usedModel,
		CreatedAt: now.UnixMilli(),
	})
	if err != nil {
		return ReviewResult{}, err
	}
	return ReviewResult{
		Content:   saved.Content,
		Model:     saved.Model,
		CreatedAt: saved.CreatedAt,
	}, nil
}

// Chat answers user questions with 7-day physiological stats and stage plan progress injected.
func (svc *Service) Chat(ctx context.Context, messages []ChatMessage) (ChatResult, error) {
	cfg := LoadConfig(svc.store)
	now := time.Now()
	todayStr := model.PhysiologicalDate(now)
	open := svc.openSpan()

	todayDay, err := timeline.LoadDay(svc.store, todayStr, now, open, cfg.OfflineGapMinutes)
	if err != nil {
		return ChatResult{}, err
	}
	planView, err := timeline.LoadPlan(svc.store, todayStr, now, open, cfg.OfflineGapMinutes)
	if err != nil {
		return ChatResult{}, err
	}

	if !cfg.Configured() {
		reply := renderTemplateChatReply(todayDay, planView)
		return ChatResult{Reply: reply, Model: "template"}, nil
	}

	trends, err := timeline.LoadTrends(svc.store, 7, now, open, cfg.OfflineGapMinutes)
	if err != nil {
		return ChatResult{}, err
	}

	sysPrompt := buildChatSystemPrompt(trends, todayDay, planView, cfg.SendRawTitles)
	full := make([]ChatMessage, 0, len(messages)+1)
	full = append(full, ChatMessage{Role: "system", Content: sysPrompt})
	for _, m := range messages {
		if m.Role != "user" && m.Role != "assistant" {
			continue
		}
		full = append(full, m)
	}
	reply, err := svc.callChat(ctx, cfg, full, 0)
	if err != nil {
		return ChatResult{}, err
	}
	return ChatResult{Reply: reply, Model: cfg.Model}, nil
}

// TestConnection tests an AI endpoint using optional unsaved overrides falling back to stored settings.
// Returns (result, httpStatus, err).
func (svc *Service) TestConnection(ctx context.Context, override TestOverride) (TestResult, int, error) {
	cfg := LoadConfig(svc.store)
	if override.BaseURL != nil && strings.TrimSpace(*override.BaseURL) != "" {
		cfg.BaseURL = strings.TrimSpace(*override.BaseURL)
	}
	if override.Model != nil && strings.TrimSpace(*override.Model) != "" {
		cfg.Model = strings.TrimSpace(*override.Model)
	}
	if override.APIKey != nil && strings.TrimSpace(*override.APIKey) != "" {
		cfg.APIKey = strings.TrimSpace(*override.APIKey)
	}

	if cfg.BaseURL == "" || (!strings.HasPrefix(cfg.BaseURL, "http://") && !strings.HasPrefix(cfg.BaseURL, "https://")) {
		return TestResult{}, http.StatusBadRequest, errors.New("接口地址无效：必须以 http:// 或 https:// 开头")
	}
	if cfg.Model == "" {
		return TestResult{}, http.StatusBadRequest, errors.New("模型名称不能为空")
	}
	if cfg.APIKey == "" {
		return TestResult{}, http.StatusBadRequest, errors.New("未填写 API Key：请先输入密钥或保存后再测试")
	}

	pingCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	start := time.Now()
	reply, err := svc.callChat(pingCtx, cfg, []ChatMessage{
		{Role: "user", Content: "Reply with OK"},
	}, 16)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return TestResult{}, http.StatusBadGateway, err
	}
	return TestResult{
		OK:        true,
		Model:     cfg.Model,
		LatencyMs: latency,
		Reply:     reply,
	}, http.StatusOK, nil
}

// ParseAndCreateNote turns a short natural-language note into a stored LifeEntry,
// binding it to explicitTaskID or auto-detecting #T1 / T1 / task title in text.
func (svc *Service) ParseAndCreateNote(ctx context.Context, text string, atMs int64, explicitTaskID ...string) (NoteResult, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return NoteResult{}, errors.New("note text cannot be empty")
	}
	now := time.Now()
	if atMs <= 0 {
		atMs = now.UnixMilli()
	}

	taskID := ""
	if len(explicitTaskID) > 0 {
		taskID = strings.TrimSpace(explicitTaskID[0])
	}
	if taskID == "" {
		if _, tasks, err := svc.store.ListActivePlanTasks(); err == nil && len(tasks) > 0 {
			taskID = detectTaskIDInNote(text, tasks)
		}
	}

	cfg := LoadConfig(svc.store)
	var entry model.LifeEntry
	parsed := false

	if cfg.Configured() {
		if aiEntry, ok := svc.parseNoteWithAI(ctx, cfg, text, atMs); ok {
			entry = aiEntry
			parsed = true
		}
	}
	if !parsed {
		entry = parseNoteHeuristic(text, atMs)
	}
	entry.Source = model.SourceAssistant
	entry.TaskID = taskID

	saved, err := svc.store.CreateLifeEntry(entry)
	if err != nil {
		return NoteResult{}, err
	}
	return NoteResult{Entry: saved, Parsed: parsed}, nil
}

// detectTaskIDInNote matches #T1, T1 (with ASCII alphanumeric boundaries so T1 does not match T10),
// or exact task title substring in text.
func detectTaskIDInNote(text string, tasks []model.PlanTask) string {
	// 1. Explicit #<code> tag
	for _, t := range tasks {
		code := strings.TrimSpace(t.Code)
		if code != "" && containsCodeToken(text, "#"+code, true) {
			return t.ID
		}
	}
	// 2. Bare <code> token (e.g. "T1 完成了...", "推进T2进度")
	for _, t := range tasks {
		code := strings.TrimSpace(t.Code)
		if code != "" && containsCodeToken(text, code, false) {
			return t.ID
		}
	}
	// 3. Exact task title substring (prefer longest matching title to disambiguate)
	lowText := strings.ToLower(text)
	bestID := ""
	bestLen := 0
	for _, t := range tasks {
		title := strings.TrimSpace(t.Title)
		if title == "" {
			continue
		}
		if strings.Contains(lowText, strings.ToLower(title)) {
			if l := len([]rune(title)); l > bestLen {
				bestLen = l
				bestID = t.ID
			}
		}
	}
	return bestID
}

func isASCIIAlphaNum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func containsCodeToken(text, token string, hasHashPrefix bool) bool {
	lowText := strings.ToLower(text)
	lowTok := strings.ToLower(token)
	if lowTok == "" {
		return false
	}
	offset := 0
	for {
		idx := strings.Index(lowText[offset:], lowTok)
		if idx < 0 {
			return false
		}
		pos := offset + idx
		end := pos + len(lowTok)
		prevOK := hasHashPrefix || pos == 0 || !isASCIIAlphaNum(lowText[pos-1])
		nextOK := end == len(lowText) || !isASCIIAlphaNum(lowText[end])
		if prevOK && nextOK {
			return true
		}
		offset = pos + 1
	}
}

func (svc *Service) parseNoteWithAI(ctx context.Context, cfg Config, text string, atMs int64) (model.LifeEntry, bool) {
	ref := time.UnixMilli(atMs).In(time.Local)
	sys := fmt.Sprintf(`你是时间记录解析器。当前参考时间是 %s（Unix ms: %d）。
把用户的生活随手记解析为严格 JSON（不要输出其他文字或代码块）：
{"category":"sleep|meal|exercise|commute|reading|rest|work|study|leisure|social|tools|other","title":"简短中文标题","note":"补充说明","durationMinutes":30,"endedOffsetMinutes":0}
其中 endedOffsetMinutes 表示结束时间相对参考时间的分钟偏移（如刚结束为0，30分钟前结束为-30），durationMinutes 为持续分钟数（正整数，默认30）。`,
		ref.Format("2006-01-02 15:04"), atMs)

	reply, err := svc.callChat(ctx, cfg, []ChatMessage{
		{Role: "system", Content: sys},
		{Role: "user", Content: text},
	}, 0)
	if err != nil {
		return model.LifeEntry{}, false
	}

	raw := extractJSONObject(reply)
	var parsed struct {
		Category           string `json:"category"`
		Title              string `json:"title"`
		Note               string `json:"note"`
		DurationMinutes    int    `json:"durationMinutes"`
		EndedOffsetMinutes int    `json:"endedOffsetMinutes"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return model.LifeEntry{}, false
	}
	if !model.ValidCategory(parsed.Category) {
		parsed.Category = model.CatOther
	}
	if parsed.DurationMinutes <= 0 || parsed.DurationMinutes > 24*60 {
		parsed.DurationMinutes = 30
	}
	endMs := atMs + int64(parsed.EndedOffsetMinutes)*60_000
	startMs := endMs - int64(parsed.DurationMinutes)*60_000
	title := strings.TrimSpace(parsed.Title)
	if title == "" {
		title = truncateRunes(text, 24)
	}
	note := strings.TrimSpace(parsed.Note)
	if note == "" {
		note = text
	}
	return model.LifeEntry{
		StartedAt: startMs,
		EndedAt:   endMs,
		Category:  parsed.Category,
		Title:     title,
		Note:      note,
		Source:    model.SourceAssistant,
	}, true
}

func parseNoteHeuristic(text string, atMs int64) model.LifeEntry {
	cat := classifyNoteKeyword(text)
	return model.LifeEntry{
		StartedAt: atMs - 30*60_000,
		EndedAt:   atMs,
		Category:  cat,
		Title:     truncateRunes(text, 24),
		Note:      text,
		Source:    model.SourceAssistant,
	}
}

func classifyNoteKeyword(text string) string {
	type kwGroup struct {
		cat   string
		words []string
	}
	groups := []kwGroup{
		{model.CatMeal, []string{"吃", "饭", "早餐", "午餐", "晚餐", "宵夜", "火锅", "咖啡", "奶茶"}},
		{model.CatExercise, []string{"跑", "健身", "运动", "游泳", "骑车", "打球", "瑜伽", "散步", "锻炼"}},
		{model.CatSleep, []string{"睡", "午休", "小憩", "打盹"}},
		{model.CatReading, []string{"读", "书", "阅读"}},
		{model.CatCommute, []string{"地铁", "通勤", "出门", "公交", "打车", "开车", "路上"}},
	}
	for _, g := range groups {
		for _, w := range g.words {
			if strings.Contains(text, w) {
				return g.cat
			}
		}
	}
	return model.CatOther
}

func (svc *Service) callChat(ctx context.Context, cfg Config, messages []ChatMessage, maxTokens int) (string, error) {
	endpoint := strings.TrimRight(cfg.BaseURL, "/") + "/chat/completions"
	payload := map[string]any{
		"model":       cfg.Model,
		"messages":    messages,
		"temperature": 0.5,
	}
	if maxTokens > 0 {
		payload["max_tokens"] = maxTokens
		payload["temperature"] = 0
	}
	reqBody, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return "", fmt.Errorf("构建请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)

	resp, err := svc.httpClient.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return "", errors.New("连接模型超时（15s），请检查接口地址或网络连通性")
		}
		return "", fmt.Errorf("请求模型接口失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return "", fmt.Errorf("读取模型响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail := extractAPIErrorDetail(body)
		return "", fmt.Errorf("模型接口返回 HTTP %d: %s", resp.StatusCode, detail)
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("解析模型 JSON 响应失败: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("模型响应为空（无 choices）")
	}
	return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
}

func extractAPIErrorDetail(body []byte) string {
	var errEnvelope struct {
		Error any `json:"error"`
	}
	if json.Unmarshal(body, &errEnvelope) == nil && errEnvelope.Error != nil {
		switch e := errEnvelope.Error.(type) {
		case string:
			if strings.TrimSpace(e) != "" {
				return truncateRunes(strings.TrimSpace(e), 200)
			}
		case map[string]any:
			if msg, ok := e["message"].(string); ok && strings.TrimSpace(msg) != "" {
				return truncateRunes(strings.TrimSpace(msg), 200)
			}
		}
	}
	s := strings.TrimSpace(string(body))
	if s == "" {
		return "无详细错误信息"
	}
	return truncateRunes(s, 200)
}

// computeLateNightActivity returns total non-sleep activity/life duration after 23:30
// within the physiological day [dayStartAt, dayEndAt), along with the latest active timestamp.
func computeLateNightActivity(day timeline.DayView) (lateMs int64, latestAt int64) {
	if day.DayStartAt <= 0 {
		return 0, 0
	}
	ds := time.UnixMilli(day.DayStartAt).In(time.Local)
	cutoff := time.Date(ds.Year(), ds.Month(), ds.Day(), 23, 30, 0, 0, ds.Location()).UnixMilli()
	for _, seg := range day.Segments {
		if seg.Kind == "offline" || seg.Category == model.CatSleep {
			continue
		}
		if seg.EndedAt > cutoff {
			st := seg.StartedAt
			if st < cutoff {
				st = cutoff
			}
			if seg.EndedAt > st {
				lateMs += seg.EndedAt - st
				if seg.EndedAt > latestAt {
					latestAt = seg.EndedAt
				}
			}
		}
	}
	return lateMs, latestAt
}

func writePlanContext(b *strings.Builder, pv timeline.PlanView) {
	b.WriteString("当前阶段计划与进度：\n")
	if pv.Plan != nil {
		title := pv.Plan.Title
		if title == "" {
			title = "当前阶段计划"
		}
		fmt.Fprintf(b, "- 阶段主题：%s\n", title)
		if strings.TrimSpace(pv.Plan.Guardrail) != "" {
			fmt.Fprintf(b, "- 个人红线：%s\n", pv.Plan.Guardrail)
		}
	} else {
		b.WriteString("- 阶段主题：尚未设定\n")
	}
	if len(pv.Tasks) > 0 {
		b.WriteString("- 目标模块与子清单：\n")
		for _, t := range pv.Tasks {
			stLabel := "进行中"
			if t.Status == model.TaskStatusDone {
				stLabel = "已完成"
			}
			grp := strings.TrimSpace(t.GroupName)
			if grp == "" {
				grp = "阶段任务"
			}
			dl := ""
			if strings.TrimSpace(t.Deadline) != "" {
				dl = "，截止 " + strings.TrimSpace(t.Deadline)
			}
			chkDone := 0
			nextStep := ""
			for _, c := range t.Checklist {
				if c.Done {
					chkDone++
				} else if nextStep == "" {
					nextStep = c.Text
				}
			}
			chkSummary := ""
			if len(t.Checklist) > 0 {
				chkSummary = fmt.Sprintf("，子清单 %d/%d", chkDone, len(t.Checklist))
				if nextStep != "" {
					chkSummary += "，当前待推：" + nextStep
				}
			}
			fmt.Fprintf(b, "  - [%s] %s（%s，每日节奏 %d 分钟%s%s）\n",
				grp, t.Title, stLabel, t.TargetDailyMin, dl, chkSummary)
		}
	}
}

func writeDeviceAndAppContext(b *strings.Builder, day timeline.DayView) {
	if len(day.DeviceTotals) > 0 {
		b.WriteString("各设备屏幕时长：\n")
		for _, d := range day.DeviceTotals {
			name := strings.TrimSpace(d.DeviceName)
			if name == "" {
				name = d.Platform
			}
			fmt.Fprintf(b, "- %s（%s）：%s\n", name, d.Platform, fmtDur(d.DurationMs))
		}
	}
	if len(day.AppSummaries) > 0 {
		b.WriteString("三端合并主要应用（按时长降序）：\n")
		for i, a := range day.AppSummaries {
			if i >= 8 {
				break
			}
			devNote := ""
			if len(a.Devices) > 1 {
				devNote = fmt.Sprintf("（%d端合并）", len(a.Devices))
			}
			fmt.Fprintf(b, "- %s [%s]%s：%s\n", a.Label, model.CategoryName(a.Category), devNote, fmtDur(a.TotalMs))
		}
	} else if len(day.TopItems) > 0 {
		b.WriteString("主要事项：\n")
		for _, it := range day.TopItems {
			fmt.Fprintf(b, "- %s [%s]：%s\n", it.Label, model.CategoryName(it.Category), fmtDur(it.DurationMs))
		}
	}
}

func buildReviewPrompt(day timeline.DayView, pv timeline.PlanView, sendRawTitles bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "日期：%s（04:00 切日）\n", day.Date)
	fmt.Fprintf(&b, "全设备去重屏幕活跃：%s，离线生活记录：%s，离开屏幕：%s\n",
		fmtDur(day.ActiveMs), fmtDur(day.LifeMs), fmtDur(day.OfflineMs))
	if day.FirstActiveAt != nil && day.LastActiveAt != nil {
		fmt.Fprintf(&b, "活跃跨度：%s – %s\n", fmtClock(*day.FirstActiveAt), fmtClock(*day.LastActiveAt))
	}
	if lateMs, latestAt := computeLateNightActivity(day); lateMs > 0 {
		fmt.Fprintf(&b, "23:30 后深夜活跃：%s（最晚至 %s）\n", fmtDur(lateMs), fmtClock(latestAt))
	} else {
		b.WriteString("23:30 后深夜活跃：无\n")
	}

	writePlanContext(&b, pv)
	writeDeviceAndAppContext(&b, day)

	if len(day.Totals) > 0 {
		b.WriteString("分类汇总：\n")
		for _, t := range day.Totals {
			fmt.Fprintf(&b, "- %s：%s\n", model.CategoryName(t.Category), fmtDur(t.DurationMs))
		}
	}
	if sendRawTitles {
		b.WriteString("详细窗口标题样本：\n")
		count := 0
		for _, seg := range day.Segments {
			if seg.Kind == "activity" && seg.Title != "" && count < 15 {
				fmt.Fprintf(&b, "- %s (%s): %s [%s]\n", fmtClock(seg.StartedAt), seg.App, seg.Title, fmtDur(seg.DurationMs))
				count++
			}
		}
	}
	return b.String()
}

func buildChatSystemPrompt(trends timeline.Trends, today timeline.DayView, pv timeline.PlanView, sendRawTitles bool) string {
	var b strings.Builder
	b.WriteString("你是「沙漏（Hourglass）」里的个人时间与备考搭子。请用自然、清醒、不废话的大白话回答用户问题：拒绝职场黑话与说教鸡汤；记住用户很多学习在纸质资料上离线完成，不要误判屏幕没记到就是没学；结合三端使用数据、阶段目标与子清单进度给出具体可落地的建议。\n\n")

	writePlanContext(&b, pv)
	writeDeviceAndAppContext(&b, today)
	if lateMs, latestAt := computeLateNightActivity(today); lateMs > 0 {
		fmt.Fprintf(&b, "- 今日 23:30 后深夜活跃：%s（至 %s）\n", fmtDur(lateMs), fmtClock(latestAt))
	}

	b.WriteString("\n最近 7 天汇总：\n")
	for _, d := range trends.Days {
		fmt.Fprintf(&b, "- %s：屏幕活跃 %s", d.Date, fmtDur(d.ActiveMs))
		if d.FirstActiveAt != nil && d.LastActiveAt != nil {
			fmt.Fprintf(&b, "（%s–%s）", fmtClock(*d.FirstActiveAt), fmtClock(*d.LastActiveAt))
		}
		if len(d.Totals) > 0 {
			var parts []string
			for i, t := range d.Totals {
				if i >= 4 {
					break
				}
				parts = append(parts, fmt.Sprintf("%s %s", model.CategoryName(t.Category), fmtDur(t.DurationMs)))
			}
			fmt.Fprintf(&b, " | %s", strings.Join(parts, "，"))
		}
		b.WriteByte('\n')
	}
	if sendRawTitles {
		b.WriteString("今日窗口标题：\n")
		count := 0
		for _, seg := range today.Segments {
			if seg.Kind == "activity" && seg.Title != "" && count < 15 {
				fmt.Fprintf(&b, "- %s %s: %s\n", fmtClock(seg.StartedAt), seg.App, seg.Title)
				count++
			}
		}
	}
	return b.String()
}

func renderTemplateReview(day timeline.DayView, pv timeline.PlanView) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s 人生导师复盘\n\n", day.Date)
	if day.ActiveMs == 0 && day.LifeMs == 0 && len(day.Totals) == 0 {
		b.WriteString("今日账本空白：尚未记录到屏幕活动或生活片段。\n")
		if pv.Plan != nil && pv.Plan.Title != "" {
			fmt.Fprintf(&b, "- 当前阶段主线：**%s**（今日计划投入 **%s**，实投 **0 分钟**）。\n", pv.Plan.Title, fmtDur(pv.TodayPlannedMs))
			if strings.TrimSpace(pv.Plan.Guardrail) != "" {
				fmt.Fprintf(&b, "- 底线护栏：**%s**\n", pv.Plan.Guardrail)
			}
		}
		b.WriteString("\n> 本地导师模板生成。在「设置」连接模型并测试通过后，可启用深度导师复盘。")
		return b.String()
	}

	b.WriteString("### 节律与精力账本\n")
	if day.FirstActiveAt != nil && day.LastActiveAt != nil {
		fmt.Fprintf(&b, "- 清醒活跃区间：**%s – %s**；屏幕活跃 **%s**",
			fmtClock(*day.FirstActiveAt), fmtClock(*day.LastActiveAt), fmtDur(day.ActiveMs))
	} else {
		fmt.Fprintf(&b, "- 屏幕活跃：**%s**", fmtDur(day.ActiveMs))
	}
	if day.LifeMs > 0 {
		fmt.Fprintf(&b, "，生活记录 **%s**", fmtDur(day.LifeMs))
	}
	if day.OfflineMs > 0 {
		fmt.Fprintf(&b, "，离线留白 **%s**", fmtDur(day.OfflineMs))
	}
	b.WriteString("。\n")

	if len(day.Totals) > 0 {
		var parts []string
		for i, t := range day.Totals {
			if i >= 5 {
				break
			}
			parts = append(parts, fmt.Sprintf("**%s** %s", model.CategoryName(t.Category), fmtDur(t.DurationMs)))
		}
		fmt.Fprintf(&b, "- 时间结构：%s。\n", strings.Join(parts, " · "))
	}

	lateMs, latestAt := computeLateNightActivity(day)
	if lateMs > 0 {
		if pv.Plan != nil && strings.TrimSpace(pv.Plan.Guardrail) != "" {
			fmt.Fprintf(&b, "- 作息越界：**23:30 后仍有 %s 活跃（持续至 %s）**，已触碰底线护栏「%s」。\n",
				fmtDur(lateMs), fmtClock(latestAt), pv.Plan.Guardrail)
		} else {
			fmt.Fprintf(&b, "- 作息警示：**23:30 后仍有 %s 活跃（持续至 %s）**，深夜用屏正在透支次日专注力。\n",
				fmtDur(lateMs), fmtClock(latestAt))
		}
	}

	b.WriteString("\n### 主线推进与漂移审计\n")
	if pv.Plan != nil {
		title := pv.Plan.Title
		if title == "" {
			title = "当前阶段计划"
		}
		fmt.Fprintf(&b, "- 阶段主线：**%s**", title)
		if strings.TrimSpace(pv.Plan.Guardrail) != "" {
			fmt.Fprintf(&b, "（护栏：%s）", pv.Plan.Guardrail)
		}
		b.WriteByte('\n')
		fmt.Fprintf(&b, "- 主线投入：**%s** / 今日目标 **%s**；舒适区漂移：**%s**。\n",
			fmtDur(pv.TodayInvestedMs), fmtDur(pv.TodayPlannedMs), fmtDur(pv.TodayDriftMs))
	} else {
		fmt.Fprintf(&b, "- 尚未设定阶段主线；今日未绑定任务的娱乐/社交漂移共 **%s**。\n", fmtDur(pv.TodayDriftMs))
	}

	var laggingTask *timeline.PlanTaskView
	for i := range pv.Tasks {
		t := &pv.Tasks[i]
		targetMs := int64(t.TargetDailyMin) * 60_000
		verdict := "已达标"
		if t.Status == model.TaskStatusDone {
			verdict = "已结项"
		} else if t.TodayMs == 0 {
			verdict = "今日零推进"
			if laggingTask == nil {
				laggingTask = t
			}
		} else if targetMs > 0 && t.TodayMs < targetMs {
			verdict = fmt.Sprintf("完成 %d%%", int(t.TodayMs*100/targetMs))
			if laggingTask == nil {
				laggingTask = t
			}
		}
		fmt.Fprintf(&b, "- **[%s] %s**：今日 **%s** / 目标 %d 分钟（%s），近 7 日累计 **%s**。\n",
			t.Code, t.Title, fmtDur(t.TodayMs), t.TargetDailyMin, verdict, fmtDur(t.WeekMs))
	}

	if pv.TodayDriftMs >= 30*60_000 {
		fmt.Fprintf(&b, "- 漂移直指：未绑定主线的娱乐/社交消耗了 **%s**，注意力存在明显碎片化逃逸。\n", fmtDur(pv.TodayDriftMs))
	}

	b.WriteString("\n### 下一步校准\n")
	stepNum := 1
	if laggingTask != nil {
		gapMin := laggingTask.TargetDailyMin - int(laggingTask.TodayMs/60_000)
		if gapMin < 30 {
			gapMin = 30
		}
		if gapMin > 90 {
			gapMin = 90
		}
		fmt.Fprintf(&b, "%d. **先锁主线**：明日开工首块完整时间直接分配给 **[%s] %s**，至少连续推进 **%d 分钟**，不看消息流。\n",
			stepNum, laggingTask.Code, laggingTask.Title, gapMin)
		stepNum++
	} else if pv.Plan == nil {
		fmt.Fprintf(&b, "%d. **立下主线**：在「计划」页写清当前阶段唯一核心目标与 1–3 个子任务，告别无锚点忙乱。\n", stepNum)
		stepNum++
	}

	if lateMs > 0 {
		fmt.Fprintf(&b, "%d. **守住护栏**：今晚 **23:30** 准时切断屏幕输入，把熬夜尾巴换成次日清晨的高质量启动。\n", stepNum)
		stepNum++
	} else if pv.TodayDriftMs >= 30*60_000 {
		cutMin := int(pv.TodayDriftMs / 60_000 / 2)
		if cutMin < 20 {
			cutMin = 20
		}
		fmt.Fprintf(&b, "%d. **压缩漂移**：将未绑定主线的娱乐/社交时长砍半（至少收回 **%d 分钟**），设置单次浏览上限。\n", stepNum, cutMin)
		stepNum++
	} else if stepNum == 1 {
		b.WriteString("1. **保持节奏**：今日主线与作息边界清晰，明日延续首段深度块并在时间轴随手绑定新产出。\n")
	}

	b.WriteString("\n> 本地导师模板生成。在「设置」填写模型密钥并点击测试连接后，即可启用 AI 深度剖析。")
	return b.String()
}

func renderTemplateChatReply(day timeline.DayView, pv timeline.PlanView) string {
	var b strings.Builder
	b.WriteString("当前尚未配置 AI 模型，可在「设置」页面填写 OpenAI 兼容接口与 API Key（支持一键测试连接）。\n\n")
	if day.ActiveMs == 0 && day.LifeMs == 0 && len(day.Totals) == 0 {
		b.WriteString("今日导师速览：目前还没有记录到活动或生活数据。")
		return b.String()
	}
	fmt.Fprintf(&b, "今日导师速览：屏幕活跃 **%s**", fmtDur(day.ActiveMs))
	if len(day.Totals) > 0 {
		top := day.Totals[0]
		fmt.Fprintf(&b, "，最高占比 **%s**（%s）", model.CategoryName(top.Category), fmtDur(top.DurationMs))
	}
	if pv.Plan != nil {
		fmt.Fprintf(&b, "；主线「%s」投入 **%s** / 计划 **%s**", pv.Plan.Title, fmtDur(pv.TodayInvestedMs), fmtDur(pv.TodayPlannedMs))
	}
	if pv.TodayDriftMs > 0 {
		fmt.Fprintf(&b, "，舒适区漂移 **%s**", fmtDur(pv.TodayDriftMs))
	}
	b.WriteString("。")
	return b.String()
}

func fmtDur(ms int64) string {
	if ms <= 0 {
		return "0 分钟"
	}
	if ms < 60_000 {
		return "不足 1 分钟"
	}
	mins := ms / 60_000
	h := mins / 60
	m := mins % 60
	if h == 0 {
		return fmt.Sprintf("%d 分钟", m)
	}
	if m == 0 {
		return fmt.Sprintf("%d 小时", h)
	}
	return fmt.Sprintf("%d 小时 %d 分钟", h, m)
}

func fmtClock(ms int64) string {
	return time.UnixMilli(ms).In(time.Local).Format("15:04")
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func extractJSONObject(s string) string {
	start := strings.IndexByte(s, '{')
	end := strings.LastIndexByte(s, '}')
	if start >= 0 && end > start {
		return s[start : end+1]
	}
	return s
}
