#include "backend.h"

#include <QDate>
#include <QDateTime>
#include <QJsonDocument>
#include <QNetworkReply>
#include <QNetworkRequest>
#include <QUrl>
#include <QUuid>
#include <algorithm>

Backend::Backend(QObject *parent)
    : QObject(parent),
      m_baseUrl(qEnvironmentVariable("HOURGLASS_API_URL", "http://127.0.0.1:7468")),
      m_date(physiologicalToday()) {
    while (m_baseUrl.endsWith('/'))
        m_baseUrl.chop(1);

    m_pollTimer.setInterval(30000);
    connect(&m_pollTimer, &QTimer::timeout, this, [this] {
        if (m_windowActive)
            refresh();
    });

    m_toastTimer.setSingleShot(true);
    m_toastTimer.setInterval(3200);
    connect(&m_toastTimer, &QTimer::timeout, this, [this] {
        if (!m_statusText.isEmpty()) {
            m_statusText.clear();
            emit changed();
        }
    });

    m_musePollTimer.setInterval(5000);
    connect(&m_musePollTimer, &QTimer::timeout, this, [this] {
        m_musePollTicks++;
        fetchOrbit(true);
        if (m_musePollTicks == 12) {
            m_musePollTimer.setInterval(10000);
        }
        if (m_musePollTicks >= 24) {
            stopMusePoll();
        }
    });

    if (!qEnvironmentVariableIsSet("HOURGLASS_NO_AUTO_FETCH")) {
        QTimer::singleShot(0, this, &Backend::refresh);
        m_pollTimer.start();
    }
}

QString Backend::physiologicalToday() {
    QDateTime now = QDateTime::currentDateTime();
    if (now.time().hour() < 4)
        now = now.addDays(-1);
    return now.date().toString(Qt::ISODate);
}

bool Backend::isToday() const {
    return m_date == physiologicalToday();
}

QString Backend::dateLabel() const {
    const QDate d = QDate::fromString(m_date, Qt::ISODate);
    const QDate today = QDate::fromString(physiologicalToday(), Qt::ISODate);
    if (!d.isValid())
        return m_date;
    const QString md = QStringLiteral("%1月%2日").arg(d.month()).arg(d.day());
    const qint64 diff = d.daysTo(today);
    if (diff == 0)
        return QStringLiteral("今天 · ") + md;
    if (diff == 1)
        return QStringLiteral("昨天 · ") + md;
    if (diff == 2)
        return QStringLiteral("前天 · ") + md;
    return md;
}

QString Backend::formatDuration(qint64 ms) {
    if (ms <= 0)
        return QStringLiteral("0 分");
    const qint64 totalMin = (ms + 30000) / 60000;
    if (totalMin <= 0)
        return QStringLiteral("<1 分");
    const qint64 h = totalMin / 60;
    const qint64 m = totalMin % 60;
    if (h > 0 && m > 0)
        return QStringLiteral("%1 小时 %2 分").arg(h).arg(m);
    if (h > 0)
        return QStringLiteral("%1 小时").arg(h);
    return QStringLiteral("%1 分").arg(m);
}

QString Backend::formatClock(qint64 epochMs) {
    if (epochMs <= 0)
        return QStringLiteral("--:--");
    return QDateTime::fromMSecsSinceEpoch(epochMs).toString(QStringLiteral("HH:mm"));
}

QString Backend::categoryLabel(const QString &cat) {
    if (cat == "work") return QStringLiteral("工作");
    if (cat == "study") return QStringLiteral("学习");
    if (cat == "leisure") return QStringLiteral("娱乐");
    if (cat == "social") return QStringLiteral("社交");
    if (cat == "tools") return QStringLiteral("工具");
    if (cat == "meal") return QStringLiteral("饮食");
    if (cat == "sleep") return QStringLiteral("睡眠");
    if (cat == "exercise") return QStringLiteral("运动");
    if (cat == "commute") return QStringLiteral("通勤");
    return QStringLiteral("其他");
}

QString Backend::categoryColor(const QString &cat) {
    if (cat == "work") return QStringLiteral("#3B82F6");
    if (cat == "study") return QStringLiteral("#10B981");
    if (cat == "leisure") return QStringLiteral("#E5484D");
    if (cat == "social") return QStringLiteral("#8B5CF6");
    if (cat == "tools") return QStringLiteral("#64748B");
    if (cat == "meal") return QStringLiteral("#F59E0B");
    if (cat == "sleep") return QStringLiteral("#6366F1");
    if (cat == "exercise") return QStringLiteral("#22C55E");
    return QStringLiteral("#71717A");
}

QString Backend::daysLeftText(const QString &deadline) {
    if (deadline.trimmed().isEmpty())
        return QString();
    const QDate target = QDate::fromString(deadline.trimmed(), Qt::ISODate);
    if (!target.isValid())
        return deadline;
    const qint64 days = QDate::currentDate().daysTo(target);
    if (days > 0)
        return QStringLiteral("距目标 %1 天").arg(days);
    if (days == 0)
        return QStringLiteral("就在今天");
    return QStringLiteral("已过 %1 天").arg(-days);
}

void Backend::setStatusMessage(const QString &msg) {
    m_statusText = msg;
    if (!msg.isEmpty())
        m_toastTimer.start();
    emit changed();
}

void Backend::setWindowActive(bool active) {
    m_windowActive = active;
    if (active && !qEnvironmentVariableIsSet("HOURGLASS_NO_AUTO_FETCH"))
        refresh();
}

void Backend::refresh() {
    m_loading = true;
    emit changed();
    fetchStatus();
    fetchTimeline();
    fetchPlan();
    fetchOrbit(true);
    fetchSettings();
    fetchRules();
}

void Backend::stepDate(int deltaDays) {
    QDate d = QDate::fromString(m_date, Qt::ISODate);
    if (!d.isValid())
        d = QDate::fromString(physiologicalToday(), Qt::ISODate);
    d = d.addDays(deltaDays);
    const QDate today = QDate::fromString(physiologicalToday(), Qt::ISODate);
    if (d > today)
        d = today;
    m_date = d.toString(Qt::ISODate);
    emit changed();
    refresh();
}

void Backend::goToday() {
    m_date = physiologicalToday();
    emit changed();
    refresh();
}

void Backend::selectDevice(const QString &deviceId) {
    if (m_selectedDeviceId == deviceId)
        m_selectedDeviceId.clear();
    else
        m_selectedDeviceId = deviceId;
    rebuildFilteredModules();
    emit changed();
}

void Backend::sendJson(const QByteArray &method, const QString &path, const QJsonObject &body,
                       std::function<void(bool, const QJsonObject &, const QString &)> cb) {
    QNetworkRequest req(QUrl(m_baseUrl + path));
    req.setHeader(QNetworkRequest::ContentTypeHeader, QStringLiteral("application/json"));
    req.setTransferTimeout(60000);

    QNetworkReply *reply = nullptr;
    if (method == "GET") {
        reply = m_nam.get(req);
    } else if (method == "DELETE") {
        reply = m_nam.deleteResource(req);
    } else {
        const QByteArray payload = QJsonDocument(body).toJson(QJsonDocument::Compact);
        reply = m_nam.sendCustomRequest(req, method, payload);
    }

    connect(reply, &QNetworkReply::finished, this, [this, reply, cb = std::move(cb)] {
        reply->deleteLater();
        const QByteArray raw = reply->readAll();
        const int code = reply->attribute(QNetworkRequest::HttpStatusCodeAttribute).toInt();
        const QJsonDocument doc = QJsonDocument::fromJson(raw);
        const QJsonObject obj = doc.isObject() ? doc.object() : QJsonObject();
        if (reply->error() != QNetworkReply::NoError || code < 200 || code >= 300) {
            const QString errMsg = obj.value("error").toString().isEmpty()
                ? reply->errorString()
                : obj.value("error").toString();
            cb(false, obj, errMsg);
            return;
        }
        cb(true, obj, QString());
    });
}

void Backend::fetchStatus() {
    sendJson("GET", QStringLiteral("/api/status"), {}, [this](bool ok, const QJsonObject &obj, const QString &) {
        m_reachable = ok;
        if (ok) {
            const qint64 pausedUntil = static_cast<qint64>(obj.value("pausedUntil").toDouble(0));
            m_paused = pausedUntil > QDateTime::currentMSecsSinceEpoch();
        }
        emit changed();
    });
}

void Backend::fetchTimeline() {
    sendJson("GET", QStringLiteral("/api/timeline?date=") + m_date, {},
             [this](bool ok, const QJsonObject &obj, const QString &err) {
                 m_loading = false;
                 m_reachable = ok;
                 if (ok) {
                     applyTimelineJson(obj);
                 } else {
                     setStatusMessage(QStringLiteral("无法连接本机引擎：") + err);
                 }
                 emit changed();
             });
}

void Backend::fetchPlan() {
    sendJson("GET", QStringLiteral("/api/plan?date=") + m_date, {},
             [this](bool ok, const QJsonObject &obj, const QString &) {
                 if (ok) {
                     applyPlanJson(obj);
                     emit changed();
                 }
             });
}

void Backend::fetchSettings() {
    sendJson("GET", QStringLiteral("/api/settings"), {},
             [this](bool ok, const QJsonObject &obj, const QString &) {
                 if (ok) {
                     applySettingsJson(obj);
                     emit changed();
                 }
             });
}

void Backend::applyTimelineJson(const QJsonObject &obj) {
    m_activeMs = static_cast<qint64>(obj.value("activeMs").toDouble(0));
    m_dayStartAt = static_cast<qint64>(obj.value("dayStartAt").toDouble(0));
    m_dayEndAt = static_cast<qint64>(obj.value("dayEndAt").toDouble(0));

    m_deviceTotals.clear();
    const QJsonArray devs = obj.value("deviceTotals").toArray();
    for (const QJsonValue &v : devs) {
        const QJsonObject d = v.toObject();
        const QString plat = d.value("platform").toString();
        QString name = d.value("deviceName").toString().trimmed();
        if (name.isEmpty())
            name = plat.startsWith("android") ? QStringLiteral("Android") : QStringLiteral("本机");
        const qint64 dur = static_cast<qint64>(d.value("durationMs").toDouble(0));
        m_deviceTotals.append(QVariantMap{
            {"deviceId", d.value("deviceId").toString()},
            {"deviceName", name},
            {"platform", plat},
            {"durationMs", dur},
            {"durationLabel", formatDuration(dur)},
        });
    }

    m_rawAppModules.clear();
    const QJsonArray apps = obj.value("appSummaries").toArray();
    for (const QJsonValue &v : apps) {
        const QJsonObject a = v.toObject();
        const QString cat = a.value("category").toString("other");
        QVariantList devList;
        for (const QJsonValue &dv : a.value("devices").toArray()) {
            const QJsonObject d = dv.toObject();
            const qint64 dur = static_cast<qint64>(d.value("durationMs").toDouble(0));
            const QString plat = d.value("platform").toString();
            QString name = d.value("deviceName").toString().trimmed();
            if (name.isEmpty())
                name = plat.startsWith("android") ? QStringLiteral("Android") : QStringLiteral("本机");
            devList.append(QVariantMap{
                {"deviceId", d.value("deviceId").toString()},
                {"deviceName", name},
                {"platform", plat},
                {"durationMs", dur},
                {"durationLabel", formatDuration(dur)},
            });
        }
        QVariantList segList;
        for (const QJsonValue &sv : a.value("segments").toArray()) {
            const QJsonObject s = sv.toObject();
            const qint64 st = static_cast<qint64>(s.value("startedAt").toDouble(0));
            const qint64 en = static_cast<qint64>(s.value("endedAt").toDouble(0));
            const qint64 dur = static_cast<qint64>(s.value("durationMs").toDouble(0));
            const QString plat = s.value("devicePlatform").toString();
            QString dname = s.value("deviceName").toString().trimmed();
            if (dname.isEmpty())
                dname = plat.startsWith("android") ? QStringLiteral("Android") : QStringLiteral("本机");
            segList.append(QVariantMap{
                {"id", s.value("id").toString()},
                {"startedAt", st},
                {"endedAt", en},
                {"durationMs", dur},
                {"durationLabel", formatDuration(dur)},
                {"rangeLabel", formatClock(st) + QStringLiteral("–") + formatClock(en)},
                {"deviceId", s.value("deviceId").toString()},
                {"deviceName", dname},
                {"title", s.value("title").toString()},
            });
        }
        const qint64 total = static_cast<qint64>(a.value("totalMs").toDouble(0));
        m_rawAppModules.append(QVariantMap{
            {"key", a.value("key").toString()},
            {"label", a.value("label").toString()},
            {"category", cat},
            {"categoryLabel", categoryLabel(cat)},
            {"categoryColor", categoryColor(cat)},
            {"totalMs", total},
            {"durationLabel", formatDuration(total)},
            {"sessionCount", a.value("sessionCount").toInt(segList.size())},
            {"devices", devList},
            {"segments", segList},
        });
    }

    // Collect all offline gaps (newest first) so user can pick any gap to fill in.
    m_offlineGap.clear();
    m_offlineGaps.clear();
    const QJsonArray segs = obj.value("segments").toArray();
    for (int i = segs.size() - 1; i >= 0; --i) {
        const QJsonObject s = segs[i].toObject();
        if (s.value("kind").toString() == "offline") {
            const qint64 st = static_cast<qint64>(s.value("startedAt").toDouble(0));
            const qint64 en = static_cast<qint64>(s.value("endedAt").toDouble(0));
            const qint64 dur = static_cast<qint64>(s.value("durationMs").toDouble(0));
            if (dur >= 15 * 60000) {
                const QJsonObject sug = s.value("suggestion").toObject();
                const QVariantMap gapMap{
                    {"id", s.value("id").toString()},
                    {"startedAt", st},
                    {"endedAt", en},
                    {"durationMs", dur},
                    {"durationLabel", formatDuration(dur)},
                    {"rangeLabel", formatClock(st) + QStringLiteral("–") + formatClock(en)},
                    {"sugCategory", sug.value("category").toString("study")},
                    {"sugLabel", sug.value("label").toString()},
                    {"sugReason", sug.value("reason").toString()},
                };
                m_offlineGaps.append(gapMap);
                if (m_offlineGap.isEmpty())
                    m_offlineGap = gapMap;
            }
        }
    }

    // Detect whether any app in category='other' has >= 5m usage
    m_hasOtherApps = false;
    for (const QVariant &v : m_rawAppModules) {
        const QVariantMap item = v.toMap();
        if (item.value("category").toString() == "other" && item.value("totalMs").toLongLong() >= 5 * 60000) {
            m_hasOtherApps = true;
            break;
        }
    }

    rebuildFilteredModules();
}

void Backend::rebuildFilteredModules() {
    QVariantList out;
    qint64 maxDur = 1;
    for (const QVariant &v : m_rawAppModules) {
        QVariantMap item = v.toMap();
        if (!m_selectedDeviceId.isEmpty()) {
            const QVariantList segs = item.value("segments").toList();
            QVariantList devSegs;
            qint64 dur = 0;
            for (const QVariant &sv : segs) {
                const QVariantMap sm = sv.toMap();
                if (sm.value("deviceId").toString() == m_selectedDeviceId) {
                    devSegs.append(sm);
                    dur += sm.value("durationMs").toLongLong();
                }
            }
            if (devSegs.isEmpty())
                continue;
            const QVariantList devs = item.value("devices").toList();
            QVariantList filteredDevs;
            for (const QVariant &dv : devs) {
                const QVariantMap dm = dv.toMap();
                if (dm.value("deviceId").toString() == m_selectedDeviceId) {
                    dur = dm.value("durationMs").toLongLong();
                    filteredDevs.append(dm);
                    break;
                }
            }
            item["totalMs"] = dur;
            item["durationLabel"] = formatDuration(dur);
            item["sessionCount"] = devSegs.size();
            item["segments"] = devSegs;
            item["devices"] = filteredDevs;
        }
        maxDur = std::max(maxDur, item.value("totalMs").toLongLong());
        out.append(item);
    }

    std::sort(out.begin(), out.end(), [](const QVariant &a, const QVariant &b) {
        return a.toMap().value("totalMs").toLongLong() > b.toMap().value("totalMs").toLongLong();
    });
    for (QVariant &v : out) {
        QVariantMap m = v.toMap();
        m["ratio"] = static_cast<double>(m.value("totalMs").toLongLong()) / static_cast<double>(maxDur);
        v = m;
    }
    m_filteredAppModules = out;
}

void Backend::applyPlanJson(const QJsonObject &obj) {
    const QJsonObject plan = obj.value("plan").toObject();
    m_planTitle = plan.value("title").toString();
    m_planGuardrail = plan.value("guardrail").toString();
    m_rawTasks = obj.value("tasks").toArray();

    m_planGroups.clear();
    m_todayFocusTasks.clear();
    m_totalTaskCount = 0;
    m_doneTaskCount = 0;

    QStringList groupOrder;
    QMap<QString, QVariantList> byGroup;
    QMap<QString, QString> groupDeadline;

    for (const QJsonValue &v : m_rawTasks) {
        const QJsonObject t = v.toObject();
        const QString id = t.value("id").toString();
        QString grp = t.value("groupName").toString().trimmed();
        if (grp.isEmpty())
            grp = QStringLiteral("阶段任务");
        const QString deadline = t.value("deadline").toString().trimmed();
        const QString status = t.value("status").toString("active");
        const bool done = (status == "done");
        m_totalTaskCount++;
        if (done)
            m_doneTaskCount++;

        QVariantList chkList;
        int chkDone = 0;
        for (const QJsonValue &cv : t.value("checklist").toArray()) {
            const QJsonObject c = cv.toObject();
            const bool cd = c.value("done").toBool();
            if (cd) chkDone++;
            chkList.append(QVariantMap{
                {"id", c.value("id").toString()},
                {"text", c.value("text").toString()},
                {"done", cd},
            });
        }

        const QVariantMap taskMap{
            {"id", id},
            {"code", t.value("code").toString()},
            {"groupName", grp},
            {"deadline", deadline},
            {"daysLeftText", daysLeftText(deadline)},
            {"title", t.value("title").toString()},
            {"targetDailyMin", t.value("targetDailyMin").toInt(60)},
            {"status", status},
            {"done", done},
            {"checklist", chkList},
            {"checklistDone", chkDone},
            {"checklistTotal", chkList.size()},
        };

        if (!byGroup.contains(grp))
            groupOrder.append(grp);
        byGroup[grp].append(taskMap);
        if (!deadline.isEmpty() && groupDeadline[grp].isEmpty())
            groupDeadline[grp] = deadline;

        if (!done && m_todayFocusTasks.size() < 3)
            m_todayFocusTasks.append(taskMap);
    }

    for (const QString &g : groupOrder) {
        const QVariantList &tasks = byGroup[g];
        int gDone = 0;
        for (const QVariant &tv : tasks) {
            if (tv.toMap().value("done").toBool())
                gDone++;
        }
        const QString dl = groupDeadline.value(g);
        m_planGroups.append(QVariantMap{
            {"groupName", g},
            {"deadline", dl},
            {"daysLeftText", daysLeftText(dl)},
            {"doneCount", gDone},
            {"totalCount", tasks.size()},
            {"tasks", tasks},
        });
    }
}

void Backend::applySettingsJson(const QJsonObject &obj) {
    const QJsonObject rs = obj.value("remoteSync").toObject();
    m_remoteSyncUrl = rs.value("url").toString();
    m_remoteHasToken = rs.value("hasToken").toBool();
    m_remoteLastError = rs.value("lastError").toString();
    const qint64 lastAt = static_cast<qint64>(rs.value("lastSyncAt").toDouble(0));
    if (m_remoteSyncUrl.isEmpty() || !m_remoteHasToken) {
        m_remoteSyncStatus = QStringLiteral("未配置云端");
    } else if (!m_remoteLastError.isEmpty()) {
        m_remoteSyncStatus = QStringLiteral("同步异常");
    } else if (lastAt <= 0) {
        m_remoteSyncStatus = QStringLiteral("等待首次同步");
    } else {
        const qint64 agoSec = (QDateTime::currentMSecsSinceEpoch() - lastAt) / 1000;
        if (agoSec < 90)
            m_remoteSyncStatus = QStringLiteral("云端已同步 · 刚刚");
        else if (agoSec < 3600)
            m_remoteSyncStatus = QStringLiteral("云端已同步 · %1 分钟前").arg(agoSec / 60);
        else
            m_remoteSyncStatus = QStringLiteral("云端已同步 · ") + formatClock(lastAt);
    }
}

void Backend::togglePause() {
    if (m_paused) {
        sendJson("POST", QStringLiteral("/api/resume"), {}, [this](bool ok, const QJsonObject &, const QString &err) {
            if (ok) {
                m_paused = false;
                setStatusMessage(QStringLiteral("已恢复记录"));
                fetchStatus();
            } else {
                setStatusMessage(err);
            }
        });
    } else {
        sendJson("POST", QStringLiteral("/api/pause"), {{"minutes", 30}},
                 [this](bool ok, const QJsonObject &, const QString &err) {
                     if (ok) {
                         m_paused = true;
                         setStatusMessage(QStringLiteral("已暂停记录 30 分钟"));
                         fetchStatus();
                     } else {
                         setStatusMessage(err);
                     }
                 });
    }
}

void Backend::syncNow(bool full) {
    if (m_syncing)
        return;
    m_syncing = true;
    emit changed();
    const QString path = full ? QStringLiteral("/api/sync/now?full=1") : QStringLiteral("/api/sync/now");
    sendJson("POST", path, {}, [this, full](bool ok, const QJsonObject &obj, const QString &err) {
        m_syncing = false;
        if (ok) {
            const int pushed = obj.value("pushed").toInt();
            const int pulled = obj.value("pulled").toInt();
            setStatusMessage(QStringLiteral("%1同步完成：上传 %2 条，拉取 %3 条")
                                 .arg(full ? QStringLiteral("全量") : QStringLiteral("双向"))
                                 .arg(pushed)
                                 .arg(pulled));
            refresh();
        } else {
            setStatusMessage(QStringLiteral("同步失败：") + err);
            fetchSettings();
        }
        emit changed();
    });
}

void Backend::toggleTaskStatus(const QString &taskId) {
    QString nextStatus = QStringLiteral("done");
    for (const QJsonValue &v : m_rawTasks) {
        const QJsonObject t = v.toObject();
        if (t.value("id").toString() == taskId) {
            nextStatus = (t.value("status").toString() == "done") ? QStringLiteral("active") : QStringLiteral("done");
            break;
        }
    }
    sendJson("PATCH", QStringLiteral("/api/plan/tasks/") + taskId, {{"status", nextStatus}},
             [this](bool ok, const QJsonObject &, const QString &err) {
                 if (ok) {
                     fetchPlan();
                 } else {
                     setStatusMessage(err);
                 }
             });
}

void Backend::toggleChecklistItem(const QString &taskId, const QString &itemId) {
    QJsonArray updated;
    bool found = false;
    for (const QJsonValue &v : m_rawTasks) {
        const QJsonObject t = v.toObject();
        if (t.value("id").toString() != taskId)
            continue;
        for (const QJsonValue &cv : t.value("checklist").toArray()) {
            QJsonObject c = cv.toObject();
            if (c.value("id").toString() == itemId) {
                c["done"] = !c.value("done").toBool();
                found = true;
            }
            updated.append(c);
        }
        break;
    }
    if (!found)
        return;
    sendJson("PATCH", QStringLiteral("/api/plan/tasks/") + taskId, {{"checklist", updated}},
             [this](bool ok, const QJsonObject &, const QString &err) {
                 if (ok)
                     fetchPlan();
                 else
                     setStatusMessage(err);
             });
}

void Backend::addChecklistItem(const QString &taskId, const QString &text) {
    const QString clean = text.trimmed();
    if (clean.isEmpty())
        return;
    QJsonArray updated;
    for (const QJsonValue &v : m_rawTasks) {
        const QJsonObject t = v.toObject();
        if (t.value("id").toString() != taskId)
            continue;
        updated = t.value("checklist").toArray();
        break;
    }
    updated.append(QJsonObject{
        {"id", QUuid::createUuid().toString(QUuid::WithoutBraces).left(8)},
        {"text", clean},
        {"done", false},
    });
    sendJson("PATCH", QStringLiteral("/api/plan/tasks/") + taskId, {{"checklist", updated}},
             [this](bool ok, const QJsonObject &, const QString &err) {
                 if (ok)
                     fetchPlan();
                 else
                     setStatusMessage(err);
             });
}

void Backend::createPlanTask(const QString &title, const QString &groupName, const QString &deadline, int targetDailyMin) {
    const QString clean = title.trimmed();
    if (clean.isEmpty())
        return;
    sendJson("POST", QStringLiteral("/api/plan/tasks"),
             QJsonObject{
                 {"title", clean},
                 {"groupName", groupName.trimmed()},
                 {"deadline", deadline.trimmed()},
                 {"targetDailyMin", targetDailyMin > 0 ? targetDailyMin : 60},
             },
             [this](bool ok, const QJsonObject &, const QString &err) {
                 if (ok) {
                     setStatusMessage(QStringLiteral("已添加计划任务"));
                     fetchPlan();
                 } else {
                     setStatusMessage(err);
                 }
             });
}

void Backend::deletePlanTask(const QString &taskId) {
    sendJson("DELETE", QStringLiteral("/api/plan/tasks/") + taskId, {},
             [this](bool ok, const QJsonObject &, const QString &err) {
                 if (ok) {
                     setStatusMessage(QStringLiteral("已删除任务"));
                     fetchPlan();
                 } else {
                     setStatusMessage(err);
                 }
             });
}

void Backend::importPlanMarkdown(const QString &text, const QString &mode) {
    if (text.trimmed().isEmpty())
        return;
    sendJson("POST", QStringLiteral("/api/plan/import"),
             QJsonObject{{"text", text}, {"mode", mode == "replace" ? "replace" : "append"}},
             [this](bool ok, const QJsonObject &obj, const QString &err) {
                 if (ok) {
                     const int count = obj.value("imported").toInt();
                     setStatusMessage(QStringLiteral("已导入 %1 条计划任务").arg(count));
                     fetchPlan();
                 } else {
                     setStatusMessage(QStringLiteral("导入失败：") + err);
                 }
             });
}

void Backend::logOfflineGap(const QString &category, const QString &title) {
    if (m_offlineGap.isEmpty())
        return;
    logOfflineRange(m_offlineGap.value("startedAt").toLongLong(), m_offlineGap.value("endedAt").toLongLong(), category, title);
}

void Backend::logOfflineRange(qint64 startedAt, qint64 endedAt, const QString &category, const QString &title) {
    if (endedAt <= startedAt)
        return;
    const QString cleanTitle = title.trimmed().isEmpty() ? categoryLabel(category) : title.trimmed();
    sendJson("POST", QStringLiteral("/api/life-entries"),
             QJsonObject{
                 {"startedAt", startedAt},
                 {"endedAt", endedAt},
                 {"category", category},
                 {"title", cleanTitle},
             },
             [this, cleanTitle](bool ok, const QJsonObject &, const QString &err) {
                 if (ok) {
                     setStatusMessage(QStringLiteral("已补全离屏时段：") + cleanTitle);
                     fetchTimeline();
                 } else {
                     setStatusMessage(err);
                 }
             });
}

void Backend::saveRemoteSync(const QString &url, const QString &token) {
    QJsonObject rs;
    rs["url"] = url.trimmed();
    if (!token.trimmed().isEmpty())
        rs["token"] = token.trimmed();
    sendJson("PUT", QStringLiteral("/api/settings"), QJsonObject{{"remoteSync", rs}},
             [this](bool ok, const QJsonObject &obj, const QString &err) {
                 if (ok) {
                     applySettingsJson(obj);
                     emit changed();
                     syncNow(false);
                 } else {
                     setStatusMessage(QStringLiteral("保存失败：") + err);
                 }
             });
}

void Backend::loginRemoteSync(const QString &url, const QString &password) {
    if (url.trimmed().isEmpty() || password.trimmed().isEmpty()) {
        setStatusMessage(QStringLiteral("请填写服务器地址和同步口令"));
        return;
    }
    m_syncing = true;
    emit changed();
    sendJson("POST", QStringLiteral("/api/sync/login"),
             QJsonObject{{"url", url.trimmed()}, {"password", password.trimmed()}},
             [this](bool ok, const QJsonObject &obj, const QString &err) {
                 m_syncing = false;
                 if (ok) {
                     const int pushed = obj.value("pushed").toInt();
                     const int pulled = obj.value("pulled").toInt();
                     setStatusMessage(QStringLiteral("已登录云端账号：上传 %1 条，拉取 %2 条").arg(pushed).arg(pulled));
                     refresh();
                 } else {
                     setStatusMessage(QStringLiteral("登录失败：") + err);
                     fetchSettings();
                 }
                 emit changed();
             });
}

void Backend::loadReview() {
    sendJson("GET", QStringLiteral("/api/assistant/review?date=") + m_date, {},
             [this](bool ok, const QJsonObject &obj, const QString &) {
                 if (ok) {
                     m_reviewText = obj.value("content").toString();
                     m_reviewModel = obj.value("model").toString();
                 } else {
                     m_reviewText.clear();
                     m_reviewModel.clear();
                 }
                 emit changed();
             });
}

void Backend::generateReview() {
    if (m_aiBusy)
        return;
    m_aiBusy = true;
    emit changed();
    sendJson("POST", QStringLiteral("/api/assistant/review"), QJsonObject{{"date", m_date}},
             [this](bool ok, const QJsonObject &obj, const QString &err) {
                 m_aiBusy = false;
                 if (ok) {
                     m_reviewText = obj.value("content").toString();
                     m_reviewModel = obj.value("model").toString();
                     setStatusMessage(QStringLiteral("今日复盘已生成并同步云端"));
                 } else {
                     setStatusMessage(QStringLiteral("生成复盘失败：") + err);
                 }
                 emit changed();
             });
}

void Backend::sendChatMessage(const QString &text) {
    const QString clean = text.trimmed();
    if (clean.isEmpty() || m_aiBusy)
        return;
    m_aiChatMessages.append(QVariantMap{{"role", "user"}, {"content", clean}});
    m_aiBusy = true;
    emit changed();

    QJsonArray msgs;
    for (const QVariant &v : m_aiChatMessages) {
        const QVariantMap m = v.toMap();
        msgs.append(QJsonObject{
            {"role", m.value("role").toString()},
            {"content", m.value("content").toString()},
        });
    }
    sendJson("POST", QStringLiteral("/api/assistant/chat"), QJsonObject{{"messages", msgs}},
             [this](bool ok, const QJsonObject &obj, const QString &err) {
                 m_aiBusy = false;
                 if (ok) {
                     const QString reply = obj.value("reply").toString();
                     if (!reply.isEmpty())
                         m_aiChatMessages.append(QVariantMap{{"role", "assistant"}, {"content", reply}});
                 } else {
                     setStatusMessage(QStringLiteral("AI 回复失败：") + err);
                 }
                 emit changed();
             });
}

void Backend::clearChat() {
    m_aiChatMessages.clear();
    emit changed();
}

static QString slotLabelCN(const QString &slot) {
    if (slot == "morning") return QStringLiteral("上午");
    if (slot == "afternoon") return QStringLiteral("下午");
    if (slot == "evening") return QStringLiteral("晚间");
    if (slot == "flex") return QStringLiteral("换脑");
    if (slot == "habit") return QStringLiteral("小格");
    if (slot == "todo") return QStringLiteral("待办");
    return slot;
}

void Backend::fetchOrbit(bool forceSync) {
    QString path = QStringLiteral("/api/orbit?date=") + m_date;
    if (forceSync)
        path += QStringLiteral("&sync=1");
    sendJson("GET", path, {},
             [this](bool ok, const QJsonObject &obj, const QString &) {
                 if (!ok)
                     return;
                 m_wakeClock = obj.value("wakeClock").toString();

                 m_anchors.clear();
                 m_nextAnchorText.clear();
                 for (const QJsonValue &v : obj.value("anchors").toArray()) {
                     const QJsonObject a = v.toObject();
                     QVariantMap m;
                     const QString kind = a.value("kind").toString();
                     const QString title = a.value("title").toString();
                     const bool passedToday = a.value("passedToday").toBool(false);
                     const bool hasTodayScore = a.value("hasTodayScore").toBool(false);
                     m["id"] = a.value("id").toString();
                     m["kind"] = kind;
                     m["title"] = title;
                     m["timeOfDay"] = a.value("timeOfDay").toString();
                     m["actualClock"] = a.value("actualClock").toString();
                     m["passedToday"] = passedToday;
                     m["hasTodayScore"] = hasTodayScore;
                     if (a.contains("daysUntil")) {
                         const int d = a.value("daysUntil").toInt();
                         m["daysUntil"] = d;
                         if (passedToday && !hasTodayScore) {
                             m["badge"] = QStringLiteral("已结束 · 记成绩");
                             if (m_nextAnchorText.isEmpty())
                                 m_nextAnchorText = title + QStringLiteral("已结束 · 记成绩");
                         } else {
                             m["badge"] = (d == 0) ? QStringLiteral("就在今天") : QStringLiteral("剩 %1 天").arg(d);
                             if (m_nextAnchorText.isEmpty()) {
                                 m_nextAnchorText = (d == 0)
                                     ? QStringLiteral("距%1 今天").arg(title)
                                     : QStringLiteral("距%1 %2 天").arg(title).arg(d);
                             }
                         }
                     } else if (!a.value("actualClock").toString().isEmpty()) {
                         m["badge"] = QStringLiteral("今 ") + a.value("actualClock").toString();
                     } else {
                         m["badge"] = QString();
                     }
                     m_anchors.append(m);
                 }

                 m_dailyBlocks.clear();
                 for (const QJsonValue &v : obj.value("dailyBlocks").toArray()) {
                     const QJsonObject b = v.toObject();
                     QVariantMap m;
                     m["id"] = b.value("id").toString();
                     m["slot"] = b.value("slot").toString();
                     m["slotLabel"] = slotLabelCN(b.value("slot").toString());
                     m["title"] = b.value("title").toString();
                     m["targetMin"] = b.value("targetMin").toInt();
                     m["actualMin"] = b.value("actualMin").toInt();
                     m["status"] = b.value("status").toString();
                     m["done"] = (b.value("status").toString() == "done");
                     m["reportedOff"] = (b.value("status").toString() == "reported_off");
                     m["note"] = b.value("note").toString();
                     m_dailyBlocks.append(m);
                 }

                 m_unscheduledTodos.clear();
                 for (const QJsonValue &v : obj.value("unscheduledTodos").toArray()) {
                     const QJsonObject b = v.toObject();
                     const QString st = b.value("status").toString();
                     if (st == "done")
                         continue;
                     QVariantMap m;
                     m["id"] = b.value("id").toString();
                     m["title"] = b.value("title").toString();
                     m["status"] = st;
                     m["done"] = false;
                     m_unscheduledTodos.append(m);
                 }

                 m_weekRhythm.clear();
                 for (const QJsonValue &v : obj.value("weekRhythm").toArray()) {
                     m_weekRhythm.append(v.toObject().toVariantMap());
                 }

                 auto parseProposalList = [](const QJsonArray &arr) -> QVariantList {
                     QVariantList out;
                     for (const QJsonValue &v : arr) {
                         const QJsonObject p = v.toObject();
                         QVariantMap m;
                         m["id"] = p.value("id").toString();
                         m["scope"] = p.value("scope").toString(QStringLiteral("today"));
                         const QString author = p.value("author").toString();
                         m["authorLabel"] = (author == "builtin" || author.isEmpty()) ? QStringLiteral("沙漏助手") : author;
                         m["summary"] = p.value("summary").toString();
                         m["opCount"] = p.value("ops").toArray().size();
                         QVariantList previewOps;
                         QString bpTitle;
                         QString bpGuardrail;
                         QVariantList bpTasks;
                         for (const QJsonValue &ov : p.value("ops").toArray()) {
                             const QJsonObject op = ov.toObject();
                             const QString opType = op.value("op").toString();
                             if (opType == "upsert_block") {
                                 QVariantMap pm;
                                 pm["date"] = op.value("date").toString();
                                 pm["slotLabel"] = slotLabelCN(op.value("slot").toString());
                                 pm["title"] = op.value("title").toString();
                                 pm["targetMin"] = op.value("targetMin").toInt();
                                 previewOps.append(pm);
                             } else if (opType == "mark_day_reported") {
                                 QVariantMap pm;
                                 pm["date"] = op.value("date").toString();
                                 pm["slotLabel"] = QStringLiteral("报备");
                                 pm["title"] = op.value("title").toString(QStringLiteral("报备休整"));
                                 pm["targetMin"] = 0;
                                 previewOps.append(pm);
                             } else if (opType == "move_block" && previewOps.size() < 6) {
                                 QVariantMap pm;
                                 const QString d = op.value("date").toString();
                                 pm["date"] = d;
                                 pm["slotLabel"] = QStringLiteral("顺延");
                                 pm["title"] = d.isEmpty() ? QStringLiteral("调整日期") : (QStringLiteral("移至 ") + d.mid(5));
                                 pm["targetMin"] = 0;
                                 previewOps.append(pm);
                             }
                             if (op.contains("blueprint") && op.value("blueprint").isObject()) {
                                 const QJsonObject bp = op.value("blueprint").toObject();
                                 bpTitle = bp.value("title").toString();
                                 bpGuardrail = bp.value("guardrail").toString();
                                 int idx = 1;
                                 for (const QJsonValue &tv : bp.value("tasks").toArray()) {
                                     const QJsonObject t = tv.toObject();
                                     QVariantMap tm;
                                     const QString code = t.value("code").toString();
                                     tm["code"] = code.isEmpty() ? QStringLiteral("T%1").arg(idx) : code;
                                     tm["title"] = t.value("title").toString();
                                     tm["groupName"] = t.value("groupName").toString();
                                     tm["targetDailyMin"] = t.value("targetDailyMin").toInt();
                                     bpTasks.append(tm);
                                     idx++;
                                 }
                             }
                         }
                         m["previewOps"] = previewOps;
                         m["blueprintTitle"] = bpTitle;
                         m["blueprintGuardrail"] = bpGuardrail;
                         m["blueprintTasks"] = bpTasks;
                         out.append(m);
                     }
                     return out;
                 };

                 m_pendingProposals = parseProposalList(obj.value("pendingProposals").toArray());
                 if (obj.contains("todayProposals")) {
                     m_todayProposals = parseProposalList(obj.value("todayProposals").toArray());
                 } else {
                     m_todayProposals.clear();
                     for (const QVariant &v : m_pendingProposals) {
                         if (v.toMap().value("scope").toString() != "blueprint")
                             m_todayProposals.append(v);
                     }
                 }
                 if (obj.contains("blueprintProposals")) {
                     m_blueprintProposals = parseProposalList(obj.value("blueprintProposals").toArray());
                 } else {
                     m_blueprintProposals.clear();
                     for (const QVariant &v : m_pendingProposals) {
                         if (v.toMap().value("scope").toString() == "blueprint")
                             m_blueprintProposals.append(v);
                     }
                 }

                 const QJsonObject mb = obj.value("museBrief").toObject();
                 m_museBrief = mb.value("content").toString();
                 m_museBriefAuthor = mb.value("author").toString(QStringLiteral("Muse"));

                 const QJsonObject tmr = obj.value("todayMuseReply").toObject();
                 m_todayMuseReply = tmr.value("content").toString();
                 m_todayMuseReplyAuthor = tmr.value("author").toString(QStringLiteral("Muse"));

                 const QJsonObject bmr = obj.value("blueprintMuseReply").toObject();
                 m_blueprintMuseReply = bmr.value("content").toString();
                 m_blueprintMuseReplyAuthor = bmr.value("author").toString(QStringLiteral("Muse"));

                 if (m_waitingMuse) {
                     const QVariantList &scopedProps = (m_musePollScope == "blueprint") ? m_blueprintProposals : m_todayProposals;
                     const QString topPropId = scopedProps.isEmpty() ? QString() : scopedProps.first().toMap().value("id").toString();
                     const QString curReply = (m_musePollScope == "blueprint") ? m_blueprintMuseReply : m_todayMuseReply;
                     const bool gotProp = !topPropId.isEmpty() && topPropId != m_museBaselinePropId;
                     const bool gotReply = !curReply.isEmpty() && curReply != m_museBaselineReply;
                     const bool gotBrief = (m_musePollScope == "today") && !m_museBrief.isEmpty() && m_museBrief != m_museBaselineBrief;
                     if (gotProp || gotReply || gotBrief) {
                         stopMusePoll();
                     }
                 }

                 const QJsonObject g = obj.value("guardrails").toObject();
                 if (!g.isEmpty()) {
                     m_driftMin = g.value("driftMin").toInt(0);
                     m_driftLimitMin = g.value("driftLimitMin").toInt(60);
                     m_driftExceeded = g.value("driftExceeded").toBool(false);
                     m_wakeTargetClock = g.value("wakeTargetClock").toString(QStringLiteral("08:00"));
                     m_wakeLateMin = g.value("wakeLateMin").toInt(0);
                     m_wakeExceeded = g.value("wakeExceeded").toBool(false);
                     m_bedtime = g.value("bedtime").toString(QStringLiteral("00:00"));
                     m_proposalOwner = g.value("proposalOwner").toString(QStringLiteral("muse_first"));
                 }

                 const QJsonObject tr = obj.value("todayReview").toObject();
                 m_todayReview = tr.value("content").toString();
                 const QJsonObject yr = obj.value("yesterdayReview").toObject();
                 m_yesterdayReview = yr.value("content").toString();

                 emit changed();
             });
}

void Backend::toggleDailyBlock(const QString &blockId, const QString &currentStatus) {
    if (currentStatus == "reported_off")
        return;
    const QString next = (currentStatus == "done") ? QStringLiteral("todo") : QStringLiteral("done");
    sendJson("PATCH", QStringLiteral("/api/daily-blocks/") + blockId, QJsonObject{{"status", next}},
             [this](bool ok, const QJsonObject &, const QString &err) {
                 if (ok)
                     fetchOrbit();
                 else
                     setStatusMessage(QStringLiteral("更新失败：") + err);
             });
}

void Backend::addDailyBlock(const QString &title, const QString &slot, int targetMin) {
    const QString clean = title.trimmed();
    if (clean.isEmpty())
        return;
    QJsonObject body{
        {"date", m_date},
        {"slot", slot.isEmpty() ? QStringLiteral("morning") : slot},
        {"title", clean},
        {"targetMin", targetMin > 0 ? targetMin : 30},
        {"status", QStringLiteral("todo")},
    };
    sendJson("POST", QStringLiteral("/api/daily-blocks"), body,
             [this](bool ok, const QJsonObject &, const QString &err) {
                 if (ok) {
                     setStatusMessage(QStringLiteral("已新增今日推进格"));
                     fetchOrbit();
                 } else {
                     setStatusMessage(QStringLiteral("新增失败：") + err);
                 }
             });
}

void Backend::submitChangeNote(const QString &text, bool autoPropose) {
    const QString clean = text.trimmed();
    if (clean.isEmpty() || m_orbitBusy)
        return;
    m_orbitBusy = true;
    emit changed();
    QJsonObject body{
        {"content", clean},
        {"autoPropose", autoPropose},
        {"date", m_date},
    };
    sendJson("POST", QStringLiteral("/api/change-notes"), body,
             [this, autoPropose](bool ok, const QJsonObject &obj, const QString &err) {
                 m_orbitBusy = false;
                 if (ok) {
                     if (autoPropose && obj.contains("proposal"))
                         setStatusMessage(QStringLiteral("已生成重排草案，请确认应用"));
                     else
                         setStatusMessage(QStringLiteral("已记入变动板，等待 Muse / AI 处理"));
                     fetchOrbit();
                 } else {
                     setStatusMessage(QStringLiteral("提交变动失败：") + err);
                 }
                 emit changed();
             });
}

void Backend::applyProposal(const QString &proposalId) {
    if (m_orbitBusy)
        return;
    m_orbitBusy = true;
    emit changed();
    sendJson("POST", QStringLiteral("/api/proposals/") + proposalId + QStringLiteral("/apply"), QJsonObject{},
             [this](bool ok, const QJsonObject &, const QString &err) {
                 m_orbitBusy = false;
                 if (ok) {
                     setStatusMessage(QStringLiteral("草案已应用到轨道并同步云端"));
                     fetchOrbit();
                     fetchPlan();
                 } else {
                     setStatusMessage(QStringLiteral("应用草案失败：") + err);
                 }
                 emit changed();
             });
}

void Backend::rejectProposal(const QString &proposalId) {
    sendJson("POST", QStringLiteral("/api/proposals/") + proposalId + QStringLiteral("/reject"), QJsonObject{},
             [this](bool ok, const QJsonObject &, const QString &err) {
                 if (ok) {
                     setStatusMessage(QStringLiteral("已忽略该草案"));
                     fetchOrbit();
                 } else {
                     setStatusMessage(QStringLiteral("操作失败：") + err);
                 }
             });
}

void Backend::startMusePoll(const QString &scope) {
    m_musePollScope = scope;
    m_musePollTicks = 0;
    const QVariantList &scopedProps = (scope == "blueprint") ? m_blueprintProposals : m_todayProposals;
    m_museBaselinePropId = scopedProps.isEmpty() ? QString() : scopedProps.first().toMap().value("id").toString();
    m_museBaselineReply = (scope == "blueprint") ? m_blueprintMuseReply : m_todayMuseReply;
    m_museBaselineBrief = m_museBrief;
    m_waitingMuse = true;
    m_musePollTimer.setInterval(5000);
    m_musePollTimer.start();
    emit changed();
}

void Backend::stopMusePoll() {
    m_musePollTimer.stop();
    m_musePollTicks = 0;
    if (m_waitingMuse) {
        m_waitingMuse = false;
        emit changed();
    }
}

void Backend::dismissMuseReply(const QString &scope) {
    const QString cleanScope = (scope == "blueprint") ? QStringLiteral("blueprint") : QStringLiteral("today");
    sendJson("DELETE", QStringLiteral("/api/assistant/reply?scope=") + cleanScope, QJsonObject{},
             [this, cleanScope](bool ok, const QJsonObject &, const QString &err) {
                 if (ok) {
                     if (cleanScope == "blueprint")
                         m_blueprintMuseReply.clear();
                     else
                         m_todayMuseReply.clear();
                     emit changed();
                 } else {
                     setStatusMessage(QStringLiteral("关闭回信失败：") + err);
                 }
             });
}

void Backend::say(const QString &text, const QString &intent, const QString &scope) {
    const QString clean = text.trimmed();
    if (clean.isEmpty() || m_orbitBusy)
        return;
    const QString cleanIntent = intent.isEmpty() ? QStringLiteral("auto") : intent;
    const QString cleanScope = (scope == "blueprint") ? QStringLiteral("blueprint") : QStringLiteral("today");
    m_orbitBusy = true;
    emit changed();
    QJsonObject body{
        {"text", clean},
        {"intent", cleanIntent},
        {"scope", cleanScope},
        {"date", m_date},
    };
    sendJson("POST", QStringLiteral("/api/say"), body,
             [this, cleanIntent, cleanScope](bool ok, const QJsonObject &obj, const QString &err) {
                 m_orbitBusy = false;
                 if (ok) {
                     const QString gotIntent = obj.value("intent").toString();
                     if (gotIntent == "ask") {
                         m_sayReply = obj.value("reply").toString();
                         m_sayModel = obj.value("model").toString();
                     } else {
                         const QString msg = obj.value("message").toString();
                         setStatusMessage(msg.isEmpty() ? QStringLiteral("已处理") : msg);
                         fetchOrbit();
                         fetchTimeline();
                         if (cleanIntent == "muse" || gotIntent == "muse" || (gotIntent == "change" && !obj.contains("proposal"))) {
                             startMusePoll(cleanScope);
                         }
                     }
                 } else {
                     setStatusMessage(QStringLiteral("发送失败：") + err);
                 }
                 emit changed();
             });
}

void Backend::clearSayReply() {
    m_sayReply.clear();
    m_sayModel.clear();
    emit changed();
}

void Backend::planDay() {
    if (m_orbitBusy)
        return;
    m_orbitBusy = true;
    emit changed();
    sendJson("POST", QStringLiteral("/api/orbit/plan-day"), QJsonObject{{"date", m_date}},
             [this](bool ok, const QJsonObject &, const QString &err) {
                 m_orbitBusy = false;
                 if (ok) {
                     setStatusMessage(QStringLiteral("已生成推进格草案，请确认"));
                     fetchOrbit();
                 } else {
                     setStatusMessage(QStringLiteral("生成失败：") + err);
                 }
                 emit changed();
             });
}

void Backend::generateGoalBlueprint(const QString &text, bool immediate) {
    const QString clean = text.trimmed();
    if (clean.isEmpty() || m_orbitBusy)
        return;
    m_orbitBusy = true;
    emit changed();
    QJsonObject body{
        {"text", clean},
        {"immediate", immediate},
        {"date", m_date},
    };
    sendJson("POST", QStringLiteral("/api/goals/generate"), body,
             [this, immediate](bool ok, const QJsonObject &obj, const QString &err) {
                 m_orbitBusy = false;
                 if (ok) {
                     const QString msg = obj.value("message").toString();
                     if (obj.contains("proposal")) {
                         setStatusMessage(msg.isEmpty() ? QStringLiteral("新蓝图草案已就地生成，请在下方确认应用") : msg);
                     } else {
                         setStatusMessage(msg.isEmpty() ? QStringLiteral("已交给 Muse 规划，正在等待响应…") : msg);
                         if (!immediate)
                             startMusePoll(QStringLiteral("blueprint"));
                     }
                     fetchOrbit();
                 } else {
                     setStatusMessage(QStringLiteral("生成失败：") + err);
                 }
                 emit changed();
             });
}

void Backend::clearGoals(bool includeEventAnchors, bool includeTodos) {
    if (m_orbitBusy)
        return;
    m_orbitBusy = true;
    emit changed();
    QJsonObject body{
        {"includeEventAnchors", includeEventAnchors},
        {"includeTodos", includeTodos},
    };
    sendJson("POST", QStringLiteral("/api/goals/clear"), body,
             [this](bool ok, const QJsonObject &, const QString &err) {
                 m_orbitBusy = false;
                 if (ok) {
                     setStatusMessage(QStringLiteral("已清空旧目标（作息节点与时间记录已保留）"));
                     fetchPlan();
                     fetchOrbit();
                 } else {
                     setStatusMessage(QStringLiteral("清空失败：") + err);
                 }
                 emit changed();
             });
}

void Backend::saveGuardrails(int driftLimitMin, const QString &bedtime, const QString &proposalOwner) {
    QJsonObject body{
        {"driftLimitMin", qBound(10, driftLimitMin, 480)},
        {"bedtime", bedtime.trimmed().isEmpty() ? QStringLiteral("00:00") : bedtime.trimmed()},
        {"proposalOwner", proposalOwner.trimmed().isEmpty() ? QStringLiteral("muse_first") : proposalOwner.trimmed()},
    };
    sendJson("PUT", QStringLiteral("/api/guardrails"), body,
             [this](bool ok, const QJsonObject &, const QString &err) {
                 if (ok) {
                     setStatusMessage(QStringLiteral("红线与草案策略已保存"));
                     fetchOrbit();
                 } else {
                     setStatusMessage(QStringLiteral("保存失败：") + err);
                 }
             });
}

void Backend::fetchRules() {
    sendJson("GET", QStringLiteral("/api/rules"), QJsonObject{},
             [this](bool ok, const QJsonObject &obj, const QString &) {
                 if (!ok)
                     return;
                 QVariantList list;
                 const QJsonArray arr = obj.value("rules").toArray();
                 for (const QJsonValue &v : arr) {
                     const QJsonObject r = v.toObject();
                     const QString rType = r.value("ruleType").toString();
                     QString typeLabel = QStringLiteral("指定分类");
                     if (rType == "privacy_skip")
                         typeLabel = QStringLiteral("隐私屏蔽");
                     else if (rType == "privacy_app_only")
                         typeLabel = QStringLiteral("隐藏标题");
                     QVariantMap m;
                     m["id"] = r.value("id").toString();
                     m["ruleType"] = rType;
                     m["ruleTypeLabel"] = typeLabel;
                     m["matchField"] = r.value("matchField").toString(QStringLiteral("any"));
                     m["pattern"] = r.value("pattern").toString();
                     m["category"] = r.value("category").toString();
                     m["categoryLabel"] = categoryLabel(r.value("category").toString());
                     m["label"] = r.value("label").toString();
                     list.append(m);
                 }
                 m_userRules = list;
                 emit changed();
             });
}

void Backend::addRule(const QString &ruleType, const QString &pattern, const QString &category, const QString &label) {
    const QString cleanPat = pattern.trimmed();
    if (cleanPat.isEmpty())
        return;
    QJsonObject body{
        {"ruleType", ruleType.isEmpty() ? QStringLiteral("privacy_skip") : ruleType},
        {"matchField", QStringLiteral("any")},
        {"pattern", cleanPat},
        {"category", category.trimmed()},
        {"label", label.trimmed()},
    };
    sendJson("POST", QStringLiteral("/api/rules"), body,
             [this, ruleType, cleanPat](bool ok, const QJsonObject &, const QString &err) {
                 if (ok) {
                     if (ruleType == "privacy_skip")
                         setStatusMessage(QStringLiteral("已隐私屏蔽「%1」（已隐藏并同步三端）").arg(cleanPat));
                     else
                         setStatusMessage(QStringLiteral("已添加规则「%1」").arg(cleanPat));
                     fetchRules();
                     fetchTimeline();
                     fetchOrbit();
                     fetchPlan();
                 } else {
                     setStatusMessage(QStringLiteral("添加规则失败：") + err);
                 }
             });
}

void Backend::deleteRule(const QString &ruleId) {
    if (ruleId.isEmpty())
        return;
    sendJson("DELETE", QStringLiteral("/api/rules/") + ruleId, QJsonObject{},
             [this](bool ok, const QJsonObject &, const QString &err) {
                 if (ok) {
                     setStatusMessage(QStringLiteral("已移除规则并恢复展示"));
                     fetchRules();
                     fetchTimeline();
                     fetchOrbit();
                     fetchPlan();
                 } else {
                     setStatusMessage(QStringLiteral("删除规则失败：") + err);
                 }
             });
}

void Backend::classifyOtherApps() {
    if (m_orbitBusy)
        return;
    m_orbitBusy = true;
    emit changed();
    sendJson("POST", QStringLiteral("/api/classify/ai"), QJsonObject{},
             [this](bool ok, const QJsonObject &obj, const QString &err) {
                 m_orbitBusy = false;
                 if (ok) {
                     const int count = obj.value("classified").toArray().size();
                     const int spans = obj.value("totalUpdatedSpans").toInt();
                     if (count > 0)
                         setStatusMessage(QStringLiteral("AI 已归类 %1 个应用（刷新 %2 条记录）").arg(count).arg(spans));
                     else
                         setStatusMessage(QStringLiteral("未发现需要重新归类的应用"));
                     fetchTimeline();
                     fetchOrbit();
                 } else {
                     setStatusMessage(QStringLiteral("AI 归类失败：") + err);
                 }
                 emit changed();
             });
}

void Backend::triageBlock(const QString &blockId, const QString &action) {
    if (blockId.isEmpty())
        return;
    if (action == "delete") {
        sendJson("DELETE", QStringLiteral("/api/daily-blocks/") + blockId, QJsonObject{},
                 [this](bool ok, const QJsonObject &, const QString &err) {
                     if (ok) {
                         setStatusMessage(QStringLiteral("已移除推进格"));
                         fetchOrbit();
                     } else {
                         setStatusMessage(QStringLiteral("删除失败：") + err);
                     }
                 });
        return;
    }
    QJsonObject patch;
    if (action == "carry") {
        QDate d = QDate::fromString(m_date, Qt::ISODate);
        if (!d.isValid())
            d = QDate::fromString(physiologicalToday(), Qt::ISODate);
        patch["date"] = d.addDays(1).toString(Qt::ISODate);
        patch["status"] = QStringLiteral("carried");
    } else if (action == "report") {
        patch["status"] = QStringLiteral("reported_off");
    } else {
        return;
    }
    sendJson("PATCH", QStringLiteral("/api/daily-blocks/") + blockId, patch,
             [this, action](bool ok, const QJsonObject &, const QString &err) {
                 if (ok) {
                     setStatusMessage(action == "carry" ? QStringLiteral("已顺延至明天") : QStringLiteral("已标记为报备"));
                     fetchOrbit();
                 } else {
                     setStatusMessage(QStringLiteral("更新失败：") + err);
                 }
             });
}
