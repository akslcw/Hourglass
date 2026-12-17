package privacy

import (
	"testing"
	"time"

	"github.com/akslcw/hourglass/internal/model"
)

func TestEvaluate(t *testing.T) {
	userRules := []model.Rule{
		{ID: "u1", RuleType: model.RulePrivacyAppOnly, MatchField: model.MatchTitle, Pattern: "招商银行"},
		{ID: "u2", RuleType: model.RulePrivacySkip, MatchField: model.MatchAny, Pattern: "secret-vault"},
	}

	tests := []struct {
		name  string
		app   string
		title string
		rules []model.Rule
		want  Action
	}{
		{"firefox private en", "firefox", "New Tab — Mozilla Firefox Private Browsing", nil, ActionSkip},
		{"firefox private zh", "firefox", "新标签页 — Mozilla Firefox 隐私浏览", nil, ActionSkip},
		{"keepassxc", "KeePassXC", "passwords.kdbx", nil, ActionSkip},
		{"bitwarden", "Bitwarden", "Vault", nil, ActionSkip},
		{"1password", "1Password", "Personal", nil, ActionSkip},
		{"wechat app only", "wechat", "张三 - 聊天", nil, ActionAppOnly},
		{"qq app only", "linuxqq", "好友聊天", nil, ActionAppOnly},
		{"telegram app only", "org.telegram.desktop", "Saved Messages", nil, ActionAppOnly},
		{"signal app only", "Signal", "Chat", nil, ActionAppOnly},
		{"discord app only", "discord", "#general", nil, ActionAppOnly},
		{"normal code", "code", "main.go — WorkLens — Visual Studio Code", nil, ActionAllow},
		{"user app only", "firefox", "招商银行个人网银 — Mozilla Firefox", userRules, ActionAppOnly},
		{"user skip beats builtin app only", "wechat", "secret-vault chat", userRules, ActionSkip},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Evaluate(tc.app, tc.title, tc.rules); got != tc.want {
				t.Fatalf("Evaluate(%q, %q) = %v, want %v", tc.app, tc.title, got, tc.want)
			}
		})
	}
}

func TestPauser(t *testing.T) {
	var p Pauser
	t0 := time.UnixMilli(1_000_000)

	if p.IsPaused(t0) || p.PausedUntil(t0) != nil {
		t.Fatal("expected unpaused initially")
	}

	// Timed pause 30m
	p.Pause(30, t0)
	if !p.IsPaused(t0.Add(10 * time.Minute)) {
		t.Fatal("expected paused at +10m")
	}
	until := p.PausedUntil(t0)
	if until == nil || *until != t0.UnixMilli()+30*60_000 {
		t.Fatalf("unexpected pausedUntil: %v", until)
	}
	// Expires at +30m
	if p.IsPaused(t0.Add(30 * time.Minute)) {
		t.Fatal("expected auto-resume at +30m")
	}
	if p.PausedUntil(t0.Add(30*time.Minute)) != nil {
		t.Fatal("expected nil after expiry")
	}

	// Manual pause (0 => -1)
	p.Pause(0, t0)
	until = p.PausedUntil(t0.Add(24 * time.Hour))
	if until == nil || *until != -1 {
		t.Fatalf("expected -1 for indefinite pause, got %v", until)
	}
	p.Resume()
	if p.IsPaused(t0) {
		t.Fatal("expected resumed")
	}
}
