// Package assistant implements daily reviews, contextual chat, and natural-language
// life note parsing via an OpenAI-compatible API, with warm Chinese fallbacks.
package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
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

// LoadConfig reads current AI/offline settings from s with defaults.
func LoadConfig(s *store.Store) Config {
	cfg := Config{
		BaseURL:           DefaultBaseURL,
		Model:             DefaultModel,
		OfflineGapMinutes: timeline.DefaultOfflineGapMinutes,
	}
	if v, ok := s.GetSetting(SettingBaseURL); ok && strings.TrimSpace(v) != "" {
		cfg.BaseURL = strings.TrimSpace(v)
	}
	if v, ok := s.GetSetting(SettingModel); ok && strings.TrimSpace(v) != "" {
		cfg.Model = strings.TrimSpace(v)
	}
	if v, ok := s.GetSetting(SettingAPIKey); ok {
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

// Service orchestrates assistant endpoints.
type Service struct {
	store      *store.Store
	httpClient *http.Client
	openSpanFn func() *model.Span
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

// GenerateReview generates (via AI or deterministic template) and persists a daily review.
func (svc *Service) GenerateReview(ctx context.Context, date string) (ReviewResult, error) {
	cfg := LoadConfig(svc.store)
	now := time.Now()
	if date == "" {
		date = now.Format("2006-01-02")
	}
	var open *model.Span
	if date == now.Format("2006-01-02") {
		open = svc.openSpan()
	}
	day, err := timeline.LoadDay(svc.store, date, now, open, cfg.OfflineGapMinutes)
	if err != nil {
		return ReviewResult{}, err
	}

	var content, usedModel string
	if cfg.Configured() {
		prompt := buildReviewPrompt(day, cfg.SendRawTitles)
		reply, err := svc.callChat(ctx, cfg, []ChatMessage{
			{
				Role: "system",
				Content: "你是「沙漏（Hourglass）」时间助手。请用温暖、克制、真诚的中文，根据用户这一天的时间分布写一份简明每日复盘（Markdown 格式，包含「今日节奏」「亮点与观察」「一点小建议」三个短节，200-350字）。不评判、不说教，像一位懂节奏的朋友。",
			},
			{Role: "user", Content: prompt},
		})
		if err != nil {
			return ReviewResult{}, err
		}
		content = reply
		usedModel = cfg.Model
	} else {
		content = renderTemplateReview(day)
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

// Chat answers user questions with 7-day aggregated stats injected in the system prompt.
func (svc *Service) Chat(ctx context.Context, messages []ChatMessage) (ChatResult, error) {
	cfg := LoadConfig(svc.store)
	now := time.Now()
	todayStr := now.Format("2006-01-02")

	if !cfg.Configured() {
		day, err := timeline.LoadDay(svc.store, todayStr, now, svc.openSpan(), cfg.OfflineGapMinutes)
		if err != nil {
			return ChatResult{}, err
		}
		reply := renderTemplateChatReply(day)
		return ChatResult{Reply: reply, Model: "template"}, nil
	}

	trends, err := timeline.LoadTrends(svc.store, 7, now, svc.openSpan(), cfg.OfflineGapMinutes)
	if err != nil {
		return ChatResult{}, err
	}
	todayDay, err := timeline.LoadDay(svc.store, todayStr, now, svc.openSpan(), cfg.OfflineGapMinutes)
	if err != nil {
		return ChatResult{}, err
	}

	sysPrompt := buildChatSystemPrompt(trends, todayDay, cfg.SendRawTitles)
	full := make([]ChatMessage, 0, len(messages)+1)
	full = append(full, ChatMessage{Role: "system", Content: sysPrompt})
	for _, m := range messages {
		if m.Role != "user" && m.Role != "assistant" {
			continue
		}
		full = append(full, m)
	}
	reply, err := svc.callChat(ctx, cfg, full)
	if err != nil {
		return ChatResult{}, err
	}
	return ChatResult{Reply: reply, Model: cfg.Model}, nil
}

// ParseAndCreateNote turns a short natural-language note into a stored LifeEntry.
func (svc *Service) ParseAndCreateNote(ctx context.Context, text string, atMs int64) (NoteResult, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return NoteResult{}, errors.New("note text cannot be empty")
	}
	now := time.Now()
	if atMs <= 0 {
		atMs = now.UnixMilli()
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

	saved, err := svc.store.CreateLifeEntry(entry)
	if err != nil {
		return NoteResult{}, err
	}
	return NoteResult{Entry: saved, Parsed: parsed}, nil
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
	})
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

// ParseNoteHeuristic maps a Chinese note to a 30-minute LifeEntry ending at atMs.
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

func (svc *Service) callChat(ctx context.Context, cfg Config, messages []ChatMessage) (string, error) {
	endpoint := strings.TrimRight(cfg.BaseURL, "/") + "/chat/completions"
	reqBody, err := json.Marshal(map[string]any{
		"model":       cfg.Model,
		"messages":    messages,
		"temperature": 0.6,
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)

	resp, err := svc.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("ai request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return "", fmt.Errorf("read ai response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("ai api returned status %d: %s", resp.StatusCode, truncateRunes(strings.TrimSpace(string(body)), 200))
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("decode ai response: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("ai response contained no choices")
	}
	return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
}

func buildReviewPrompt(day timeline.DayView, sendRawTitles bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "日期：%s\n", day.Date)
	fmt.Fprintf(&b, "屏幕活跃总计：%s，离开屏幕：%s\n", fmtDur(day.ActiveMs), fmtDur(day.OfflineMs))
	if day.FirstActiveAt != nil && day.LastActiveAt != nil {
		fmt.Fprintf(&b, "首末活跃：%s – %s\n", fmtClock(*day.FirstActiveAt), fmtClock(*day.LastActiveAt))
	}
	b.WriteString("分类汇总：\n")
	for _, t := range day.Totals {
		fmt.Fprintf(&b, "- %s（%s）：%s\n", model.CategoryName(t.Category), t.Category, fmtDur(t.DurationMs))
	}
	b.WriteString("主要事项：\n")
	for _, it := range day.TopItems {
		fmt.Fprintf(&b, "- %s [%s]：%s\n", it.Label, model.CategoryName(it.Category), fmtDur(it.DurationMs))
	}
	if sendRawTitles {
		b.WriteString("详细窗口标题样本：\n")
		count := 0
		for _, seg := range day.Segments {
			if seg.Kind == "activity" && seg.Title != "" && count < 20 {
				fmt.Fprintf(&b, "- %s (%s): %s [%s]\n", fmtClock(seg.StartedAt), seg.App, seg.Title, fmtDur(seg.DurationMs))
				count++
			}
		}
	}
	return b.String()
}

func buildChatSystemPrompt(trends timeline.Trends, today timeline.DayView, sendRawTitles bool) string {
	var b strings.Builder
	b.WriteString("你是「沙漏（Hourglass）」个人时间助手，请用温暖简洁的中文回答用户关于时间与节奏的问题。\n")
	b.WriteString("以下是用户最近 7 天的汇总统计：\n")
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
	if len(today.TopItems) > 0 {
		b.WriteString("今日主要事项：\n")
		for _, it := range today.TopItems {
			fmt.Fprintf(&b, "- %s（%s）：%s\n", it.Label, model.CategoryName(it.Category), fmtDur(it.DurationMs))
		}
	}
	if sendRawTitles {
		b.WriteString("今日窗口标题：\n")
		count := 0
		for _, seg := range today.Segments {
			if seg.Kind == "activity" && seg.Title != "" && count < 20 {
				fmt.Fprintf(&b, "- %s %s: %s\n", fmtClock(seg.StartedAt), seg.App, seg.Title)
				count++
			}
		}
	}
	return b.String()
}

func renderTemplateReview(day timeline.DayView) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s 每日复盘\n\n", day.Date)
	if day.ActiveMs == 0 && len(day.Totals) == 0 {
		b.WriteString("这一天还没有记录到屏幕活动或生活片段，好好享受离线时光吧。\n\n")
		b.WriteString("> 提示：在「设置」中配置 OpenAI 兼容模型密钥后，可以生成更贴合你节奏的个性化复盘。")
		return b.String()
	}

	b.WriteString("### 今日节奏\n")
	if day.FirstActiveAt != nil && day.LastActiveAt != nil {
		fmt.Fprintf(&b, "- 屏幕活跃共 **%s**，从 **%s** 持续到 **%s**。\n",
			fmtDur(day.ActiveMs), fmtClock(*day.FirstActiveAt), fmtClock(*day.LastActiveAt))
	} else {
		fmt.Fprintf(&b, "- 屏幕活跃共 **%s**。\n", fmtDur(day.ActiveMs))
	}
	if day.OfflineMs > 0 {
		fmt.Fprintf(&b, "- 离线与离开屏幕共 **%s**。\n", fmtDur(day.OfflineMs))
	}

	if len(day.Totals) > 0 {
		b.WriteString("\n### 时间去向\n")
		for i, t := range day.Totals {
			if i >= 4 {
				break
			}
			fmt.Fprintf(&b, "- **%s**：%s\n", model.CategoryName(t.Category), fmtDur(t.DurationMs))
		}
	}

	if len(day.TopItems) > 0 {
		b.WriteString("\n### 最专注的片段\n")
		for i, it := range day.TopItems {
			if i >= 3 {
				break
			}
			fmt.Fprintf(&b, "- %s（%s，%s）\n", it.Label, model.CategoryName(it.Category), fmtDur(it.DurationMs))
		}
	}

	b.WriteString("\n> 当前为本地模板复盘。在「设置」里填写模型 API Key 后，即可启用 AI 深度复盘。")
	return b.String()
}

func renderTemplateChatReply(day timeline.DayView) string {
	var b strings.Builder
	b.WriteString("当前还没有配置 AI 模型，可以在「设置」页面填写 OpenAI 兼容接口地址和 API Key。\n\n")
	if day.ActiveMs == 0 && len(day.Totals) == 0 {
		b.WriteString("今天的速览：目前还没有记录到活动数据。")
		return b.String()
	}
	fmt.Fprintf(&b, "今天的速览：屏幕活跃 **%s**", fmtDur(day.ActiveMs))
	if len(day.Totals) > 0 {
		top := day.Totals[0]
		fmt.Fprintf(&b, "，占比最多的是 **%s**（%s）", model.CategoryName(top.Category), fmtDur(top.DurationMs))
	}
	b.WriteString("。")
	return b.String()
}

func fmtDur(ms int64) string {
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
