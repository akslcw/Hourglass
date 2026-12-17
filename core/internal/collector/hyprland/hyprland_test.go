package hyprland

import "testing"

func TestStateHandleLine(t *testing.T) {
	var st State

	// Seed from j/activewindow (includes 0x prefix)
	addr, cls, title, ok := ParseInitialJSON([]byte(`{"address":"0x55a1b2c3","class":"firefox","title":"GitHub — Mozilla Firefox"}`))
	if !ok || addr != "55a1b2c3" || cls != "firefox" {
		t.Fatalf("ParseInitialJSON failed: %q %q %q %v", addr, cls, title, ok)
	}
	st.Seed(addr, cls, title)

	// windowtitlev2 for a DIFFERENT window must be ignored
	if _, _, emit := st.HandleLine("windowtitlev2>>deadbeef,Background Tab"); emit {
		t.Fatal("expected non-active windowtitlev2 to be ignored")
	}

	// windowtitlev2 for the ACTIVE window (with comma in title) must emit
	app, ttl, emit := st.HandleLine("windowtitlev2>>55a1b2c3,News, Weather — Mozilla Firefox")
	if !emit || app != "firefox" || ttl != "News, Weather — Mozilla Firefox" {
		t.Fatalf("unexpected windowtitlev2 result: %q %q %v", app, ttl, emit)
	}

	// activewindow switches focus (with comma in title)
	app, ttl, emit = st.HandleLine("activewindow>>code,a,b.go — WorkLens — Visual Studio Code")
	if !emit || app != "code" || ttl != "a,b.go — WorkLens — Visual Studio Code" {
		t.Fatalf("unexpected activewindow result: %q %q %v", app, ttl, emit)
	}

	// activewindowv2 updates active addr without emitting
	if _, _, emit := st.HandleLine("activewindowv2>>998877"); emit {
		t.Fatal("activewindowv2 with non-empty addr should not emit")
	}

	// Now windowtitlev2 for 998877 emits for code
	app, ttl, emit = st.HandleLine("windowtitlev2>>998877,store.go — WorkLens — Visual Studio Code")
	if !emit || app != "code" || ttl != "store.go — WorkLens — Visual Studio Code" {
		t.Fatalf("unexpected windowtitlev2 after switch: %q %q %v", app, ttl, emit)
	}

	// Empty class on activewindow => no window
	app, ttl, emit = st.HandleLine("activewindow>>,")
	if !emit || app != "" || ttl != "" {
		t.Fatalf("expected empty window emit, got %q %q %v", app, ttl, emit)
	}
}
