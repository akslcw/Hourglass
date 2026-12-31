//go:build windows

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2/pkg/edge"
)

const (
	wsOverlappedWindow = 0x00CF0000
	wsPopup            = 0x80000000
	wsChild            = 0x40000000
	wsVisible          = 0x10000000
	wsClipChildren     = 0x02000000

	wsExToolWindow = 0x00000080
	wsExTopmost    = 0x00000008
	wsExAppWindow  = 0x00040000

	gwlStyle   = ^uintptr(15) // -16
	gwlExStyle = ^uintptr(19) // -20

	swHide = 0
	swShow = 5

	swpNoZOrder     = 0x0004
	swpFrameChanged = 0x0020
	swpShowWindow   = 0x0040
	hwndTopmost     = ^uintptr(0) // -1
	hwndNoTopmost   = ^uintptr(1) // -2

	wmActivate      = 0x0006
	wmSize          = 0x0005
	wmPaint         = 0x000F
	wmClose         = 0x0010
	wmEraseBkgnd     = 0x0014
	wmCtlColorStatic = 0x0138
	wmNcHitTest      = 0x0084
	wmLButtonUp     = 0x0202
	wmMouseMove     = 0x0200
	wmMouseLeave    = 0x02A3
	wmDPIChanged    = 0x02E0
	wmGetMinMaxInfo = 0x0024

	waInactive = 0

	htClient  = 1
	htCaption = 2

	spiGetWorkArea = 0x0030

	dwmwaUseImmersiveDarkMode = 20
	dwmwaWindowCornerPref     = 33
	dwmwaBorderColor          = 34
	dwmwcpRound               = 2

	dtLeft       = 0x00000000
	dtCenter     = 0x00000001
	dtVCenter    = 0x00000004
	dtSingleLine = 0x00000020
	transparentB = 1
)

var (
	modGdi32    = syscall.NewLazyDLL("gdi32.dll")
	modDwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	modOle32    = syscall.NewLazyDLL("ole32.dll")

	procSystemParametersInfoW = modUser32.NewProc("SystemParametersInfoW")
	procShowWindow            = modUser32.NewProc("ShowWindow")
	procMoveWindow            = modUser32.NewProc("MoveWindow")
	procSetWindowPos          = modUser32.NewProc("SetWindowPos")
	procGetClientRect         = modUser32.NewProc("GetClientRect")
	procScreenToClient        = modUser32.NewProc("ScreenToClient")
	procInvalidateRect        = modUser32.NewProc("InvalidateRect")
	procBeginPaint            = modUser32.NewProc("BeginPaint")
	procEndPaint              = modUser32.NewProc("EndPaint")
	procFillRect              = modUser32.NewProc("FillRect")
	procDrawTextW             = modUser32.NewProc("DrawTextW")
	procLoadCursorW           = modUser32.NewProc("LoadCursorW")
	procSetWindowLongPtrW     = modUser32.NewProc("SetWindowLongPtrW")
	procGetDpiForWindow       = modUser32.NewProc("GetDpiForWindow")
	procSetProcessDpiCtx      = modUser32.NewProc("SetProcessDpiAwarenessContext")
	procDwmSetWindowAttr      = modDwmapi.NewProc("DwmSetWindowAttribute")
	procCoInitializeEx        = modOle32.NewProc("CoInitializeEx")
	procCreateSolidBrush      = modGdi32.NewProc("CreateSolidBrush")
	procCreateFontW           = modGdi32.NewProc("CreateFontW")
	procSelectObject          = modGdi32.NewProc("SelectObject")
	procSetBkMode             = modGdi32.NewProc("SetBkMode")
	procSetTextColor          = modGdi32.NewProc("SetTextColor")
)

type winRect struct {
	left, top, right, bottom int32
}

type paintStruct struct {
	hdc        uintptr
	fErase     int32
	rcPaint    winRect
	fRestore   int32
	fIncUpdate int32
	rgbRes     [32]byte
}

type minMaxInfo struct {
	reserved     point
	maxSize      point
	maxPosition  point
	minTrackSize point
	maxTrackSize point
}

type popoverHost struct {
	hwnd        uintptr
	webHostHwnd uintptr
	chromium    *edge.Chromium
	url         string

	visible      bool
	pinned       bool
	expanded     bool
	lastHideTime time.Time

	hoverBtn int // 0=none, 1=pin, 2=expand, 3=close

	brushHeader  uintptr
	brushBorder  uintptr
	brushHover   uintptr
	brushPinOn   uintptr
	fontTitle    uintptr
	fontBtn      uintptr
}

var appPopover *popoverHost

func rgbColor(r, g, b byte) uintptr {
	return uintptr(uint32(r) | uint32(g)<<8 | uint32(b)<<16)
}

func (p *popoverHost) dpi() int32 {
	if p.hwnd != 0 && procGetDpiForWindow.Find() == nil {
		d, _, _ := procGetDpiForWindow.Call(p.hwnd)
		if d >= 96 && d <= 480 {
			return int32(d)
		}
	}
	return 96
}

func (p *popoverHost) scale(dip int32) int32 {
	return (dip * p.dpi()) / 96
}

func (p *popoverHost) headerHeight() int32 {
	return p.scale(34)
}

func (p *popoverHost) buttonRects(clientW int32) (rcPin, rcExpand, rcClose winRect) {
	h := p.headerHeight()
	pad := p.scale(4)
	btnH := h - pad*2
	closeW := p.scale(30)
	expandW := p.scale(48)
	pinW := p.scale(48)
	gap := p.scale(4)

	right := clientW - p.scale(6)
	rcClose = winRect{right - closeW, pad, right, pad + btnH}
	right = rcClose.left - gap
	rcExpand = winRect{right - expandW, pad, right, pad + btnH}
	right = rcExpand.left - gap
	rcPin = winRect{right - pinW, pad, right, pad + btnH}
	return
}

func ptInRect(rc winRect, x, y int32) bool {
	return x >= rc.left && x < rc.right && y >= rc.top && y < rc.bottom
}

func (p *popoverHost) applyWin11Style() {
	if p.hwnd == 0 || procDwmSetWindowAttr.Find() != nil {
		return
	}
	dark := int32(1)
	procDwmSetWindowAttr.Call(p.hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
	corner := int32(dwmwcpRound)
	procDwmSetWindowAttr.Call(p.hwnd, dwmwaWindowCornerPref, uintptr(unsafe.Pointer(&corner)), unsafe.Sizeof(corner))
	border := uint32(rgbColor(0x26, 0x2A, 0x33))
	procDwmSetWindowAttr.Call(p.hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&border)), unsafe.Sizeof(border))
}

func (p *popoverHost) popoverBounds() (x, y, w, h int32) {
	w = p.scale(420)
	h = p.scale(680)
	var rc winRect
	r, _, _ := procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&rc)), 0)
	if r != 0 && rc.right > rc.left && rc.bottom > rc.top {
		workW := rc.right - rc.left
		workH := rc.bottom - rc.top
		margin := p.scale(12)
		if h > workH-margin*2 {
			h = workH - margin*2
		}
		if w > workW-margin*2 {
			w = workW - margin*2
		}
		x = rc.right - w - margin
		y = rc.bottom - h - margin
		return x, y, w, h
	}
	return 960, 180, w, h
}

func (p *popoverHost) expandedBounds() (x, y, w, h int32) {
	w = p.scale(1060)
	h = p.scale(760)
	var rc winRect
	r, _, _ := procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&rc)), 0)
	if r != 0 && rc.right > rc.left && rc.bottom > rc.top {
		workW := rc.right - rc.left
		workH := rc.bottom - rc.top
		if w > workW-48 {
			w = workW - 48
		}
		if h > workH-48 {
			h = workH - 48
		}
		x = rc.left + (workW-w)/2
		y = rc.top + (workH-h)/2
		return x, y, w, h
	}
	return 180, 100, w, h
}

func (p *popoverHost) layoutChildren() {
	if p.hwnd == 0 || p.webHostHwnd == 0 {
		return
	}
	var rc winRect
	procGetClientRect.Call(p.hwnd, uintptr(unsafe.Pointer(&rc)))
	w := rc.right - rc.left
	h := rc.bottom - rc.top
	hdr := p.headerHeight()
	if h < hdr {
		h = hdr
	}
	procMoveWindow.Call(p.webHostHwnd, 0, uintptr(hdr), uintptr(w), uintptr(h-hdr), 1)
	if p.chromium != nil {
		p.chromium.Resize()
	}
}

func (p *popoverHost) ensureCreated() bool {
	if p.hwnd != 0 {
		return true
	}
	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString("HourglassPopoverWindowClass")
	titlePtr, _ := syscall.UTF16PtrFromString("沙漏 Hourglass")
	cursor, _, _ := procLoadCursorW.Call(0, 32512) // IDC_ARROW

	p.brushHeader, _, _ = procCreateSolidBrush.Call(rgbColor(0x0D, 0x0F, 0x12))
	p.brushBorder, _, _ = procCreateSolidBrush.Call(rgbColor(0x26, 0x2A, 0x33))
	p.brushHover, _, _ = procCreateSolidBrush.Call(rgbColor(0x1E, 0x22, 0x2B))
	p.brushPinOn, _, _ = procCreateSolidBrush.Call(rgbColor(0x1D, 0x35, 0x57))

	fontName, _ := syscall.UTF16PtrFromString("Segoe UI")
	p.fontTitle, _, _ = procCreateFontW.Call(^uintptr(12), 0, 0, 0, 600, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(fontName)))
	p.fontBtn, _, _ = procCreateFontW.Call(^uintptr(11), 0, 0, 0, 500, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(fontName)))

	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(popoverWndProc),
		hInstance:     hInst,
		hIcon:         loadTrayIcon(),
		hIconSm:       loadTrayIcon(),
		hCursor:       cursor,
		hbrBackground: p.brushHeader,
		lpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	x, y, w, h := p.popoverBounds()
	hwnd, _, _ := procCreateWindowExW.Call(
		wsExToolWindow|wsExTopmost,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(titlePtr)),
		wsPopup|wsClipChildren,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return false
	}
	p.hwnd = hwnd
	p.applyWin11Style()

	// Create child container for WebView2 so the 34px native header bar stays cleanly above it.
	staticCls, _ := syscall.UTF16PtrFromString("STATIC")
	hdr := p.headerHeight()
	child, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(staticCls)),
		0,
		wsChild|wsVisible|wsClipChildren,
		0, uintptr(hdr), uintptr(w), uintptr(h-hdr),
		hwnd, 0, hInst, 0,
	)
	if child == 0 {
		return false
	}
	p.webHostHwnd = child

	// Keep WebView2 cache cleanly separated in %LOCALAPPDATA%\Hourglass\WebView2.
	cacheDir := filepath.Join(os.Getenv("LOCALAPPDATA"), "Hourglass", "WebView2")
	_ = os.MkdirAll(cacheDir, 0o755)

	chrom := edge.NewChromium()
	chrom.DataPath = cacheDir
	if !chrom.Embed(child) {
		// WebView2 Runtime unavailable: fall back to default browser.
		procDestroyWindow.Call(hwnd)
		p.hwnd = 0
		p.webHostHwnd = 0
		openURLInBrowser(p.url)
		return false
	}
	p.chromium = chrom
	chrom.Resize()
	chrom.Navigate(p.url)
	return true
}

func (p *popoverHost) show(expanded bool) {
	if !p.ensureCreated() {
		return
	}
	if expanded != p.expanded {
		p.setExpanded(expanded)
	} else if !p.expanded {
		// Reposition popover cleanly above bottom-right taskbar on every show (handles DPI / taskbar move).
		x, y, w, h := p.popoverBounds()
		procSetWindowPos.Call(p.hwnd, hwndTopmost, uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpShowWindow)
	}
	procShowWindow.Call(p.hwnd, swShow)
	procSetForegroundWindow.Call(p.hwnd)
	p.visible = true
	p.layoutChildren()
	if p.chromium != nil {
		_ = p.chromium.Show()
		p.chromium.Focus()
	}
	procInvalidateRect.Call(p.hwnd, 0, 1)
}

func (p *popoverHost) hide() {
	if p.hwnd == 0 || !p.visible {
		return
	}
	p.visible = false
	p.lastHideTime = time.Now()
	if p.chromium != nil {
		_ = p.chromium.Hide()
	}
	procShowWindow.Call(p.hwnd, swHide)
}

func (p *popoverHost) toggle() {
	if p.visible {
		p.hide()
		return
	}
	// Avoid double-toggle bounce when clicking the tray icon just caused WM_ACTIVATE(WA_INACTIVE).
	if time.Since(p.lastHideTime) < 250*time.Millisecond {
		return
	}
	p.show(p.expanded)
}

func (p *popoverHost) setExpanded(expanded bool) {
	p.expanded = expanded
	if p.hwnd == 0 {
		return
	}
	if expanded {
		procSetWindowLongPtrW.Call(p.hwnd, gwlStyle, wsOverlappedWindow|wsClipChildren|wsVisible)
		procSetWindowLongPtrW.Call(p.hwnd, gwlExStyle, wsExAppWindow)
		x, y, w, h := p.expandedBounds()
		procSetWindowPos.Call(p.hwnd, hwndNoTopmost, uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpFrameChanged|swpShowWindow)
	} else {
		procSetWindowLongPtrW.Call(p.hwnd, gwlStyle, wsPopup|wsClipChildren|wsVisible)
		procSetWindowLongPtrW.Call(p.hwnd, gwlExStyle, wsExToolWindow|wsExTopmost)
		x, y, w, h := p.popoverBounds()
		procSetWindowPos.Call(p.hwnd, hwndTopmost, uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpFrameChanged|swpShowWindow)
	}
	p.applyWin11Style()
	p.layoutChildren()
	procInvalidateRect.Call(p.hwnd, 0, 1)
}

func (p *popoverHost) destroy() {
	if p.chromium != nil {
		p.chromium.Release()
		p.chromium = nil
	}
	if p.hwnd != 0 {
		procDestroyWindow.Call(p.hwnd)
		p.hwnd = 0
	}
}

func popoverWndProc(hwnd uintptr, uMsg uint32, wParam, lParam uintptr) uintptr {
	p := appPopover
	if p == nil || hwnd != p.hwnd {
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
		return r
	}

	switch uMsg {
	case wmSize:
		p.layoutChildren()
		procInvalidateRect.Call(hwnd, 0, 0)
		return 0

	case wmGetMinMaxInfo:
		var ptr unsafe.Pointer
		*(*uintptr)(unsafe.Pointer(&ptr)) = lParam
		mmi := (*minMaxInfo)(ptr)
		mmi.minTrackSize.x = p.scale(380)
		mmi.minTrackSize.y = p.scale(520)
		return 0

	case wmActivate:
		if uint16(wParam&0xffff) == waInactive {
			if !p.pinned && !p.expanded && p.visible {
				p.hide()
			}
		} else if p.chromium != nil && p.visible {
			p.chromium.Focus()
		}
		return 0

	case wmClose:
		// Closing the window always hides back to the system tray instead of killing the engine.
		p.hide()
		return 0

	case wmEraseBkgnd:
		return 1

	case wmCtlColorStatic:
		return p.brushHeader

	case wmNcHitTest:
		x := int32(int16(lParam & 0xffff))
		y := int32(int16((lParam >> 16) & 0xffff))
		pt := point{x, y}
		procScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
		var rc winRect
		procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		if pt.y >= 0 && pt.y < p.headerHeight() {
			rcPin, rcExp, rcCls := p.buttonRects(rc.right)
			if ptInRect(rcPin, pt.x, pt.y) || ptInRect(rcExp, pt.x, pt.y) || ptInRect(rcCls, pt.x, pt.y) {
				return htClient
			}
			return htCaption // Allow dragging the popover/window by the top strip
		}
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
		return r

	case wmMouseMove:
		x := int32(int16(lParam & 0xffff))
		y := int32(int16((lParam >> 16) & 0xffff))
		var rc winRect
		procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		rcPin, rcExp, rcCls := p.buttonRects(rc.right)
		hit := 0
		if ptInRect(rcPin, x, y) {
			hit = 1
		} else if ptInRect(rcExp, x, y) {
			hit = 2
		} else if ptInRect(rcCls, x, y) {
			hit = 3
		}
		if hit != p.hoverBtn {
			p.hoverBtn = hit
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0

	case wmMouseLeave:
		if p.hoverBtn != 0 {
			p.hoverBtn = 0
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0

	case wmLButtonUp:
		x := int32(int16(lParam & 0xffff))
		y := int32(int16((lParam >> 16) & 0xffff))
		var rc winRect
		procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		rcPin, rcExp, rcCls := p.buttonRects(rc.right)
		switch {
		case ptInRect(rcPin, x, y):
			p.pinned = !p.pinned
			procInvalidateRect.Call(hwnd, 0, 0)
		case ptInRect(rcExp, x, y):
			p.setExpanded(!p.expanded)
		case ptInRect(rcCls, x, y):
			p.hide()
		}
		return 0

	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		var rc winRect
		procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		hdr := p.headerHeight()

		// Obsidian header background
		hdrRect := winRect{0, 0, rc.right, hdr}
		procFillRect.Call(hdc, uintptr(unsafe.Pointer(&hdrRect)), p.brushHeader)

		// Subtle 1px bottom divider
		divRect := winRect{0, hdr - 1, rc.right, hdr}
		procFillRect.Call(hdc, uintptr(unsafe.Pointer(&divRect)), p.brushBorder)

		procSetBkMode.Call(hdc, transparentB)

		// Title
		procSelectObject.Call(hdc, p.fontTitle)
		procSetTextColor.Call(hdc, rgbColor(0xE8, 0xEC, 0xF2))
		titleRc := winRect{p.scale(12), 0, p.scale(180), hdr}
		titleU16, _ := syscall.UTF16PtrFromString("沙漏 Hourglass")
		procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(titleU16)), ^uintptr(0), uintptr(unsafe.Pointer(&titleRc)), dtLeft|dtVCenter|dtSingleLine)

		// Header buttons: Pin / Expand / Hide
		rcPin, rcExp, rcCls := p.buttonRects(rc.right)
		drawBtn := func(brc winRect, label string, active bool, hovered bool) {
			if active {
				procFillRect.Call(hdc, uintptr(unsafe.Pointer(&brc)), p.brushPinOn)
			} else if hovered {
				procFillRect.Call(hdc, uintptr(unsafe.Pointer(&brc)), p.brushHover)
			}
			procSelectObject.Call(hdc, p.fontBtn)
			if active {
				procSetTextColor.Call(hdc, rgbColor(0x93, 0xC5, 0xFD))
			} else {
				procSetTextColor.Call(hdc, rgbColor(0x9C, 0xA3, 0xAF))
			}
			u16, _ := syscall.UTF16PtrFromString(label)
			procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(u16)), ^uintptr(0), uintptr(unsafe.Pointer(&brc)), dtCenter|dtVCenter|dtSingleLine)
		}

		pinLabel := "固定"
		if p.pinned {
			pinLabel = "已固定"
		}
		expLabel := "展开"
		if p.expanded {
			expLabel = "浮窗"
		}
		drawBtn(rcPin, pinLabel, p.pinned, p.hoverBtn == 1)
		drawBtn(rcExp, expLabel, p.expanded, p.hoverBtn == 2)
		drawBtn(rcCls, "×", false, p.hoverBtn == 3)

		procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	}

	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
	return r
}
