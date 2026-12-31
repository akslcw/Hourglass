package dev.akslcw.hourglass.data

import android.app.AppOpsManager
import android.app.usage.UsageEvents
import android.app.usage.UsageStatsManager
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import android.os.Process
import java.util.Calendar
import java.util.TimeZone
import java.util.concurrent.ConcurrentHashMap

data class CollectedSpan(
  val id: String,
  val deviceId: String,
  val startedAt: Long,
  val endedAt: Long,
  val app: String,
  val label: String,
  val category: String,
  val platform: String,
  val tzOffsetMin: Int,
)

data class AppUsageSummary(
  val packageName: String,
  val label: String,
  val category: String,
  val durationMs: Long,
  val excluded: Boolean,
)

object UsageCollector {
  private const val MIN_SPAN_MS = 10_000L
  private const val MERGE_GAP_MS = 30_000L

  // Process-wide caches eliminate repeated cross-process PackageManager Binder IPC & string scans
  private val appLabelCache = ConcurrentHashMap<String, String>(64)
  private val appCategoryCache = ConcurrentHashMap<String, String>(64)

  // Incremental intraday raw-interval cache so foreground resumes only scan recent delta events
  private val cacheLock = Any()
  private var cachedDayStartMs: Long = 0L
  private var cachedCursorMs: Long = 0L
  private val cachedDayRaw = mutableListOf<Triple<String, Long, Long>>()

  private val SYSTEM_IGNORES = setOf(
    "android",
    "com.android.systemui",
    "com.android.launcher",
    "com.android.launcher3",
    "com.miui.home",
    "com.huawei.android.launcher",
    "com.oppo.launcher",
    "com.sec.android.app.launcher",
    "com.google.android.apps.nexuslauncher",
    "com.android.permissioncontroller",
    "com.google.android.permissioncontroller",
    "dev.akslcw.hourglass",
  )

  fun hasUsageAccess(context: Context): Boolean {
    val appOps = context.getSystemService(Context.APP_OPS_SERVICE) as? AppOpsManager ?: return false
    val mode = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
      appOps.unsafeCheckOpNoThrow(AppOpsManager.OPSTR_GET_USAGE_STATS, Process.myUid(), context.packageName)
    } else {
      @Suppress("DEPRECATION")
      appOps.checkOpNoThrow(AppOpsManager.OPSTR_GET_USAGE_STATS, Process.myUid(), context.packageName)
    }
    return mode == AppOpsManager.MODE_ALLOWED
  }

  /** Physiological day start at local 04:00 (matches Hourglass core DayRolloverHour = 4). */
  fun physiologicalTodayStartMs(nowMs: Long = System.currentTimeMillis()): Long {
    val cal = Calendar.getInstance().apply { timeInMillis = nowMs }
    if (cal.get(Calendar.HOUR_OF_DAY) < 4) {
      cal.add(Calendar.DAY_OF_YEAR, -1)
    }
    cal.set(Calendar.HOUR_OF_DAY, 4)
    cal.set(Calendar.MINUTE, 0)
    cal.set(Calendar.SECOND, 0)
    cal.set(Calendar.MILLISECOND, 0)
    return cal.timeInMillis
  }

  fun collectSpans(
    context: Context,
    sinceMs: Long,
    untilMs: Long,
    deviceId: String,
    platform: String,
    excludedPackages: Set<String>,
  ): List<CollectedSpan> {
    if (!hasUsageAccess(context) || untilMs <= sinceMs) return emptyList()
    val usm = context.getSystemService(Context.USAGE_STATS_SERVICE) as? UsageStatsManager ?: return emptyList()

    val todayStart = physiologicalTodayStartMs(untilMs)
    val useIntradayCache = (sinceMs == todayStart)
    val raw: List<Triple<String, Long, Long>>

    if (useIntradayCache) {
      synchronized(cacheLock) {
        if (cachedDayStartMs != todayStart || untilMs < cachedCursorMs) {
          cachedDayStartMs = todayStart
          cachedCursorMs = todayStart
          cachedDayRaw.clear()
        }
        // Overlap by 2 minutes so any still-open foreground session at previous cursor is updated cleanly
        val queryFrom = maxOf(todayStart, cachedCursorMs - 120_000L)
        if (untilMs - cachedCursorMs >= 3_000L || cachedDayRaw.isEmpty()) {
          val delta = queryRawIntervals(usm, queryFrom, untilMs)
          cachedDayRaw.removeAll { it.third >= queryFrom }
          cachedDayRaw.addAll(delta)
          cachedCursorMs = untilMs
        }
        raw = cachedDayRaw.filterNot { shouldIgnore(it.first, excludedPackages) }
      }
    } else {
      raw = queryRawIntervals(usm, sinceMs, untilMs).filterNot { shouldIgnore(it.first, excludedPackages) }
    }

    if (raw.isEmpty()) return emptyList()

    // Merge consecutive intervals of the same app separated by < 30s
    val merged = mutableListOf<Triple<String, Long, Long>>()
    for (item in raw) {
      val last = merged.lastOrNull()
      if (last != null && last.first == item.first && item.second - last.third <= MERGE_GAP_MS) {
        merged[merged.lastIndex] = Triple(last.first, last.second, maxOf(last.third, item.third))
      } else {
        merged.add(item)
      }
    }

    val pm = context.packageManager
    val tzOffsetMin = TimeZone.getDefault().getOffset(untilMs) / 60_000
    val devPrefix = deviceId.take(8).ifEmpty { "android" }

    return merged.map { (pkg, st, en) ->
      val label = appLabelCache.getOrPut(pkg) { resolveAppLabel(pm, pkg) }
      val cat = appCategoryCache.getOrPut(pkg) { classifyPackage(pkg, label) }
      val pkgHash = pkg.hashCode().toUInt().toString(16)
      CollectedSpan(
        id = "and-$devPrefix-$st-$pkgHash",
        deviceId = deviceId,
        startedAt = st,
        endedAt = en,
        app = pkg,
        label = label,
        category = cat,
        platform = platform,
        tzOffsetMin = tzOffsetMin,
      )
    }
  }

  private fun queryRawIntervals(
    usm: UsageStatsManager,
    sinceMs: Long,
    untilMs: Long,
  ): List<Triple<String, Long, Long>> {
    val events = usm.queryEvents(sinceMs, untilMs) ?: return emptyList()
    val out = mutableListOf<Triple<String, Long, Long>>()
    var activePkg: String? = null
    var activeStart = 0L
    val ev = UsageEvents.Event()

    fun closeActive(endTs: Long) {
      val pkg = activePkg ?: return
      if (endTs - activeStart >= MIN_SPAN_MS && pkg !in SYSTEM_IGNORES) {
        out.add(Triple(pkg, activeStart, endTs))
      }
      activePkg = null
      activeStart = 0L
    }

    while (events.hasNextEvent()) {
      events.getNextEvent(ev)
      val pkg = ev.packageName ?: continue
      when (ev.eventType) {
        UsageEvents.Event.ACTIVITY_RESUMED -> {
          if (activePkg != pkg) {
            closeActive(ev.timeStamp)
            activePkg = pkg
            activeStart = ev.timeStamp
          }
        }
        UsageEvents.Event.ACTIVITY_PAUSED -> {
          if (activePkg == pkg) {
            closeActive(ev.timeStamp)
          }
        }
        UsageEvents.Event.SCREEN_NON_INTERACTIVE,
        UsageEvents.Event.KEYGUARD_SHOWN,
        UsageEvents.Event.DEVICE_SHUTDOWN -> {
          closeActive(ev.timeStamp)
        }
      }
    }
    closeActive(untilMs)
    return out
  }

  fun todaySummary(context: Context, excludedPackages: Set<String>): Pair<Long, List<AppUsageSummary>> {
    val now = System.currentTimeMillis()
    val start = physiologicalTodayStartMs(now)
    // Include excluded apps in the summary list (marked excluded=true) so users can toggle them back on easily.
    val allSpans = collectSpans(context, start, now, "local", "android", emptySet())
    val byPkg = mutableMapOf<String, MutableList<CollectedSpan>>()
    for (sp in allSpans) {
      byPkg.getOrPut(sp.app) { mutableListOf() }.add(sp)
    }
    val items = byPkg.map { (pkg, list) ->
      val dur = list.sumOf { it.endedAt - it.startedAt }
      val first = list.first()
      AppUsageSummary(
        packageName = pkg,
        label = first.label,
        category = first.category,
        durationMs = dur,
        excluded = pkg in excludedPackages,
      )
    }.sortedByDescending { it.durationMs }

    val activeTotal = items.filterNot { it.excluded }.sumOf { it.durationMs }
    return activeTotal to items
  }

  /** Builds duration-sorted MergedAppModules with per-session details for local-only mode. */
  fun todayLocalModules(context: Context, excludedPackages: Set<String>, deviceName: String): Pair<Long, List<MergedAppModule>> {
    val now = System.currentTimeMillis()
    val start = physiologicalTodayStartMs(now)
    val spans = collectSpans(context, start, now, "local", "android", excludedPackages)
    val byPkg = mutableMapOf<String, MutableList<CollectedSpan>>()
    for (sp in spans) {
      byPkg.getOrPut(sp.app) { mutableListOf() }.add(sp)
    }
    val modules = byPkg.map { (pkg, list) ->
      val sorted = list.sortedBy { it.startedAt }
      val dur = sorted.sumOf { it.endedAt - it.startedAt }
      val first = sorted.first()
      MergedAppModule(
        key = pkg,
        label = first.label,
        category = first.category,
        primaryApp = pkg,
        totalMs = dur,
        sessionCount = sorted.size,
        devices = listOf(MergedDeviceTotal("local", deviceName.ifEmpty { "本机" }, "android", dur)),
        sessions = sorted.map { s ->
          MergedSession(
            id = s.id,
            startedAt = s.startedAt,
            endedAt = s.endedAt,
            durationMs = s.endedAt - s.startedAt,
            deviceName = deviceName.ifEmpty { "本机" },
            devicePlatform = "android",
            title = "",
            project = "",
            site = "",
            taskCode = "",
          )
        },
      )
    }.sortedByDescending { it.totalMs }
    return modules.sumOf { it.totalMs } to modules
  }

  private fun shouldIgnore(pkg: String, excluded: Set<String>): Boolean {
    if (pkg in SYSTEM_IGNORES || pkg in excluded) return true
    if (pkg.contains("launcher", ignoreCase = true) || pkg.contains("inputmethod", ignoreCase = true)) return true
    return false
  }

  private fun resolveAppLabel(pm: PackageManager, pkg: String): String {
    return runCatching {
      val info = pm.getApplicationInfo(pkg, 0)
      pm.getApplicationLabel(info).toString().trim().ifEmpty { pkg }
    }.getOrElse { pkg.substringAfterLast('.') }
  }

  private fun classifyPackage(pkg: String, label: String): String {
    val hay = "$pkg $label".lowercase()
    return when {
      hay.containsAny("aweme", "douyin", "抖音", "tiktok", "bili", "danmaku", "红果", "短剧", "tsukimi", "youtube", "netflix", "iqiyi", "youku", "kuaishou", "spotify", "netease.cloudmusic", "qqmusic", "tslgame", "narakabladepoint", "game", "genshin", "mihoyo", "steam", "twitch") -> "leisure"
      hay.containsAny("tencent.mm", "wechat", "微信", "tencent.mobileqq", "qq", "telegram", "discord", "whatsapp", "slack", "feishu", "lark", "dingtalk", "weibo", "微博", "xiaohongshu", "xhs", "小红书", "xiaoheihe", "小黑盒", "reddit", "twitter", "x.com", "instagram") -> "social"
      hay.containsAny("fenbi", "粉笔", "zhihu", "知乎", "aipaper", "folio", "anki", "duolingo", "kindle", "weread", "微信读书", "obsidian", "notion", "coursera", "udemy", "shanbay", "eudic", "read", "book", "pdf", "academic") -> "study"
      hay.containsAny("termux", "github", "vscode", "mail", "gmail", "outlook", "docs", "sheets", "wps", "office", "calendar", "linear", "jira") -> "work"
      hay.containsAny("settings", "calculator", "clock", "files", "camera", "gallery", "maps", "amap", "baidu.map", "chrome", "firefox", "browser") -> "tools"
      else -> "other"
    }
  }

  private fun String.containsAny(vararg needles: String): Boolean = needles.any { this.contains(it) }
}
