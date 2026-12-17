// Package hyprland collects active window events from Hyprland's IPC sockets.
package hyprland

import (
	"encoding/json"
	"strings"
)

// State tracks the active window across Hyprland socket2 events so
// windowtitlev2 events are only emitted for the currently focused window.
type State struct {
	ActiveAddr  string
	ActiveClass string
	ActiveTitle string
}

// NormalizeAddr strips any leading "0x" and lowercases the Hyprland address.
func NormalizeAddr(addr string) string {
	addr = strings.ToLower(strings.TrimSpace(addr))
	return strings.TrimPrefix(addr, "0x")
}

// ParseInitialJSON parses the response from Hyprland's `j/activewindow` query.
func ParseInitialJSON(data []byte) (addr, class, title string, ok bool) {
	var payload struct {
		Address string `json:"address"`
		Class   string `json:"class"`
		Title   string `json:"title"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return "", "", "", false
	}
	return NormalizeAddr(payload.Address), payload.Class, payload.Title, true
}

// Seed sets the initial window state from `j/activewindow`.
func (s *State) Seed(addr, class, title string) {
	s.ActiveAddr = NormalizeAddr(addr)
	s.ActiveClass = class
	s.ActiveTitle = title
}

// HandleLine processes one line from `.socket2.sock` (`EVENT>>DATA`).
// Returns (app, title, true) when a focused-window update should be emitted.
// Empty app with emit=true represents no active window.
func (s *State) HandleLine(line string) (app, title string, emit bool) {
	line = strings.TrimRight(line, "\r\n")
	ev, data, ok := strings.Cut(line, ">>")
	if !ok {
		return "", "", false
	}
	switch ev {
	case "activewindow":
		class, titleStr, _ := strings.Cut(data, ",")
		s.ActiveClass = class
		s.ActiveTitle = titleStr
		if class == "" {
			s.ActiveAddr = ""
		}
		return class, titleStr, true

	case "activewindowv2":
		addr := NormalizeAddr(data)
		s.ActiveAddr = addr
		if addr == "" {
			hadWindow := s.ActiveClass != ""
			s.ActiveClass = ""
			s.ActiveTitle = ""
			if hadWindow {
				return "", "", true
			}
		}
		return "", "", false

	case "windowtitlev2":
		addrRaw, titleStr, hasComma := strings.Cut(data, ",")
		if !hasComma {
			return "", "", false
		}
		addr := NormalizeAddr(addrRaw)
		if addr == "" || addr != s.ActiveAddr || s.ActiveClass == "" {
			return "", "", false
		}
		s.ActiveTitle = titleStr
		return s.ActiveClass, titleStr, true
	}
	return "", "", false
}
