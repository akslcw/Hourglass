import QtQuick
import QtQuick.Layouts
import qs.Commons
import qs.Commons as Commons
import qs.Ui

BarWidget {
  id: root
  moduleName: "akslcw.hourglass"

  // Settings (validated and bounded)
  readonly property int apiPort: {
    var p = Number(setting("port", 7468))
    if (!isFinite(p) || p < 1024 || p > 65535) return 7468
    return Math.round(p)
  }
  readonly property bool showDuration: setting("showDuration", true) === true
  readonly property int pollMs: {
    var sec = Number(setting("pollSeconds", 30))
    if (!isFinite(sec)) sec = 30
    return Math.max(10, Math.min(120, Math.round(sec))) * 1000
  }
  readonly property string apiBase: "http://127.0.0.1:" + apiPort

  // Live state (also writable via `omarchy agent look plugin --set` for previewing states)
  property bool popupOpen: false
  property bool online: false
  property bool paused: false
  property string presence: "active"
  property double activeMs: 0
  property string currentLabel: ""
  property double pausedUntilMs: 0
  property string planTitle: ""
  property double planPlannedMs: 0
  property double planInvestedMs: 0
  property bool actionBusy: false

  // Popout host contract
  readonly property bool opened: popupOpen
  function open() {
    popupOpen = true
  }
  function close() {
    popupOpen = false
  }
  function togglePopup() {
    popupOpen = !popupOpen
  }

  // Translations (follows Omarchy system language)
  Commons.Translations {
    id: i18n
    directory: Qt.resolvedUrl("i18n")
  }

  // Nerd Font Material Design glyphs
  readonly property string glyphActive: "\u{f051f}"   // nf-md-timer_sand
  readonly property string glyphPaused: "\u{f199f}"   // nf-md-timer_sand_paused
  readonly property string glyphEmpty: "\u{f06ad}"    // nf-md-timer_sand_empty
  readonly property string glyphOpen: "\u{f03cc}"     // nf-md-open_in_new
  readonly property string glyphPauseBtn: "\u{f03e6}" // nf-md-pause_circle_outline
  readonly property string glyphPlayBtn: "\u{f040d}"  // nf-md-play_circle_outline

  readonly property string barGlyph: {
    if (!online) return glyphEmpty
    if (paused) return glyphPaused
    if (presence === "idle") return glyphEmpty
    return glyphActive
  }

  readonly property string compactDuration: formatDuration(activeMs)

  readonly property string barLabel: {
    if (root.vertical || !root.showDuration) return barGlyph
    if (!online) return barGlyph
    if (paused) return barGlyph + " " + i18n.t("status.paused")
    if (activeMs > 0) return barGlyph + " " + compactDuration
    return barGlyph
  }

  readonly property string statusText: {
    if (!online) return i18n.t("status.offline")
    if (paused) return i18n.t("status.paused")
    if (presence === "idle") return i18n.t("status.idle")
    return i18n.t("status.running")
  }

  readonly property color statusAccent: {
    if (!online) return Qt.alpha(Commons.Color.popups.text, 0.45)
    if (paused) return Commons.Color.urgent
    if (presence === "idle") return Qt.alpha(Commons.Color.popups.text, 0.6)
    return Commons.Color.accent
  }

  readonly property bool hasPlan: planTitle.length > 0 && planPlannedMs > 0
  readonly property real planRatio: hasPlan ? Math.max(0, Math.min(1, planInvestedMs / planPlannedMs)) : 0

  readonly property string safeTooltip: {
    if (popupOpen) return ""
    if (!online) return neutralizeMarkup(i18n.t("tooltip.offline"))
    if (paused) return neutralizeMarkup(i18n.t("tooltip.paused"))
    var dur = activeMs > 0 ? compactDuration : i18n.t("time.lessThanMinute")
    return neutralizeMarkup(i18n.t("tooltip.active").arg(dur))
  }

  function sanitizePlain(value, maxLen) {
    var s = String(value || "").replace(/[\r\n\t]+/g, " ").replace(/\s+/g, " ").trim()
    var limit = maxLen || 64
    return s.length > limit ? s.slice(0, limit - 1) + "…" : s
  }

  function neutralizeMarkup(value) {
    return sanitizePlain(value, 120).replace(/[<>]/g, "")
  }

  function formatDuration(ms) {
    var totalMin = Math.floor(Math.max(0, Number(ms) || 0) / 60000)
    if (totalMin <= 0) return i18n.t("time.lessThanMinute")
    var h = Math.floor(totalMin / 60)
    var m = totalMin % 60
    if (h > 0 && m > 0) return i18n.t("time.hoursMinutes").arg(h).arg(m)
    if (h > 0) return i18n.t("time.hours").arg(h)
    return i18n.t("time.minutes").arg(m)
  }

  function formatClock(epochMs) {
    var n = Number(epochMs) || 0
    if (n <= 0) return ""
    var d = new Date(n)
    var hh = String(d.getHours()).padStart(2, "0")
    var mm = String(d.getMinutes()).padStart(2, "0")
    return hh + ":" + mm
  }

  function requestJson(method, path, bodyObj, onDone) {
    var xhr = new XMLHttpRequest()
    xhr.open(method, root.apiBase + path, true)
    xhr.timeout = 3000
    if (bodyObj !== null && bodyObj !== undefined) {
      xhr.setRequestHeader("Content-Type", "application/json")
    }
    xhr.onreadystatechange = function() {
      if (xhr.readyState !== XMLHttpRequest.DONE) return
      if (xhr.status >= 200 && xhr.status < 300) {
        var raw = xhr.responseText || ""
        if (raw.length > 65536) {
          if (onDone) onDone(false, null)
          return
        }
        try {
          var parsed = raw.length > 0 ? JSON.parse(raw) : ({})
          if (onDone) onDone(true, parsed)
        } catch (e) {
          if (onDone) onDone(false, null)
        }
      } else {
        if (onDone) onDone(false, null)
      }
    }
    xhr.ontimeout = function() {
      if (onDone) onDone(false, null)
    }
    try {
      xhr.send(bodyObj !== null && bodyObj !== undefined ? JSON.stringify(bodyObj) : null)
    } catch (e) {
      if (onDone) onDone(false, null)
    }
  }

  function refreshCore() {
    requestJson("GET", "/api/status", null, function(ok, data) {
      if (!ok || !data) {
        root.online = false
        root.paused = false
        root.currentLabel = ""
        root.pausedUntilMs = 0
        return
      }
      root.online = true
      var collectorState = data.collector ? String(data.collector.state || "") : ""
      root.paused = (collectorState === "paused") || (data.pausedUntil !== null && data.pausedUntil !== undefined && Number(data.pausedUntil) > Date.now())
      root.pausedUntilMs = data.pausedUntil ? Number(data.pausedUntil) : 0
      root.presence = data.presence ? String(data.presence) : "active"
      if (data.current) {
        var label = sanitizePlain(data.current.label || data.current.app || "", 48)
        root.currentLabel = label
      } else {
        root.currentLabel = ""
      }

      // Fetch today's active total only while daemon is reachable
      requestJson("GET", "/api/timeline", null, function(tlOk, tl) {
        if (tlOk && tl && typeof tl.activeMs === "number") {
          root.activeMs = Math.max(0, tl.activeMs)
        }
      })

      if (root.popupOpen) {
        refreshPlan()
      }
    })
  }

  function refreshPlan() {
    requestJson("GET", "/api/plan", null, function(ok, data) {
      if (!ok || !data || !data.plan) {
        root.planTitle = ""
        root.planPlannedMs = 0
        root.planInvestedMs = 0
        return
      }
      root.planTitle = sanitizePlain(data.plan.name || "", 40)
      root.planPlannedMs = Math.max(0, Number(data.todayPlannedMs) || 0)
      root.planInvestedMs = Math.max(0, Number(data.todayInvestedMs) || 0)
    })
  }

  function togglePause() {
    if (!root.online || root.actionBusy) return
    root.actionBusy = true
    if (root.paused) {
      requestJson("POST", "/api/resume", {}, function() {
        root.actionBusy = false
        root.refreshCore()
      })
    } else {
      requestJson("POST", "/api/pause", { minutes: 30 }, function() {
        root.actionBusy = false
        root.refreshCore()
      })
    }
  }

  function openWebApp() {
    root.popupOpen = false
    if (root.bar) {
      root.bar.run("hyprctl dispatch focuswindow class:^hourglass-app$ || ~/.local/bin/hourglass-app")
    }
  }

  onPopupOpenChanged: {
    if (popupOpen) {
      refreshCore()
      refreshPlan()
    }
  }

  Component.onCompleted: refreshCore()

  // Calm background refresh; automatically pauses while hidden or behind fullscreen windows
  Timer {
    id: pollTimer
    interval: root.pollMs
    repeat: true
    running: root.visible && !root.underFullscreen
    onTriggered: root.refreshCore()
  }

  implicitWidth: trigger.implicitWidth
  implicitHeight: trigger.implicitHeight

  WidgetButton {
    id: trigger
    anchors.fill: parent
    bar: root.bar
    text: root.barLabel
    active: root.paused
    dimmed: !root.online || root.presence === "idle"
    tooltipText: root.safeTooltip
    onPressed: function(button) {
      if (button === Qt.RightButton) root.openWebApp()
      else if (button === Qt.MiddleButton) root.refreshCore()
      else root.togglePopup()
    }
  }

  PopupCard {
    id: popup
    anchorItem: trigger
    bar: root.bar
    owner: root
    open: root.popupOpen
    contentWidth: popup.fittedContentWidth(Style.space(292))
    contentHeight: popup.fittedContentHeight(cardContent.implicitHeight)

    ColumnLayout {
      id: cardContent
      anchors.fill: parent
      spacing: Style.spacing.xxl

      // Header: Brand + Status pill
      RowLayout {
        Layout.fillWidth: true
        spacing: Style.spacing.md

        PlainText {
          text: root.barGlyph
          font.family: Style.font.family
          font.pixelSize: Style.font.subtitle
          color: root.statusAccent
        }

        PlainText {
          text: i18n.t("appName")
          font.family: Style.font.family
          font.pixelSize: Style.font.subtitle
          font.weight: Font.Medium
          color: Commons.Color.popups.text
          Layout.fillWidth: true
        }

        Rectangle {
          radius: Style.cornerRadius > 0 ? Math.min(Style.cornerRadius, height / 2) : height / 2
          color: Qt.alpha(root.statusAccent, 0.14)
          implicitWidth: statusPillLabel.implicitWidth + Style.space(14)
          implicitHeight: statusPillLabel.implicitHeight + Style.space(6)

          PlainText {
            id: statusPillLabel
            anchors.centerIn: parent
            text: root.statusText
            font.family: Style.font.family
            font.pixelSize: Style.font.caption
            font.weight: Font.Medium
            color: root.statusAccent
          }
        }
      }

      // Main metric area (Online vs Offline)
      ColumnLayout {
        Layout.fillWidth: true
        spacing: Style.spacing.sm
        visible: root.online

        PlainText {
          text: i18n.t("today.label")
          font.family: Style.font.family
          font.pixelSize: Style.font.caption
          color: Qt.alpha(Commons.Color.popups.text, 0.58)
        }

        PlainText {
          text: root.activeMs > 0 ? root.compactDuration : i18n.t("today.empty")
          font.family: Style.font.family
          font.pixelSize: Style.fontPx(1.85)
          font.weight: Font.DemiBold
          color: Commons.Color.popups.text
          Layout.fillWidth: true
        }

        PlainText {
          visible: root.paused && root.pausedUntilMs > 0
          text: i18n.t("paused.until").arg(root.formatClock(root.pausedUntilMs))
          font.family: Style.font.family
          font.pixelSize: Style.font.bodySmall
          color: Commons.Color.urgent
          Layout.fillWidth: true
        }

        PlainText {
          visible: !root.paused && root.currentLabel.length > 0
          text: i18n.t("now.prefix") + " · " + root.currentLabel
          font.family: Style.font.family
          font.pixelSize: Style.font.bodySmall
          color: Qt.alpha(Commons.Color.popups.text, 0.68)
          Layout.fillWidth: true
        }
      }

      // Offline hint
      PlainText {
        visible: !root.online
        text: i18n.t("offline.hint")
        font.family: Style.font.family
        font.pixelSize: Style.font.bodySmall
        color: Qt.alpha(Commons.Color.popups.text, 0.68)
        wrapMode: Text.WordWrap
        elide: Text.ElideNone
        Layout.fillWidth: true
      }

      // Optional Stage Plan progress (only shown when a plan with daily target exists)
      ColumnLayout {
        Layout.fillWidth: true
        spacing: Style.spacing.sm
        visible: root.online && root.hasPlan

        Rectangle {
          Layout.fillWidth: true
          height: Style.spacing.hairline
          color: Qt.alpha(Commons.Color.popups.text, 0.10)
        }

        RowLayout {
          Layout.fillWidth: true
          spacing: Style.spacing.md

          PlainText {
            text: root.planTitle
            font.family: Style.font.family
            font.pixelSize: Style.font.bodySmall
            color: Qt.alpha(Commons.Color.popups.text, 0.78)
            Layout.fillWidth: true
          }

          PlainText {
            text: root.formatDuration(root.planInvestedMs) + " / " + root.formatDuration(root.planPlannedMs)
            font.family: Style.font.family
            font.pixelSize: Style.font.caption
            color: Qt.alpha(Commons.Color.popups.text, 0.58)
          }
        }

        Rectangle {
          Layout.fillWidth: true
          height: Style.space(5)
          radius: height / 2
          color: Qt.alpha(Commons.Color.popups.text, 0.12)

          Rectangle {
            width: Math.round(parent.width * root.planRatio)
            height: parent.height
            radius: parent.radius
            color: Commons.Color.accent

            Behavior on width {
              NumberAnimation {
                duration: Style.duration(220)
                easing.type: Easing.Bezier
                easing.bezierCurve: Style.easeOut
              }
            }
          }
        }
      }

      // Hairline divider before actions
      Rectangle {
        Layout.fillWidth: true
        height: Style.spacing.hairline
        color: Qt.alpha(Commons.Color.popups.text, 0.10)
      }

      // Action buttons
      RowLayout {
        Layout.fillWidth: true
        spacing: Style.spacing.controlGap

        Button {
          Layout.fillWidth: true
          bordered: true
          iconText: root.glyphOpen
          text: i18n.t("action.open")
          foreground: Commons.Color.popups.text
          accent: Commons.Color.accent
          onClicked: root.openWebApp()
        }

        Button {
          visible: root.online
          Layout.fillWidth: true
          bordered: true
          selected: root.paused
          enabled: !root.actionBusy
          iconText: root.paused ? root.glyphPlayBtn : root.glyphPauseBtn
          text: root.paused ? i18n.t("action.resume") : i18n.t("action.pause")
          foreground: Commons.Color.popups.text
          accent: root.paused ? Commons.Color.urgent : Commons.Color.accent
          onClicked: root.togglePause()
        }

        Button {
          visible: !root.online
          Layout.fillWidth: true
          bordered: true
          text: i18n.t("action.retry")
          foreground: Commons.Color.popups.text
          accent: Commons.Color.accent
          onClicked: root.refreshCore()
        }
      }
    }
  }
}
