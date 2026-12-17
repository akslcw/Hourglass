package assistant

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/store"
)

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.OpenFile(filepath.Join(t.TempDir(), "asst.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if _, err := s.EnsureSelfDevice("laptop", "linux_hyprland"); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAssistantTemplateFallbacksAndNoteHeuristic(t *testing.T) {
	s := openTestStore(t)
	now := time.Now()
	today := now.Format("2006-01-02")

	// Seed a span today
	_ = s.InsertSpan(&model.Span{
		StartedAt: now.Add(-45 * time.Minute).UnixMilli(),
		EndedAt:   now.Add(-5 * time.Minute).UnixMilli(),
		App:       "code",
		Title:     "main.go — WorkLens — Visual Studio Code",
		Category:  model.CatWork,
		Label:     "WorkLens · 开发",
		Platform:  "linux_hyprland",
	})

	svc := New(s, nil)

	// Template review (no API key)
	rev, err := svc.GenerateReview(context.Background(), today)
	if err != nil {
		t.Fatal(err)
	}
	if rev.Model != "template" || !strings.Contains(rev.Content, "工作") {
		t.Fatalf("unexpected template review: %+v", rev)
	}
	gotRev, err := svc.GetReview(today)
	if err != nil || gotRev.Content != rev.Content {
		t.Fatalf("GetReview mismatch: %+v, %v", gotRev, err)
	}

	// Template chat (no API key)
	chat, err := svc.Chat(context.Background(), []ChatMessage{{Role: "user", Content: "今天怎么样？"}})
	if err != nil {
		t.Fatal(err)
	}
	if chat.Model != "template" || !strings.Contains(chat.Reply, "设置") {
		t.Fatalf("unexpected template chat: %+v", chat)
	}

	// Note heuristics
	cases := []struct {
		text string
		want string
	}{
		{"刚才吃了拉面", model.CatMeal},
		{"去公园跑步了", model.CatExercise},
		{"午休睡了一会儿", model.CatSleep},
		{"读了半小时书", model.CatReading},
		{"坐地铁通勤回家", model.CatCommute},
		{"整理房间", model.CatOther},
	}
	atMs := now.UnixMilli()
	for _, tc := range cases {
		res, err := svc.ParseAndCreateNote(context.Background(), tc.text, atMs)
		if err != nil {
			t.Fatalf("ParseAndCreateNote(%q): %v", tc.text, err)
		}
		if res.Parsed {
			t.Fatalf("expected parsed=false without AI for %q", tc.text)
		}
		if res.Entry.Category != tc.want {
			t.Fatalf("category for %q = %q, want %q", tc.text, res.Entry.Category, tc.want)
		}
		if res.Entry.EndedAt != atMs || res.Entry.StartedAt != atMs-30*60_000 {
			t.Fatalf("expected 30-min block ending at %d, got [%d, %d]", atMs, res.Entry.StartedAt, res.Entry.EndedAt)
		}
	}
}

func TestAssistantOpenAICompatRawTitlesPrivacy(t *testing.T) {
	s := openTestStore(t)
	now := time.Now()
	secretTitle := "SUPER_SECRET_RAW_WINDOW_TITLE"
	_ = s.InsertSpan(&model.Span{
		StartedAt: now.Add(-30 * time.Minute).UnixMilli(),
		EndedAt:   now.Add(-5 * time.Minute).UnixMilli(),
		App:       "code",
		Title:     secretTitle,
		Category:  model.CatWork,
		Label:     "WorkLens · 开发",
	})

	var lastSystemPrompt string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []ChatMessage `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if len(body.Messages) > 0 {
			lastSystemPrompt = body.Messages[0].Content
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": "AI回复内容"}},
			},
		})
	}))
	defer ts.Close()

	_ = s.SetSetting(SettingBaseURL, ts.URL)
	_ = s.SetSetting(SettingModel, "test-model")
	_ = s.SetSetting(SettingAPIKey, "sk-test")
	_ = s.SetSetting(SettingSendRawTitles, "false")

	svc := New(s, nil)
	res, err := svc.Chat(context.Background(), []ChatMessage{{Role: "user", Content: "hi"}})
	if err != nil || res.Model != "test-model" || res.Reply != "AI回复内容" {
		t.Fatalf("unexpected AI chat result: %+v, %v", res, err)
	}
	if strings.Contains(lastSystemPrompt, secretTitle) {
		t.Fatal("raw title leaked into system prompt when sendRawTitles=false")
	}

	// Now enable sendRawTitles
	_ = s.SetSetting(SettingSendRawTitles, "true")
	_, err = svc.Chat(context.Background(), []ChatMessage{{Role: "user", Content: "hi"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(lastSystemPrompt, secretTitle) {
		t.Fatal("expected raw title in system prompt when sendRawTitles=true")
	}
}
