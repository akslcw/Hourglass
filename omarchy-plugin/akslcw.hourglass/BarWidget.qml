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

  // Live state (also writable via `omarchy agent look plugin --set`)
  property bool popupOpen: false
  property bool online: false
  property bool paused: false
  property string presence: "active"
  property double activeMs: 0
  property double pausedUntilMs: 0
  property string deviceBreakdownText: ""
  property bool actionBusy: false
  property bool syncBusy: false

  // Orbit state
  property var dailyBlocks: []
  property int blocksDoneCount: 0
  property int blocksTotalCount: 0
  property int driftMin: 0
  property int driftLimitMin: 60
  property bool driftExceeded: false
  property string wakeClock: ""
  property string nextAnchorTitle: ""
  property int nextAnchorDays: -1
  property int pendingProposalCount: 0
  property string pendingProposalId: ""
  property string pendingProposalSummary: ""
  property string museBrief: ""
  property string museBriefAuthor: "Muse"

  // Popout host contract
  readonly property bool opened: popupOpen
  function open() { popupOpen = true }
  function close() { popupOpen = false }
  function togglePopup() { popupOpen = !popupOpen }

  // Translations (follows Omarchy system language live)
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

  readonly property string compactDuration: formatCompactDuration(activeMs)

  // Ultra-clean top bar label (~65-80px wide, zero truncated text)
  readonly property string barLabel: {
    if (root.vertical || !root.showDuration) return barGlyph
    if (!online) return barGlyph
    if (paused) return barGlyph + " " + i18n.t("status.paused")
    if (blocksTotalCount > 0) {
      if (blocksDoneCount >= blocksTotalCount) {
        return barGlyph + " " + blocksDoneCount + "/" + blocksTotalCount + " ✓"
      }
      return barGlyph + " " + blocksDoneCount + "/" + blocksTotalCount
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
    if (presence === "idle") return Qt.alpha(Commons.Color.popups.text, 0.58)
    return Commons.Color.accent
  }

  readonly property color subtleTileBg: Qt.alpha(Commons.Color.popups.text, 0.05)
  readonly property color subtleTileBorder: Qt.alpha(Commons.Color.popups.text, 0.09)
  readonly property color mutedText: Qt.alpha(Commons.Color.popups.text, 0.56)

  readonly property var nowBlock: {
    var list = root.dailyBlocks || []
    for (var i = 0; i < list.length; i++) {
      if (!list[i].done) return list[i]
    }
    return null
  }

  readonly property var secondaryBlocks: {
    var list = root.dailyBlocks || []
    var heroId = nowBlock ? nowBlock.id : ""
    var out = []
    for (var i = 0; i < list.length; i++) {
      if (list[i].id === heroId) continue
      out.push(list[i])
      if (out.length >= 6) break
    }
    return out
  }

  readonly property real blockRatio: blocksTotalCount > 0
    ? Math.max(0, Math.min(1, blocksDoneCount / blocksTotalCount))
    : 0

  readonly property real driftRatio: driftLimitMin > 0
    ? Math.max(0, Math.min(1, driftMin / driftLimitMin))
    : 0

  readonly property string anchorPillText: {
    if (!nextAnchorTitle || nextAnchorDays < 0) return ""
    if (nextAnchorDays === 0) return i18n.t("anchor.today").arg(nextAnchorTitle)
    return i18n.t("anchor.days").arg(nextAnchorTitle).arg(nextAnchorDays)
  }

  readonly property string safeTooltip: {
    if (popupOpen) return ""
    if (!online) return neutralizeMarkup(i18n.t("tooltip.offline"))
    if (paused) return neutralizeMarkup(i18n.t("tooltip.paused"))
    var dur = activeMs > 0 ? compactDuration : i18n.t("time.lessThanMinute")
    if (blocksTotalCount > 0) {
      return neutralizeMarkup(
        i18n.t("tooltip.activeBlocks")
          .arg(dur).arg(blocksDoneCount).arg(blocksTotalCount)
          .arg(driftMin).arg(driftLimitMin)
      )
    }
    return neutralizeMarkup(
      i18n.t("tooltip.active").arg(dur).arg(driftMin).arg(driftLimitMin)
    )
  }

  function sanitizePlain(value, maxLen) {
    var s = String(value || "").replace(/[\r\n\t]+/g, " ").replace(/\s+/g, " ").trim()
    var limit = maxLen || 64
    return s.length > limit ? s.slice(0, limit - 1) + "…" : s
  }

  function neutralizeMarkup(value) {
    return sanitizePlain(value, 140).replace(/[<>]/g, "")
  }

  function formatCompactDuration(ms) {
    var totalMin = Math.floor(Math.max(0, Number(ms) || 0) / 60000)
    if (totalMin <= 0) return i18n.t("time.lessThanMinute")
    var h = Math.floor(totalMin / 60)
    var m = totalMin % 60
    if (h > 0 && m > 0) return h + "h " + m + "m"
    if (h > 0) return h + "h"
    return m + "m"
  }

  function formatClock(epochMs) {
    var n = Number(epochMs) || 0
    if (n <= 0) return ""
    var d = new Date(n)
    var hh = String(d.getHours()).padStart(2, "0")
    var mm = String(d.getMinutes()).padStart(2, "0")
    return hh + ":" + mm
  }

  function slotLabel(slot) {
    switch (String(slot || "")) {
      case "morning": return i18n.t("slot.morning")
      case "afternoon": return i18n.t("slot.afternoon")
      case "evening": return i18n.t("slot.evening")
      case "flex": return i18n.t("slot.flex")
      case "habit": return i18n.t("slot.habit")
      default: return sanitizePlain(slot, 8)
    }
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

  // Ultra-light bar-only refresh (~160B, 0 7-day plan scan) used whenever popup is closed
  function refreshBar() {
    if (root.popupOpen) {
      refreshCore()
      return
    }
    requestJson("GET", "/api/bar", null, function(ok, data) {
      if (!ok || !data) {
        root.online = false
        root.paused = false
        root.pausedUntilMs = 0
        return
      }
      root.online = true
      var st = String(data.state || "")
      root.paused = (st === "paused") || (data.pausedUntil !== null && data.pausedUntil !== undefined && Number(data.pausedUntil) > Date.now())
      root.pausedUntilMs = data.pausedUntil ? Number(data.pausedUntil) : 0
      root.presence = data.presence ? String(data.presence) : "active"
      if (typeof data.activeMs === "number") root.activeMs = Math.max(0, data.activeMs)
      if (typeof data.blocksDone === "number") root.blocksDoneCount = Math.max(0, Math.round(data.blocksDone))
      if (typeof data.blocksTotal === "number") root.blocksTotalCount = Math.max(0, Math.round(data.blocksTotal))
      if (typeof data.driftMin === "number") root.driftMin = Math.max(0, Math.round(data.driftMin))
      if (typeof data.driftLimitMin === "number") root.driftLimitMin = Math.max(10, Math.round(data.driftLimitMin))
      root.driftExceeded = data.driftExceeded === true
    })
  }

  function refreshCore() {
    requestJson("GET", "/api/status", null, function(ok, data) {
      if (!ok || !data) {
        root.online = false
        root.paused = false
        root.pausedUntilMs = 0
        return
      }
      root.online = true
      var collectorState = data.collector ? String(data.collector.state || "") : ""
      root.paused = (collectorState === "paused") || (data.pausedUntil !== null && data.pausedUntil !== undefined && Number(data.pausedUntil) > Date.now())
      root.pausedUntilMs = data.pausedUntil ? Number(data.pausedUntil) : 0
      root.presence = data.presence ? String(data.presence) : "active"

      requestJson("GET", "/api/timeline", null, function(tlOk, tl) {
        if (tlOk && tl && typeof tl.activeMs === "number") {
          root.activeMs = Math.max(0, tl.activeMs)
          if (Array.isArray(tl.deviceTotals) && tl.deviceTotals.length > 0) {
            var parts = []
            var limit = Math.min(3, tl.deviceTotals.length)
            for (var i = 0; i < limit; i++) {
              var d = tl.deviceTotals[i]
              var dn = sanitizePlain(d.deviceName || (String(d.platform || "").indexOf("android") === 0 ? "Android" : "Linux"), 14)
              parts.push(dn + " " + formatCompactDuration(d.durationMs))
            }
            root.deviceBreakdownText = parts.join(" · ")
          } else {
            root.deviceBreakdownText = ""
          }
        }
      })

      refreshOrbit()
    })
  }

  function refreshOrbit() {
    requestJson("GET", "/api/orbit", null, function(ok, data) {
      if (!ok || !data) return
      var rawBlocks = Array.isArray(data.dailyBlocks) ? data.dailyBlocks : []
      var list = []
      var done = 0
      var total = 0
      for (var i = 0; i < rawBlocks.length && list.length < 10; i++) {
        var b = rawBlocks[i]
        if (b.status === "reported_off") continue
        total++
        var isDone = b.status === "done"
        if (isDone) done++
        list.push({
          id: String(b.id || ""),
          slot: String(b.slot || "morning"),
          title: sanitizePlain(b.title || "", 36),
          note: sanitizePlain(b.note || "", 44),
          targetMin: Math.max(0, Math.round(Number(b.targetMin || 0))),
          done: isDone
        })
      }
      root.dailyBlocks = list
      root.blocksDoneCount = done
      root.blocksTotalCount = total

      root.wakeClock = sanitizePlain(data.wakeClock || "", 8)

      var anchors = Array.isArray(data.anchors) ? data.anchors : []
      var foundAnchor = false
      for (var j = 0; j < anchors.length; j++) {
        var a = anchors[j]
        if (a.kind === "event" && a.daysUntil !== undefined && a.daysUntil !== null) {
          root.nextAnchorTitle = sanitizePlain(a.title || "", 16)
          root.nextAnchorDays = Math.max(0, Math.round(Number(a.daysUntil)))
          foundAnchor = true
          break
        }
      }
      if (!foundAnchor) {
        root.nextAnchorTitle = ""
        root.nextAnchorDays = -1
      }

      var props = Array.isArray(data.todayProposals) ? data.todayProposals : (Array.isArray(data.pendingProposals) ? data.pendingProposals : [])
      root.pendingProposalCount = props.length
      if (props.length > 0) {
        root.pendingProposalId = String(props[0].id || "")
        root.pendingProposalSummary = sanitizePlain(props[0].summary || "", 80)
      } else {
        root.pendingProposalId = ""
        root.pendingProposalSummary = ""
      }

      if (data.museBrief && data.museBrief.content) {
        root.museBrief = sanitizePlain(data.museBrief.content, 110)
        root.museBriefAuthor = sanitizePlain(data.museBrief.author || "Muse", 16)
      } else {
        root.museBrief = ""
      }

      if (data.guardrails) {
        root.driftMin = Math.max(0, Math.round(Number(data.guardrails.driftMin || 0)))
        root.driftLimitMin = Math.max(10, Math.round(Number(data.guardrails.driftLimitMin || 60)))
        root.driftExceeded = data.guardrails.driftExceeded === true
      }
    })
  }

  // Instant 0ms optimistic toggle for any block
  function toggleBlock(blockId, nextDone) {
    if (!blockId) return
    var prev = root.dailyBlocks
    var updated = []
    var done = 0
    for (var i = 0; i < prev.length; i++) {
      var item = prev[i]
      var d = (item.id === blockId) ? nextDone : item.done
      if (d) done++
      updated.push({
        id: item.id,
        slot: item.slot,
        title: item.title,
        note: item.note,
        targetMin: item.targetMin,
        done: d
      })
    }
    root.dailyBlocks = updated
    root.blocksDoneCount = done

    requestJson("PATCH", "/api/daily-blocks/" + encodeURIComponent(blockId), { status: nextDone ? "done" : "todo" }, function(ok) {
      if (!ok) {
        root.refreshOrbit()
      }
    })
  }

  function applyPendingProposal() {
    if (!root.pendingProposalId || root.actionBusy) return
    root.actionBusy = true
    requestJson("POST", "/api/proposals/" + encodeURIComponent(root.pendingProposalId) + "/apply", {}, function() {
      root.actionBusy = false
      root.refreshOrbit()
    })
  }

  function rejectPendingProposal() {
    if (!root.pendingProposalId || root.actionBusy) return
    root.actionBusy = true
    requestJson("POST", "/api/proposals/" + encodeURIComponent(root.pendingProposalId) + "/reject", {}, function() {
      root.actionBusy = false
      root.refreshOrbit()
    })
  }

  function planToday() {
    if (!root.online || root.actionBusy) return
    root.actionBusy = true
    requestJson("POST", "/api/orbit/plan-day", {}, function() {
      root.actionBusy = false
      root.refreshOrbit()
    })
  }

  function triggerSync() {
    if (!root.online || root.syncBusy) return
    root.syncBusy = true
    requestJson("POST", "/api/sync/now", {}, function() {
      root.syncBusy = false
      root.refreshCore()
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
    if (popupOpen) refreshCore()
  }

  Component.onCompleted: refreshBar()

  Timer {
    id: pollTimer
    // Automatically stretch polling interval to 2 minutes when user is idle and popup is closed
    interval: (!root.popupOpen && root.presence === "idle") ? Math.max(root.pollMs, 120000) : root.pollMs
    repeat: true
    running: root.visible && !root.underFullscreen
    onTriggered: root.popupOpen ? root.refreshCore() : root.refreshBar()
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
      else if (button === Qt.MiddleButton) root.triggerSync()
      else root.togglePopup()
    }
  }

  PopupCard {
    id: popup
    anchorItem: trigger
    bar: root.bar
    owner: root
    open: root.popupOpen
    contentWidth: popup.fittedContentWidth(Style.space(340))
    contentHeight: popup.fittedContentHeight(cardContent.implicitHeight)

    ColumnLayout {
      id: cardContent
      anchors.fill: parent
      spacing: Style.space(12)

      // 1. HEADER: Brand + Live Dot + Anchor Countdown + Icon Controls
      RowLayout {
        Layout.fillWidth: true
        spacing: Style.space(6)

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
          font.weight: Font.DemiBold
          color: Commons.Color.popups.text
        }

        Rectangle {
          width: Style.space(6)
          height: Style.space(6)
          radius: width / 2
          color: root.statusAccent
        }

        PlainText {
          text: root.statusText
          font.family: Style.font.family
          font.pixelSize: Style.font.caption
          color: root.mutedText
        }

        Item { Layout.fillWidth: true }

        // Next hard anchor countdown pill
        Rectangle {
          visible: root.online && root.anchorPillText.length > 0
          radius: height / 2
          color: Qt.alpha(Commons.Color.accent, 0.14)
          implicitWidth: ancLbl.implicitWidth + Style.space(12)
          implicitHeight: ancLbl.implicitHeight + Style.space(6)

          PlainText {
            id: ancLbl
            anchors.centerIn: parent
            text: root.anchorPillText
            font.family: Style.font.family
            font.pixelSize: Style.font.caption
            font.weight: Font.Medium
            color: Commons.Color.accent
          }
        }

        // Sleek icon-only Sync button
        Rectangle {
          visible: root.online
          implicitWidth: Style.space(26)
          implicitHeight: Style.space(26)
          radius: height / 2
          color: syncMa.containsMouse ? Qt.alpha(Commons.Color.popups.text, 0.12) : root.subtleTileBg
          opacity: root.syncBusy ? 0.45 : 1.0

          PlainText {
            anchors.centerIn: parent
            text: root.glyphSync
            font.family: Style.font.family
            font.pixelSize: Style.font.bodySmall
            color: Commons.Color.popups.text
          }

          MouseArea {
            id: syncMa
            anchors.fill: parent
            hoverEnabled: true
            cursorShape: Qt.PointingHandCursor
            onClicked: root.triggerSync()
          }
        }

        // Sleek icon-only Pause/Resume toggle
        Rectangle {
          visible: root.online
          implicitWidth: Style.space(26)
          implicitHeight: Style.space(26)
          radius: height / 2
          color: root.paused
            ? Qt.alpha(Commons.Color.urgent, 0.18)
            : (pauseMa.containsMouse ? Qt.alpha(Commons.Color.popups.text, 0.12) : root.subtleTileBg)

          PlainText {
            anchors.centerIn: parent
            text: root.paused ? root.glyphPlayBtn : root.glyphPauseBtn
            font.family: Style.font.family
            font.pixelSize: Style.font.bodySmall
            color: root.paused ? Commons.Color.urgent : Commons.Color.popups.text
          }

          MouseArea {
            id: pauseMa
            anchors.fill: parent
            hoverEnabled: true
            cursorShape: Qt.PointingHandCursor
            onClicked: root.togglePause()
          }
        }
      }

      // Paused banner if paused
      PlainText {
        visible: root.online && root.paused && root.pausedUntilMs > 0
        text: i18n.t("paused.until").arg(root.formatClock(root.pausedUntilMs))
        font.family: Style.font.family
        font.pixelSize: Style.font.caption
        color: Commons.Color.urgent
        Layout.fillWidth: true
      }

      // Offline hint
      PlainText {
        visible: !root.online
        text: i18n.t("offline.hint")
        font.family: Style.font.family
        font.pixelSize: Style.font.bodySmall
        color: root.mutedText
        wrapMode: Text.WordWrap
        elide: Text.ElideNone
        Layout.fillWidth: true
      }

      // 1.5 MUSE BRIEF (concise 1-2 line commander focus)
      Rectangle {
        visible: root.online && root.museBrief.length > 0
        Layout.fillWidth: true
        implicitHeight: briefPopupCol.implicitHeight + Style.space(16)
        radius: Style.cornerRadius > 0 ? Math.min(Style.cornerRadius, Style.space(10)) : Style.space(10)
        color: Qt.alpha(Commons.Color.accent, 0.09)
        border.color: Qt.alpha(Commons.Color.accent, 0.28)
        border.width: 1

        ColumnLayout {
          id: briefPopupCol
          anchors.left: parent.left
          anchors.right: parent.right
          anchors.top: parent.top
          anchors.margins: Style.space(8)
          spacing: Style.space(3)

          PlainText {
            text: root.museBriefAuthor + " 今日主线"
            font.family: Style.font.family
            font.pixelSize: Style.fontPx(0.76)
            font.weight: Font.DemiBold
            color: Commons.Color.accent
          }

          PlainText {
            text: root.museBrief
            font.family: Style.font.family
            font.pixelSize: Style.font.caption
            color: Commons.Color.popups.text
            wrapMode: Text.WordWrap
            maximumLineCount: 2
            Layout.fillWidth: true
          }
        }
      }

      // 2. TELEMETRY STRIP: 2 balanced metric cards (Active Time + Drift Redline)
      RowLayout {
        visible: root.online
        Layout.fillWidth: true
        spacing: Style.space(8)

        // Left tile: Today Active
        Rectangle {
          Layout.fillWidth: true
          Layout.preferredWidth: 1
          implicitHeight: activeTileCol.implicitHeight + Style.space(18)
          radius: Style.cornerRadius > 0 ? Math.min(Style.cornerRadius, Style.space(10)) : Style.space(10)
          color: root.subtleTileBg
          border.color: root.subtleTileBorder
          border.width: 1

          ColumnLayout {
            id: activeTileCol
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: parent.top
            anchors.margins: Style.space(9)
            spacing: Style.space(3)

            PlainText {
              text: i18n.t("today.label")
              font.family: Style.font.family
              font.pixelSize: Style.font.caption
              color: root.mutedText
            }

            PlainText {
              text: root.activeMs > 0 ? root.compactDuration : i18n.t("today.empty")
              font.family: Style.font.family
              font.pixelSize: Style.fontPx(1.35)
              font.weight: Font.DemiBold
              color: Commons.Color.popups.text
              Layout.fillWidth: true
            }

            PlainText {
              visible: root.deviceBreakdownText.length > 0
              text: root.deviceBreakdownText
              font.family: Style.font.family
              font.pixelSize: Style.fontPx(0.76)
              color: root.mutedText
              Layout.fillWidth: true
            }
          }
        }

        // Right tile: Drift Redline + Wake Clock
        Rectangle {
          Layout.fillWidth: true
          Layout.preferredWidth: 1
          implicitHeight: Math.max(activeTileCol.implicitHeight, driftTileCol.implicitHeight) + Style.space(18)
          radius: Style.cornerRadius > 0 ? Math.min(Style.cornerRadius, Style.space(10)) : Style.space(10)
          color: root.driftExceeded ? Qt.alpha(Commons.Color.urgent, 0.08) : root.subtleTileBg
          border.color: root.driftExceeded ? Qt.alpha(Commons.Color.urgent, 0.35) : root.subtleTileBorder
          border.width: 1

          ColumnLayout {
            id: driftTileCol
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: parent.top
            anchors.margins: Style.space(9)
            spacing: Style.space(4)

            PlainText {
              text: i18n.t("redline.label")
              font.family: Style.font.family
              font.pixelSize: Style.font.caption
              color: root.driftExceeded ? Commons.Color.urgent : root.mutedText
            }

            PlainText {
              text: i18n.t("redline.value").arg(root.driftMin).arg(root.driftLimitMin)
              font.family: Style.font.family
              font.pixelSize: Style.fontPx(1.25)
              font.weight: Font.DemiBold
              color: root.driftExceeded ? Commons.Color.urgent : Commons.Color.popups.text
              Layout.fillWidth: true
            }

            // Mini drift meter
            Rectangle {
              Layout.fillWidth: true
              height: Style.space(3)
              radius: height / 2
              color: Qt.alpha(Commons.Color.popups.text, 0.12)

              Rectangle {
                width: Math.round(parent.width * root.driftRatio)
                height: parent.height
                radius: parent.radius
                color: root.driftExceeded ? Commons.Color.urgent : Commons.Color.accent

                Behavior on width {
                  NumberAnimation {
                    duration: Style.duration(180)
                    easing.type: Easing.Bezier
                    easing.bezierCurve: Style.easeOut
                  }
                }
              }
            }

            PlainText {
              visible: root.wakeClock.length > 0
              text: i18n.t("today.wake").arg(root.wakeClock)
              font.family: Style.font.family
              font.pixelSize: Style.fontPx(0.76)
              color: root.mutedText
              Layout.fillWidth: true
            }
          }
        }
      }

      // 3A. PENDING PROPOSAL BANNER (1-click apply/dismiss)
      Rectangle {
        visible: root.online && root.pendingProposalCount > 0
        Layout.fillWidth: true
        implicitHeight: propCol.implicitHeight + Style.space(18)
        radius: Style.cornerRadius > 0 ? Math.min(Style.cornerRadius, Style.space(10)) : Style.space(10)
        color: Qt.alpha(Commons.Color.accent, 0.10)
        border.color: Qt.alpha(Commons.Color.accent, 0.32)
        border.width: 1

        ColumnLayout {
          id: propCol
          anchors.left: parent.left
          anchors.right: parent.right
          anchors.top: parent.top
          anchors.margins: Style.space(9)
          spacing: Style.space(6)

          PlainText {
            text: i18n.t("proposal.title").arg(root.pendingProposalCount)
            font.family: Style.font.family
            font.pixelSize: Style.font.caption
            font.weight: Font.DemiBold
            color: Commons.Color.accent
          }

          PlainText {
            visible: root.pendingProposalSummary.length > 0
            text: root.pendingProposalSummary
            font.family: Style.font.family
            font.pixelSize: Style.font.caption
            color: Commons.Color.popups.text
            wrapMode: Text.WordWrap
            maximumLineCount: 2
            Layout.fillWidth: true
          }

          RowLayout {
            Layout.fillWidth: true
            spacing: Style.space(6)

            Button {
              Layout.fillWidth: true
              bordered: true
              selected: true
              enabled: !root.actionBusy
              text: i18n.t("proposal.apply")
              foreground: Commons.Color.popups.text
              accent: Commons.Color.accent
              onClicked: root.applyPendingProposal()
            }

            Button {
              bordered: true
              enabled: !root.actionBusy
              text: i18n.t("proposal.reject")
              foreground: Commons.Color.popups.text
              accent: Commons.Color.accent
              onClicked: root.rejectPendingProposal()
            }
          }
        }
      }

      // 3B. HERO "NOW" FOCUS BLOCK + TODAY'S INTERACTIVE BLOCK LIST
      ColumnLayout {
        visible: root.online
        Layout.fillWidth: true
        spacing: Style.space(8)

        // Section header + progress bar
        RowLayout {
          Layout.fillWidth: true
          spacing: Style.space(6)

          PlainText {
            text: i18n.t("orbit.label")
            font.family: Style.font.family
            font.pixelSize: Style.font.caption
            font.weight: Font.Medium
            color: root.mutedText
            Layout.fillWidth: true
          }

          PlainText {
            visible: root.blocksTotalCount > 0
            text: root.blocksDoneCount + " / " + root.blocksTotalCount
            font.family: Style.font.family
            font.pixelSize: Style.font.caption
            font.weight: Font.DemiBold
            color: Commons.Color.popups.text
          }
        }

        Rectangle {
          visible: root.blocksTotalCount > 0
          Layout.fillWidth: true
          height: Style.space(4)
          radius: height / 2
          color: Qt.alpha(Commons.Color.popups.text, 0.10)

          Rectangle {
            width: Math.round(parent.width * root.blockRatio)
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

        // Hero "Now" Focus Card
        Rectangle {
          visible: root.nowBlock !== null
          Layout.fillWidth: true
          implicitHeight: heroRow.implicitHeight + Style.space(18)
          radius: Style.cornerRadius > 0 ? Math.min(Style.cornerRadius, Style.space(10)) : Style.space(10)
          color: Qt.alpha(Commons.Color.accent, 0.09)
          border.color: Qt.alpha(Commons.Color.accent, 0.28)
          border.width: 1

          RowLayout {
            id: heroRow
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: parent.top
            anchors.margins: Style.space(9)
            spacing: Style.space(8)

            ColumnLayout {
              Layout.fillWidth: true
              spacing: Style.space(3)

              RowLayout {
                spacing: Style.space(6)

                Rectangle {
                  radius: height / 2
                  color: Commons.Color.accent
                  implicitWidth: nowTagLbl.implicitWidth + Style.space(10)
                  implicitHeight: nowTagLbl.implicitHeight + Style.space(4)

                  PlainText {
                    id: nowTagLbl
                    anchors.centerIn: parent
                    text: root.nowBlock ? root.slotLabel(root.nowBlock.slot) : i18n.t("orbit.nowTag")
                    font.family: Style.font.family
                    font.pixelSize: Style.fontPx(0.74)
                    font.weight: Font.DemiBold
                    color: Commons.Color.popups.background
                  }
                }

                PlainText {
                  visible: root.nowBlock !== null && root.nowBlock.targetMin > 0
                  text: root.nowBlock ? (root.nowBlock.targetMin + "m") : ""
                  font.family: Style.font.family
                  font.pixelSize: Style.font.caption
                  color: root.mutedText
                }
              }

              PlainText {
                text: root.nowBlock ? root.nowBlock.title : ""
                font.family: Style.font.family
                font.pixelSize: Style.font.bodySmall
                font.weight: Font.DemiBold
                color: Commons.Color.popups.text
                Layout.fillWidth: true
              }

              PlainText {
                visible: root.nowBlock !== null && root.nowBlock.note.length > 0
                text: root.nowBlock ? root.nowBlock.note : ""
                font.family: Style.font.family
                font.pixelSize: Style.fontPx(0.76)
                color: root.mutedText
                Layout.fillWidth: true
              }
            }

            // 1-click Complete pill
            Rectangle {
              Layout.alignment: Qt.AlignVCenter
              radius: height / 2
              color: doneBtnMa.containsMouse ? Qt.darker(Commons.Color.accent, 1.1) : Commons.Color.accent
              implicitWidth: doneBtnLbl.implicitWidth + Style.space(18)
              implicitHeight: Style.space(28)

              PlainText {
                id: doneBtnLbl
                anchors.centerIn: parent
                text: i18n.t("orbit.done")
                font.family: Style.font.family
                font.pixelSize: Style.font.caption
                font.weight: Font.DemiBold
                color: Commons.Color.popups.background
              }

              MouseArea {
                id: doneBtnMa
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: {
                  if (root.nowBlock) root.toggleBlock(root.nowBlock.id, true)
                }
              }
            }
          }
        }

        // All done celebratory calm line
        PlainText {
          visible: root.blocksTotalCount > 0 && root.nowBlock === null
          text: i18n.t("orbit.allDone").arg(root.blocksTotalCount)
          font.family: Style.font.family
          font.pixelSize: Style.font.bodySmall
          font.weight: Font.Medium
          color: Commons.Color.accent
          Layout.fillWidth: true
        }

        // Remaining & completed blocks list (every row clickable!)
        ColumnLayout {
          visible: root.secondaryBlocks.length > 0
          Layout.fillWidth: true
          spacing: Style.space(2)

          Repeater {
            model: root.secondaryBlocks
            delegate: Rectangle {
              id: blkRow
              required property var modelData
              Layout.fillWidth: true
              implicitHeight: Style.space(28)
              radius: Style.space(6)
              color: blkMa.containsMouse ? Qt.alpha(Commons.Color.popups.text, 0.07) : "transparent"

              RowLayout {
                anchors.fill: parent
                anchors.leftMargin: Style.space(6)
                anchors.rightMargin: Style.space(6)
                spacing: Style.space(7)

                Rectangle {
                  implicitWidth: Style.space(14)
                  implicitHeight: Style.space(14)
                  radius: Style.space(4)
                  color: blkRow.modelData.done ? Commons.Color.accent : "transparent"
                  border.color: blkRow.modelData.done ? Commons.Color.accent : Qt.alpha(Commons.Color.popups.text, 0.42)
                  border.width: 1.3

                  PlainText {
                    anchors.centerIn: parent
                    text: blkRow.modelData.done ? "✓" : ""
                    font.family: Style.font.family
                    font.pixelSize: Style.fontPx(0.72)
                    font.weight: Font.Bold
                    color: Commons.Color.popups.background
                  }
                }

                PlainText {
                  text: root.slotLabel(blkRow.modelData.slot)
                  font.family: Style.font.family
                  font.pixelSize: Style.fontPx(0.74)
                  color: root.mutedText
                }

                PlainText {
                  text: blkRow.modelData.title
                  font.family: Style.font.family
                  font.pixelSize: Style.font.caption
                  font.strikeout: blkRow.modelData.done
                  color: blkRow.modelData.done ? root.mutedText : Commons.Color.popups.text
                  Layout.fillWidth: true
                }

                PlainText {
                  visible: blkRow.modelData.targetMin > 0
                  text: blkRow.modelData.targetMin + "m"
                  font.family: Style.font.family
                  font.pixelSize: Style.fontPx(0.74)
                  color: root.mutedText
                }
              }

              MouseArea {
                id: blkMa
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: root.toggleBlock(blkRow.modelData.id, !blkRow.modelData.done)
              }
            }
          }
        }

        // Empty state when no blocks scheduled
        RowLayout {
          visible: root.blocksTotalCount === 0
          Layout.fillWidth: true
          spacing: Style.space(8)

          PlainText {
            text: i18n.t("orbit.empty")
            font.family: Style.font.family
            font.pixelSize: Style.font.caption
            color: root.mutedText
            Layout.fillWidth: true
          }

          Button {
            bordered: true
            enabled: !root.actionBusy
            text: i18n.t("orbit.planDay")
            foreground: Commons.Color.popups.text
            accent: Commons.Color.accent
            onClicked: root.planToday()
          }
        }
      }

      // 4. CLEAN FOOTER: Single primary action button
      Button {
        Layout.fillWidth: true
        bordered: true
        iconText: root.online ? root.glyphOpen : ""
        text: root.online ? i18n.t("action.open") : i18n.t("action.retry")
        foreground: Commons.Color.popups.text
        accent: Commons.Color.accent
        onClicked: {
          if (root.online) root.openWebApp()
          else root.refreshCore()
        }
      }
    }
  }
}
