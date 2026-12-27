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
  property int planDoneCount: 0
  property int planTotalCount: 0
  property var focusTasks: []
  property string deviceBreakdownText: ""
  property bool actionBusy: false
  property bool syncBusy: false

  // v0.7.0 Orbit state
  property string nowBlockId: ""
  property string nowBlockTitle: ""
  property int blocksDoneCount: 0
  property int blocksTotalCount: 0
  property int driftMin: 0
  property int driftLimitMin: 60
  property bool driftExceeded: false
  property int pendingProposalCount: 0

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
  readonly property string glyphSync: "\u{f04e6}"     // nf-md-sync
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
    if (blocksTotalCount > 0 && nowBlockTitle.length > 0) {
      var shortTitle = nowBlockTitle.length > 10 ? nowBlockTitle.slice(0, 9) + "…" : nowBlockTitle
      return barGlyph + " " + shortTitle + " · " + blocksDoneCount + "/" + blocksTotalCount
    }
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

  readonly property bool hasBlocks: blocksTotalCount > 0
  readonly property bool hasPlan: planTotalCount > 0
  readonly property real planRatio: hasBlocks
    ? Math.max(0, Math.min(1, blocksDoneCount / blocksTotalCount))
    : (hasPlan ? Math.max(0, Math.min(1, planDoneCount / planTotalCount)) : 0)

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
    xhr.timeout = 8000
    if (bodyObj !== null && bodyObj !== undefined) {
      xhr.setRequestHeader("Content-Type", "application/json")
    }
    xhr.onreadystatechange = function() {
      if (xhr.readyState !== XMLHttpRequest.DONE) return
      if (xhr.status >= 200 && xhr.status < 300) {
        var raw = xhr.responseText || ""
        if (raw.length > 4194304) {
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

      // Fetch today's active total & multi-device breakdown
      requestJson("GET", "/api/timeline", null, function(tlOk, tl) {
        if (tlOk && tl && typeof tl.activeMs === "number") {
          root.activeMs = Math.max(0, tl.activeMs)
          if (Array.isArray(tl.deviceTotals) && tl.deviceTotals.length > 0) {
            var parts = []
            for (var i = 0; i < tl.deviceTotals.length; i++) {
              var d = tl.deviceTotals[i]
              var dn = sanitizePlain(d.deviceName || (String(d.platform || "").indexOf("android") === 0 ? "Android" : "本机"), 20)
              parts.push(dn + " " + formatDuration(d.durationMs))
            }
            root.deviceBreakdownText = parts.join(" · ")
          } else {
            root.deviceBreakdownText = ""
          }
        }
      })

      refreshOrbit()
      if (root.popupOpen) {
        refreshPlan()
      }
    })
  }

  function refreshOrbit() {
    requestJson("GET", "/api/orbit", null, function(ok, data) {
      if (!ok || !data) return
      var blocks = Array.isArray(data.dailyBlocks) ? data.dailyBlocks : []
      var done = 0
      var total = 0
      var firstTodoId = ""
      var firstTodoTitle = ""
      for (var i = 0; i < blocks.length; i++) {
        var b = blocks[i]
        if (b.status === "reported_off") continue
        total++
        if (b.status === "done") {
          done++
        } else if (!firstTodoId) {
          firstTodoId = String(b.id || "")
          firstTodoTitle = sanitizePlain(b.title || "", 32)
        }
      }
      root.blocksDoneCount = done
      root.blocksTotalCount = total
      root.nowBlockId = firstTodoId
      root.nowBlockTitle = firstTodoTitle

      var props = Array.isArray(data.pendingProposals) ? data.pendingProposals : []
      root.pendingProposalCount = props.length

      if (data.guardrails) {
        root.driftMin = Number(data.guardrails.driftMin || 0)
        root.driftLimitMin = Number(data.guardrails.driftLimitMin || 60)
        root.driftExceeded = data.guardrails.driftExceeded === true
      }
    })
  }

  function completeNowBlock() {
    if (!root.nowBlockId || root.actionBusy) return
    root.actionBusy = true
    requestJson("PATCH", "/api/daily-blocks/" + encodeURIComponent(root.nowBlockId), { status: "done" }, function() {
      root.actionBusy = false
      root.refreshOrbit()
    })
  }

  function refreshPlan() {
    requestJson("GET", "/api/plan", null, function(ok, data) {
      if (!ok || !data || !data.plan) {
        root.planTitle = ""
        root.planDoneCount = 0
        root.planTotalCount = 0
        root.focusTasks = []
        return
      }
      root.planTitle = sanitizePlain(data.plan.title || i18n.t("plan.label"), 40)
      var tasks = Array.isArray(data.tasks) ? data.tasks : []
      var done = 0
      var active = []
      for (var i = 0; i < tasks.length; i++) {
        var t = tasks[i]
        if (t.status === "done") {
          done++
        } else if (active.length < 2) {
          active.push({
            id: String(t.id || ""),
            title: sanitizePlain(t.title || "", 32)
          })
        }
      }
      root.planDoneCount = done
      root.planTotalCount = tasks.length
      root.focusTasks = active
    })
  }

  function completeTask(taskId) {
    if (!taskId || root.actionBusy) return
    root.actionBusy = true
    requestJson("PATCH", "/api/plan/tasks/" + encodeURIComponent(taskId), { status: "done" }, function() {
      root.actionBusy = false
      root.refreshPlan()
    })
  }

  function triggerSync() {
    if (!root.online || root.syncBusy) return
    root.syncBusy = true
    requestJson("POST", "/api/sync/now", {}, function() {
      root.syncBusy = false
      root.refreshCore()
      root.refreshOrbit()
      root.refreshPlan()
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
    active: root.paused || root.driftExceeded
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
          visible: root.deviceBreakdownText.length > 0
          text: root.deviceBreakdownText
          font.family: Style.font.family
          font.pixelSize: Style.font.caption
          color: Qt.alpha(Commons.Color.popups.text, 0.58)
          wrapMode: Text.WordWrap
          elide: Text.ElideNone
          Layout.fillWidth: true
        }

        PlainText {
          visible: root.driftMin > 0
          text: i18n.t("redline.drift").arg(root.driftMin).arg(root.driftLimitMin)
          font.family: Style.font.family
          font.pixelSize: Style.font.caption
          font.weight: root.driftExceeded ? Font.DemiBold : Font.Normal
          color: root.driftExceeded ? Commons.Color.urgent : Qt.alpha(Commons.Color.popups.text, 0.65)
          Layout.fillWidth: true
        }

        PlainText {
          visible: root.pendingProposalCount > 0
          text: i18n.t("proposal.pending").arg(root.pendingProposalCount)
          font.family: Style.font.family
          font.pixelSize: Style.font.caption
          font.weight: Font.Medium
          color: Commons.Color.accent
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

      // Today's Orbit blocks (preferred) or Stage Plan progress fallback
      ColumnLayout {
        Layout.fillWidth: true
        spacing: Style.spacing.sm
        visible: root.online && (root.hasBlocks || root.hasPlan)

        Rectangle {
          Layout.fillWidth: true
          height: Style.spacing.hairline
          color: Qt.alpha(Commons.Color.popups.text, 0.10)
        }

        RowLayout {
          Layout.fillWidth: true
          spacing: Style.spacing.md

          PlainText {
            text: root.hasBlocks ? i18n.t("orbit.label") : root.planTitle
            font.family: Style.font.family
            font.pixelSize: Style.font.bodySmall
            color: Qt.alpha(Commons.Color.popups.text, 0.78)
            Layout.fillWidth: true
          }

          PlainText {
            text: root.hasBlocks
              ? (root.blocksDoneCount + " / " + root.blocksTotalCount)
              : (root.planDoneCount + " / " + root.planTotalCount)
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

        RowLayout {
          visible: root.hasBlocks && root.nowBlockId.length > 0
          Layout.fillWidth: true
          spacing: Style.spacing.sm

          Rectangle {
            implicitWidth: Style.space(15)
            implicitHeight: Style.space(15)
            radius: Style.space(4)
            color: "transparent"
            border.color: Commons.Color.accent
            border.width: 1.5
            MouseArea {
              anchors.fill: parent
              cursorShape: Qt.PointingHandCursor
              onClicked: root.completeNowBlock()
            }
          }

          PlainText {
            text: i18n.t("orbit.now").arg(root.nowBlockTitle)
            font.family: Style.font.family
            font.pixelSize: Style.font.caption
            font.weight: Font.Medium
            color: Commons.Color.popups.text
            Layout.fillWidth: true
          }
        }

        Repeater {
          model: root.hasBlocks ? [] : root.focusTasks
          delegate: RowLayout {
            required property var modelData
            Layout.fillWidth: true
            spacing: Style.spacing.sm

            Rectangle {
              implicitWidth: Style.space(14)
              implicitHeight: Style.space(14)
              radius: Style.space(3)
              color: "transparent"
              border.color: Qt.alpha(Commons.Color.popups.text, 0.45)
              border.width: 1
              MouseArea {
                anchors.fill: parent
                cursorShape: Qt.PointingHandCursor
                onClicked: root.completeTask(modelData.id)
              }
            }

            PlainText {
              text: modelData.title
              font.family: Style.font.family
              font.pixelSize: Style.font.caption
              color: Qt.alpha(Commons.Color.popups.text, 0.82)
              Layout.fillWidth: true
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
          enabled: !root.syncBusy
          iconText: root.glyphSync
          text: root.syncBusy ? i18n.t("action.syncing") : i18n.t("action.sync")
          foreground: Commons.Color.popups.text
          accent: Commons.Color.accent
          onClicked: root.triggerSync()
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
