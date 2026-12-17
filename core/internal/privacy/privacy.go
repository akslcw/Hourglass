// Package privacy evaluates privacy rules and manages pause state.
package privacy

import (
	"strings"
	"sync"
	"time"

	"github.com/akslcw/hourglass/internal/model"
)

// Action is the privacy verdict for an observed window.
type Action int

const (
	ActionAllow   Action = iota // store app + title normally
	ActionAppOnly               // store app only, clear title
	ActionSkip                  // do not store span at all
)

var builtinPrivacyRules = []model.Rule{
	{ID: "builtin-priv-1", RuleType: model.RulePrivacySkip, MatchField: model.MatchTitle, Pattern: "private browsing"},
	{ID: "builtin-priv-2", RuleType: model.RulePrivacySkip, MatchField: model.MatchTitle, Pattern: "隐私浏览"},
	{ID: "builtin-priv-3", RuleType: model.RulePrivacySkip, MatchField: model.MatchTitle, Pattern: "inprivate"},
	{ID: "builtin-priv-4", RuleType: model.RulePrivacySkip, MatchField: model.MatchTitle, Pattern: "无痕"},
	{ID: "builtin-priv-5", RuleType: model.RulePrivacySkip, MatchField: model.MatchApp, Pattern: "keepassxc"},
	{ID: "builtin-priv-6", RuleType: model.RulePrivacySkip, MatchField: model.MatchApp, Pattern: "bitwarden"},
	{ID: "builtin-priv-7", RuleType: model.RulePrivacySkip, MatchField: model.MatchApp, Pattern: "1password"},
	{ID: "builtin-priv-8", RuleType: model.RulePrivacyAppOnly, MatchField: model.MatchApp, Pattern: "wechat"},
	{ID: "builtin-priv-9", RuleType: model.RulePrivacyAppOnly, MatchField: model.MatchApp, Pattern: "weixin"},
	{ID: "builtin-priv-10", RuleType: model.RulePrivacyAppOnly, MatchField: model.MatchApp, Pattern: "qq"},
	{ID: "builtin-priv-11", RuleType: model.RulePrivacyAppOnly, MatchField: model.MatchApp, Pattern: "telegram"},
	{ID: "builtin-priv-12", RuleType: model.RulePrivacyAppOnly, MatchField: model.MatchApp, Pattern: "signal"},
	{ID: "builtin-priv-13", RuleType: model.RulePrivacyAppOnly, MatchField: model.MatchApp, Pattern: "discord"},
}

// BuiltinRules returns a copy of the read-only builtin privacy rules.
func BuiltinRules() []model.Rule {
	out := make([]model.Rule, len(builtinPrivacyRules))
	copy(out, builtinPrivacyRules)
	return out
}

// MatchRule checks whether rule r matches (app, title) via case-insensitive substring.
func MatchRule(r model.Rule, app, title string) bool {
	pat := strings.ToLower(strings.TrimSpace(r.Pattern))
	if pat == "" {
		return false
	}
	appL := strings.ToLower(app)
	titleL := strings.ToLower(title)
	switch r.MatchField {
	case model.MatchApp:
		return strings.Contains(appL, pat)
	case model.MatchTitle:
		return strings.Contains(titleL, pat)
	default: // MatchAny
		return strings.Contains(appL, pat) || strings.Contains(titleL, pat)
	}
}

// Evaluate checks user privacy rules first, then builtin privacy rules.
// Within each tier, privacy_skip takes precedence over privacy_app_only.
func Evaluate(app, title string, userRules []model.Rule) Action {
	if act := evalTier(app, title, userRules); act != ActionAllow {
		return act
	}
	return evalTier(app, title, builtinPrivacyRules)
}

func evalTier(app, title string, rules []model.Rule) Action {
	act := ActionAllow
	for _, r := range rules {
		switch r.RuleType {
		case model.RulePrivacySkip:
			if MatchRule(r, app, title) {
				return ActionSkip
			}
		case model.RulePrivacyAppOnly:
			if act == ActionAllow && MatchRule(r, app, title) {
				act = ActionAppOnly
			}
		}
	}
	return act
}

// Pauser manages the thread-safe pause state.
// pausedUntil: nil = not paused, -1 = paused until manual resume, >0 = epoch ms.
type Pauser struct {
	mu          sync.Mutex
	pausedUntil *int64
}

// Pause pauses tracking for minutes (>0) or until manual resume (minutes <= 0).
func (p *Pauser) Pause(minutes int, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var until int64
	if minutes <= 0 {
		until = -1
	} else {
		until = now.UnixMilli() + int64(minutes)*60_000
	}
	p.pausedUntil = &until
}

// Resume clears any active pause.
func (p *Pauser) Resume() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.pausedUntil = nil
}

// PausedUntil returns the current pause deadline (nil, -1, or epoch ms),
// clearing expired timed pauses automatically.
func (p *Pauser) PausedUntil(now time.Time) *int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.pausedUntil == nil {
		return nil
	}
	v := *p.pausedUntil
	if v > 0 && now.UnixMilli() >= v {
		p.pausedUntil = nil
		return nil
	}
	cp := v
	return &cp
}

// IsPaused reports whether tracking is currently paused at time now.
func (p *Pauser) IsPaused(now time.Time) bool {
	return p.PausedUntil(now) != nil
}
