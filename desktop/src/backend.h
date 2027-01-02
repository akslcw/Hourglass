#pragma once

#include <QJsonArray>
#include <QJsonObject>
#include <QNetworkAccessManager>
#include <QObject>
#include <QString>
#include <QTimer>
#include <QVariantList>
#include <QVariantMap>

class Backend : public QObject {
    Q_OBJECT

    Q_PROPERTY(QString date READ date NOTIFY changed)
    Q_PROPERTY(QString dateLabel READ dateLabel NOTIFY changed)
    Q_PROPERTY(bool isToday READ isToday NOTIFY changed)
    Q_PROPERTY(bool loading READ loading NOTIFY changed)
    Q_PROPERTY(bool syncing READ syncing NOTIFY changed)
    Q_PROPERTY(bool reachable READ reachable NOTIFY changed)
    Q_PROPERTY(bool paused READ paused NOTIFY changed)
    Q_PROPERTY(QString statusText READ statusText NOTIFY changed)
    Q_PROPERTY(QString remoteSyncUrl READ remoteSyncUrl NOTIFY changed)
    Q_PROPERTY(bool remoteHasToken READ remoteHasToken NOTIFY changed)
    Q_PROPERTY(QString remoteSyncStatus READ remoteSyncStatus NOTIFY changed)
    Q_PROPERTY(QString remoteLastError READ remoteLastError NOTIFY changed)

    Q_PROPERTY(qint64 activeMs READ activeMs NOTIFY changed)
    Q_PROPERTY(QString activeLabel READ activeLabel NOTIFY changed)
    Q_PROPERTY(qint64 dayStartAt READ dayStartAt NOTIFY changed)
    Q_PROPERTY(qint64 dayEndAt READ dayEndAt NOTIFY changed)
    Q_PROPERTY(QString selectedDeviceId READ selectedDeviceId NOTIFY changed)
    Q_PROPERTY(QVariantList deviceTotals READ deviceTotals NOTIFY changed)
    Q_PROPERTY(QVariantList appModules READ appModules NOTIFY changed)
    Q_PROPERTY(QVariantMap offlineGap READ offlineGap NOTIFY changed)
    Q_PROPERTY(QVariantList offlineGaps READ offlineGaps NOTIFY changed)

    Q_PROPERTY(QString planTitle READ planTitle NOTIFY changed)
    Q_PROPERTY(QString planGuardrail READ planGuardrail NOTIFY changed)
    Q_PROPERTY(QVariantList planGroups READ planGroups NOTIFY changed)
    Q_PROPERTY(QVariantList todayFocusTasks READ todayFocusTasks NOTIFY changed)
    Q_PROPERTY(int totalTaskCount READ totalTaskCount NOTIFY changed)
    Q_PROPERTY(int doneTaskCount READ doneTaskCount NOTIFY changed)

    Q_PROPERTY(QString reviewText READ reviewText NOTIFY changed)
    Q_PROPERTY(QString reviewModel READ reviewModel NOTIFY changed)
    Q_PROPERTY(bool aiBusy READ aiBusy NOTIFY changed)
    Q_PROPERTY(QVariantList aiChatMessages READ aiChatMessages NOTIFY changed)

    Q_PROPERTY(QVariantList anchors READ anchors NOTIFY changed)
    Q_PROPERTY(QVariantList dailyBlocks READ dailyBlocks NOTIFY changed)
    Q_PROPERTY(QVariantList unscheduledTodos READ unscheduledTodos NOTIFY changed)
    Q_PROPERTY(QVariantList weekRhythm READ weekRhythm NOTIFY changed)
    Q_PROPERTY(QVariantList pendingProposals READ pendingProposals NOTIFY changed)
    Q_PROPERTY(QVariantList todayProposals READ todayProposals NOTIFY changed)
    Q_PROPERTY(QVariantList blueprintProposals READ blueprintProposals NOTIFY changed)
    Q_PROPERTY(QString museBrief READ museBrief NOTIFY changed)
    Q_PROPERTY(QString museBriefAuthor READ museBriefAuthor NOTIFY changed)
    Q_PROPERTY(QString todayMuseReply READ todayMuseReply NOTIFY changed)
    Q_PROPERTY(QString todayMuseReplyAuthor READ todayMuseReplyAuthor NOTIFY changed)
    Q_PROPERTY(QString blueprintMuseReply READ blueprintMuseReply NOTIFY changed)
    Q_PROPERTY(QString blueprintMuseReplyAuthor READ blueprintMuseReplyAuthor NOTIFY changed)
    Q_PROPERTY(bool waitingMuse READ waitingMuse NOTIFY changed)
    Q_PROPERTY(bool orbitBusy READ orbitBusy NOTIFY changed)
    Q_PROPERTY(int driftMin READ driftMin NOTIFY changed)
    Q_PROPERTY(int driftLimitMin READ driftLimitMin NOTIFY changed)
    Q_PROPERTY(bool driftExceeded READ driftExceeded NOTIFY changed)
    Q_PROPERTY(QString wakeClock READ wakeClock NOTIFY changed)
    Q_PROPERTY(QString wakeTargetClock READ wakeTargetClock NOTIFY changed)
    Q_PROPERTY(int wakeLateMin READ wakeLateMin NOTIFY changed)
    Q_PROPERTY(bool wakeExceeded READ wakeExceeded NOTIFY changed)
    Q_PROPERTY(QString bedtime READ bedtime NOTIFY changed)
    Q_PROPERTY(QString proposalOwner READ proposalOwner NOTIFY changed)
    Q_PROPERTY(QString nextAnchorText READ nextAnchorText NOTIFY changed)
    Q_PROPERTY(QString sayReply READ sayReply NOTIFY changed)
    Q_PROPERTY(QString sayModel READ sayModel NOTIFY changed)
    Q_PROPERTY(QString todayReview READ todayReview NOTIFY changed)
    Q_PROPERTY(QString yesterdayReview READ yesterdayReview NOTIFY changed)
    Q_PROPERTY(bool hasOtherApps READ hasOtherApps NOTIFY changed)
    Q_PROPERTY(QVariantList userRules READ userRules NOTIFY changed)

public:
    explicit Backend(QObject *parent = nullptr);

    QString date() const { return m_date; }
    QString dateLabel() const;
    bool isToday() const;
    bool loading() const { return m_loading; }
    bool syncing() const { return m_syncing; }
    bool reachable() const { return m_reachable; }
    bool paused() const { return m_paused; }
    QString statusText() const { return m_statusText; }
    QString remoteSyncUrl() const { return m_remoteSyncUrl; }
    bool remoteHasToken() const { return m_remoteHasToken; }
    QString remoteSyncStatus() const { return m_remoteSyncStatus; }
    QString remoteLastError() const { return m_remoteLastError; }

    qint64 activeMs() const { return m_activeMs; }
    QString activeLabel() const { return formatDuration(m_activeMs); }
    qint64 dayStartAt() const { return m_dayStartAt; }
    qint64 dayEndAt() const { return m_dayEndAt; }
    QString selectedDeviceId() const { return m_selectedDeviceId; }
    QVariantList deviceTotals() const { return m_deviceTotals; }
    QVariantList appModules() const { return m_filteredAppModules; }
    QVariantMap offlineGap() const { return m_offlineGap; }
    QVariantList offlineGaps() const { return m_offlineGaps; }

    QString planTitle() const { return m_planTitle; }
    QString planGuardrail() const { return m_planGuardrail; }
    QVariantList planGroups() const { return m_planGroups; }
    QVariantList todayFocusTasks() const { return m_todayFocusTasks; }
    int totalTaskCount() const { return m_totalTaskCount; }
    int doneTaskCount() const { return m_doneTaskCount; }

    QString reviewText() const { return m_reviewText; }
    QString reviewModel() const { return m_reviewModel; }
    bool aiBusy() const { return m_aiBusy; }
    QVariantList aiChatMessages() const { return m_aiChatMessages; }

    QVariantList anchors() const { return m_anchors; }
    QVariantList dailyBlocks() const { return m_dailyBlocks; }
    QVariantList unscheduledTodos() const { return m_unscheduledTodos; }
    QVariantList weekRhythm() const { return m_weekRhythm; }
    QVariantList pendingProposals() const { return m_pendingProposals; }
    QVariantList todayProposals() const { return m_todayProposals; }
    QVariantList blueprintProposals() const { return m_blueprintProposals; }
    QString museBrief() const { return m_museBrief; }
    QString museBriefAuthor() const { return m_museBriefAuthor; }
    QString todayMuseReply() const { return m_todayMuseReply; }
    QString todayMuseReplyAuthor() const { return m_todayMuseReplyAuthor; }
    QString blueprintMuseReply() const { return m_blueprintMuseReply; }
    QString blueprintMuseReplyAuthor() const { return m_blueprintMuseReplyAuthor; }
    bool waitingMuse() const { return m_waitingMuse; }
    bool orbitBusy() const { return m_orbitBusy; }
    int driftMin() const { return m_driftMin; }
    int driftLimitMin() const { return m_driftLimitMin; }
    bool driftExceeded() const { return m_driftExceeded; }
    QString wakeClock() const { return m_wakeClock; }
    QString wakeTargetClock() const { return m_wakeTargetClock; }
    int wakeLateMin() const { return m_wakeLateMin; }
    bool wakeExceeded() const { return m_wakeExceeded; }
    QString bedtime() const { return m_bedtime; }
    QString proposalOwner() const { return m_proposalOwner; }
    QString nextAnchorText() const { return m_nextAnchorText; }
    QString sayReply() const { return m_sayReply; }
    QString sayModel() const { return m_sayModel; }
    QString todayReview() const { return m_todayReview; }
    QString yesterdayReview() const { return m_yesterdayReview; }
    bool hasOtherApps() const { return m_hasOtherApps; }
    QVariantList userRules() const { return m_userRules; }

    Q_INVOKABLE void refresh();
    Q_INVOKABLE void stepDate(int deltaDays);
    Q_INVOKABLE void goToday();
    Q_INVOKABLE void selectDevice(const QString &deviceId);
    Q_INVOKABLE void togglePause();
    Q_INVOKABLE void syncNow(bool full = false);
    Q_INVOKABLE void toggleTaskStatus(const QString &taskId);
    Q_INVOKABLE void toggleChecklistItem(const QString &taskId, const QString &itemId);
    Q_INVOKABLE void addChecklistItem(const QString &taskId, const QString &text);
    Q_INVOKABLE void createPlanTask(const QString &title, const QString &groupName, const QString &deadline, int targetDailyMin);
    Q_INVOKABLE void deletePlanTask(const QString &taskId);
    Q_INVOKABLE void importPlanMarkdown(const QString &text, const QString &mode);
    Q_INVOKABLE void logOfflineGap(const QString &category, const QString &title);
    Q_INVOKABLE void logOfflineRange(qint64 startedAt, qint64 endedAt, const QString &category, const QString &title);
    Q_INVOKABLE void saveRemoteSync(const QString &url, const QString &token);
    Q_INVOKABLE void loginRemoteSync(const QString &url, const QString &password);
    Q_INVOKABLE void loadReview();
    Q_INVOKABLE void generateReview();
    Q_INVOKABLE void sendChatMessage(const QString &text);
    Q_INVOKABLE void clearChat();
    Q_INVOKABLE void toggleDailyBlock(const QString &blockId, const QString &currentStatus);
    Q_INVOKABLE void addDailyBlock(const QString &title, const QString &slot, int targetMin);
    Q_INVOKABLE void submitChangeNote(const QString &text, bool autoPropose);
    Q_INVOKABLE void applyProposal(const QString &proposalId);
    Q_INVOKABLE void rejectProposal(const QString &proposalId);
    Q_INVOKABLE void say(const QString &text, const QString &intent = QStringLiteral("auto"), const QString &scope = QStringLiteral("today"));
    Q_INVOKABLE void dismissMuseReply(const QString &scope = QStringLiteral("today"));
    Q_INVOKABLE void stopMusePoll();
    Q_INVOKABLE void clearSayReply();
    Q_INVOKABLE void planDay();
    Q_INVOKABLE void generateGoalBlueprint(const QString &text, bool immediate);
    Q_INVOKABLE void clearGoals(bool includeEventAnchors = true, bool includeTodos = false);
    Q_INVOKABLE void saveGuardrails(int driftLimitMin, const QString &bedtime, const QString &proposalOwner);
    Q_INVOKABLE void classifyOtherApps();
    Q_INVOKABLE void addRule(const QString &ruleType, const QString &pattern, const QString &category = QString(), const QString &label = QString());
    Q_INVOKABLE void deleteRule(const QString &ruleId);
    Q_INVOKABLE void triageBlock(const QString &blockId, const QString &action);
    Q_INVOKABLE void setWindowActive(bool active);
    Q_INVOKABLE static QString formatDuration(qint64 ms);
    Q_INVOKABLE static QString formatClock(qint64 epochMs);

    // Helpers used by unit tests to inject JSON without a live HTTP server.
    void applyTimelineJson(const QJsonObject &obj);
    void applyPlanJson(const QJsonObject &obj);
    void applySettingsJson(const QJsonObject &obj);

signals:
    void changed();

private:
    static QString physiologicalToday();
    static QString categoryLabel(const QString &cat);
    static QString categoryColor(const QString &cat);
    static QString daysLeftText(const QString &deadline);

    void setStatusMessage(const QString &msg);
    void rebuildFilteredModules();
    void fetchTimeline();
    void fetchPlan();
    void fetchOrbit(bool forceSync = false);
    void fetchStatus();
    void fetchSettings();
    void fetchRules();
    void startMusePoll(const QString &scope);
    void sendJson(const QByteArray &method, const QString &path, const QJsonObject &body, std::function<void(bool, const QJsonObject &, const QString &)> cb);

    QString m_baseUrl;
    QNetworkAccessManager m_nam;
    QTimer m_pollTimer;
    QTimer m_toastTimer;
    QTimer m_musePollTimer;
    int m_musePollTicks = 0;
    QString m_musePollScope;
    QString m_museBaselinePropId;
    QString m_museBaselineReply;
    QString m_museBaselineBrief;
    bool m_waitingMuse = false;
    bool m_windowActive = true;

    QString m_date;
    bool m_loading = false;
    bool m_syncing = false;
    bool m_reachable = true;
    bool m_paused = false;
    QString m_statusText;
    QString m_remoteSyncUrl;
    bool m_remoteHasToken = false;
    QString m_remoteSyncStatus;
    QString m_remoteLastError;

    qint64 m_activeMs = 0;
    qint64 m_dayStartAt = 0;
    qint64 m_dayEndAt = 0;
    QString m_selectedDeviceId;
    QVariantList m_deviceTotals;
    QVariantList m_rawAppModules;
    QVariantList m_filteredAppModules;
    QVariantMap m_offlineGap;
    QVariantList m_offlineGaps;

    QString m_planTitle;
    QString m_planGuardrail;
    QJsonArray m_rawTasks;
    QVariantList m_planGroups;
    QVariantList m_userRules;
    QVariantList m_todayFocusTasks;
    int m_totalTaskCount = 0;
    int m_doneTaskCount = 0;

    QString m_reviewText;
    QString m_reviewModel;
    bool m_aiBusy = false;
    QVariantList m_aiChatMessages;

    QVariantList m_anchors;
    QVariantList m_dailyBlocks;
    QVariantList m_unscheduledTodos;
    QVariantList m_weekRhythm;
    QVariantList m_pendingProposals;
    QVariantList m_todayProposals;
    QVariantList m_blueprintProposals;
    QString m_museBrief;
    QString m_museBriefAuthor = QStringLiteral("Muse");
    QString m_todayMuseReply;
    QString m_todayMuseReplyAuthor = QStringLiteral("Muse");
    QString m_blueprintMuseReply;
    QString m_blueprintMuseReplyAuthor = QStringLiteral("Muse");
    bool m_orbitBusy = false;
    int m_driftMin = 0;
    int m_driftLimitMin = 60;
    bool m_driftExceeded = false;
    QString m_wakeClock;
    QString m_wakeTargetClock = QStringLiteral("08:00");
    int m_wakeLateMin = 0;
    bool m_wakeExceeded = false;
    QString m_bedtime = QStringLiteral("00:00");
    QString m_proposalOwner = QStringLiteral("muse_first");
    QString m_nextAnchorText;
    QString m_sayReply;
    QString m_sayModel;
    QString m_todayReview;
    QString m_yesterdayReview;
    bool m_hasOtherApps = false;
};
