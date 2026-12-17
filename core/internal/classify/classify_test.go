package classify

import (
	"testing"

	"github.com/akslcw/hourglass/internal/model"
)

func TestClassify(t *testing.T) {
	userRules := []model.Rule{
		{ID: "u1", RuleType: model.RuleCategory, MatchField: model.MatchTitle, Pattern: "6.824", Category: model.CatStudy, Label: "MIT 6.824"},
		{ID: "u2", RuleType: model.RuleCategory, MatchField: model.MatchApp, Pattern: "steam", Category: model.CatWork, Label: "游戏测试"},
	}

	tests := []struct {
		name     string
		app      string
		title    string
		rules    []model.Rule
		wantCat  string
		wantLbl  string
		wantProj string
		wantSite string
	}{
		{
			name:     "vscode project extraction",
			app:      "code",
			title:    "main.go — WorkLens — Visual Studio Code",
			wantCat:  model.CatWork,
			wantLbl:  "WorkLens · 开发",
			wantProj: "WorkLens",
		},
		{
			name:     "zed project extraction",
			app:      "dev.zed.Zed",
			title:    "Hourglass — tracker.go",
			wantCat:  model.CatWork,
			wantLbl:  "Hourglass · 开发",
			wantProj: "Hourglass",
		},
		{
			name:     "jetbrains project extraction",
			app:      "jetbrains-goland",
			title:    "WorkLens – store.go",
			wantCat:  model.CatWork,
			wantLbl:  "WorkLens · 开发",
			wantProj: "WorkLens",
		},
		{
			name:     "nvim in ghostty terminal",
			app:      "com.mitchellh.ghostty",
			title:    "nvim main.go (~/Projects/WorkLens/core)",
			wantCat:  model.CatWork,
			wantLbl:  "WorkLens · 开发",
			wantProj: "WorkLens",
		},
		{
			name:     "alacritty terminal with path",
			app:      "Alacritty",
			title:    "go test ./... — ~/Projects/WorkLens/core",
			wantCat:  model.CatWork,
			wantLbl:  "WorkLens · 终端",
			wantProj: "WorkLens",
		},
		{
			name:    "kitty terminal plain",
			app:     "kitty",
			title:   "zsh",
			wantCat: model.CatWork,
			wantLbl: "终端",
		},
		{
			name:    "foot terminal",
			app:     "foot",
			title:   "~",
			wantCat: model.CatWork,
			wantLbl: "终端",
		},
		{
			name:    "wezterm terminal",
			app:     "org.wezfurlong.wezterm",
			title:   "bash",
			wantCat: model.CatWork,
			wantLbl: "终端",
		},
		{
			name:     "firefox douyin",
			app:      "firefox",
			title:    "抖音-记录美好生活 — Mozilla Firefox",
			wantCat:  model.CatLeisure,
			wantLbl:  "抖音",
			wantSite: "抖音",
		},
		{
			name:     "firefox bilibili",
			app:      "firefox",
			title:    "动画番剧_哔哩哔哩_bilibili — Mozilla Firefox",
			wantCat:  model.CatLeisure,
			wantLbl:  "哔哩哔哩",
			wantSite: "哔哩哔哩",
		},
		{
			name:     "chrome youtube",
			app:      "google-chrome",
			title:    "Lo-fi Beats - YouTube - Google Chrome",
			wantCat:  model.CatLeisure,
			wantLbl:  "YouTube",
			wantSite: "YouTube",
		},
		{
			name:     "firefox netflix",
			app:      "firefox",
			title:    "Stranger Things - Netflix — Mozilla Firefox",
			wantCat:  model.CatLeisure,
			wantLbl:  "Netflix",
			wantSite: "Netflix",
		},
		{
			name:     "firefox github",
			app:      "firefox",
			title:    "akslcw/WorkLens · GitHub — Mozilla Firefox",
			wantCat:  model.CatWork,
			wantLbl:  "GitHub",
			wantSite: "GitHub",
		},
		{
			name:     "firefox stackoverflow",
			app:      "firefox",
			title:    "Go context cancel - Stack Overflow — Mozilla Firefox",
			wantCat:  model.CatStudy,
			wantLbl:  "Stack Overflow",
			wantSite: "Stack Overflow",
		},
		{
			name:     "firefox mdn",
			app:      "firefox",
			title:    "Fetch API - MDN Web Docs — Mozilla Firefox",
			wantCat:  model.CatStudy,
			wantLbl:  "MDN",
			wantSite: "MDN",
		},
		{
			name:     "firefox arxiv",
			app:      "firefox",
			title:    "[2401.00001] Attention Paper - arXiv — Mozilla Firefox",
			wantCat:  model.CatStudy,
			wantLbl:  "arXiv",
			wantSite: "arXiv",
		},
		{
			name:     "firefox zhihu",
			app:      "firefox",
			title:    "如何评价 Go 1.27 - 知乎 — Mozilla Firefox",
			wantCat:  model.CatStudy,
			wantLbl:  "知乎",
			wantSite: "知乎",
		},
		{
			name:     "firefox weibo",
			app:      "firefox",
			title:    "微博热搜 — Mozilla Firefox",
			wantCat:  model.CatSocial,
			wantLbl:  "微博",
			wantSite: "微博",
		},
		{
			name:     "firefox xiaohongshu",
			app:      "firefox",
			title:    "小红书 - 你的生活指南 — Mozilla Firefox",
			wantCat:  model.CatSocial,
			wantLbl:  "小红书",
			wantSite: "小红书",
		},
		{
			name:     "firefox twitter/x",
			app:      "firefox",
			title:    "Home / X — Mozilla Firefox",
			wantCat:  model.CatSocial,
			wantLbl:  "X",
			wantSite: "X",
		},
		{
			name:    "steam leisure",
			app:     "steam",
			title:   "Steam",
			wantCat: model.CatLeisure,
			wantLbl: "Steam",
		},
		{
			name:    "wechat empty title (app_only)",
			app:     "wechat",
			title:   "",
			wantCat: model.CatSocial,
			wantLbl: "微信",
		},
		{
			name:     "user rule beats builtin (bilibili -> study)",
			app:      "firefox",
			title:    "MIT 6.824 Lecture 3_哔哩哔哩_bilibili — Mozilla Firefox",
			rules:    userRules,
			wantCat:  model.CatStudy,
			wantLbl:  "MIT 6.824",
			wantSite: "哔哩哔哩",
		},
		{
			name:    "user rule beats builtin app (steam -> work)",
			app:     "steam",
			title:   "Steam",
			rules:   userRules,
			wantCat: model.CatWork,
			wantLbl: "游戏测试",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Classify(tc.app, tc.title, tc.rules)
			if got.Category != tc.wantCat {
				t.Errorf("Category = %q, want %q (full: %+v)", got.Category, tc.wantCat, got)
			}
			if tc.wantLbl != "" && got.Label != tc.wantLbl {
				t.Errorf("Label = %q, want %q (full: %+v)", got.Label, tc.wantLbl, got)
			}
			if tc.wantProj != "" && got.Project != tc.wantProj {
				t.Errorf("Project = %q, want %q", got.Project, tc.wantProj)
			}
			if tc.wantSite != "" && got.Site != tc.wantSite {
				t.Errorf("Site = %q, want %q", got.Site, tc.wantSite)
			}
		})
	}
}
