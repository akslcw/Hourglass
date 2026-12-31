import QtQuick
import QtQuick.Controls
import QtQuick.Controls.Material
import QtQuick.Layouts

ApplicationWindow {
    id: win
    width: 980
    height: 700
    minimumWidth: 680
    minimumHeight: 500
    visible: true
    title: "沙漏 Hourglass"
    color: theme.background

    Material.theme: theme.light ? Material.Light : Material.Dark
    Material.accent: theme.accent
    Material.background: theme.background
    Material.foreground: theme.foreground

    onActiveChanged: backend.setWindowActive(active)

    readonly property bool rightToLeft: Qt.application.layoutDirection === Qt.RightToLeft
    // 0 = 今天 (Today), 1 = 账本 (Ledger/Review), 2 = 蓝图 (Blueprint/Goals), 3 = 设置 (Settings)
    property int currentTab: 0
    onCurrentTabChanged: tabFadeAnim.restart()
    property var selectedApp: null
    property bool sayMuseMode: false
    property bool goalComposerOpen: false
    readonly property color horoBlue: theme.light ? "#2563EB" : "#3B82F6"
    readonly property color horoGreen: theme.light ? "#10B981" : "#34D399"
    readonly property color horoAmber: theme.light ? "#D97706" : "#F59E0B"
    readonly property color horoRed: "#E5484D"
    readonly property color surfaceColor: theme.colors.lighter_background || (theme.light ? "#FCFCFD" : "#14171C")
    readonly property color borderColor: theme.colors.selection || (theme.light ? "#E6E8EC" : "#252A34")
    readonly property color mutedColor: theme.colors.muted || Qt.rgba(theme.foreground.r, theme.foreground.g, theme.foreground.b, 0.58)
    readonly property bool typing: addTaskDialog.opened || importDialog.opened || aiPopup.opened || clearGoalsDialog.opened || (activeFocusItem instanceof TextInput) || (activeFocusItem instanceof TextEdit)

    readonly property var actionableBlocks: {
        var out = []
        var list = backend.dailyBlocks || []
        for (var i = 0; i < list.length; i++) {
            if (list[i].status !== "reported_off") out.push(list[i])
        }
        return out
    }
    readonly property var todoBlocks: {
        var out = []
        for (var i = 0; i < actionableBlocks.length; i++) {
            if (!actionableBlocks[i].done) out.push(actionableBlocks[i])
        }
        return out
    }
    readonly property var doneBlocks: {
        var out = []
        for (var i = 0; i < actionableBlocks.length; i++) {
            if (actionableBlocks[i].done) out.push(actionableBlocks[i])
        }
        return out
    }
    readonly property var nowBlock: todoBlocks.length > 0 ? todoBlocks[0] : null
    readonly property var restTodoBlocks: todoBlocks.length > 1 ? todoBlocks.slice(1) : []

    Shortcut { sequence: "1"; enabled: !win.typing; onActivated: win.currentTab = 0 }
    Shortcut { sequence: "2"; enabled: !win.typing; onActivated: win.currentTab = 1 }
    Shortcut { sequence: "3"; enabled: !win.typing; onActivated: win.currentTab = 2 }
    Shortcut { sequence: "4"; enabled: !win.typing; onActivated: win.currentTab = 3 }
    Shortcut { sequence: "A"; enabled: !win.typing; onActivated: { backend.loadReview(); aiPopup.open() } }
    Shortcut { sequence: "["; enabled: !win.typing; onActivated: backend.stepDate(-1) }
    Shortcut { sequence: "]"; enabled: !win.typing && !backend.isToday; onActivated: backend.stepDate(1) }
    Shortcut { sequence: "R"; enabled: !win.typing; onActivated: backend.syncNow(false) }
    Shortcut { sequence: "Space"; enabled: !win.typing; onActivated: backend.togglePause() }
    Shortcut { sequence: ","; enabled: !win.typing; onActivated: win.currentTab = 3 }
    Shortcut { sequence: "?"; enabled: !win.typing; onActivated: helpPopup.opened ? helpPopup.close() : helpPopup.open() }
    Shortcut { sequence: "Escape"; enabled: detailPopup.opened || helpPopup.opened || addTaskDialog.opened || importDialog.opened || aiPopup.opened; onActivated: { detailPopup.close(); helpPopup.close(); addTaskDialog.close(); importDialog.close(); aiPopup.close(); } }
    Shortcut { sequence: "Q"; enabled: !win.typing; onActivated: Qt.quit() }

    Item {
        anchors.fill: parent
        LayoutMirroring.enabled: win.rightToLeft
        LayoutMirroring.childrenInherit: true

        ColumnLayout {
            anchors.fill: parent
            spacing: 0

            // Top bar
            Rectangle {
                Layout.fillWidth: true
                Layout.preferredHeight: 56
                color: theme.background

                RowLayout {
                    anchors.fill: parent
                    anchors.leftMargin: 20
                    anchors.rightMargin: 20
                    spacing: 12

                    // View switcher: 今天 / 账本 / 蓝图 / 设置
                    RowLayout {
                        spacing: 6
                        Repeater {
                            model: [
                                { idx: 0, label: qsTr("今天") },
                                { idx: 1, label: qsTr("账本") },
                                { idx: 2, label: qsTr("蓝图") },
                                { idx: 3, label: qsTr("设置") }
                            ]
                            delegate: Rectangle {
                                required property var modelData
                                readonly property bool active: win.currentTab === modelData.idx
                                implicitWidth: tabLbl.implicitWidth + 24
                                implicitHeight: 32
                                radius: Math.min(8, theme.radius > 0 ? theme.radius : 8)
                                color: active ? theme.accent : "transparent"

                                Label {
                                    id: tabLbl
                                    anchors.centerIn: parent
                                    text: modelData.label
                                    font.pixelSize: 13
                                    font.bold: active
                                    color: active ? theme.accentForeground : win.mutedColor
                                }
                                MouseArea {
                                    anchors.fill: parent
                                    cursorShape: Qt.PointingHandCursor
                                    onClicked: win.currentTab = modelData.idx
                                }
                            }
                        }
                    }

                    Item { Layout.fillWidth: true }

                    // Date stepper
                    RowLayout {
                        spacing: 4
                        ToolButton {
                            text: "‹"
                            focusPolicy: Qt.NoFocus
                            onClicked: backend.stepDate(-1)
                        }
                        Label {
                            text: backend.dateLabel
                            font.pixelSize: 13
                            font.bold: true
                            color: theme.foreground
                            MouseArea {
                                anchors.fill: parent
                                cursorShape: Qt.PointingHandCursor
                                onClicked: backend.goToday()
                            }
                        }
                        ToolButton {
                            text: "›"
                            enabled: !backend.isToday
                            focusPolicy: Qt.NoFocus
                            onClicked: backend.stepDate(1)
                        }
                    }

                    Item { Layout.fillWidth: true }

                    // Sync status pill + Pause + Settings
                    RowLayout {
                        spacing: 8

                        Rectangle {
                            implicitWidth: syncRow.implicitWidth + 16
                            implicitHeight: 28
                            radius: Math.min(14, theme.radius > 0 ? theme.radius : 14)
                            color: win.surfaceColor
                            border.color: win.borderColor
                            border.width: 1

                            RowLayout {
                                id: syncRow
                                anchors.centerIn: parent
                                spacing: 6
                                Rectangle {
                                    implicitWidth: 7
                                    implicitHeight: 7
                                    radius: 4
                                    color: !backend.reachable || backend.remoteLastError.length > 0
                                        ? "#D9534F"
                                        : (backend.syncing ? theme.accent : "#3B9A62")
                                }
                                Label {
                                    text: backend.syncing ? qsTr("同步中…") : backend.remoteSyncStatus
                                    font.pixelSize: 11
                                    color: win.mutedColor
                                }
                            }
                            MouseArea {
                                anchors.fill: parent
                                cursorShape: Qt.PointingHandCursor
                                onClicked: backend.syncNow(false)
                            }
                        }

                        Rectangle {
                            implicitWidth: pauseLbl.implicitWidth + 16
                            implicitHeight: 28
                            radius: Math.min(8, theme.radius > 0 ? theme.radius : 8)
                            color: backend.paused ? theme.accent : win.surfaceColor
                            border.color: backend.paused ? theme.accent : win.borderColor
                            border.width: 1
                            Label {
                                id: pauseLbl
                                anchors.centerIn: parent
                                text: backend.paused ? qsTr("已暂停") : qsTr("记录中")
                                font.pixelSize: 11
                                color: backend.paused ? theme.accentForeground : theme.foreground
                            }
                            MouseArea {
                                anchors.fill: parent
                                cursorShape: Qt.PointingHandCursor
                                onClicked: backend.togglePause()
                            }
                        }

                        Rectangle {
                            implicitWidth: aiBtnLbl.implicitWidth + 16
                            implicitHeight: 28
                            radius: Math.min(8, theme.radius > 0 ? theme.radius : 8)
                            color: win.surfaceColor
                            border.color: theme.accent
                            border.width: 1
                            Label {
                                id: aiBtnLbl
                                anchors.centerIn: parent
                                text: qsTr("✦ AI")
                                font.pixelSize: 11
                                font.bold: true
                                color: theme.accent
                            }
                            MouseArea {
                                anchors.fill: parent
                                cursorShape: Qt.PointingHandCursor
                                onClicked: {
                                    backend.loadReview()
                                    aiPopup.open()
                                }
                            }
                        }
                    }
                }

                Rectangle {
                    anchors.left: parent.left
                    anchors.right: parent.right
                    anchors.bottom: parent.bottom
                    height: 1
                    color: win.borderColor
                    opacity: 0.6
                }
            }

            // Toast bar (only visible when statusText non-empty)
            Rectangle {
                Layout.fillWidth: true
                Layout.preferredHeight: backend.statusText.length > 0 ? 32 : 0
                visible: backend.statusText.length > 0
                color: theme.accent
                Label {
                    anchors.centerIn: parent
                    text: backend.statusText
                    font.pixelSize: 12
                    color: theme.accentForeground
                }
            }

            // Main content pages (in-plane 170ms fade transition)
            NumberAnimation {
                id: tabFadeAnim
                target: mainStack
                property: "opacity"
                from: 0.35
                to: 1.0
                duration: 170
                easing.type: Easing.OutCubic
            }

            StackLayout {
                id: mainStack
                Layout.fillWidth: true
                Layout.fillHeight: true
                currentIndex: win.currentTab

                // ============================================================
                // PAGE 0: 今天 (v0.7.0 Orbit — Status + Now + Todos + Say)
                // ============================================================
                Item {
                    ScrollView {
                        anchors.fill: parent
                        contentWidth: availableWidth
                        clip: true

                        ColumnLayout {
                            width: Math.min(740, parent.width - 48)
                            anchors.horizontalCenter: parent.horizontalCenter
                            spacing: 14

                            Item { Layout.preferredHeight: 12 }

                            // 1. Horological Minimalism Card (3-Ring Dial + Metrics + 04:00-04:00 Strip)
                            Rectangle {
                                Layout.fillWidth: true
                                implicitHeight: horoRow.implicitHeight + 32
                                radius: 14
                                color: win.surfaceColor
                                border.color: win.borderColor
                                border.width: 1

                                RowLayout {
                                    id: horoRow
                                    anchors.left: parent.left
                                    anchors.right: parent.right
                                    anchors.top: parent.top
                                    anchors.margins: 16
                                    spacing: 20

                                    // Apple Watch 3-Ring Canvas
                                    Canvas {
                                        id: dialCanvas
                                        Layout.preferredWidth: 82
                                        Layout.preferredHeight: 82
                                        property real driftRatio: backend.driftLimitMin > 0 ? Math.min(1, backend.driftMin / backend.driftLimitMin) : 0
                                        property real taskRatio: win.actionableBlocks.length > 0 ? Math.min(1, win.doneBlocks.length / win.actionableBlocks.length) : 0
                                        property real focusRatio: Math.min(1, backend.activeMs / (6 * 3600 * 1000))
                                        onDriftRatioChanged: requestPaint()
                                        onTaskRatioChanged: requestPaint()
                                        onFocusRatioChanged: requestPaint()
                                        onPaint: {
                                            var ctx = getContext("2d")
                                            ctx.clearRect(0, 0, width, height)
                                            var cx = width / 2, cy = height / 2
                                            var rings = [
                                                { r: 35, ratio: driftRatio, col: win.horoRed },
                                                { r: 25.5, ratio: taskRatio, col: win.horoGreen },
                                                { r: 16, ratio: focusRatio, col: win.horoBlue }
                                            ]
                                            ctx.lineWidth = 6.5
                                            ctx.lineCap = "round"
                                            for (var i = 0; i < rings.length; i++) {
                                                var rg = rings[i]
                                                ctx.beginPath()
                                                ctx.strokeStyle = Qt.alpha(rg.col, 0.16)
                                                ctx.arc(cx, cy, rg.r, 0, Math.PI * 2)
                                                ctx.stroke()

                                                ctx.beginPath()
                                                ctx.strokeStyle = rg.col
                                                var sweep = Math.max(0.18, rg.ratio * Math.PI * 2)
                                                ctx.arc(cx, cy, rg.r, -Math.PI / 2, -Math.PI / 2 + sweep)
                                                ctx.stroke()
                                            }
                                        }
                                    }

                                    // 2x2 Tabular Metrics
                                    GridLayout {
                                        columns: 2
                                        columnSpacing: 20
                                        rowSpacing: 6
                                        Layout.preferredWidth: 180

                                        Label { text: qsTr("专注"); font.pixelSize: 12; color: win.mutedColor }
                                        Label { text: backend.activeLabel; font.pixelSize: 13; font.bold: true; color: theme.foreground; Layout.alignment: Qt.AlignRight }

                                        Label { text: qsTr("推进"); font.pixelSize: 12; color: win.mutedColor }
                                        Label { text: qsTr("%1/%2 格").arg(win.doneBlocks.length).arg(win.actionableBlocks.length); font.pixelSize: 13; font.bold: true; color: theme.foreground; Layout.alignment: Qt.AlignRight }

                                        Label { text: qsTr("偏航"); font.pixelSize: 12; color: win.mutedColor }
                                        Label {
                                            text: qsTr("%1/%2m").arg(backend.driftMin).arg(backend.driftLimitMin)
                                            font.pixelSize: 13
                                            font.bold: true
                                            color: backend.driftExceeded ? win.horoRed : theme.foreground
                                            Layout.alignment: Qt.AlignRight
                                        }

                                        Label { text: qsTr("起床"); font.pixelSize: 12; color: win.mutedColor }
                                        Label {
                                            text: backend.wakeClock.length > 0 ? backend.wakeClock : "--:--"
                                            font.pixelSize: 13
                                            font.bold: true
                                            color: backend.wakeExceeded ? win.horoRed : theme.foreground
                                            Layout.alignment: Qt.AlignRight
                                        }
                                    }

                                    // 04:00-04:00 Cron-style Physiological Strip
                                    ColumnLayout {
                                        Layout.fillWidth: true
                                        spacing: 6

                                        RowLayout {
                                            Layout.fillWidth: true
                                            Label { text: qsTr("生理日 04:00–04:00"); font.pixelSize: 11; color: win.mutedColor }
                                            Item { Layout.fillWidth: true }
                                            Label {
                                                visible: backend.nextAnchorText.length > 0
                                                text: backend.nextAnchorText
                                                font.pixelSize: 11
                                                font.bold: true
                                                color: win.horoBlue
                                                MouseArea {
                                                    anchors.fill: parent
                                                    cursorShape: Qt.PointingHandCursor
                                                    onClicked: win.currentTab = 2
                                                }
                                            }
                                        }

                                        Rectangle {
                                            Layout.fillWidth: true
                                            height: 22
                                            radius: 6
                                            color: Qt.rgba(theme.foreground.r, theme.foreground.g, theme.foreground.b, 0.08)

                                            property real nowFrac: {
                                                var d = new Date()
                                                var mins = ((d.getHours() - 4 + 24) % 24) * 60 + d.getMinutes()
                                                return Math.max(0.03, Math.min(0.97, mins / 1440))
                                            }

                                            Rectangle {
                                                x: parent.width * 0.18
                                                y: 3
                                                height: parent.height - 6
                                                width: Math.max(10, Math.min(parent.width * (parent.nowFrac - 0.18), parent.width * dialCanvas.focusRatio * 0.6))
                                                radius: 4
                                                color: win.horoBlue
                                            }

                                            Rectangle {
                                                x: parent.width * parent.nowFrac - 1
                                                y: -3
                                                width: 2
                                                height: parent.height + 6
                                                color: win.horoRed
                                            }
                                        }

                                        RowLayout {
                                            Layout.fillWidth: true
                                            Repeater {
                                                model: ["04", "08", "12", "16", "20", "00", "04"]
                                                delegate: Label {
                                                    required property string modelData
                                                    required property int index
                                                    text: modelData
                                                    font.pixelSize: 10
                                                    color: win.mutedColor
                                                    Layout.fillWidth: index < 6
                                                }
                                            }
                                        }
                                    }
                                }
                            }

                            // 1.3 Muse 60s Waiting Banner
                            Rectangle {
                                Layout.fillWidth: true
                                visible: backend.waitingMuse
                                implicitHeight: 38
                                radius: 10
                                color: Qt.alpha(win.horoBlue, 0.12)
                                border.color: Qt.alpha(win.horoBlue, 0.35)
                                RowLayout {
                                    anchors.fill: parent
                                    anchors.leftMargin: 12
                                    anchors.rightMargin: 12
                                    Label {
                                        Layout.fillWidth: true
                                        text: qsTr("已交给 Muse，正在等待响应（约 30 秒，每 5 秒自动刷新）…")
                                        font.pixelSize: 12
                                        color: theme.foreground
                                    }
                                    Label {
                                        text: qsTr("停止")
                                        font.pixelSize: 12
                                        font.bold: true
                                        color: win.horoBlue
                                        MouseArea {
                                            anchors.fill: parent
                                            cursorShape: Qt.PointingHandCursor
                                            onClicked: backend.stopMusePoll()
                                        }
                                    }
                                }
                            }

                            // 1.4 Pinned Muse Brief ("Muse 今日主线")
                            Rectangle {
                                Layout.fillWidth: true
                                visible: backend.museBrief.length > 0
                                implicitHeight: briefCol.implicitHeight + 24
                                radius: 12
                                color: Qt.alpha(win.horoBlue, 0.08)
                                border.color: Qt.alpha(win.horoBlue, 0.28)
                                ColumnLayout {
                                    id: briefCol
                                    anchors.left: parent.left
                                    anchors.right: parent.right
                                    anchors.top: parent.top
                                    anchors.margins: 12
                                    spacing: 4
                                    Label {
                                        text: qsTr("%1 今日主线").arg(backend.museBriefAuthor)
                                        font.pixelSize: 11
                                        font.bold: true
                                        color: win.horoBlue
                                    }
                                    Label {
                                        Layout.fillWidth: true
                                        text: backend.museBrief
                                        font.pixelSize: 13
                                        wrapMode: Text.WordWrap
                                        color: theme.foreground
                                    }
                                }
                            }

                            // 1.5 In-Place Today Muse Reply Card
                            Rectangle {
                                Layout.fillWidth: true
                                visible: backend.todayMuseReply.length > 0
                                implicitHeight: todayReplyCol.implicitHeight + 24
                                radius: 12
                                color: Qt.alpha(win.horoBlue, 0.11)
                                border.color: Qt.alpha(win.horoBlue, 0.4)
                                ColumnLayout {
                                    id: todayReplyCol
                                    anchors.left: parent.left
                                    anchors.right: parent.right
                                    anchors.top: parent.top
                                    anchors.margins: 12
                                    spacing: 6
                                    RowLayout {
                                        Layout.fillWidth: true
                                        Label {
                                            text: qsTr("%1 回信").arg(backend.todayMuseReplyAuthor)
                                            font.pixelSize: 12
                                            font.bold: true
                                            color: win.horoBlue
                                        }
                                        Item { Layout.fillWidth: true }
                                        Label {
                                            text: qsTr("回复")
                                            font.pixelSize: 12
                                            font.bold: true
                                            color: win.horoBlue
                                            MouseArea {
                                                anchors.fill: parent
                                                cursorShape: Qt.PointingHandCursor
                                                onClicked: {
                                                    win.sayMuseMode = true
                                                    v7SayInput.forceActiveFocus()
                                                }
                                            }
                                        }
                                        Item { Layout.preferredWidth: 10 }
                                        Label {
                                            text: qsTr("知道了")
                                            font.pixelSize: 12
                                            color: win.mutedColor
                                            MouseArea {
                                                anchors.fill: parent
                                                cursorShape: Qt.PointingHandCursor
                                                onClicked: backend.dismissMuseReply("today")
                                            }
                                        }
                                    }
                                    Label {
                                        Layout.fillWidth: true
                                        text: backend.todayMuseReply
                                        font.pixelSize: 13
                                        wrapMode: Text.WordWrap
                                        color: theme.foreground
                                    }
                                }
                            }

                            // 2. Scoped Today Proposals (never mixes blueprint proposals)
                            Repeater {
                                model: backend.todayProposals
                                delegate: Rectangle {
                                    id: v7PropCard
                                    required property var modelData
                                    Layout.fillWidth: true
                                    implicitHeight: v7PropCol.implicitHeight + 28
                                    radius: Math.min(14, theme.radius > 0 ? theme.radius : 12)
                                    color: theme.selectionBackground
                                    border.color: theme.accent
                                    border.width: 1

                                    ColumnLayout {
                                        id: v7PropCol
                                        anchors.left: parent.left
                                        anchors.right: parent.right
                                        anchors.top: parent.top
                                        anchors.margins: 14
                                        spacing: 10

                                        Label {
                                            text: qsTr("%1 草案（待确认）").arg(v7PropCard.modelData.authorLabel)
                                            font.pixelSize: 12
                                            font.bold: true
                                            color: theme.accent
                                        }
                                        Label {
                                            Layout.fillWidth: true
                                            text: v7PropCard.modelData.summary
                                            font.pixelSize: 13
                                            wrapMode: Text.WordWrap
                                            color: theme.foreground
                                        }
                                        Repeater {
                                            model: v7PropCard.modelData.previewOps || []
                                            delegate: RowLayout {
                                                required property var modelData
                                                Layout.fillWidth: true
                                                spacing: 8
                                                Label {
                                                    text: modelData.slotLabel
                                                    font.pixelSize: 11
                                                    font.bold: true
                                                    color: theme.accent
                                                }
                                                Label {
                                                    Layout.fillWidth: true
                                                    text: modelData.title
                                                    font.pixelSize: 13
                                                    color: theme.foreground
                                                    elide: Text.ElideRight
                                                }
                                                Label {
                                                    visible: (modelData.targetMin || 0) > 0
                                                    text: modelData.targetMin + "m"
                                                    font.pixelSize: 11
                                                    color: win.mutedColor
                                                }
                                            }
                                        }
                                        RowLayout {
                                            spacing: 8
                                            Rectangle {
                                                implicitWidth: v7AppLbl.implicitWidth + 24
                                                implicitHeight: 30
                                                radius: 15
                                                color: theme.accent
                                                Label {
                                                    id: v7AppLbl
                                                    anchors.centerIn: parent
                                                    text: qsTr("确认并应用")
                                                    font.pixelSize: 12
                                                    font.bold: true
                                                    color: theme.accentForeground
                                                }
                                                MouseArea {
                                                    anchors.fill: parent
                                                    cursorShape: Qt.PointingHandCursor
                                                    onClicked: backend.applyProposal(v7PropCard.modelData.id)
                                                }
                                            }
                                            Rectangle {
                                                implicitWidth: v7RejLbl.implicitWidth + 20
                                                implicitHeight: 30
                                                radius: 15
                                                color: theme.background
                                                border.color: win.borderColor
                                                Label {
                                                    id: v7RejLbl
                                                    anchors.centerIn: parent
                                                    text: qsTr("暂不")
                                                    font.pixelSize: 12
                                                    color: win.mutedColor
                                                }
                                                MouseArea {
                                                    anchors.fill: parent
                                                    cursorShape: Qt.PointingHandCursor
                                                    onClicked: backend.rejectProposal(v7PropCard.modelData.id)
                                                }
                                            }
                                            Item { Layout.fillWidth: true }
                                        }
                                    }
                                }
                            }

                            // 3. Elevated "现在" Focus Card (or Empty-State "帮我排今天")
                            Rectangle {
                                Layout.fillWidth: true
                                visible: win.nowBlock !== null
                                implicitHeight: nowCol.implicitHeight + 32
                                radius: Math.min(16, theme.radius > 0 ? theme.radius : 14)
                                color: win.surfaceColor
                                border.color: win.borderColor
                                border.width: 1

                                ColumnLayout {
                                    id: nowCol
                                    anchors.left: parent.left
                                    anchors.right: parent.right
                                    anchors.top: parent.top
                                    anchors.margins: 16
                                    spacing: 10

                                    RowLayout {
                                        Layout.fillWidth: true
                                        Rectangle {
                                            implicitWidth: nSlotLbl.implicitWidth + 16
                                            implicitHeight: 22
                                            radius: 11
                                            color: theme.selectionBackground
                                            Label {
                                                id: nSlotLbl
                                                anchors.centerIn: parent
                                                text: win.nowBlock ? win.nowBlock.slotLabel : ""
                                                font.pixelSize: 11
                                                font.bold: true
                                                color: theme.accent
                                            }
                                        }
                                        Item { Layout.fillWidth: true }
                                        Label {
                                            visible: win.nowBlock && (win.nowBlock.targetMin || 0) > 0
                                            text: win.nowBlock && (win.nowBlock.actualMin || 0) > 0
                                                ? qsTr("已投入 %1m / %2m").arg(win.nowBlock.actualMin).arg(win.nowBlock.targetMin)
                                                : ((win.nowBlock ? win.nowBlock.targetMin : 0) + "m")
                                            font.pixelSize: 12
                                            color: win.mutedColor
                                        }
                                    }

                                    Label {
                                        Layout.fillWidth: true
                                        text: win.nowBlock ? win.nowBlock.title : ""
                                        font.pixelSize: 20
                                        font.bold: true
                                        wrapMode: Text.WordWrap
                                        color: theme.foreground
                                    }

                                    Label {
                                        visible: win.nowBlock && (win.nowBlock.note || "").length > 0
                                        Layout.fillWidth: true
                                        text: win.nowBlock ? (win.nowBlock.note || "") : ""
                                        font.pixelSize: 12
                                        color: win.mutedColor
                                        wrapMode: Text.WordWrap
                                    }

                                    Rectangle {
                                        visible: win.nowBlock && (win.nowBlock.targetMin || 0) > 0
                                        Layout.fillWidth: true
                                        Layout.preferredHeight: 5
                                        radius: 3
                                        color: win.borderColor
                                        Rectangle {
                                            width: win.nowBlock && win.nowBlock.targetMin > 0
                                                ? Math.min(parent.width, parent.width * (win.nowBlock.actualMin / win.nowBlock.targetMin))
                                                : 0
                                            height: parent.height
                                            radius: 3
                                            color: theme.accent
                                        }
                                    }

                                    RowLayout {
                                        spacing: 8
                                        Rectangle {
                                            implicitWidth: doneBtnLbl.implicitWidth + 28
                                            implicitHeight: 32
                                            radius: 16
                                            color: theme.accent
                                            Label {
                                                id: doneBtnLbl
                                                anchors.centerIn: parent
                                                text: qsTr("完成")
                                                font.pixelSize: 13
                                                font.bold: true
                                                color: theme.accentForeground
                                            }
                                            MouseArea {
                                                anchors.fill: parent
                                                cursorShape: Qt.PointingHandCursor
                                                onClicked: if (win.nowBlock) backend.toggleDailyBlock(win.nowBlock.id, win.nowBlock.status)
                                            }
                                        }
                                        Rectangle {
                                            implicitWidth: carryLbl.implicitWidth + 20
                                            implicitHeight: 32
                                            radius: 16
                                            color: theme.background
                                            border.color: win.borderColor
                                            Label {
                                                id: carryLbl
                                                anchors.centerIn: parent
                                                text: qsTr("顺延明天")
                                                font.pixelSize: 12
                                                color: win.mutedColor
                                            }
                                            MouseArea {
                                                anchors.fill: parent
                                                cursorShape: Qt.PointingHandCursor
                                                onClicked: if (win.nowBlock) backend.triageBlock(win.nowBlock.id, "carry")
                                            }
                                        }
                                        Rectangle {
                                            implicitWidth: repLbl.implicitWidth + 20
                                            implicitHeight: 32
                                            radius: 16
                                            color: theme.background
                                            border.color: win.borderColor
                                            Label {
                                                id: repLbl
                                                anchors.centerIn: parent
                                                text: qsTr("报备")
                                                font.pixelSize: 12
                                                color: win.mutedColor
                                            }
                                            MouseArea {
                                                anchors.fill: parent
                                                cursorShape: Qt.PointingHandCursor
                                                onClicked: if (win.nowBlock) backend.triageBlock(win.nowBlock.id, "report")
                                            }
                                        }
                                        Item { Layout.fillWidth: true }
                                    }
                                }
                            }

                            Rectangle {
                                Layout.fillWidth: true
                                visible: win.nowBlock === null && backend.pendingProposals.length === 0
                                implicitHeight: emptyOrbCol.implicitHeight + 36
                                radius: Math.min(16, theme.radius > 0 ? theme.radius : 14)
                                color: win.surfaceColor
                                border.color: win.borderColor
                                border.width: 1

                                ColumnLayout {
                                    id: emptyOrbCol
                                    anchors.left: parent.left
                                    anchors.right: parent.right
                                    anchors.top: parent.top
                                    anchors.margins: 18
                                    spacing: 8

                                    Label {
                                        text: win.actionableBlocks.length > 0 ? qsTr("今天的推进格已全部完成") : qsTr("今天还没有排推进格")
                                        font.pixelSize: 16
                                        font.bold: true
                                        color: theme.foreground
                                    }
                                    Label {
                                        text: win.actionableBlocks.length > 0 ? qsTr("剩下的时间放心休息，23:30 对账见。") : qsTr("从阶段蓝图切出今天的弹性推进格，确认后再开始。")
                                        font.pixelSize: 13
                                        color: win.mutedColor
                                        wrapMode: Text.WordWrap
                                        Layout.fillWidth: true
                                    }
                                    Rectangle {
                                        visible: win.actionableBlocks.length === 0
                                        implicitWidth: planDayBtnLbl.implicitWidth + 28
                                        implicitHeight: 32
                                        radius: 16
                                        color: theme.accent
                                        Layout.topMargin: 4
                                        Label {
                                            id: planDayBtnLbl
                                            anchors.centerIn: parent
                                            text: backend.orbitBusy ? qsTr("生成中…") : qsTr("帮我排今天")
                                            font.pixelSize: 12
                                            font.bold: true
                                            color: theme.accentForeground
                                        }
                                        MouseArea {
                                            anchors.fill: parent
                                            cursorShape: Qt.PointingHandCursor
                                            enabled: !backend.orbitBusy
                                            onClicked: backend.planDay()
                                        }
                                    }
                                }
                            }

                            // 4. Compact remaining & done blocks
                            Repeater {
                                model: win.restTodoBlocks.concat(win.doneBlocks)
                                delegate: Rectangle {
                                    required property var modelData
                                    Layout.fillWidth: true
                                    implicitHeight: 42
                                    radius: Math.min(12, theme.radius > 0 ? theme.radius : 10)
                                    color: win.surfaceColor
                                    border.color: win.borderColor
                                    opacity: modelData.done ? 0.58 : 1.0

                                    RowLayout {
                                        anchors.fill: parent
                                        anchors.leftMargin: 12
                                        anchors.rightMargin: 12
                                        spacing: 10
                                        Rectangle {
                                            implicitWidth: 18
                                            implicitHeight: 18
                                            radius: 5
                                            color: modelData.done ? theme.accent : "transparent"
                                            border.color: modelData.done ? theme.accent : win.mutedColor
                                            border.width: 1.5
                                            Label {
                                                anchors.centerIn: parent
                                                text: modelData.done ? "✓" : ""
                                                font.pixelSize: 11
                                                color: theme.accentForeground
                                            }
                                        }
                                        Label {
                                            text: modelData.slotLabel
                                            font.pixelSize: 11
                                            color: win.mutedColor
                                        }
                                        Label {
                                            Layout.fillWidth: true
                                            text: modelData.title
                                            font.pixelSize: 13
                                            font.strikeout: modelData.done
                                            elide: Text.ElideRight
                                            color: theme.foreground
                                        }
                                        Label {
                                            visible: (modelData.targetMin || 0) > 0
                                            text: modelData.targetMin + "m"
                                            font.pixelSize: 11
                                            color: win.mutedColor
                                        }
                                    }
                                    MouseArea {
                                        anchors.fill: parent
                                        cursorShape: Qt.PointingHandCursor
                                        onClicked: backend.toggleDailyBlock(modelData.id, modelData.status)
                                    }
                                }
                            }

                            // 5. Unscheduled Todo Pool (for Muse)
                            Rectangle {
                                Layout.fillWidth: true
                                visible: backend.unscheduledTodos.length > 0
                                implicitHeight: todoPoolCol.implicitHeight + 28
                                radius: Math.min(14, theme.radius > 0 ? theme.radius : 12)
                                color: win.surfaceColor
                                border.color: win.borderColor

                                ColumnLayout {
                                    id: todoPoolCol
                                    anchors.left: parent.left
                                    anchors.right: parent.right
                                    anchors.top: parent.top
                                    anchors.margins: 14
                                    spacing: 8

                                    RowLayout {
                                        Layout.fillWidth: true
                                        Label {
                                            text: qsTr("待办池（%1）").arg(backend.unscheduledTodos.length)
                                            font.pixelSize: 12
                                            font.bold: true
                                            color: theme.foreground
                                        }
                                        Item { Layout.fillWidth: true }
                                        Label {
                                            text: qsTr("Muse 会自动排进空闲时间")
                                            font.pixelSize: 11
                                            color: win.mutedColor
                                        }
                                    }

                                    Repeater {
                                        model: backend.unscheduledTodos
                                        delegate: RowLayout {
                                            required property var modelData
                                            Layout.fillWidth: true
                                            spacing: 8
                                            Rectangle {
                                                implicitWidth: 16
                                                implicitHeight: 16
                                                radius: 4
                                                color: "transparent"
                                                border.color: win.mutedColor
                                                border.width: 1.5
                                                MouseArea {
                                                    anchors.fill: parent
                                                    cursorShape: Qt.PointingHandCursor
                                                    onClicked: backend.toggleDailyBlock(modelData.id, "todo")
                                                }
                                            }
                                            Label {
                                                Layout.fillWidth: true
                                                text: modelData.title
                                                font.pixelSize: 13
                                                color: theme.foreground
                                                elide: Text.ElideRight
                                            }
                                        }
                                    }
                                }
                            }

                            // 6. 1-line Mirror Summary -> jumps to Tab 1 (回看)
                            Rectangle {
                                Layout.fillWidth: true
                                implicitHeight: 46
                                radius: Math.min(14, theme.radius > 0 ? theme.radius : 12)
                                color: win.surfaceColor
                                border.color: win.borderColor
                                RowLayout {
                                    anchors.fill: parent
                                    anchors.leftMargin: 16
                                    anchors.rightMargin: 16
                                    spacing: 10
                                    Label { text: qsTr("今日概况"); font.pixelSize: 12; color: win.mutedColor }
                                    Label { text: backend.activeLabel; font.pixelSize: 14; font.bold: true; color: theme.foreground }
                                    Label {
                                        visible: backend.wakeClock.length > 0
                                        text: qsTr("起床 %1").arg(backend.wakeClock)
                                        font.pixelSize: 12
                                        color: backend.wakeExceeded ? "#E06D5E" : win.mutedColor
                                    }
                                    Item { Layout.fillWidth: true }
                                    Label { text: qsTr("查看明细 ›"); font.pixelSize: 12; color: win.mutedColor }
                                }
                                MouseArea {
                                    anchors.fill: parent
                                    cursorShape: Qt.PointingHandCursor
                                    onClicked: win.currentTab = 1
                                }
                            }

                            // 7. Inline Mentor Reply (from Say bar question)
                            Rectangle {
                                Layout.fillWidth: true
                                visible: backend.sayReply.length > 0
                                implicitHeight: sayRepCol.implicitHeight + 24
                                radius: 12
                                color: win.surfaceColor
                                border.color: theme.accent
                                ColumnLayout {
                                    id: sayRepCol
                                    anchors.left: parent.left
                                    anchors.right: parent.right
                                    anchors.top: parent.top
                                    anchors.margins: 12
                                    spacing: 6
                                    RowLayout {
                                        Layout.fillWidth: true
                                        Label {
                                            text: qsTr("导师回复")
                                            font.pixelSize: 12
                                            font.bold: true
                                            color: theme.accent
                                        }
                                        Item { Layout.fillWidth: true }
                                        Label {
                                            text: qsTr("关闭")
                                            font.pixelSize: 11
                                            color: win.mutedColor
                                            MouseArea {
                                                anchors.fill: parent
                                                cursorShape: Qt.PointingHandCursor
                                                onClicked: backend.clearSayReply()
                                            }
                                        }
                                    }
                                    Label {
                                        Layout.fillWidth: true
                                        text: backend.sayReply
                                        font.pixelSize: 13
                                        wrapMode: Text.WordWrap
                                        color: theme.foreground
                                    }
                                }
                            }

                            // 8. Unified Single "说一句" Input Bar with one-click @Muse toggle
                            Rectangle {
                                Layout.fillWidth: true
                                implicitHeight: 50
                                radius: 14
                                color: win.surfaceColor
                                border.color: v7SayInput.activeFocus ? win.horoBlue : win.borderColor
                                RowLayout {
                                    anchors.fill: parent
                                    anchors.leftMargin: 10
                                    anchors.rightMargin: 8
                                    spacing: 8
                                    Rectangle {
                                        implicitWidth: museToggleLbl.implicitWidth + 18
                                        implicitHeight: 28
                                        radius: 14
                                        color: win.sayMuseMode ? Qt.alpha(win.horoBlue, 0.18) : Qt.rgba(theme.foreground.r, theme.foreground.g, theme.foreground.b, 0.07)
                                        border.color: win.sayMuseMode ? win.horoBlue : win.borderColor
                                        Label {
                                            id: museToggleLbl
                                            anchors.centerIn: parent
                                            text: "@Muse"
                                            font.pixelSize: 11
                                            font.bold: true
                                            color: win.sayMuseMode ? win.horoBlue : win.mutedColor
                                        }
                                        MouseArea {
                                            anchors.fill: parent
                                            cursorShape: Qt.PointingHandCursor
                                            onClicked: {
                                                win.sayMuseMode = !win.sayMuseMode
                                                v7SayInput.forceActiveFocus()
                                            }
                                        }
                                    }
                                    TextField {
                                        id: v7SayInput
                                        Layout.fillWidth: true
                                        placeholderText: win.sayMuseMode ? qsTr("发给 Muse 重排或追问…") : qsTr("说一句…（待办 / 变动 / 补记 / 提问）")
                                        font.pixelSize: 13
                                        color: theme.foreground
                                        enabled: !backend.orbitBusy
                                        background: Item {}
                                        onAccepted: {
                                            if (text.trim().length > 0) {
                                                backend.say(text, win.sayMuseMode ? "muse" : "auto", "today")
                                                text = ""
                                                win.sayMuseMode = false
                                            }
                                        }
                                    }
                                    Rectangle {
                                        implicitWidth: saySendLbl.implicitWidth + 24
                                        implicitHeight: 34
                                        radius: 10
                                        color: win.horoBlue
                                        opacity: backend.orbitBusy ? 0.5 : 1.0
                                        Label {
                                            id: saySendLbl
                                            anchors.centerIn: parent
                                            text: backend.orbitBusy ? qsTr("处理中…") : qsTr("发送")
                                            font.pixelSize: 12
                                            font.bold: true
                                            color: "#FFFFFF"
                                        }
                                        MouseArea {
                                            anchors.fill: parent
                                            cursorShape: Qt.PointingHandCursor
                                            enabled: !backend.orbitBusy && v7SayInput.text.trim().length > 0
                                            onClicked: v7SayInput.accepted()
                                        }
                                    }
                                }
                            }

                            Item { Layout.preferredHeight: 24 }
                        }
                    }
                }

                // ============================================================
                // PAGE 1: 回看 (Review — Hero Total + AI Classify + Gaps + Apps)
                // ============================================================
                Item {
                    ScrollView {
                        anchors.fill: parent
                        contentWidth: availableWidth
                        clip: true

                        ColumnLayout {
                            width: Math.min(780, parent.width - 48)
                            anchors.horizontalCenter: parent.horizontalCenter
                            spacing: 20

                            Item { Layout.preferredHeight: 8 }

                            // Hero active time + inline clickable device strip + AI classify button
                            ColumnLayout {
                                Layout.fillWidth: true
                                spacing: 8

                                RowLayout {
                                    Layout.fillWidth: true
                                    Label {
                                        text: backend.selectedDeviceId.length > 0 ? qsTr("设备活跃时长") : qsTr("全设备去重活跃")
                                        font.pixelSize: 12
                                        color: win.mutedColor
                                    }
                                    Item { Layout.fillWidth: true }
                                    Rectangle {
                                        visible: backend.hasOtherApps
                                        implicitWidth: aiClsLbl.implicitWidth + 18
                                        implicitHeight: 26
                                        radius: 13
                                        color: theme.selectionBackground
                                        border.color: theme.accent
                                        Label {
                                            id: aiClsLbl
                                            anchors.centerIn: parent
                                            text: backend.orbitBusy ? qsTr("归类中…") : qsTr("AI 归类「其他」")
                                            font.pixelSize: 11
                                            font.bold: true
                                            color: theme.accent
                                        }
                                        MouseArea {
                                            anchors.fill: parent
                                            cursorShape: Qt.PointingHandCursor
                                            enabled: !backend.orbitBusy
                                            onClicked: backend.classifyOtherApps()
                                        }
                                    }
                                }

                                Label {
                                    objectName: "heroDuration"
                                    text: backend.activeLabel
                                    font.pixelSize: 40
                                    font.bold: true
                                    color: theme.foreground
                                }

                                Flow {
                                    Layout.fillWidth: true
                                    spacing: 8
                                    visible: backend.deviceTotals.length > 0

                                    Rectangle {
                                        implicitWidth: allDevLbl.implicitWidth + 18
                                        implicitHeight: 26
                                        radius: Math.min(13, theme.radius > 0 ? theme.radius : 13)
                                        color: backend.selectedDeviceId.length === 0 ? theme.accent : win.surfaceColor
                                        border.color: backend.selectedDeviceId.length === 0 ? theme.accent : win.borderColor
                                        Label {
                                            id: allDevLbl
                                            anchors.centerIn: parent
                                            text: qsTr("全部设备")
                                            font.pixelSize: 12
                                            color: backend.selectedDeviceId.length === 0 ? theme.accentForeground : theme.foreground
                                        }
                                        MouseArea {
                                            anchors.fill: parent
                                            cursorShape: Qt.PointingHandCursor
                                            onClicked: backend.selectDevice("")
                                        }
                                    }

                                    Repeater {
                                        model: backend.deviceTotals
                                        delegate: Rectangle {
                                            required property var modelData
                                            readonly property bool sel: backend.selectedDeviceId === modelData.deviceId
                                            implicitWidth: devChipLbl.implicitWidth + 18
                                            implicitHeight: 26
                                            radius: Math.min(13, theme.radius > 0 ? theme.radius : 13)
                                            color: sel ? theme.accent : win.surfaceColor
                                            border.color: sel ? theme.accent : win.borderColor
                                            Label {
                                                id: devChipLbl
                                                anchors.centerIn: parent
                                                text: modelData.deviceName + " · " + modelData.durationLabel
                                                font.pixelSize: 12
                                                color: sel ? theme.accentForeground : theme.foreground
                                            }
                                            MouseArea {
                                                anchors.fill: parent
                                                cursorShape: Qt.PointingHandCursor
                                                onClicked: backend.selectDevice(modelData.deviceId)
                                            }
                                        }
                                    }
                                }
                            }

                            // Offline gaps picker (choose any unrecorded offline gap to fill in)
                            Rectangle {
                                Layout.fillWidth: true
                                visible: backend.offlineGaps && backend.offlineGaps.length > 0
                                implicitHeight: gapsCol.implicitHeight + 28
                                radius: Math.min(12, theme.radius > 0 ? theme.radius : 10)
                                color: win.surfaceColor
                                border.color: win.borderColor
                                border.width: 1

                                ColumnLayout {
                                    id: gapsCol
                                    anchors.left: parent.left
                                    anchors.right: parent.right
                                    anchors.top: parent.top
                                    anchors.margins: 14
                                    spacing: 12

                                    RowLayout {
                                        Layout.fillWidth: true
                                        Label {
                                            text: qsTr("待补全的离开屏幕时段（%1 段）").arg(backend.offlineGaps.length)
                                            font.pixelSize: 12
                                            font.bold: true
                                            color: win.mutedColor
                                        }
                                        Item { Layout.fillWidth: true }
                                        Label {
                                            text: qsTr("任选一段点标签或输入自定义补全")
                                            font.pixelSize: 11
                                            color: win.mutedColor
                                        }
                                    }

                                    Repeater {
                                        model: backend.offlineGaps
                                        delegate: ColumnLayout {
                                            id: gapItemCol
                                            required property var modelData
                                            required property int index
                                            property bool customOpen: false
                                            Layout.fillWidth: true
                                            spacing: 8

                                            Rectangle {
                                                visible: gapItemCol.index > 0
                                                Layout.fillWidth: true
                                                Layout.preferredHeight: 1
                                                color: win.borderColor
                                                opacity: 0.6
                                            }

                                            RowLayout {
                                                Layout.fillWidth: true
                                                spacing: 8

                                                Label {
                                                    text: gapItemCol.modelData.rangeLabel + " · " + gapItemCol.modelData.durationLabel
                                                    font.pixelSize: 12
                                                    font.bold: true
                                                    color: theme.foreground
                                                }
                                                Label {
                                                    visible: (gapItemCol.modelData.sugLabel || "").length > 0
                                                    text: qsTr("推荐：%1").arg(gapItemCol.modelData.sugLabel || "")
                                                    font.pixelSize: 11
                                                    color: theme.accent
                                                }
                                                Item { Layout.fillWidth: true }
                                            }

                                            Flow {
                                                Layout.fillWidth: true
                                                spacing: 6

                                                Repeater {
                                                    model: [
                                                        { cat: "study", title: "纸质自习" },
                                                        { cat: "meal", title: "吃饭" },
                                                        { cat: "sleep", title: "午休" },
                                                        { cat: "sleep", title: "睡眠" },
                                                        { cat: "exercise", title: "运动" },
                                                        { cat: "commute", title: "外出/通勤" },
                                                        { cat: "reading", title: "阅读" },
                                                        { cat: "rest", title: "休息" },
                                                        { cat: "social", title: "社交/聚会" },
                                                        { cat: "other", title: "其他" }
                                                    ]
                                                    delegate: Rectangle {
                                                        required property var modelData
                                                        readonly property string sug: gapItemCol.modelData.sugLabel || ""
                                                        readonly property bool isSug: sug.length > 0 && (modelData.title === sug || modelData.title.indexOf(sug) === 0)
                                                        implicitWidth: gLbl.implicitWidth + 16
                                                        implicitHeight: 26
                                                        radius: 13
                                                        color: isSug ? theme.accent : theme.background
                                                        border.color: isSug ? theme.accent : win.borderColor
                                                        Label {
                                                            id: gLbl
                                                            anchors.centerIn: parent
                                                            text: modelData.title
                                                            font.pixelSize: 11
                                                            color: isSug ? theme.accentForeground : theme.foreground
                                                        }
                                                        MouseArea {
                                                            anchors.fill: parent
                                                            cursorShape: Qt.PointingHandCursor
                                                            onClicked: backend.logOfflineRange(
                                                                gapItemCol.modelData.startedAt,
                                                                gapItemCol.modelData.endedAt,
                                                                modelData.cat,
                                                                modelData.title
                                                            )
                                                        }
                                                    }
                                                }

                                                Rectangle {
                                                    implicitWidth: customToggleLbl.implicitWidth + 16
                                                    implicitHeight: 26
                                                    radius: 13
                                                    color: gapItemCol.customOpen ? theme.selectionBackground : theme.background
                                                    border.color: win.borderColor
                                                    Label {
                                                        id: customToggleLbl
                                                        anchors.centerIn: parent
                                                        text: gapItemCol.customOpen ? qsTr("收起") : qsTr("+ 自定义")
                                                        font.pixelSize: 11
                                                        color: win.mutedColor
                                                    }
                                                    MouseArea {
                                                        anchors.fill: parent
                                                        cursorShape: Qt.PointingHandCursor
                                                        onClicked: gapItemCol.customOpen = !gapItemCol.customOpen
                                                    }
                                                }
                                            }

                                            RowLayout {
                                                visible: gapItemCol.customOpen
                                                Layout.fillWidth: true
                                                spacing: 6

                                                TextField {
                                                    id: customGapInput
                                                    Layout.fillWidth: true
                                                    implicitHeight: 30
                                                    placeholderText: qsTr("输入这段时间做了什么（如：刷纸质真题、洗漱、开会）")
                                                    font.pixelSize: 12
                                                    color: theme.foreground
                                                    background: Rectangle {
                                                        radius: 8
                                                        color: theme.background
                                                        border.color: customGapInput.activeFocus ? theme.accent : win.borderColor
                                                    }
                                                    onAccepted: {
                                                        var t = text.trim()
                                                        if (t.length > 0) {
                                                            backend.logOfflineRange(
                                                                gapItemCol.modelData.startedAt,
                                                                gapItemCol.modelData.endedAt,
                                                                gapItemCol.modelData.sugCat || "other",
                                                                t
                                                            )
                                                            text = ""
                                                            gapItemCol.customOpen = false
                                                        }
                                                    }
                                                }

                                                Rectangle {
                                                    implicitWidth: customSubmitLbl.implicitWidth + 20
                                                    implicitHeight: 30
                                                    radius: 8
                                                    color: theme.accent
                                                    Label {
                                                        id: customSubmitLbl
                                                        anchors.centerIn: parent
                                                        text: qsTr("补全")
                                                        font.pixelSize: 12
                                                        font.bold: true
                                                        color: theme.accentForeground
                                                    }
                                                    MouseArea {
                                                        anchors.fill: parent
                                                        cursorShape: Qt.PointingHandCursor
                                                        onClicked: customGapInput.accepted()
                                                    }
                                                }
                                            }
                                        }
                                    }
                                }
                            }

                            // App usage list (sorted descending by duration, click for detail timeline)
                            ColumnLayout {
                                Layout.fillWidth: true
                                spacing: 6

                                RowLayout {
                                    Layout.fillWidth: true
                                    Label {
                                        text: qsTr("使用分布 · 单击查看时间轴与明细")
                                        font.pixelSize: 12
                                        font.bold: true
                                        color: win.mutedColor
                                    }
                                    Item { Layout.fillWidth: true }
                                    Label {
                                        text: qsTr("%1 个模块").arg(backend.appModules.length)
                                        font.pixelSize: 11
                                        color: win.mutedColor
                                    }
                                }

                                Label {
                                    visible: backend.appModules.length === 0
                                    text: backend.loading ? qsTr("正在加载今日记录…") : qsTr("这一天暂无使用记录")
                                    color: win.mutedColor
                                    font.pixelSize: 13
                                    Layout.topMargin: 16
                                }

                                Repeater {
                                    model: backend.appModules
                                    delegate: Rectangle {
                                        required property var modelData
                                        Layout.fillWidth: true
                                        implicitHeight: 54
                                        radius: Math.min(10, theme.radius > 0 ? theme.radius : 8)
                                        color: rowMouse.containsMouse ? win.surfaceColor : "transparent"

                                        ColumnLayout {
                                            anchors.fill: parent
                                            anchors.leftMargin: 12
                                            anchors.rightMargin: 12
                                            anchors.topMargin: 8
                                            anchors.bottomMargin: 8
                                            spacing: 6

                                            RowLayout {
                                                Layout.fillWidth: true
                                                spacing: 8

                                                Rectangle {
                                                    implicitWidth: 8
                                                    implicitHeight: 8
                                                    radius: 4
                                                    color: modelData.categoryColor
                                                }

                                                Label {
                                                    text: modelData.label
                                                    font.pixelSize: 14
                                                    font.bold: true
                                                    color: theme.foreground
                                                    elide: Text.ElideRight
                                                    Layout.maximumWidth: 360
                                                }

                                                Label {
                                                    text: modelData.categoryLabel
                                                    font.pixelSize: 11
                                                    color: win.mutedColor
                                                }

                                                Label {
                                                    visible: modelData.devices && modelData.devices.length > 1
                                                    text: qsTr("%1 端合并").arg(modelData.devices.length)
                                                    font.pixelSize: 11
                                                    color: theme.accent
                                                }

                                                Item { Layout.fillWidth: true }

                                                Label {
                                                    text: modelData.durationLabel
                                                    font.pixelSize: 13
                                                    font.bold: true
                                                    color: theme.foreground
                                                }
                                            }

                                            Rectangle {
                                                Layout.fillWidth: true
                                                Layout.preferredHeight: 4
                                                radius: 2
                                                color: win.borderColor
                                                opacity: 0.45

                                                Rectangle {
                                                    width: Math.max(6, parent.width * (modelData.ratio || 0))
                                                    height: parent.height
                                                    radius: 2
                                                    color: modelData.categoryColor
                                                }
                                            }
                                        }

                                        MouseArea {
                                            id: rowMouse
                                            anchors.fill: parent
                                            hoverEnabled: true
                                            cursorShape: Qt.PointingHandCursor
                                            onClicked: {
                                                win.selectedApp = modelData
                                                detailPopup.open()
                                            }
                                        }
                                    }
                                }
                            }

                            Item { Layout.preferredHeight: 24 }
                        }
                    }
                }

                // ============================================================
                // PAGE 2: 目标 (Goals — 1-Sentence Generator + Guardrails + Anchors + Blueprint)
                // ============================================================
                Item {
                    ScrollView {
                        id: goalsScroll
                        anchors.fill: parent
                        contentWidth: availableWidth
                        clip: true

                        Item {
                            width: goalsScroll.availableWidth
                            implicitHeight: goalsMainCol.implicitHeight + 32

                            ColumnLayout {
                                id: goalsMainCol
                                width: Math.min(780, parent.width - 48)
                                anchors.horizontalCenter: parent.horizontalCenter
                                anchors.top: parent.top
                                spacing: 18

                                Item { Layout.preferredHeight: 8 }

                            // 1. Compact Collapsible "定 / 改目标（交给 Muse）"
                            Rectangle {
                                Layout.fillWidth: true
                                implicitHeight: goalGenCol.implicitHeight + 28
                                radius: 14
                                color: win.surfaceColor
                                border.color: win.borderColor

                                ColumnLayout {
                                    id: goalGenCol
                                    anchors.left: parent.left
                                    anchors.right: parent.right
                                    anchors.top: parent.top
                                    anchors.margins: 14
                                    spacing: 10

                                    RowLayout {
                                        Layout.fillWidth: true
                                        Label {
                                            text: qsTr("定 / 改目标（交给 Muse）")
                                            font.pixelSize: 14
                                            font.bold: true
                                            color: theme.foreground
                                        }
                                        Label {
                                            text: qsTr("就地预览并确认新蓝图 · 红线设置已移入设置")
                                            font.pixelSize: 11
                                            color: win.mutedColor
                                        }
                                        Item { Layout.fillWidth: true }
                                        Label {
                                            text: win.goalComposerOpen ? qsTr("收起") : qsTr("展开")
                                            font.pixelSize: 12
                                            font.bold: true
                                            color: win.horoBlue
                                            MouseArea {
                                                anchors.fill: parent
                                                cursorShape: Qt.PointingHandCursor
                                                onClicked: win.goalComposerOpen = !win.goalComposerOpen
                                            }
                                        }
                                    }

                                    TextField {
                                        id: goalGenInput
                                        visible: win.goalComposerOpen
                                        Layout.fillWidth: true
                                        implicitHeight: 38
                                        leftPadding: 12
                                        rightPadding: 12
                                        topPadding: 6
                                        bottomPadding: 6
                                        verticalAlignment: TextInput.AlignVCenter
                                        placeholderText: qsTr("如：3个月冲刺省考 + 后端项目，每周日模考…")
                                        font.pixelSize: 13
                                        color: theme.foreground
                                        enabled: !backend.orbitBusy
                                        background: Rectangle {
                                            radius: 8
                                            color: theme.background
                                            border.color: goalGenInput.activeFocus ? win.horoBlue : win.borderColor
                                        }
                                    }

                                    RowLayout {
                                        visible: win.goalComposerOpen
                                        Layout.fillWidth: true
                                        spacing: 8
                                        Button {
                                            id: clearGoalsBtn
                                            text: qsTr("清空旧目标")
                                            enabled: !backend.orbitBusy && (backend.planTitle.length > 0 || backend.planGroups.length > 0 || backend.anchors.length > 2)
                                            focusPolicy: Qt.NoFocus
                                            implicitHeight: 34
                                            leftPadding: 12
                                            rightPadding: 12
                                            onClicked: clearGoalsDialog.open()
                                            background: Rectangle {
                                                radius: 8
                                                color: clearGoalsBtn.hovered && clearGoalsBtn.enabled ? win.borderColor : Qt.rgba(theme.foreground.r, theme.foreground.g, theme.foreground.b, 0.06)
                                                border.color: win.borderColor
                                                border.width: 1
                                            }
                                            contentItem: Label {
                                                text: clearGoalsBtn.text
                                                font.pixelSize: 12
                                                font.bold: true
                                                color: clearGoalsBtn.enabled ? win.horoRed : win.mutedColor
                                                horizontalAlignment: Text.AlignHCenter
                                                verticalAlignment: Text.AlignVCenter
                                            }
                                        }
                                        Item { Layout.fillWidth: true }
                                        Button {
                                            id: draftGoalBtn
                                            text: qsTr("立即出蓝图")
                                            enabled: !backend.orbitBusy && goalGenInput.text.trim().length > 0
                                            focusPolicy: Qt.NoFocus
                                            implicitHeight: 34
                                            leftPadding: 12
                                            rightPadding: 12
                                            onClicked: {
                                                backend.generateGoalBlueprint(goalGenInput.text, true)
                                                goalGenInput.text = ""
                                                win.goalComposerOpen = false
                                            }
                                            background: Rectangle {
                                                radius: 8
                                                color: draftGoalBtn.hovered && draftGoalBtn.enabled ? win.borderColor : Qt.rgba(theme.foreground.r, theme.foreground.g, theme.foreground.b, 0.06)
                                                border.color: win.borderColor
                                                border.width: 1
                                            }
                                            contentItem: Label {
                                                text: draftGoalBtn.text
                                                font.pixelSize: 12
                                                font.bold: true
                                                color: draftGoalBtn.enabled ? theme.foreground : win.mutedColor
                                                horizontalAlignment: Text.AlignHCenter
                                                verticalAlignment: Text.AlignVCenter
                                            }
                                        }
                                        Button {
                                            id: museGoalBtn
                                            text: qsTr("交给 Muse 规划")
                                            enabled: !backend.orbitBusy && goalGenInput.text.trim().length > 0
                                            focusPolicy: Qt.NoFocus
                                            implicitHeight: 34
                                            leftPadding: 14
                                            rightPadding: 14
                                            onClicked: {
                                                backend.generateGoalBlueprint(goalGenInput.text, false)
                                                goalGenInput.text = ""
                                                win.goalComposerOpen = false
                                            }
                                            background: Rectangle {
                                                radius: 8
                                                color: museGoalBtn.enabled ? (museGoalBtn.down ? Qt.darker(win.horoBlue, 1.1) : win.horoBlue) : win.borderColor
                                            }
                                            contentItem: Label {
                                                text: museGoalBtn.text
                                                font.pixelSize: 12
                                                font.bold: true
                                                color: museGoalBtn.enabled ? "#FFFFFF" : win.mutedColor
                                                horizontalAlignment: Text.AlignHCenter
                                                verticalAlignment: Text.AlignVCenter
                                            }
                                        }
                                    }
                                }
                            }

                            // 1.5 Muse Waiting Banner (Blueprint)
                            Rectangle {
                                Layout.fillWidth: true
                                visible: backend.waitingMuse
                                implicitHeight: 38
                                radius: 10
                                color: Qt.alpha(win.horoBlue, 0.12)
                                border.color: Qt.alpha(win.horoBlue, 0.35)
                                RowLayout {
                                    anchors.fill: parent
                                    anchors.leftMargin: 12
                                    anchors.rightMargin: 12
                                    Label {
                                        Layout.fillWidth: true
                                        text: qsTr("已交给 Muse，正在等待蓝图响应（约 30 秒，每 5 秒自动刷新）…")
                                        font.pixelSize: 12
                                        color: theme.foreground
                                    }
                                    Label {
                                        text: qsTr("停止")
                                        font.pixelSize: 12
                                        font.bold: true
                                        color: win.horoBlue
                                        MouseArea {
                                            anchors.fill: parent
                                            cursorShape: Qt.PointingHandCursor
                                            onClicked: backend.stopMusePoll()
                                        }
                                    }
                                }
                            }

                            // 1.6 In-Place Blueprint Muse Reply Card
                            Rectangle {
                                Layout.fillWidth: true
                                visible: backend.blueprintMuseReply.length > 0
                                implicitHeight: bpReplyCol.implicitHeight + 24
                                radius: 12
                                color: Qt.alpha(win.horoBlue, 0.10)
                                border.color: Qt.alpha(win.horoBlue, 0.4)
                                ColumnLayout {
                                    id: bpReplyCol
                                    anchors.left: parent.left
                                    anchors.right: parent.right
                                    anchors.top: parent.top
                                    anchors.margins: 12
                                    spacing: 6
                                    RowLayout {
                                        Layout.fillWidth: true
                                        Label {
                                            text: qsTr("%1 蓝图追问 / 回信").arg(backend.blueprintMuseReplyAuthor)
                                            font.pixelSize: 12
                                            font.bold: true
                                            color: win.horoBlue
                                        }
                                        Item { Layout.fillWidth: true }
                                        Label {
                                            text: qsTr("就地回复")
                                            font.pixelSize: 12
                                            font.bold: true
                                            color: win.horoBlue
                                            MouseArea {
                                                anchors.fill: parent
                                                cursorShape: Qt.PointingHandCursor
                                                onClicked: {
                                                    win.goalComposerOpen = true
                                                    goalGenInput.forceActiveFocus()
                                                }
                                            }
                                        }
                                        Item { Layout.preferredWidth: 10 }
                                        Label {
                                            text: qsTr("知道了")
                                            font.pixelSize: 12
                                            color: win.mutedColor
                                            MouseArea {
                                                anchors.fill: parent
                                                cursorShape: Qt.PointingHandCursor
                                                onClicked: backend.dismissMuseReply("blueprint")
                                            }
                                        }
                                    }
                                    Label {
                                        Layout.fillWidth: true
                                        text: backend.blueprintMuseReply
                                        font.pixelSize: 13
                                        wrapMode: Text.WordWrap
                                        color: theme.foreground
                                    }
                                }
                            }

                            // 2. In-Place Blueprint Proposals (Preview T1..Tn + Apply / Reject right here)
                            Repeater {
                                model: backend.blueprintProposals
                                delegate: Rectangle {
                                    id: bpPropCard
                                    required property var modelData
                                    Layout.fillWidth: true
                                    implicitHeight: bpPropCol.implicitHeight + 28
                                    radius: 14
                                    color: win.surfaceColor
                                    border.color: win.horoBlue
                                    border.width: 1

                                    ColumnLayout {
                                        id: bpPropCol
                                        anchors.left: parent.left
                                        anchors.right: parent.right
                                        anchors.top: parent.top
                                        anchors.margins: 14
                                        spacing: 10

                                        RowLayout {
                                            Layout.fillWidth: true
                                            Label {
                                                text: qsTr("待确认新阶段蓝图（来自 %1）").arg(bpPropCard.modelData.authorLabel)
                                                font.pixelSize: 13
                                                font.bold: true
                                                color: win.horoBlue
                                            }
                                            Item { Layout.fillWidth: true }
                                        }

                                        Label {
                                            visible: (bpPropCard.modelData.summary || "").length > 0
                                            Layout.fillWidth: true
                                            text: bpPropCard.modelData.summary || ""
                                            font.pixelSize: 12
                                            wrapMode: Text.WordWrap
                                            color: win.mutedColor
                                        }

                                        Rectangle {
                                            visible: (bpPropCard.modelData.blueprintTitle || "").length > 0
                                            Layout.fillWidth: true
                                            implicitHeight: bpPrevCol.implicitHeight + 20
                                            radius: 10
                                            color: theme.background
                                            border.color: win.borderColor
                                            ColumnLayout {
                                                id: bpPrevCol
                                                anchors.left: parent.left
                                                anchors.right: parent.right
                                                anchors.top: parent.top
                                                anchors.margins: 10
                                                spacing: 6
                                                Label {
                                                    text: bpPropCard.modelData.blueprintTitle || ""
                                                    font.pixelSize: 14
                                                    font.bold: true
                                                    color: theme.foreground
                                                }
                                                Label {
                                                    visible: (bpPropCard.modelData.blueprintGuardrail || "").length > 0
                                                    Layout.fillWidth: true
                                                    text: bpPropCard.modelData.blueprintGuardrail || ""
                                                    font.pixelSize: 12
                                                    wrapMode: Text.WordWrap
                                                    color: win.mutedColor
                                                }
                                                Repeater {
                                                    model: bpPropCard.modelData.blueprintTasks || []
                                                    delegate: RowLayout {
                                                        required property var modelData
                                                        Layout.fillWidth: true
                                                        spacing: 8
                                                        Label { text: modelData.code; font.pixelSize: 11; font.bold: true; color: win.horoBlue }
                                                        Label { Layout.fillWidth: true; text: modelData.title; font.pixelSize: 12; color: theme.foreground; elide: Text.ElideRight }
                                                        Label { visible: (modelData.targetDailyMin || 0) > 0; text: modelData.targetDailyMin + "m/天"; font.pixelSize: 11; color: win.mutedColor }
                                                    }
                                                }
                                            }
                                        }

                                        RowLayout {
                                            spacing: 8
                                            Rectangle {
                                                implicitWidth: bpAppLbl.implicitWidth + 24
                                                implicitHeight: 32
                                                radius: 10
                                                color: win.horoBlue
                                                Label { id: bpAppLbl; anchors.centerIn: parent; text: qsTr("确认应用新蓝图"); font.pixelSize: 12; font.bold: true; color: "#FFFFFF" }
                                                MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: backend.applyProposal(bpPropCard.modelData.id) }
                                            }
                                            Rectangle {
                                                implicitWidth: bpRejLbl.implicitWidth + 20
                                                implicitHeight: 32
                                                radius: 10
                                                color: theme.background
                                                border.color: win.borderColor
                                                Label { id: bpRejLbl; anchors.centerIn: parent; text: qsTr("暂不"); font.pixelSize: 12; color: win.mutedColor }
                                                MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: backend.rejectProposal(bpPropCard.modelData.id) }
                                            }
                                            Item { Layout.fillWidth: true }
                                        }
                                    }
                                }
                            }

                            // 3. Immovable Anchors summary
                            Rectangle {
                                Layout.fillWidth: true
                                visible: backend.anchors.length > 0
                                implicitHeight: ancListCol.implicitHeight + 28
                                radius: Math.min(12, theme.radius > 0 ? theme.radius : 10)
                                color: win.surfaceColor
                                border.color: win.borderColor

                                ColumnLayout {
                                    id: ancListCol
                                    anchors.left: parent.left
                                    anchors.right: parent.right
                                    anchors.top: parent.top
                                    anchors.margins: 14
                                    spacing: 8

                                    Label {
                                        text: qsTr("不可挪动锚点（%1）").arg(backend.anchors.length)
                                        font.pixelSize: 13
                                        font.bold: true
                                        color: theme.foreground
                                    }

                                    Repeater {
                                        model: backend.anchors
                                        delegate: RowLayout {
                                            required property var modelData
                                            Layout.fillWidth: true
                                            spacing: 8
                                            Label {
                                                text: modelData.title
                                                font.pixelSize: 13
                                                font.bold: true
                                                color: theme.foreground
                                            }
                                            Label {
                                                text: modelData.timeOfDay
                                                font.pixelSize: 12
                                                color: win.mutedColor
                                            }
                                            Item { Layout.fillWidth: true }
                                            Label {
                                                text: modelData.badge || ""
                                                font.pixelSize: 11
                                                color: modelData.kind === "event" ? theme.accent : win.mutedColor
                                            }
                                        }
                                    }
                                }
                            }

                            ColumnLayout {
                                Layout.fillWidth: true
                                spacing: 8

                                RowLayout {
                                    Layout.fillWidth: true
                                    spacing: 10

                                    Label {
                                        text: backend.planTitle.length > 0 ? backend.planTitle : qsTr("还没有设定阶段目标")
                                        font.pixelSize: 20
                                        font.bold: true
                                        color: theme.foreground
                                        wrapMode: Text.Wrap
                                        Layout.fillWidth: true
                                    }

                                    Button {
                                        id: importMdBtn
                                        text: qsTr("导入 Markdown")
                                        focusPolicy: Qt.NoFocus
                                        implicitHeight: 34
                                        leftPadding: 12
                                        rightPadding: 12
                                        Layout.alignment: Qt.AlignVCenter
                                        onClicked: importDialog.open()
                                        background: Rectangle {
                                            radius: 8
                                            color: importMdBtn.hovered && importMdBtn.enabled ? win.borderColor : Qt.rgba(theme.foreground.r, theme.foreground.g, theme.foreground.b, 0.06)
                                            border.color: win.borderColor
                                            border.width: 1
                                        }
                                        contentItem: Label {
                                            text: importMdBtn.text
                                            font.pixelSize: 12
                                            font.bold: true
                                            color: importMdBtn.enabled ? theme.foreground : win.mutedColor
                                            horizontalAlignment: Text.AlignHCenter
                                            verticalAlignment: Text.AlignVCenter
                                        }
                                    }

                                    Button {
                                        id: addTaskBtn
                                        text: qsTr("+ 新建任务")
                                        focusPolicy: Qt.NoFocus
                                        implicitHeight: 34
                                        leftPadding: 14
                                        rightPadding: 14
                                        Layout.alignment: Qt.AlignVCenter
                                        onClicked: addTaskDialog.open()
                                        background: Rectangle {
                                            radius: 8
                                            color: addTaskBtn.enabled ? (addTaskBtn.down ? Qt.darker(theme.accent, 1.1) : theme.accent) : win.borderColor
                                        }
                                        contentItem: Label {
                                            text: addTaskBtn.text
                                            font.pixelSize: 12
                                            font.bold: true
                                            color: addTaskBtn.enabled ? theme.accentForeground : win.mutedColor
                                            horizontalAlignment: Text.AlignHCenter
                                            verticalAlignment: Text.AlignVCenter
                                        }
                                    }
                                }

                                Label {
                                    visible: backend.planGuardrail.length > 0
                                    text: backend.planGuardrail
                                    font.pixelSize: 12
                                    lineHeight: 1.35
                                    color: win.mutedColor
                                    wrapMode: Text.Wrap
                                    Layout.fillWidth: true
                                }
                            }

                            Label {
                                visible: backend.planGroups.length === 0
                                text: qsTr("还没有阶段计划任务，可在上方「定 / 改目标（交给 Muse）」生成，或点「导入 Markdown」/「+ 新建任务」开始。")
                                color: win.mutedColor
                                font.pixelSize: 13
                                Layout.topMargin: 16
                            }

                            Repeater {
                                model: backend.planGroups
                                delegate: Rectangle {
                                    required property var modelData
                                    Layout.fillWidth: true
                                    implicitHeight: grpCol.implicitHeight + 32
                                    radius: Math.min(12, theme.radius > 0 ? theme.radius : 10)
                                    color: win.surfaceColor
                                    border.color: win.borderColor
                                    border.width: 1

                                    ColumnLayout {
                                        id: grpCol
                                        anchors.left: parent.left
                                        anchors.right: parent.right
                                        anchors.top: parent.top
                                        anchors.margins: 16
                                        spacing: 12

                                        RowLayout {
                                            Layout.fillWidth: true
                                            spacing: 8
                                            Label {
                                                text: modelData.groupName
                                                font.pixelSize: 15
                                                font.bold: true
                                                color: theme.foreground
                                            }
                                            Rectangle {
                                                visible: modelData.daysLeftText.length > 0
                                                implicitWidth: dlLbl.implicitWidth + 14
                                                implicitHeight: 22
                                                radius: 11
                                                color: theme.accent
                                                Label {
                                                    id: dlLbl
                                                    anchors.centerIn: parent
                                                    text: modelData.daysLeftText
                                                    font.pixelSize: 11
                                                    color: theme.accentForeground
                                                }
                                            }
                                            Item { Layout.fillWidth: true }
                                            Label {
                                                text: qsTr("%1 / %2 已完成").arg(modelData.doneCount).arg(modelData.totalCount)
                                                font.pixelSize: 12
                                                color: win.mutedColor
                                            }
                                        }

                                        Repeater {
                                            model: modelData.tasks
                                            delegate: ColumnLayout {
                                                id: taskItemCol
                                                required property var modelData
                                                Layout.fillWidth: true
                                                spacing: 6

                                                Rectangle {
                                                    Layout.fillWidth: true
                                                    Layout.preferredHeight: 1
                                                    color: win.borderColor
                                                    opacity: 0.45
                                                }

                                                RowLayout {
                                                    Layout.fillWidth: true
                                                    spacing: 10

                                                    Rectangle {
                                                        implicitWidth: 18
                                                        implicitHeight: 18
                                                        radius: 5
                                                        color: taskItemCol.modelData.done ? theme.accent : "transparent"
                                                        border.color: taskItemCol.modelData.done ? theme.accent : win.mutedColor
                                                        border.width: 1.5
                                                        Label {
                                                            anchors.centerIn: parent
                                                            text: taskItemCol.modelData.done ? "✓" : ""
                                                            font.pixelSize: 11
                                                            color: theme.accentForeground
                                                        }
                                                        MouseArea {
                                                            anchors.fill: parent
                                                            cursorShape: Qt.PointingHandCursor
                                                            onClicked: backend.toggleTaskStatus(taskItemCol.modelData.id)
                                                        }
                                                    }

                                                    Label {
                                                        Layout.fillWidth: true
                                                        text: taskItemCol.modelData.title
                                                        font.pixelSize: 14
                                                        font.strikeout: taskItemCol.modelData.done
                                                        color: taskItemCol.modelData.done ? win.mutedColor : theme.foreground
                                                        wrapMode: Text.Wrap
                                                        MouseArea {
                                                            anchors.fill: parent
                                                            cursorShape: Qt.PointingHandCursor
                                                            onClicked: backend.toggleTaskStatus(taskItemCol.modelData.id)
                                                        }
                                                    }

                                                    Label {
                                                        text: qsTr("%1 分/天").arg(taskItemCol.modelData.targetDailyMin)
                                                        font.pixelSize: 11
                                                        color: win.mutedColor
                                                    }

                                                    ToolButton {
                                                        text: "×"
                                                        focusPolicy: Qt.NoFocus
                                                        onClicked: backend.deletePlanTask(taskItemCol.modelData.id)
                                                    }
                                                }

                                                // Keep-style sub-checklist items
                                                ColumnLayout {
                                                    Layout.fillWidth: true
                                                    Layout.leftMargin: 28
                                                    spacing: 4

                                                    Repeater {
                                                        model: taskItemCol.modelData.checklist
                                                        delegate: RowLayout {
                                                            required property var modelData
                                                            Layout.fillWidth: true
                                                            spacing: 8

                                                            Rectangle {
                                                                implicitWidth: 15
                                                                implicitHeight: 15
                                                                radius: 4
                                                                color: modelData.done ? theme.accent : "transparent"
                                                                border.color: modelData.done ? theme.accent : win.mutedColor
                                                                border.width: 1.2
                                                                Label {
                                                                    anchors.centerIn: parent
                                                                    text: modelData.done ? "✓" : ""
                                                                    font.pixelSize: 10
                                                                    color: theme.accentForeground
                                                                }
                                                                MouseArea {
                                                                    anchors.fill: parent
                                                                    cursorShape: Qt.PointingHandCursor
                                                                    onClicked: backend.toggleChecklistItem(taskItemCol.modelData.id, modelData.id)
                                                                }
                                                            }

                                                            Label {
                                                                Layout.fillWidth: true
                                                                text: modelData.text
                                                                font.pixelSize: 12
                                                                font.strikeout: modelData.done
                                                                color: modelData.done ? win.mutedColor : theme.foreground
                                                                wrapMode: Text.Wrap
                                                                MouseArea {
                                                                    anchors.fill: parent
                                                                    cursorShape: Qt.PointingHandCursor
                                                                    onClicked: backend.toggleChecklistItem(taskItemCol.modelData.id, modelData.id)
                                                                }
                                                            }
                                                        }
                                                    }

                                                    TextField {
                                                        id: chkField
                                                        Layout.fillWidth: true
                                                        implicitHeight: 30
                                                        leftPadding: 6
                                                        rightPadding: 6
                                                        topPadding: 4
                                                        bottomPadding: 4
                                                        verticalAlignment: TextInput.AlignVCenter
                                                        placeholderText: qsTr("+ 添加一条具体小待办（回车保存）")
                                                        font.pixelSize: 12
                                                        background: Rectangle {
                                                            color: "transparent"
                                                            border.color: chkField.activeFocus ? theme.accent : "transparent"
                                                            border.width: 1
                                                            radius: 4
                                                        }
                                                        onAccepted: {
                                                            if (text.trim().length > 0) {
                                                                backend.addChecklistItem(taskItemCol.modelData.id, text)
                                                                text = ""
                                                            }
                                                        }
                                                    }
                                                }
                                            }
                                        }
                                    }
                                }
                            }

                            Item { Layout.preferredHeight: 24 }
                            }
                        }
                    }
                }

                // ============================================================
                // PAGE 3: 设置 (Peer Tab — Guardrails, Cloud Sync & Privacy Rules)
                // ============================================================
                Item {
                    ScrollView {
                        anchors.fill: parent
                        contentWidth: availableWidth
                        clip: true

                        ColumnLayout {
                            width: Math.min(740, parent.width - 48)
                            anchors.horizontalCenter: parent.horizontalCenter
                            spacing: 14

                            Item { Layout.preferredHeight: 12 }

                            // 1. Guardrails & Proposal Strategy
                            Rectangle {
                                Layout.fillWidth: true
                                implicitHeight: guardCol.implicitHeight + 32
                                radius: 14
                                color: win.surfaceColor
                                border.color: win.borderColor
                                border.width: 1

                                ColumnLayout {
                                    id: guardCol
                                    anchors.fill: parent
                                    anchors.margins: 16
                                    spacing: 12

                                    Label {
                                        text: qsTr("红线与草案策略")
                                        font.pixelSize: 15
                                        font.bold: true
                                        color: theme.foreground
                                    }

                                    RowLayout {
                                        Layout.fillWidth: true
                                        spacing: 10
                                        Label { text: qsTr("刷屏上限(分)"); font.pixelSize: 12; color: win.mutedColor }
                                        TextField {
                                            id: settingsDriftField
                                            Layout.preferredWidth: 80
                                            text: String(backend.driftLimitMin)
                                            font.pixelSize: 12
                                        }
                                        Label { text: qsTr("放手机时间"); font.pixelSize: 12; color: win.mutedColor }
                                        TextField {
                                            id: settingsBedtimeField
                                            Layout.preferredWidth: 88
                                            text: backend.bedtime
                                            font.pixelSize: 12
                                        }
                                        Item { Layout.fillWidth: true }
                                        Button {
                                            text: qsTr("保存红线")
                                            onClicked: backend.saveGuardrails(parseInt(settingsDriftField.text) || 60, settingsBedtimeField.text, backend.proposalOwner)
                                        }
                                    }
                                }
                            }

                            // 2. Cloud Sync
                            Rectangle {
                                Layout.fillWidth: true
                                implicitHeight: cloudCol.implicitHeight + 32
                                radius: 14
                                color: win.surfaceColor
                                border.color: win.borderColor
                                border.width: 1

                                ColumnLayout {
                                    id: cloudCol
                                    anchors.fill: parent
                                    anchors.margins: 16
                                    spacing: 10

                                    RowLayout {
                                        Layout.fillWidth: true
                                        Label {
                                            text: qsTr("同账号云同步")
                                            font.pixelSize: 15
                                            font.bold: true
                                            color: theme.foreground
                                        }
                                        Item { Layout.fillWidth: true }
                                        Label {
                                            text: backend.remoteSyncStatus
                                            font.pixelSize: 12
                                            color: win.mutedColor
                                        }
                                    }

                                    TextField {
                                        id: cloudUrlField
                                        Layout.fillWidth: true
                                        text: backend.remoteSyncUrl
                                        placeholderText: qsTr("云服务器地址（如 https://hg.example.com 或 http://IP:7468）")
                                    }
                                    TextField {
                                        id: cloudPassField
                                        Layout.fillWidth: true
                                        echoMode: TextInput.Password
                                        placeholderText: backend.remoteHasToken ? qsTr("已登录账号（重输口令可刷新凭证）") : qsTr("输入你的同步口令")
                                    }
                                    Label {
                                        visible: backend.remoteLastError.length > 0
                                        text: qsTr("上次同步出错：") + backend.remoteLastError
                                        color: "#D9534F"
                                        font.pixelSize: 12
                                        wrapMode: Text.Wrap
                                        Layout.fillWidth: true
                                    }
                                    RowLayout {
                                        Layout.fillWidth: true
                                        spacing: 8
                                        Button {
                                            text: qsTr("全量重同步")
                                            onClicked: backend.syncNow(true)
                                        }
                                        Item { Layout.fillWidth: true }
                                        Button {
                                            id: saveCloudBtn
                                            text: qsTr("登录并同步")
                                            implicitHeight: 34
                                            leftPadding: 14
                                            rightPadding: 14
                                            onClicked: {
                                                if (cloudPassField.text.trim().length > 0) {
                                                    backend.loginRemoteSync(cloudUrlField.text, cloudPassField.text)
                                                    cloudPassField.text = ""
                                                } else {
                                                    backend.syncNow(false)
                                                }
                                            }
                                            background: Rectangle {
                                                radius: 8
                                                color: saveCloudBtn.enabled ? (saveCloudBtn.down ? Qt.darker(theme.accent, 1.1) : theme.accent) : win.borderColor
                                            }
                                            contentItem: Label {
                                                text: saveCloudBtn.text
                                                font.pixelSize: 12
                                                font.bold: true
                                                color: saveCloudBtn.enabled ? theme.accentForeground : win.mutedColor
                                                horizontalAlignment: Text.AlignHCenter
                                                verticalAlignment: Text.AlignVCenter
                                            }
                                        }
                                    }
                                }
                            }

                            // 3. Privacy Shielding & Rules
                            Rectangle {
                                Layout.fillWidth: true
                                implicitHeight: privCol.implicitHeight + 32
                                radius: 14
                                color: win.surfaceColor
                                border.color: win.borderColor
                                border.width: 1

                                ColumnLayout {
                                    id: privCol
                                    anchors.fill: parent
                                    anchors.margins: 16
                                    spacing: 10

                                    RowLayout {
                                        Layout.fillWidth: true
                                        Label {
                                            text: qsTr("隐私屏蔽与规则")
                                            font.pixelSize: 15
                                            font.bold: true
                                            color: theme.foreground
                                        }
                                        Item { Layout.fillWidth: true }
                                        Label {
                                            text: qsTr("屏蔽后立即隐藏并同步三端")
                                            font.pixelSize: 11
                                            color: win.mutedColor
                                        }
                                    }

                                    RowLayout {
                                        Layout.fillWidth: true
                                        spacing: 8
                                        ComboBox {
                                            id: ruleTypeBox
                                            Layout.preferredWidth: 140
                                            model: [qsTr("隐私屏蔽"), qsTr("隐藏标题")]
                                        }
                                        TextField {
                                            id: rulePatternField
                                            Layout.fillWidth: true
                                            placeholderText: qsTr("输入应用名、包名或关键词…")
                                            onAccepted: {
                                                if (text.trim().length > 0) {
                                                    backend.addRule(ruleTypeBox.currentIndex === 0 ? "privacy_skip" : "privacy_app_only", text)
                                                    text = ""
                                                }
                                            }
                                        }
                                        Button {
                                            text: qsTr("添加规则")
                                            enabled: rulePatternField.text.trim().length > 0
                                            onClicked: {
                                                backend.addRule(ruleTypeBox.currentIndex === 0 ? "privacy_skip" : "privacy_app_only", rulePatternField.text)
                                                rulePatternField.text = ""
                                            }
                                        }
                                    }

                                    Label {
                                        visible: backend.userRules.length === 0
                                        text: qsTr("暂无屏蔽规则。可在「账本」点击任意应用一键屏蔽，或在此输入关键词添加。")
                                        font.pixelSize: 12
                                        color: win.mutedColor
                                        wrapMode: Text.Wrap
                                        Layout.fillWidth: true
                                    }

                                    Repeater {
                                        model: backend.userRules
                                        delegate: Rectangle {
                                            required property var modelData
                                            Layout.fillWidth: true
                                            implicitHeight: 38
                                            radius: 8
                                            color: theme.background
                                            border.color: win.borderColor

                                            RowLayout {
                                                anchors.fill: parent
                                                anchors.leftMargin: 12
                                                anchors.rightMargin: 8
                                                spacing: 8
                                                Label {
                                                    text: modelData.ruleTypeLabel
                                                    font.pixelSize: 11
                                                    font.bold: true
                                                    color: modelData.ruleType === "privacy_skip" ? win.horoRed : theme.accent
                                                }
                                                Label {
                                                    Layout.fillWidth: true
                                                    text: modelData.label && modelData.label !== modelData.pattern
                                                        ? (modelData.label + " (" + modelData.pattern + ")")
                                                        : modelData.pattern
                                                    font.pixelSize: 12
                                                    color: theme.foreground
                                                    elide: Text.ElideRight
                                                }
                                                Button {
                                                    text: qsTr("恢复")
                                                    implicitHeight: 26
                                                    onClicked: backend.deleteRule(modelData.id)
                                                }
                                            }
                                        }
                                    }
                                }
                            }

                            Item { Layout.preferredHeight: 24 }
                        }
                    }
                }
            }
        }
    }

    // ============================================================
    // DETAIL POPUP: App module timeline + per-device + session list
    // ============================================================
    Popup {
        id: detailPopup
        anchors.centerIn: Overlay.overlay
        width: Math.min(640, win.width - 48)
        height: Math.min(540, win.height - 64)
        modal: true
        focus: true
        padding: 20
        background: Rectangle {
            color: theme.background
            border.color: win.borderColor
            radius: Math.min(12, theme.radius > 0 ? theme.radius : 12)
        }

        ColumnLayout {
            anchors.fill: parent
            spacing: 14
            LayoutMirroring.enabled: win.rightToLeft
            LayoutMirroring.childrenInherit: true

            RowLayout {
                Layout.fillWidth: true
                Label {
                    Layout.fillWidth: true
                    text: win.selectedApp ? win.selectedApp.label : ""
                    font.pixelSize: 18
                    font.bold: true
                    color: theme.foreground
                }
                Label {
                    text: win.selectedApp ? win.selectedApp.durationLabel : ""
                    font.pixelSize: 16
                    font.bold: true
                    color: theme.accent
                }
                Button {
                    text: qsTr("隐私屏蔽")
                    implicitHeight: 28
                    onClicked: {
                        if (win.selectedApp) {
                            var pat = win.selectedApp.primaryApp || win.selectedApp.key || win.selectedApp.label
                            backend.addRule("privacy_skip", pat, "", win.selectedApp.label || "")
                            detailPopup.close()
                        }
                    }
                }
                ToolButton {
                    text: "×"
                    focusPolicy: Qt.NoFocus
                    onClicked: detailPopup.close()
                }
            }

            // Per-device breakdown pills
            Flow {
                Layout.fillWidth: true
                spacing: 8
                visible: win.selectedApp && win.selectedApp.devices && win.selectedApp.devices.length > 0
                Repeater {
                    model: win.selectedApp ? win.selectedApp.devices : []
                    delegate: Rectangle {
                        required property var modelData
                        implicitWidth: dPillLbl.implicitWidth + 16
                        implicitHeight: 24
                        radius: 12
                        color: win.surfaceColor
                        border.color: win.borderColor
                        Label {
                            id: dPillLbl
                            anchors.centerIn: parent
                            text: modelData.deviceName + " · " + modelData.durationLabel
                            font.pixelSize: 11
                            color: theme.foreground
                        }
                    }
                }
            }

            // 24h mini timeline bar
            ColumnLayout {
                Layout.fillWidth: true
                spacing: 4
                Label {
                    text: qsTr("今日分布时间轴（04:00 – 次日 04:00）")
                    font.pixelSize: 11
                    color: win.mutedColor
                }
                Rectangle {
                    Layout.fillWidth: true
                    Layout.preferredHeight: 18
                    radius: 4
                    color: win.surfaceColor
                    border.color: win.borderColor
                    clip: true

                    Repeater {
                        model: win.selectedApp ? win.selectedApp.segments : []
                        delegate: Rectangle {
                            required property var modelData
                            readonly property real daySpan: Math.max(1, backend.dayEndAt - backend.dayStartAt)
                            x: Math.max(0, ((modelData.startedAt - backend.dayStartAt) / daySpan) * parent.width)
                            width: Math.max(3, ((modelData.endedAt - modelData.startedAt) / daySpan) * parent.width)
                            y: 2
                            height: parent.height - 4
                            radius: 2
                            color: win.selectedApp ? win.selectedApp.categoryColor : theme.accent
                        }
                    }
                }
            }

            Label {
                text: qsTr("使用明细（%1 条）").arg(win.selectedApp && win.selectedApp.segments ? win.selectedApp.segments.length : 0)
                font.pixelSize: 12
                font.bold: true
                color: win.mutedColor
            }

            ListView {
                Layout.fillWidth: true
                Layout.fillHeight: true
                clip: true
                spacing: 6
                model: win.selectedApp ? win.selectedApp.segments : []
                delegate: Rectangle {
                    required property var modelData
                    width: ListView.view.width
                    implicitHeight: 38
                    radius: 6
                    color: win.surfaceColor

                    RowLayout {
                        anchors.fill: parent
                        anchors.leftMargin: 12
                        anchors.rightMargin: 12
                        spacing: 10
                        Label {
                            text: modelData.rangeLabel
                            font.pixelSize: 12
                            font.bold: true
                            color: theme.foreground
                        }
                        Label {
                            text: modelData.deviceName
                            font.pixelSize: 11
                            color: theme.accent
                        }
                        Label {
                            Layout.fillWidth: true
                            text: modelData.title
                            font.pixelSize: 11
                            color: win.mutedColor
                            elide: Text.ElideRight
                        }
                        Label {
                            text: modelData.durationLabel
                            font.pixelSize: 12
                            color: theme.foreground
                        }
                    }
                }
            }
        }
    }

    // ============================================================
    // ADD TASK DIALOG
    // ============================================================
    Dialog {
        id: addTaskDialog
        anchors.centerIn: Overlay.overlay
        modal: true
        title: qsTr("新建计划任务")
        onOpened: taskTitleField.forceActiveFocus()
        background: Rectangle {
            color: theme.background
            border.color: win.borderColor
            radius: Math.min(12, theme.radius > 0 ? theme.radius : 12)
        }
        contentItem: ColumnLayout {
            implicitWidth: 420
            spacing: 12
            TextField {
                id: taskTitleField
                Layout.fillWidth: true
                placeholderText: qsTr("任务标题（如：资料分析 2 篇 + 速算）")
            }
            TextField {
                id: taskGroupField
                Layout.fillWidth: true
                placeholderText: qsTr("目标分组（如：阶段冲刺目标 / 长期项目）")
            }
            RowLayout {
                Layout.fillWidth: true
                spacing: 10
                TextField {
                    id: taskDeadlineField
                    Layout.fillWidth: true
                    placeholderText: qsTr("截止日期（如：2026-03-15，可选）")
                }
                TextField {
                    id: taskMinField
                    Layout.preferredWidth: 110
                    text: "60"
                    placeholderText: qsTr("每日分钟")
                }
            }
            RowLayout {
                Layout.fillWidth: true
                Item { Layout.fillWidth: true }
                Button {
                    text: qsTr("取消")
                    onClicked: addTaskDialog.close()
                }
                Button {
                    id: saveTaskBtn
                    text: qsTr("保存")
                    implicitHeight: 34
                    leftPadding: 14
                    rightPadding: 14
                    onClicked: {
                        backend.createPlanTask(taskTitleField.text, taskGroupField.text, taskDeadlineField.text, parseInt(taskMinField.text) || 60)
                        taskTitleField.text = ""
                        addTaskDialog.close()
                    }
                    background: Rectangle {
                        radius: 8
                        color: saveTaskBtn.enabled ? (saveTaskBtn.down ? Qt.darker(theme.accent, 1.1) : theme.accent) : win.borderColor
                    }
                    contentItem: Label {
                        text: saveTaskBtn.text
                        font.pixelSize: 12
                        font.bold: true
                        color: saveTaskBtn.enabled ? theme.accentForeground : win.mutedColor
                        horizontalAlignment: Text.AlignHCenter
                        verticalAlignment: Text.AlignVCenter
                    }
                }
            }
        }
    }

    // ============================================================
    // IMPORT KEEP / GEMINI DIALOG
    // ============================================================
    Dialog {
        id: importDialog
        anchors.centerIn: Overlay.overlay
        modal: true
        title: qsTr("从 Gemini / Google Keep 导入计划")
        onOpened: importArea.forceActiveFocus()
        background: Rectangle {
            color: theme.background
            border.color: win.borderColor
            radius: Math.min(12, theme.radius > 0 ? theme.radius : 12)
        }
        contentItem: ColumnLayout {
            implicitWidth: 500
            spacing: 12
            ScrollView {
                Layout.fillWidth: true
                Layout.preferredHeight: 220
                TextArea {
                    id: importArea
                    wrapMode: TextArea.Wrap
                    placeholderText: qsTr("粘贴 Gemini 整理的 Markdown 或 Google Keep 清单…")
                }
            }
            RowLayout {
                Layout.fillWidth: true
                CheckBox {
                    id: replaceModeChk
                    text: qsTr("覆盖现有任务")
                }
                Item { Layout.fillWidth: true }
                Button {
                    text: qsTr("取消")
                    onClicked: importDialog.close()
                }
                Button {
                    id: doImportBtn
                    text: qsTr("导入")
                    implicitHeight: 34
                    leftPadding: 14
                    rightPadding: 14
                    onClicked: {
                        backend.importPlanMarkdown(importArea.text, replaceModeChk.checked ? "replace" : "append")
                        importArea.text = ""
                        importDialog.close()
                    }
                    background: Rectangle {
                        radius: 8
                        color: doImportBtn.enabled ? (doImportBtn.down ? Qt.darker(theme.accent, 1.1) : theme.accent) : win.borderColor
                    }
                    contentItem: Label {
                        text: doImportBtn.text
                        font.pixelSize: 12
                        font.bold: true
                        color: doImportBtn.enabled ? theme.accentForeground : win.mutedColor
                        horizontalAlignment: Text.AlignHCenter
                        verticalAlignment: Text.AlignVCenter
                    }
                }
            }
        }
    }

    Dialog {
        id: clearGoalsDialog
        modal: true
        anchors.centerIn: parent
        width: Math.min(420, win.width - 48)
        title: qsTr("清空旧目标")
        standardButtons: Dialog.Cancel | Dialog.Ok
        onAccepted: backend.clearGoals(true, false)
        Label {
            width: parent.width
            wrapMode: Text.Wrap
            text: qsTr("将清空当前目标、任务、推进格、草案与事件锚点；作息节点与历史时间记录会保留。")
            color: theme.foreground
            font.pixelSize: 13
        }
    }

    // ============================================================
    // AI REVIEW & CHAT POPUP (A)
    // ============================================================
    Popup {
        id: aiPopup
        anchors.centerIn: Overlay.overlay
        width: Math.min(680, win.width - 48)
        height: Math.min(580, win.height - 64)
        modal: true
        focus: true
        padding: 20
        background: Rectangle {
            color: theme.background
            border.color: win.borderColor
            radius: Math.min(12, theme.radius > 0 ? theme.radius : 12)
        }

        ColumnLayout {
            anchors.fill: parent
            spacing: 12
            LayoutMirroring.enabled: win.rightToLeft
            LayoutMirroring.childrenInherit: true

            RowLayout {
                Layout.fillWidth: true
                spacing: 10
                Label {
                    Layout.fillWidth: true
                    text: qsTr("✦ AI 复盘与助手")
                    font.pixelSize: 17
                    font.bold: true
                    color: theme.foreground
                }
                Button {
                    id: genRevBtn
                    text: backend.aiBusy ? qsTr("思考中…") : (backend.reviewText.length > 0 ? qsTr("重新生成复盘") : qsTr("生成今日复盘"))
                    enabled: !backend.aiBusy
                    focusPolicy: Qt.NoFocus
                    implicitHeight: 34
                    leftPadding: 14
                    rightPadding: 14
                    onClicked: backend.generateReview()
                    background: Rectangle {
                        radius: 8
                        color: genRevBtn.enabled ? (genRevBtn.down ? Qt.darker(theme.accent, 1.1) : theme.accent) : win.borderColor
                    }
                    contentItem: Label {
                        text: genRevBtn.text
                        font.pixelSize: 12
                        font.bold: true
                        color: genRevBtn.enabled ? theme.accentForeground : win.mutedColor
                        horizontalAlignment: Text.AlignHCenter
                        verticalAlignment: Text.AlignVCenter
                    }
                }
                ToolButton {
                    text: "×"
                    focusPolicy: Qt.NoFocus
                    onClicked: aiPopup.close()
                }
            }

            ScrollView {
                Layout.fillWidth: true
                Layout.fillHeight: true
                contentWidth: availableWidth
                clip: true

                ColumnLayout {
                    width: parent.width
                    spacing: 12

                    Rectangle {
                        Layout.fillWidth: true
                        implicitHeight: revCol.implicitHeight + 24
                        radius: Math.min(10, theme.radius > 0 ? theme.radius : 10)
                        color: win.surfaceColor
                        border.color: win.borderColor

                        ColumnLayout {
                            id: revCol
                            anchors.fill: parent
                            anchors.margins: 14
                            spacing: 6
                            Label {
                                text: backend.reviewModel.length > 0 ? qsTr("今日跨设备复盘 · ") + backend.reviewModel : qsTr("今日跨设备复盘")
                                font.pixelSize: 11
                                font.bold: true
                                color: win.mutedColor
                            }
                            Label {
                                Layout.fillWidth: true
                                text: backend.reviewText.length > 0 ? backend.reviewText : qsTr("今天还没有生成复盘。点击上方「生成今日复盘」，AI 会结合三端时长与目标进度给出总结与明日建议。")
                                font.pixelSize: 13
                                color: backend.reviewText.length > 0 ? theme.foreground : win.mutedColor
                                wrapMode: Text.Wrap
                            }
                        }
                    }

                    Repeater {
                        model: backend.aiChatMessages
                        delegate: Rectangle {
                            required property var modelData
                            readonly property bool isUser: modelData.role === "user"
                            Layout.fillWidth: true
                            implicitHeight: msgLbl.implicitHeight + 18
                            radius: 8
                            color: isUser ? theme.accent : win.surfaceColor

                            Label {
                                id: msgLbl
                                anchors.fill: parent
                                anchors.margins: 10
                                text: modelData.content
                                font.pixelSize: 13
                                color: isUser ? theme.accentForeground : theme.foreground
                                wrapMode: Text.Wrap
                            }
                        }
                    }
                }
            }

            RowLayout {
                Layout.fillWidth: true
                spacing: 8
                TextField {
                    id: aiInput
                    Layout.fillWidth: true
                    enabled: !backend.aiBusy
                    placeholderText: qsTr("随手问一句，比如：今天进度够吗？明天怎么排？")
                    onAccepted: {
                        if (text.trim().length > 0) {
                            backend.sendChatMessage(text)
                            text = ""
                        }
                    }
                }
                Button {
                    id: sendAiBtn
                    text: qsTr("发送")
                    enabled: !backend.aiBusy && aiInput.text.trim().length > 0
                    implicitHeight: 34
                    leftPadding: 14
                    rightPadding: 14
                    onClicked: {
                        backend.sendChatMessage(aiInput.text)
                        aiInput.text = ""
                    }
                    background: Rectangle {
                        radius: 8
                        color: sendAiBtn.enabled ? (sendAiBtn.down ? Qt.darker(theme.accent, 1.1) : theme.accent) : win.borderColor
                    }
                    contentItem: Label {
                        text: sendAiBtn.text
                        font.pixelSize: 12
                        font.bold: true
                        color: sendAiBtn.enabled ? theme.accentForeground : win.mutedColor
                        horizontalAlignment: Text.AlignHCenter
                        verticalAlignment: Text.AlignVCenter
                    }
                }
            }
        }
    }

    // ============================================================
    // KEYBOARD SHORTCUTS POPUP (?)
    // ============================================================
    Popup {
        id: helpPopup
        objectName: "help"
        anchors.centerIn: Overlay.overlay
        modal: true
        focus: true
        padding: 24
        background: Rectangle {
            color: theme.background
            border.color: win.borderColor
            radius: Math.min(12, theme.radius > 0 ? theme.radius : 12)
        }

        ColumnLayout {
            spacing: 8
            LayoutMirroring.enabled: win.rightToLeft
            LayoutMirroring.childrenInherit: true

            Repeater {
                model: [
                    { keys: "1–4", action: qsTr("切换 今天 / 账本 / 蓝图 / 设置") },
                    { keys: "A", action: qsTr("打开 AI 复盘与助手") },
                    { keys: "[ / ]", action: qsTr("切换前一天 / 后一天") },
                    { keys: "R", action: qsTr("立即双向同步") },
                    { keys: "Space", action: qsTr("暂停 / 恢复记录") },
                    { keys: ",", action: qsTr("切换到设置") },
                    { keys: "?", action: qsTr("显示或隐藏快捷键") },
                    { keys: "Q", action: qsTr("退出") }
                ]
                delegate: RowLayout {
                    required property var modelData
                    spacing: 24
                    Label {
                        Layout.preferredWidth: 72
                        text: modelData.keys
                        color: theme.accent
                        font.bold: true
                    }
                    Label { text: modelData.action }
                }
            }
        }
    }
}
