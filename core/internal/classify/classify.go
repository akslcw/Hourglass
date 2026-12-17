// Package classify maps (app, title) to category, Chinese human label, project, and site.
package classify

import (
	"path/filepath"
	"strings"
	"unicode"

	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/privacy"
)

// Result is the classification output for an observation.
type Result struct {
	Category string
	Label    string
	Project  string
	Site     string
}

var builtinCategoryRules = []model.Rule{
	{ID: "builtin-cat-1", RuleType: model.RuleCategory, MatchField: model.MatchApp, Pattern: "code", Category: model.CatWork, Label: "开发"},
	{ID: "builtin-cat-2", RuleType: model.RuleCategory, MatchField: model.MatchApp, Pattern: "zed", Category: model.CatWork, Label: "开发"},
	{ID: "builtin-cat-3", RuleType: model.RuleCategory, MatchField: model.MatchApp, Pattern: "jetbrains", Category: model.CatWork, Label: "开发"},
	{ID: "builtin-cat-4", RuleType: model.RuleCategory, MatchField: model.MatchApp, Pattern: "ghostty", Category: model.CatWork, Label: "终端"},
	{ID: "builtin-cat-5", RuleType: model.RuleCategory, MatchField: model.MatchApp, Pattern: "alacritty", Category: model.CatWork, Label: "终端"},
	{ID: "builtin-cat-6", RuleType: model.RuleCategory, MatchField: model.MatchApp, Pattern: "kitty", Category: model.CatWork, Label: "终端"},
	{ID: "builtin-cat-7", RuleType: model.RuleCategory, MatchField: model.MatchApp, Pattern: "foot", Category: model.CatWork, Label: "终端"},
	{ID: "builtin-cat-8", RuleType: model.RuleCategory, MatchField: model.MatchApp, Pattern: "wezterm", Category: model.CatWork, Label: "终端"},
	{ID: "builtin-cat-9", RuleType: model.RuleCategory, MatchField: model.MatchTitle, Pattern: "抖音", Category: model.CatLeisure, Label: "抖音"},
	{ID: "builtin-cat-10", RuleType: model.RuleCategory, MatchField: model.MatchTitle, Pattern: "bilibili", Category: model.CatLeisure, Label: "哔哩哔哩"},
	{ID: "builtin-cat-11", RuleType: model.RuleCategory, MatchField: model.MatchTitle, Pattern: "youtube", Category: model.CatLeisure, Label: "YouTube"},
	{ID: "builtin-cat-12", RuleType: model.RuleCategory, MatchField: model.MatchTitle, Pattern: "netflix", Category: model.CatLeisure, Label: "Netflix"},
	{ID: "builtin-cat-13", RuleType: model.RuleCategory, MatchField: model.MatchTitle, Pattern: "github", Category: model.CatWork, Label: "GitHub"},
	{ID: "builtin-cat-14", RuleType: model.RuleCategory, MatchField: model.MatchTitle, Pattern: "stackoverflow", Category: model.CatStudy, Label: "Stack Overflow"},
	{ID: "builtin-cat-15", RuleType: model.RuleCategory, MatchField: model.MatchTitle, Pattern: "arxiv", Category: model.CatStudy, Label: "arXiv"},
	{ID: "builtin-cat-16", RuleType: model.RuleCategory, MatchField: model.MatchTitle, Pattern: "知乎", Category: model.CatStudy, Label: "知乎"},
	{ID: "builtin-cat-17", RuleType: model.RuleCategory, MatchField: model.MatchTitle, Pattern: "微博", Category: model.CatSocial, Label: "微博"},
	{ID: "builtin-cat-18", RuleType: model.RuleCategory, MatchField: model.MatchTitle, Pattern: "小红书", Category: model.CatSocial, Label: "小红书"},
	{ID: "builtin-cat-19", RuleType: model.RuleCategory, MatchField: model.MatchApp, Pattern: "steam", Category: model.CatLeisure, Label: "Steam"},
	{ID: "builtin-cat-20", RuleType: model.RuleCategory, MatchField: model.MatchApp, Pattern: "wechat", Category: model.CatSocial, Label: "微信"},
}

// BuiltinRules returns a copy of the read-only builtin category rules.
func BuiltinRules() []model.Rule {
	out := make([]model.Rule, len(builtinCategoryRules))
	copy(out, builtinCategoryRules)
	return out
}

// Classify categorises (app, title), applying user category rules before builtins.
// Callers should evaluate privacy rules before invoking Classify.
func Classify(app, title string, userRules []model.Rule) Result {
	appL := strings.ToLower(strings.TrimSpace(app))
	titleT := strings.TrimSpace(title)

	// Builtin analysis first so we always know project/site and default label.
	res := classifyBuiltin(appL, titleT)

	// User category rules beat builtin classification.
	for _, r := range userRules {
		if r.RuleType != model.RuleCategory {
			continue
		}
		if privacy.MatchRule(r, appL, titleT) {
			if model.ValidCategory(r.Category) {
				res.Category = r.Category
			} else if res.Category == "" {
				res.Category = model.CatOther
			}
			if strings.TrimSpace(r.Label) != "" {
				res.Label = strings.TrimSpace(r.Label)
			} else if res.Label == "" {
				res.Label = model.CategoryName(res.Category)
			}
			return res
		}
	}
	return res
}

func classifyBuiltin(appL, title string) Result {
	// 1. Editors
	if edName, kind := matchEditor(appL); kind != "" {
		proj := extractEditorProject(kind, title)
		label := edName + " · 开发"
		if proj != "" {
			label = proj + " · 开发"
		}
		return Result{Category: model.CatWork, Label: label, Project: proj}
	}

	// 2. Terminals
	if isTerminal(appL) {
		proj, isVim := extractTerminalProject(title)
		label := "终端"
		if proj != "" {
			if isVim {
				label = proj + " · 开发"
			} else {
				label = proj + " · 终端"
			}
		} else if isVim {
			label = "Neovim · 开发"
		}
		return Result{Category: model.CatWork, Label: label, Project: proj}
	}

	// 3. Browsers
	if browserName := matchBrowser(appL); browserName != "" {
		stripped := stripBrowserSuffix(title)
		if site, cat, ok := matchBrowserSite(stripped); ok {
			return Result{Category: cat, Label: site, Site: site}
		}
		site := extractFallbackSite(stripped)
		label := browserName
		if site != "" {
			label = site
		}
		return Result{Category: model.CatOther, Label: label, Site: site}
	}

	// 4. Desktop apps
	if cat, label, ok := matchDesktopApp(appL); ok {
		return Result{Category: cat, Label: label}
	}

	// 5. Fallback
	label := prettyAppName(appL)
	if label == "" {
		label = "未知应用"
	}
	return Result{Category: model.CatOther, Label: label}
}

func matchEditor(appL string) (displayName, kind string) {
	switch {
	case appL == "code" || appL == "code-oss" || appL == "vscodium" || appL == "codium" ||
		strings.Contains(appL, "visual-studio-code") || strings.HasPrefix(appL, "code-"):
		return "VS Code", "vscode"
	case appL == "cursor" || strings.Contains(appL, "cursor"):
		return "Cursor", "vscode"
	case appL == "windsurf":
		return "Windsurf", "vscode"
	case appL == "antigravity":
		return "Antigravity", "vscode"
	case appL == "zed" || appL == "dev.zed.zed" || strings.HasSuffix(appL, ".zed"):
		return "Zed", "zed"
	case strings.HasPrefix(appL, "jetbrains-") || appL == "idea" || appL == "goland" ||
		appL == "pycharm" || appL == "webstorm" || appL == "clion" ||
		appL == "rustrover" || appL == "rider" || appL == "datagrip" ||
		appL == "phpstorm" || appL == "android-studio":
		return "JetBrains", "jetbrains"
	case appL == "neovide" || appL == "nvim" || appL == "gvim":
		return "Neovim", "vim"
	}
	return "", ""
}

func extractEditorProject(kind, title string) string {
	if title == "" {
		return ""
	}
	switch kind {
	case "vscode":
		// Typical: "file.go — WorkLens — Visual Studio Code"
		// Also: "● file.go — WorkLens [SSH: box] — Visual Studio Code"
		parts := splitTitleSegments(title)
		if len(parts) >= 3 {
			cand := cleanProjectToken(parts[len(parts)-2])
			if cand != "" {
				return cand
			}
		}
		if len(parts) == 2 {
			// "WorkLens — Visual Studio Code"
			if isEditorSuffix(parts[1]) {
				return cleanProjectToken(parts[0])
			}
		}
	case "zed":
		// Typical on Linux: "WorkLens — main.go" or "main.go — WorkLens — Zed"
		parts := splitTitleSegments(title)
		if len(parts) >= 3 && strings.Contains(strings.ToLower(parts[len(parts)-1]), "zed") {
			return cleanProjectToken(parts[len(parts)-2])
		}
		if len(parts) >= 2 {
			return cleanProjectToken(parts[0])
		}
	case "jetbrains":
		// Typical: "WorkLens – main.go" or "WorkLens - main.go"
		parts := splitTitleSegments(title)
		if len(parts) >= 2 {
			return cleanProjectToken(parts[0])
		}
	case "vim":
		proj, _ := extractTerminalProject(title)
		return proj
	}
	return ""
}

func isEditorSuffix(s string) bool {
	l := strings.ToLower(s)
	return strings.Contains(l, "visual studio code") ||
		strings.Contains(l, "code - oss") ||
		strings.Contains(l, "vscodium") ||
		strings.Contains(l, "cursor") ||
		strings.Contains(l, "windsurf") ||
		strings.Contains(l, "antigravity")
}

func splitTitleSegments(title string) []string {
	for _, sep := range []string{" — ", " – ", " - "} {
		if strings.Contains(title, sep) {
			raw := strings.Split(title, sep)
			out := make([]string, 0, len(raw))
			for _, p := range raw {
				p = strings.TrimSpace(p)
				if p != "" {
					out = append(out, p)
				}
			}
			if len(out) > 1 {
				return out
			}
		}
	}
	return []string{strings.TrimSpace(title)}
}

func cleanProjectToken(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimLeft(s, "●•* ")
	if idx := strings.Index(s, " ["); idx > 0 {
		s = strings.TrimSpace(s[:idx])
	}
	// Strip parenthesized workspace suffix if needed
	if s == "" || s == "~" || s == "/" {
		return ""
	}
	return s
}

func isTerminal(appL string) bool {
	switch appL {
	case "ghostty", "com.mitchellh.ghostty",
		"alacritty",
		"kitty",
		"foot", "footclient",
		"wezterm", "org.wezfurlong.wezterm",
		"konsole", "gnome-terminal", "org.gnome.console", "kgx",
		"xterm", "urxvt", "st", "tilix", "rio", "warp", "dev.warp.warp":
		return true
	}
	return strings.Contains(appL, "ghostty") ||
		strings.Contains(appL, "alacritty") ||
		strings.Contains(appL, "wezterm")
}

var genericDirs = map[string]bool{
	"": true, ".": true, "/": true, "~": true,
	"home": true, "users": true, "projects": true, "project": true,
	"src": true, "code": true, "repos": true, "repo": true,
	"work": true, "workspace": true, "dev": true, "git": true,
	"core": true, "web": true, "cmd": true, "app": true, "pkg": true, "internal": true,
}

func extractTerminalProject(title string) (project string, isVim bool) {
	if title == "" {
		return "", false
	}
	low := strings.ToLower(title)
	isVim = strings.Contains(low, "nvim") || strings.Contains(low, "neovim") ||
		strings.HasPrefix(low, "vim ") || strings.Contains(low, " - vim") ||
		strings.HasPrefix(low, "hx ")

	// Pattern: "main.go (~/Projects/WorkLens) - NVIM" or "nvim (WorkLens)"
	if open := strings.IndexByte(title, '('); open >= 0 {
		if close := strings.IndexByte(title[open+1:], ')'); close > 0 {
			inside := strings.TrimSpace(title[open+1 : open+1+close])
			if p := projectFromPath(inside); p != "" {
				return p, isVim
			}
			if !strings.ContainsAny(inside, " /\\") && inside != "" {
				return inside, isVim
			}
		}
	}

	// Scan whitespace-separated tokens (and after ':' in user@host:~/path) for path-like strings
	fields := strings.Fields(title)
	for i := len(fields) - 1; i >= 0; i-- {
		tok := strings.Trim(fields[i], "()[]\"',")
		if idx := strings.IndexByte(tok, ':'); idx >= 0 && idx+1 < len(tok) {
			after := tok[idx+1:]
			if strings.HasPrefix(after, "~") || strings.HasPrefix(after, "/") {
				tok = after
			}
		}
		if strings.HasPrefix(tok, "~/") || strings.HasPrefix(tok, "/") {
			if p := projectFromPath(tok); p != "" {
				return p, isVim
			}
		}
	}
	return "", isVim
}

func projectFromPath(p string) string {
	p = strings.TrimSpace(p)
	p = strings.TrimRight(p, "/")
	if p == "" || p == "~" || p == "/" {
		return ""
	}
	// If it looks like a file (has extension), step up to its directory.
	base := filepath.Base(p)
	if strings.Contains(base, ".") && !strings.HasPrefix(base, ".") {
		p = filepath.Dir(p)
	}
	parts := strings.Split(strings.TrimPrefix(p, "~/"), "/")
	// Walk from leaf backwards skipping generic subdirs like core/web/src to find project root.
	for i := len(parts) - 1; i >= 0; i-- {
		seg := strings.TrimSpace(parts[i])
		if seg == "" || seg == "~" {
			continue
		}
		if genericDirs[strings.ToLower(seg)] {
			// If we hit a top-level container like Projects/work/home, stop.
			switch strings.ToLower(seg) {
			case "projects", "project", "repos", "repo", "workspace", "code", "home", "users":
				return ""
			}
			continue
		}
		// Avoid returning Linux username right under /home/<user>
		if i > 0 && (strings.EqualFold(parts[i-1], "home") || strings.EqualFold(parts[i-1], "users")) {
			return ""
		}
		return seg
	}
	return ""
}

func matchBrowser(appL string) string {
	switch {
	case appL == "firefox" || strings.HasPrefix(appL, "firefox") || appL == "org.mozilla.firefox":
		return "Firefox"
	case appL == "librewolf":
		return "LibreWolf"
	case appL == "zen" || strings.HasPrefix(appL, "zen-browser") || appL == "app.zen_browser.zen":
		return "Zen"
	case appL == "chromium" || strings.HasPrefix(appL, "chromium"):
		return "Chromium"
	case appL == "google-chrome" || appL == "chrome" || strings.HasPrefix(appL, "google-chrome"):
		return "Chrome"
	case appL == "brave-browser" || appL == "brave":
		return "Brave"
	case strings.HasPrefix(appL, "microsoft-edge") || appL == "msedge":
		return "Edge"
	case strings.HasPrefix(appL, "vivaldi"):
		return "Vivaldi"
	case appL == "opera" || appL == "safari" || appL == "arc" || appL == "floorp" || appL == "waterfox" || appL == "epiphany":
		return prettyAppName(appL)
	}
	return ""
}

var browserSuffixes = []string{
	" — Mozilla Firefox",
	" - Mozilla Firefox",
	" — Firefox Developer Edition",
	" — Zen Browser",
	" - Google Chrome",
	" - Chromium",
	" - Brave",
	" - Microsoft Edge",
	" — LibreWolf",
	" - Vivaldi",
	" - Opera",
}

func stripBrowserSuffix(title string) string {
	for _, suf := range browserSuffixes {
		if strings.HasSuffix(title, suf) {
			return strings.TrimSpace(strings.TrimSuffix(title, suf))
		}
	}
	return strings.TrimSpace(title)
}

type sitePattern struct {
	substrs  []string
	site     string
	category string
}

var knownSites = []sitePattern{
	{[]string{"抖音", "douyin", "tiktok"}, "抖音", model.CatLeisure},
	{[]string{"bilibili", "哔哩哔哩", "b站"}, "哔哩哔哩", model.CatLeisure},
	{[]string{"youtube"}, "YouTube", model.CatLeisure},
	{[]string{"netflix"}, "Netflix", model.CatLeisure},
	{[]string{"twitch"}, "Twitch", model.CatLeisure},
	{[]string{"spotify"}, "Spotify", model.CatLeisure},
	{[]string{"网易云音乐"}, "网易云音乐", model.CatLeisure},
	{[]string{"qq音乐"}, "QQ音乐", model.CatLeisure},
	{[]string{"steam"}, "Steam", model.CatLeisure},

	{[]string{"github"}, "GitHub", model.CatWork},
	{[]string{"gitlab"}, "GitLab", model.CatWork},
	{[]string{"linear"}, "Linear", model.CatWork},
	{[]string{"jira"}, "Jira", model.CatWork},
	{[]string{"figma"}, "Figma", model.CatWork},
	{[]string{"notion"}, "Notion", model.CatWork},
	{[]string{"飞书", "feishu", "lark"}, "飞书", model.CatWork},
	{[]string{"语雀", "yuque"}, "语雀", model.CatWork},
	{[]string{"gmail", "outlook", "proton mail", "邮箱"}, "邮件", model.CatWork},
	{[]string{"google docs", "google sheets", "google slides"}, "Google Docs", model.CatWork},

	{[]string{"stackoverflow", "stack overflow"}, "Stack Overflow", model.CatStudy},
	{[]string{"mdn", "mozilla developer"}, "MDN", model.CatStudy},
	{[]string{"arxiv"}, "arXiv", model.CatStudy},
	{[]string{"知乎", "zhihu"}, "知乎", model.CatStudy},
	{[]string{"wikipedia", "维基百科"}, "Wikipedia", model.CatStudy},
	{[]string{"leetcode", "力扣"}, "LeetCode", model.CatStudy},
	{[]string{"coursera"}, "Coursera", model.CatStudy},
	{[]string{"pkg.go.dev", "go.dev", "the go programming language", "docs.", "documentation", "官方文档", "api docs"}, "文档", model.CatStudy},

	{[]string{"weibo", "微博"}, "微博", model.CatSocial},
	{[]string{"小红书", "xiaohongshu"}, "小红书", model.CatSocial},
	{[]string{"twitter", " / x", "x.com"}, "X", model.CatSocial},
	{[]string{"reddit"}, "Reddit", model.CatSocial},
	{[]string{"v2ex"}, "V2EX", model.CatSocial},
}

func matchBrowserSite(stripped string) (site, category string, ok bool) {
	low := strings.ToLower(stripped)
	if low == "" {
		return "", "", false
	}
	for _, sp := range knownSites {
		for _, sub := range sp.substrs {
			if strings.Contains(low, sub) {
				return sp.site, sp.category, true
			}
		}
	}
	return "", "", false
}

func extractFallbackSite(stripped string) string {
	if stripped == "" {
		return ""
	}
	for _, sep := range []string{" - ", " | ", " — ", " · "} {
		if idx := strings.LastIndex(stripped, sep); idx >= 0 {
			tail := strings.TrimSpace(stripped[idx+len(sep):])
			if tail != "" && len([]rune(tail)) <= 24 {
				return tail
			}
		}
	}
	return ""
}

func matchDesktopApp(appL string) (category, label string, ok bool) {
	switch {
	case appL == "steam" || strings.HasPrefix(appL, "steam_app_") || appL == "lutris" || appL == "heroic":
		return model.CatLeisure, "Steam", true
	case appL == "spotify":
		return model.CatLeisure, "Spotify", true
	case strings.Contains(appL, "netease-cloud-music") || appL == "yesplaymusic":
		return model.CatLeisure, "网易云音乐", true
	case appL == "mpv" || appL == "vlc" || appL == "celluloid":
		return model.CatLeisure, strings.ToUpper(appL), true

	case strings.Contains(appL, "wechat") || strings.Contains(appL, "weixin"):
		return model.CatSocial, "微信", true
	case appL == "qq" || appL == "linuxqq" || strings.Contains(appL, "tencent.qq"):
		return model.CatSocial, "QQ", true
	case strings.Contains(appL, "telegram"):
		return model.CatSocial, "Telegram", true
	case strings.Contains(appL, "discord") || appL == "vesktop":
		return model.CatSocial, "Discord", true
	case strings.Contains(appL, "signal"):
		return model.CatSocial, "Signal", true

	case appL == "slack":
		return model.CatWork, "Slack", true
	case strings.Contains(appL, "feishu") || strings.Contains(appL, "lark"):
		return model.CatWork, "飞书", true
	case appL == "thunderbird":
		return model.CatWork, "Thunderbird", true
	case strings.HasPrefix(appL, "libreoffice") || appL == "soffice" || strings.HasPrefix(appL, "wps"):
		return model.CatWork, "办公文档", true
	case appL == "figma-linux" || appL == "blender" || appL == "gimp" || appL == "inkscape" || appL == "postman" || appL == "dbeaver":
		return model.CatWork, prettyAppName(appL), true

	case appL == "obsidian" || appL == "logseq" || appL == "anki" || appL == "zotero" ||
		appL == "calibre" || appL == "okular" || appL == "evince" || appL == "zathura" || appL == "foliate":
		return model.CatStudy, prettyAppName(appL), true

	case appL == "nautilus" || appL == "org.gnome.nautilus" || appL == "dolphin" || appL == "thunar" ||
		appL == "pcmanfm" || appL == "nemo" || appL == "pavucontrol" || appL == "blueman-manager" ||
		appL == "gnome-control-center" || appL == "systemsettings":
		return model.CatTools, prettyAppName(appL), true
	}
	return "", "", false
}

func prettyAppName(appL string) string {
	if appL == "" {
		return ""
	}
	// If reverse-DNS (e.g. org.gnome.nautilus), take the last segment.
	if strings.Contains(appL, ".") {
		parts := strings.Split(appL, ".")
		if last := parts[len(parts)-1]; last != "" {
			appL = last
		}
	}
	r := []rune(appL)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}
