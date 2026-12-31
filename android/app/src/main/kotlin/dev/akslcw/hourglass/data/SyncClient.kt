package dev.akslcw.hourglass.data

import android.content.Context
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
import java.io.IOException
import java.io.OutputStreamWriter
import java.net.HttpURLConnection
import java.net.URL
import java.util.TimeZone
import java.util.concurrent.TimeUnit

sealed class SyncOutcome {
  data class Success(val accepted: Int, val totalSent: Int, val url: String) : SyncOutcome()
  data class Offline(val reason: String) : SyncOutcome()
  data class NeedsSetup(val reason: String) : SyncOutcome()
}

object SyncClient {
  private const val CONNECT_TIMEOUT_MS = 6000
  private const val READ_TIMEOUT_MS = 15000
  private const val LOOKBACK_OVERLAP_MS = 5 * 60_000L
  private const val MAX_CATCHUP_MS = 7L * 24 * 60 * 60 * 1000L
  private const val BATCH_SIZE = 200
  private const val URL_CACHE_TTL_MS = 60_000L
  private val JSON_MEDIA_TYPE = "application/json; charset=utf-8".toMediaType()

  private val httpClient: OkHttpClient = OkHttpClient.Builder()
    .connectTimeout(CONNECT_TIMEOUT_MS.toLong(), TimeUnit.MILLISECONDS)
    .readTimeout(30_000L, TimeUnit.MILLISECONDS)
    .writeTimeout(15_000L, TimeUnit.MILLISECONDS)
    .retryOnConnectionFailure(true)
    .build()

  @Volatile
  private var cachedUrl: String? = null

  @Volatile
  private var cachedUrlAt: Long = 0L

  @Volatile
  private var cachedOrbitKey: String? = null

  @Volatile
  private var cachedOrbitEtag: String? = null

  @Volatile
  private var cachedOrbitSnap: OrbitSnapshot? = null

  fun invalidateOrbitCache() {
    cachedOrbitEtag = null
  }

  private suspend fun resolveActiveUrl(urls: List<String>, forceRefresh: Boolean = false): String? {
    val now = System.currentTimeMillis()
    val cur = cachedUrl
    if (!forceRefresh && cur != null && cur in urls && (now - cachedUrlAt) < URL_CACHE_TTL_MS) {
      return cur
    }
    val found = pingHost(urls).getOrNull()?.first
    if (found != null) {
      cachedUrl = found
      cachedUrlAt = System.currentTimeMillis()
    } else if (forceRefresh) {
      cachedUrl = null
      cachedUrlAt = 0L
    }
    return found
  }

  private fun executePlanHttp(
    baseUrl: String,
    token: String,
    method: String,
    path: String,
    payload: JSONObject?,
  ): Pair<Int, String> {
    val reqBuilder = Request.Builder()
      .url("$baseUrl$path")
      .header("Authorization", "Bearer $token")
    val body = payload?.toString()?.toRequestBody(JSON_MEDIA_TYPE)
    when (method.uppercase()) {
      "GET" -> reqBuilder.get()
      "DELETE" -> if (body != null) reqBuilder.delete(body) else reqBuilder.delete()
      "POST" -> reqBuilder.post(body ?: "{}".toRequestBody(JSON_MEDIA_TYPE))
      "PUT" -> reqBuilder.put(body ?: "{}".toRequestBody(JSON_MEDIA_TYPE))
      "PATCH" -> reqBuilder.patch(body ?: "{}".toRequestBody(JSON_MEDIA_TYPE))
      else -> reqBuilder.method(method.uppercase(), body)
    }
    httpClient.newCall(reqBuilder.build()).execute().use { resp ->
      return resp.code to (resp.body?.string().orEmpty())
    }
  }

  suspend fun loginWithAccount(
    context: Context,
    serverUrl: String,
    password: String,
    deviceName: String,
    platform: String,
  ): Result<PairingConfig> = withContext(Dispatchers.IO) {
    val base = serverUrl.trim().trimEnd('/')
    if (!base.startsWith("http://") && !base.startsWith("https://")) {
      return@withContext Result.failure(IllegalArgumentException("服务器地址需以 http:// 或 https:// 开头"))
    }
    if (password.isBlank()) {
      return@withContext Result.failure(IllegalArgumentException("请输入同步口令"))
    }
    val prefs = PrefsStore(context)
    val stableId = prefs.getOrCreateStableDeviceId()
    val payload = JSONObject()
      .put("password", password.trim())
      .put("deviceId", stableId)
      .put("deviceName", deviceName.trim().ifEmpty { android.os.Build.MODEL ?: "Android" })
      .put("platform", platform.ifEmpty { "android" })
      .toString()
    try {
      val conn = (URL("$base/sync/v1/login").openConnection() as HttpURLConnection).apply {
        requestMethod = "POST"
        doOutput = true
        connectTimeout = CONNECT_TIMEOUT_MS
        readTimeout = READ_TIMEOUT_MS
        setRequestProperty("Content-Type", "application/json; charset=utf-8")
      }
      try {
        OutputStreamWriter(conn.outputStream, Charsets.UTF_8).use { it.write(payload) }
        val code = conn.responseCode
        val stream = if (code in 200..299) conn.inputStream else conn.errorStream
        val text = stream?.bufferedReader()?.use { it.readText() }.orEmpty()
        val obj = runCatching { JSONObject(text) }.getOrNull()
        if (code !in 200..299) {
          val msg = obj?.optString("error")?.takeIf { it.isNotBlank() } ?: "登录失败（HTTP $code）"
          return@withContext Result.failure(IllegalStateException(msg))
        }
        val token = obj?.optString("token").orEmpty()
        if (token.isEmpty()) {
          return@withContext Result.failure(IllegalStateException("服务器未返回同步凭证"))
        }
        val cfg = PairingConfig(
          urls = listOf(base),
          token = token,
          deviceId = obj?.optString("deviceId")?.takeIf { it.isNotBlank() } ?: stableId,
          deviceName = obj?.optString("deviceName")?.takeIf { it.isNotBlank() } ?: deviceName,
          platform = obj?.optString("platform")?.takeIf { it.isNotBlank() } ?: platform,
          hostName = obj?.optString("host")?.takeIf { it.isNotBlank() } ?: "私人云同步中心",
        )
        prefs.savePairing(cfg)
        cachedUrl = base
        cachedUrlAt = System.currentTimeMillis()
        Result.success(cfg)
      } finally {
        conn.disconnect()
      }
    } catch (e: Exception) {
      Result.failure(IllegalStateException("无法连接服务器：${e.message ?: "网络异常"}"))
    }
  }

  suspend fun pingHost(urls: List<String>): Result<Pair<String, String>> = withContext(Dispatchers.IO) {
    var lastErr: Exception? = null
    for (base in urls) {
      try {
        val conn = (URL("$base/api/ping").openConnection() as HttpURLConnection).apply {
          requestMethod = "GET"
          connectTimeout = CONNECT_TIMEOUT_MS
          readTimeout = CONNECT_TIMEOUT_MS
        }
        try {
          val code = conn.responseCode
          if (code in 200..299) {
            val body = conn.inputStream.bufferedReader().use { it.readText() }
            val host = JSONObject(body).optString("host", "电脑")
            return@withContext Result.success(base to host)
          }
          lastErr = IllegalStateException("HTTP $code")
        } finally {
          conn.disconnect()
        }
      } catch (e: Exception) {
        lastErr = e
      }
    }
    Result.failure(lastErr ?: IllegalStateException("无法连接到电脑"))
  }

  suspend fun syncNow(context: Context): SyncOutcome = withContext(Dispatchers.IO) {
    val prefs = PrefsStore(context)
    val cfg = prefs.loadPairing() ?: return@withContext SyncOutcome.NeedsSetup("尚未配对电脑")
    if (!UsageCollector.hasUsageAccess(context)) {
      return@withContext SyncOutcome.NeedsSetup("请先开启「使用情况访问权限」")
    }

    val activeUrl = resolveActiveUrl(cfg.urls)
      ?: return@withContext SyncOutcome.Offline("无法连接到同步主机，已保留待同步记录")

    val now = System.currentTimeMillis()
    val prevCursor = prefs.lastSyncedAt()
    val sinceMs = when {
      prevCursor <= 0L -> UsageCollector.physiologicalTodayStartMs(now)
      else -> maxOf(now - MAX_CATCHUP_MS, prevCursor - LOOKBACK_OVERLAP_MS)
    }

    val spans = UsageCollector.collectSpans(
      context = context,
      sinceMs = sinceMs,
      untilMs = now,
      deviceId = cfg.deviceId,
      platform = cfg.platform,
      excludedPackages = prefs.excludedPackages(),
    )
    val pendingLife = prefs.lifeEntries().filterNot { it.synced }

    if (spans.isEmpty() && pendingLife.isEmpty()) {
      pullMergedSummary(activeUrl, cfg.token, prefs, now)
      prefs.setLastSyncResult(now, "已是最新", 0)
      return@withContext SyncOutcome.Success(accepted = 0, totalSent = 0, url = activeUrl)
    }

    val allChanges = mutableListOf<JSONObject>()
    for (sp in spans) {
      val row = JSONObject()
        .put("id", sp.id)
        .put("device_id", sp.deviceId)
        .put("started_at", sp.startedAt)
        .put("ended_at", sp.endedAt)
        .put("app", sp.app)
        .put("title", "")
        .put("category", sp.category)
        .put("label", sp.label)
        .put("project", "")
        .put("site", "")
        .put("platform", sp.platform)
        .put("task_id", "")
        .put("open", 0)
        .put("updated_at", sp.endedAt)
        .put("deleted", 0)
        .put("tz_offset_min", sp.tzOffsetMin)
      allChanges.add(JSONObject().put("table", "activity_spans").put("row", row))
    }
    for (le in pendingLife) {
      val row = JSONObject()
        .put("id", le.id)
        .put("device_id", cfg.deviceId)
        .put("started_at", le.startedAt)
        .put("ended_at", le.endedAt)
        .put("category", le.category)
        .put("title", le.title)
        .put("note", le.note)
        .put("source", "manual")
        .put("task_id", "")
        .put("updated_at", le.endedAt)
        .put("deleted", 0)
        .put("tz_offset_min", le.tzOffsetMin)
      allChanges.add(JSONObject().put("table", "life_entries").put("row", row))
    }

    var totalAccepted = 0
    for (chunk in allChanges.chunked(BATCH_SIZE)) {
      val changes = JSONArray()
      chunk.forEach { changes.put(it) }
      val payload = JSONObject()
        .put("changes", changes)
        .put(
          "devices",
          JSONArray().put(
            JSONObject()
              .put("id", cfg.deviceId)
              .put("name", cfg.deviceName)
              .put("platform", cfg.platform),
          ),
        )
        .toString()

      try {
        val conn = (URL("$activeUrl/sync/v1/push").openConnection() as HttpURLConnection).apply {
          requestMethod = "POST"
          doOutput = true
          connectTimeout = CONNECT_TIMEOUT_MS
          readTimeout = READ_TIMEOUT_MS
          setRequestProperty("Content-Type", "application/json; charset=utf-8")
          setRequestProperty("Authorization", "Bearer ${cfg.token}")
        }
        try {
          OutputStreamWriter(conn.outputStream, Charsets.UTF_8).use { it.write(payload) }
          val code = conn.responseCode
          if (code !in 200..299) {
            val msg = if (code == 401 || code == 403) "配对已失效或电脑关闭了局域网同步（HTTP $code）" else "同步失败（HTTP $code）"
            prefs.setLastSyncResult(0L, msg, 0)
            return@withContext SyncOutcome.Offline(msg)
          }
          val respText = conn.inputStream.bufferedReader().use { it.readText() }
          totalAccepted += JSONObject(respText).optInt("accepted", 0)
        } finally {
          conn.disconnect()
        }
      } catch (e: Exception) {
        return@withContext SyncOutcome.Offline("网络中断，稍后自动重试")
      }
    }

    if (pendingLife.isNotEmpty()) {
      prefs.markLifeEntriesSynced(pendingLife.map { it.id }.toSet())
    }
    pullMergedSummary(activeUrl, cfg.token, prefs, now)
    val statusText = if (totalAccepted > 0) "已同步 $totalAccepted 条记录" else "已是最新"
    prefs.setLastSyncResult(now, statusText, totalAccepted)
    SyncOutcome.Success(accepted = totalAccepted, totalSent = allChanges.size, url = activeUrl)
  }

  private fun pullMergedSummary(activeUrl: String, token: String, prefs: PrefsStore, nowMs: Long) {
    runCatching {
      val conn = (URL("$activeUrl/sync/v1/summary").openConnection() as HttpURLConnection).apply {
        requestMethod = "GET"
        connectTimeout = CONNECT_TIMEOUT_MS
        readTimeout = READ_TIMEOUT_MS
        setRequestProperty("Authorization", "Bearer $token")
      }
      try {
        if (conn.responseCode in 200..299) {
          val body = conn.inputStream.bufferedReader().use { it.readText() }
          if (body.length in 10..4_000_000) {
            prefs.saveMergedSummary(body, nowMs)
          }
        }
      } finally {
        conn.disconnect()
      }
    }
    // Best-effort sync of cloud privacy_skip rules into local excludedPackages
    runCatching {
      val (code, respText) = executePlanHttp(activeUrl, token, "GET", "/sync/v1/rules", null)
      if (code in 200..299) {
        val arr = JSONObject(respText).optJSONArray("rules") ?: JSONArray()
        val cloudPkgs = mutableSetOf<String>()
        for (i in 0 until arr.length()) {
          val r = arr.optJSONObject(i) ?: continue
          if (r.optString("ruleType") == "privacy_skip") {
            val pat = r.optString("pattern").trim()
            if (pat.isNotEmpty()) cloudPkgs.add(pat)
          }
        }
        prefs.mergeCloudExcludedPackages(cloudPkgs)
      }
    }
  }

  private suspend fun planRequest(
    context: Context,
    method: String,
    path: String,
    payload: JSONObject? = null,
    refreshSummary: Boolean = true,
  ): Result<Unit> = withContext(Dispatchers.IO) {
    val prefs = PrefsStore(context)
    val cfg = prefs.loadPairing() ?: return@withContext Result.failure(IllegalStateException("尚未连接云端主机"))
    var activeUrl = resolveActiveUrl(cfg.urls)
      ?: return@withContext Result.failure(IllegalStateException("无法连接到同步主机"))
    try {
      val (code, respText) = try {
        executePlanHttp(activeUrl, cfg.token, method, path, payload)
      } catch (_: IOException) {
        // Cached URL might be stale (e.g. switched Wi-Fi / LAN -> WAN). Re-resolve once.
        activeUrl = resolveActiveUrl(cfg.urls, forceRefresh = true)
          ?: return@withContext Result.failure(IllegalStateException("无法连接到同步主机"))
        executePlanHttp(activeUrl, cfg.token, method, path, payload)
      }
      if (code !in 200..299) {
        val errMsg = runCatching { JSONObject(respText).optString("error") }.getOrNull()?.takeIf { it.isNotBlank() }
        return@withContext Result.failure(IllegalStateException(errMsg ?: "请求失败（HTTP $code）"))
      }
      invalidateOrbitCache()
      if (refreshSummary) {
        pullMergedSummary(activeUrl, cfg.token, prefs, System.currentTimeMillis())
      }
      Result.success(Unit)
    } catch (e: Exception) {
      Result.failure(e)
    }
  }

  suspend fun togglePlanTaskStatus(context: Context, taskId: String, nextStatus: String): Result<Unit> =
    planRequest(context, "PATCH", "/sync/v1/plan/tasks/$taskId", JSONObject().put("status", nextStatus))

  suspend fun updatePlanTaskChecklist(context: Context, taskId: String, items: List<PlanChecklistItem>): Result<Unit> {
    val arr = JSONArray()
    for (c in items) {
      arr.put(JSONObject().put("id", c.id).put("text", c.text).put("done", c.done))
    }
    return planRequest(context, "PATCH", "/sync/v1/plan/tasks/$taskId", JSONObject().put("checklist", arr))
  }

  suspend fun createPlanTask(
    context: Context,
    title: String,
    groupName: String,
    deadline: String,
    targetDailyMin: Int,
  ): Result<Unit> = planRequest(
    context,
    "POST",
    "/sync/v1/plan/tasks",
    JSONObject()
      .put("title", title.trim())
      .put("groupName", groupName.trim())
      .put("deadline", deadline.trim())
      .put("targetDailyMin", targetDailyMin.coerceAtLeast(10)),
  )

  suspend fun deletePlanTask(context: Context, taskId: String): Result<Unit> =
    planRequest(context, "DELETE", "/sync/v1/plan/tasks/$taskId")

  suspend fun importPlanMarkdown(context: Context, text: String, replace: Boolean): Result<Unit> =
    planRequest(
      context,
      "POST",
      "/sync/v1/plan/import",
      JSONObject().put("text", text).put("mode", if (replace) "replace" else "append"),
    )

  suspend fun createCloudLifeEntry(
    context: Context,
    startedAt: Long,
    endedAt: Long,
    category: String,
    title: String,
    note: String = "",
  ): Result<Unit> = planRequest(
    context,
    "POST",
    "/sync/v1/life-entries",
    JSONObject()
      .put("startedAt", startedAt)
      .put("endedAt", endedAt)
      .put("category", category)
      .put("title", title.trim())
      .put("note", note.trim()),
  )

  suspend fun getAiReview(context: Context): Result<Pair<String, String>?> = withContext(Dispatchers.IO) {
    val cfg = PrefsStore(context).loadPairing() ?: return@withContext Result.success(null)
    val activeUrl = resolveActiveUrl(cfg.urls)
      ?: return@withContext Result.failure(IllegalStateException("无法连接云端服务器"))
    try {
      val conn = (URL("$activeUrl/sync/v1/assistant/review").openConnection() as HttpURLConnection).apply {
        requestMethod = "GET"
        connectTimeout = CONNECT_TIMEOUT_MS
        readTimeout = READ_TIMEOUT_MS
        setRequestProperty("Authorization", "Bearer ${cfg.token}")
      }
      try {
        if (conn.responseCode == 404) return@withContext Result.success(null)
        if (conn.responseCode !in 200..299) return@withContext Result.failure(IllegalStateException("HTTP ${conn.responseCode}"))
        val obj = JSONObject(conn.inputStream.bufferedReader().use { it.readText() })
        Result.success(obj.optString("content") to obj.optString("model"))
      } finally {
        conn.disconnect()
      }
    } catch (e: Exception) {
      Result.failure(e)
    }
  }

  suspend fun generateAiReview(context: Context): Result<Pair<String, String>> = withContext(Dispatchers.IO) {
    val cfg = PrefsStore(context).loadPairing()
      ?: return@withContext Result.failure(IllegalStateException("请先登录云端同步账号"))
    val activeUrl = resolveActiveUrl(cfg.urls)
      ?: return@withContext Result.failure(IllegalStateException("无法连接云端服务器"))
    try {
      val conn = (URL("$activeUrl/sync/v1/assistant/review").openConnection() as HttpURLConnection).apply {
        requestMethod = "POST"
        doOutput = true
        connectTimeout = CONNECT_TIMEOUT_MS
        readTimeout = 60_000
        setRequestProperty("Authorization", "Bearer ${cfg.token}")
        setRequestProperty("Content-Type", "application/json; charset=utf-8")
      }
      try {
        OutputStreamWriter(conn.outputStream, Charsets.UTF_8).use { it.write("{}") }
        val code = conn.responseCode
        val stream = if (code in 200..299) conn.inputStream else conn.errorStream
        val text = stream?.bufferedReader()?.use { it.readText() }.orEmpty()
        val obj = runCatching { JSONObject(text) }.getOrNull()
        if (code !in 200..299) {
          val msg = obj?.optString("error")?.takeIf { it.isNotBlank() } ?: "生成失败（HTTP $code）"
          return@withContext Result.failure(IllegalStateException(msg))
        }
        Result.success((obj?.optString("content").orEmpty()) to (obj?.optString("model").orEmpty()))
      } finally {
        conn.disconnect()
      }
    } catch (e: Exception) {
      Result.failure(e)
    }
  }

  suspend fun chatWithAi(context: Context, history: List<Pair<String, String>>): Result<String> = withContext(Dispatchers.IO) {
    val cfg = PrefsStore(context).loadPairing()
      ?: return@withContext Result.failure(IllegalStateException("请先登录云端同步账号"))
    val activeUrl = resolveActiveUrl(cfg.urls)
      ?: return@withContext Result.failure(IllegalStateException("无法连接云端服务器"))
    val arr = JSONArray()
    for ((role, content) in history) {
      arr.put(JSONObject().put("role", role).put("content", content))
    }
    try {
      val conn = (URL("$activeUrl/sync/v1/assistant/chat").openConnection() as HttpURLConnection).apply {
        requestMethod = "POST"
        doOutput = true
        connectTimeout = CONNECT_TIMEOUT_MS
        readTimeout = 60_000
        setRequestProperty("Authorization", "Bearer ${cfg.token}")
        setRequestProperty("Content-Type", "application/json; charset=utf-8")
      }
      try {
        OutputStreamWriter(conn.outputStream, Charsets.UTF_8).use {
          it.write(JSONObject().put("messages", arr).toString())
        }
        val code = conn.responseCode
        val stream = if (code in 200..299) conn.inputStream else conn.errorStream
        val text = stream?.bufferedReader()?.use { it.readText() }.orEmpty()
        val obj = runCatching { JSONObject(text) }.getOrNull()
        if (code !in 200..299) {
          val msg = obj?.optString("error")?.takeIf { it.isNotBlank() } ?: "请求失败（HTTP $code）"
          return@withContext Result.failure(IllegalStateException(msg))
        }
        Result.success(obj?.optString("reply").orEmpty())
      } finally {
        conn.disconnect()
      }
    } catch (e: Exception) {
      Result.failure(e)
    }
  }

  // ---- v0.7 Orbit (Anchors, Elastic Daily Blocks, Todo Pool, Guardrails, Say, Goal Blueprint, AI Classify) ----

  data class OrbitAnchor(
    val id: String,
    val kind: String,
    val title: String,
    val timeOfDay: String,
    val badge: String,
    val passedToday: Boolean = false,
    val hasTodayScore: Boolean = false,
    val daysUntil: Int? = null,
  )

  data class OrbitBlock(
    val id: String,
    val slot: String,
    val title: String,
    val targetMin: Int,
    val actualMin: Int,
    val status: String,
    val note: String,
  )

  data class OrbitBlueprintTask(
    val code: String,
    val groupName: String,
    val deadline: String,
    val title: String,
    val targetDailyMin: Int,
  )

  data class OrbitProposal(
    val id: String,
    val scope: String = "today", // "today" | "blueprint"
    val author: String,
    val summary: String,
    val opCount: Int,
    val previewBlocks: List<OrbitBlock> = emptyList(),
    val blueprintTitle: String? = null,
    val blueprintGuardrail: String? = null,
    val blueprintTasks: List<OrbitBlueprintTask> = emptyList(),
  )

  data class OrbitSnapshot(
    val date: String,
    val museBrief: String? = null,
    val museBriefAuthor: String = "Muse",
    val todayMuseReply: String? = null,
    val todayMuseReplyAuthor: String = "Muse",
    val blueprintMuseReply: String? = null,
    val blueprintMuseReplyAuthor: String = "Muse",
    val anchors: List<OrbitAnchor>,
    val dailyBlocks: List<OrbitBlock>,
    val unscheduledTodos: List<OrbitBlock> = emptyList(),
    val pendingProposals: List<OrbitProposal>,
    val todayProposals: List<OrbitProposal> = emptyList(),
    val blueprintProposals: List<OrbitProposal> = emptyList(),
    val activeMs: Long = 0L,
    val driftMin: Int = 0,
    val driftLimitMin: Int = 60,
    val driftExceeded: Boolean = false,
    val wakeClock: String = "",
    val wakeTargetClock: String = "08:00",
    val wakeLateMin: Int = 0,
    val wakeExceeded: Boolean = false,
    val bedtime: String = "00:00",
    val proposalOwner: String = "muse_first",
    val todayReview: String? = null,
    val yesterdayReview: String? = null,
  )

  data class SayResult(
    val intent: String,
    val message: String,
    val reply: String = "",
    val model: String = "",
  )

  suspend fun fetchOrbit(context: Context): Result<OrbitSnapshot?> = withContext(Dispatchers.IO) {
    val cfg = PrefsStore(context).loadPairing() ?: return@withContext Result.success(null)
    var activeUrl = resolveActiveUrl(cfg.urls)
      ?: return@withContext Result.failure(IllegalStateException("无法连接云端服务器"))
    try {
      val tzOffsetMin = TimeZone.getDefault().getOffset(System.currentTimeMillis()) / 60_000
      val path = "/sync/v1/orbit?tzOffsetMin=$tzOffsetMin"
      val cacheKey = "$activeUrl|$path"

      fun doGet(urlBase: String): Triple<Int, String, String?> {
        val reqBuilder = Request.Builder()
          .url("$urlBase$path")
          .header("Authorization", "Bearer ${cfg.token}")
          .get()
        if (cachedOrbitKey == "$urlBase|$path" && !cachedOrbitEtag.isNullOrBlank() && cachedOrbitSnap != null) {
          reqBuilder.header("If-None-Match", cachedOrbitEtag!!)
        }
        httpClient.newCall(reqBuilder.build()).execute().use { resp ->
          val etag = resp.header("ETag")
          val bodyStr = if (resp.code == 304) "" else resp.body?.string().orEmpty()
          return Triple(resp.code, bodyStr, etag)
        }
      }

      val (code, respText, newEtag) = try {
        doGet(activeUrl)
      } catch (_: IOException) {
        activeUrl = resolveActiveUrl(cfg.urls, forceRefresh = true)
          ?: return@withContext Result.failure(IllegalStateException("无法连接云端服务器"))
        doGet(activeUrl)
      }
      if (code == 304 && cachedOrbitSnap != null) {
        return@withContext Result.success(cachedOrbitSnap)
      }
      if (code == 404) return@withContext Result.success(null)
      if (code !in 200..299) {
        return@withContext Result.failure(IllegalStateException("HTTP $code"))
      }
      val obj = JSONObject(respText)
      val anchorsArr = obj.optJSONArray("anchors") ?: JSONArray()
        val anchors = buildList {
          for (i in 0 until anchorsArr.length()) {
            val a = anchorsArr.optJSONObject(i) ?: continue
            val kind = a.optString("kind", "event")
            val passedToday = a.optBoolean("passedToday", false)
            val hasTodayScore = a.optBoolean("hasTodayScore", false)
            val daysUntil = if (a.has("daysUntil")) a.optInt("daysUntil") else null
            val badge = when {
              passedToday && !hasTodayScore -> "已结束 · 记成绩"
              daysUntil != null -> if (daysUntil == 0) "就在今天" else "剩 $daysUntil 天"
              a.optString("actualClock").isNotBlank() -> "今 ${a.optString("actualClock")}"
              else -> ""
            }
            add(
              OrbitAnchor(
                id = a.optString("id"),
                kind = kind,
                title = a.optString("title"),
                timeOfDay = a.optString("timeOfDay"),
                badge = badge,
                passedToday = passedToday,
                hasTodayScore = hasTodayScore,
                daysUntil = daysUntil,
              ),
            )
          }
        }
        val blocksArr = obj.optJSONArray("dailyBlocks") ?: JSONArray()
        val blocks = buildList {
          for (i in 0 until blocksArr.length()) {
            val b = blocksArr.optJSONObject(i) ?: continue
            add(
              OrbitBlock(
                id = b.optString("id"),
                slot = b.optString("slot", "morning"),
                title = b.optString("title"),
                targetMin = b.optInt("targetMin", 0),
                actualMin = b.optInt("actualMin", 0),
                status = b.optString("status", "todo"),
                note = b.optString("note"),
              ),
            )
          }
        }
        val todosArr = obj.optJSONArray("unscheduledTodos") ?: JSONArray()
        val todos = buildList {
          for (i in 0 until todosArr.length()) {
            val b = todosArr.optJSONObject(i) ?: continue
            val st = b.optString("status", "todo")
            if (st == "done") continue
            add(
              OrbitBlock(
                id = b.optString("id"),
                slot = "todo",
                title = b.optString("title"),
                targetMin = b.optInt("targetMin", 0),
                actualMin = 0,
                status = st,
                note = b.optString("note"),
              ),
            )
          }
        }
        fun parseProposalList(arr: JSONArray): List<OrbitProposal> = buildList {
          for (i in 0 until arr.length()) {
            val p = arr.optJSONObject(i) ?: continue
            val author = p.optString("author", "builtin")
            val rawScope = p.optString("scope", "")
            val opsArr = p.optJSONArray("ops") ?: JSONArray()
            var bpTitle: String? = null
            var bpGuardrail: String? = null
            val bpTasks = mutableListOf<OrbitBlueprintTask>()
            val preview = buildList {
              for (j in 0 until opsArr.length()) {
                val op = opsArr.optJSONObject(j) ?: continue
                val opName = op.optString("op")
                if (opName == "upsert_block" && op.optString("title").isNotBlank()) {
                  add(
                    OrbitBlock(
                      id = op.optString("blockId", "prev-$j"),
                      slot = op.optString("slot", "morning"),
                      title = op.optString("title"),
                      targetMin = op.optInt("targetMin", 0),
                      actualMin = 0,
                      status = "todo",
                      note = op.optString("note"),
                    ),
                  )
                } else if (opName == "upsert_blueprint") {
                  val bp = op.optJSONObject("blueprint")
                  if (bp != null) {
                    bpTitle = bp.optString("title").takeIf { it.isNotBlank() }
                    bpGuardrail = bp.optString("guardrail").takeIf { it.isNotBlank() }
                    val tArr = bp.optJSONArray("tasks") ?: JSONArray()
                    for (k in 0 until tArr.length()) {
                      val tObj = tArr.optJSONObject(k) ?: continue
                      val tTitle = tObj.optString("title")
                      if (tTitle.isNotBlank()) {
                        bpTasks.add(
                          OrbitBlueprintTask(
                            code = tObj.optString("code", "T${k + 1}"),
                            groupName = tObj.optString("groupName"),
                            deadline = tObj.optString("deadline"),
                            title = tTitle,
                            targetDailyMin = tObj.optInt("targetDailyMin", 30),
                          ),
                        )
                      }
                    }
                  }
                }
              }
            }
            val resolvedScope = when {
              rawScope == "blueprint" || bpTitle != null || bpTasks.isNotEmpty() -> "blueprint"
              else -> "today"
            }
            add(
              OrbitProposal(
                id = p.optString("id"),
                scope = resolvedScope,
                author = if (author == "builtin" || author.isBlank()) "沙漏助手" else author,
                summary = p.optString("summary"),
                opCount = opsArr.length(),
                previewBlocks = preview,
                blueprintTitle = bpTitle,
                blueprintGuardrail = bpGuardrail,
                blueprintTasks = bpTasks,
              ),
            )
          }
        }

        val proposals = parseProposalList(obj.optJSONArray("pendingProposals") ?: JSONArray())
        val todayProps = obj.optJSONArray("todayProposals")?.let(::parseProposalList)
          ?: proposals.filter { it.scope != "blueprint" }
        val blueprintProps = obj.optJSONArray("blueprintProposals")?.let(::parseProposalList)
          ?: proposals.filter { it.scope == "blueprint" }

        val g = obj.optJSONObject("guardrails")
        val mb = obj.optJSONObject("museBrief")
        val mbText = mb?.optString("content")?.takeIf { it.isNotBlank() }
        val mbAuthor = mb?.optString("author")?.takeIf { it.isNotBlank() } ?: "Muse"
        val tReplyObj = obj.optJSONObject("todayMuseReply")
        val tReply = tReplyObj?.optString("content")?.takeIf { it.isNotBlank() }
        val tReplyAuthor = tReplyObj?.optString("author")?.takeIf { it.isNotBlank() } ?: "Muse"
        val bpReplyObj = obj.optJSONObject("blueprintMuseReply")
        val bpReply = bpReplyObj?.optString("content")?.takeIf { it.isNotBlank() }
        val bpReplyAuthor = bpReplyObj?.optString("author")?.takeIf { it.isNotBlank() } ?: "Muse"
        val tr = obj.optJSONObject("todayReview")?.optString("content")?.takeIf { it.isNotBlank() }
        val yr = obj.optJSONObject("yesterdayReview")?.optString("content")?.takeIf { it.isNotBlank() }
        val parsedSnap = OrbitSnapshot(
          date = obj.optString("date"),
          museBrief = mbText,
          museBriefAuthor = mbAuthor,
          todayMuseReply = tReply,
          todayMuseReplyAuthor = tReplyAuthor,
          blueprintMuseReply = bpReply,
          blueprintMuseReplyAuthor = bpReplyAuthor,
          anchors = anchors,
          dailyBlocks = blocks,
          unscheduledTodos = todos,
          pendingProposals = todayProps,
          todayProposals = todayProps,
          blueprintProposals = blueprintProps,
          activeMs = obj.optLong("activeMs", 0L),
          driftMin = g?.optInt("driftMin", 0) ?: 0,
          driftLimitMin = g?.optInt("driftLimitMin", 60) ?: 60,
          driftExceeded = g?.optBoolean("driftExceeded", false) ?: false,
          wakeClock = obj.optString("wakeClock", ""),
          wakeTargetClock = g?.optString("wakeTargetClock", "08:00") ?: "08:00",
          wakeLateMin = g?.optInt("wakeLateMin", 0) ?: 0,
          wakeExceeded = g?.optBoolean("wakeExceeded", false) ?: false,
          bedtime = g?.optString("bedtime", "00:00") ?: "00:00",
          proposalOwner = g?.optString("proposalOwner", "muse_first") ?: "muse_first",
          todayReview = tr,
          yesterdayReview = yr,
        )
        cachedOrbitKey = "$activeUrl|$path"
        cachedOrbitEtag = newEtag
        cachedOrbitSnap = parsedSnap
        Result.success(parsedSnap)
    } catch (e: Exception) {
      Result.failure(e)
    }
  }

  suspend fun toggleDailyBlock(context: Context, blockId: String, nextStatus: String): Result<Unit> =
    planRequest(context, "PATCH", "/sync/v1/daily-blocks/$blockId", JSONObject().put("status", nextStatus), refreshSummary = false)

  suspend fun triageDailyBlock(
    context: Context,
    blockId: String,
    status: String,
    newDate: String? = null,
  ): Result<Unit> {
    val body = JSONObject().put("status", status)
    if (!newDate.isNullOrBlank()) body.put("date", newDate)
    return planRequest(context, "PATCH", "/sync/v1/daily-blocks/$blockId", body, refreshSummary = false)
  }

  suspend fun deleteDailyBlock(context: Context, blockId: String): Result<Unit> =
    planRequest(context, "DELETE", "/sync/v1/daily-blocks/$blockId", JSONObject(), refreshSummary = false)

  suspend fun submitChangeNote(context: Context, content: String, autoPropose: Boolean): Result<Unit> =
    planRequest(
      context,
      "POST",
      "/sync/v1/change-notes",
      JSONObject().put("content", content.trim()).put("autoPropose", autoPropose),
      refreshSummary = false,
    )

  suspend fun applyProposal(context: Context, proposalId: String): Result<Unit> =
    planRequest(context, "POST", "/sync/v1/proposals/$proposalId/apply", JSONObject(), refreshSummary = false)

  suspend fun rejectProposal(context: Context, proposalId: String): Result<Unit> =
    planRequest(context, "POST", "/sync/v1/proposals/$proposalId/reject", JSONObject(), refreshSummary = false)

  suspend fun planDay(context: Context, date: String = ""): Result<Unit> {
    val body = JSONObject()
    if (date.isNotBlank()) body.put("date", date)
    return planRequest(context, "POST", "/sync/v1/orbit/plan-day", body, refreshSummary = false)
  }

  suspend fun generateGoalBlueprint(context: Context, text: String, immediate: Boolean): Result<String> = withContext(Dispatchers.IO) {
    val cfg = PrefsStore(context).loadPairing()
      ?: return@withContext Result.failure(IllegalStateException("请先登录云端同步账号"))
    val activeUrl = resolveActiveUrl(cfg.urls)
      ?: return@withContext Result.failure(IllegalStateException("无法连接云端服务器"))
    try {
      val conn = (URL("$activeUrl/sync/v1/goals/generate").openConnection() as HttpURLConnection).apply {
        requestMethod = "POST"
        doOutput = true
        connectTimeout = CONNECT_TIMEOUT_MS
        readTimeout = 60_000
        setRequestProperty("Authorization", "Bearer ${cfg.token}")
        setRequestProperty("Content-Type", "application/json; charset=utf-8")
      }
      try {
        val payload = JSONObject().put("text", text.trim()).put("immediate", immediate).toString()
        OutputStreamWriter(conn.outputStream, Charsets.UTF_8).use { it.write(payload) }
        val code = conn.responseCode
        val stream = if (code in 200..299) conn.inputStream else conn.errorStream
        val respText = stream?.bufferedReader()?.use { it.readText() }.orEmpty()
        val obj = runCatching { JSONObject(respText) }.getOrNull()
        if (code !in 200..299) {
          return@withContext Result.failure(IllegalStateException(obj?.optString("error")?.ifBlank { null } ?: "请求失败（HTTP $code）"))
        }
        invalidateOrbitCache()
        Result.success(obj?.optString("message").orEmpty().ifBlank { "已在当前蓝图页提交，稍候查看草案或回复" })
      } finally {
        conn.disconnect()
      }
    } catch (e: Exception) {
      Result.failure(e)
    }
  }

  suspend fun clearGoals(
    context: Context,
    includeEventAnchors: Boolean = true,
    includeTodos: Boolean = false,
  ): Result<String> = withContext(Dispatchers.IO) {
    val cfg = PrefsStore(context).loadPairing()
      ?: return@withContext Result.failure(IllegalStateException("请先登录云端同步账号"))
    val activeUrl = resolveActiveUrl(cfg.urls)
      ?: return@withContext Result.failure(IllegalStateException("无法连接云端服务器"))
    try {
      val conn = (URL("$activeUrl/sync/v1/goals/clear").openConnection() as HttpURLConnection).apply {
        requestMethod = "POST"
        doOutput = true
        connectTimeout = CONNECT_TIMEOUT_MS
        readTimeout = READ_TIMEOUT_MS
        setRequestProperty("Authorization", "Bearer ${cfg.token}")
        setRequestProperty("Content-Type", "application/json; charset=utf-8")
      }
      try {
        val payload = JSONObject()
          .put("includeEventAnchors", includeEventAnchors)
          .put("includeTodos", includeTodos)
          .toString()
        OutputStreamWriter(conn.outputStream, Charsets.UTF_8).use { it.write(payload) }
        val code = conn.responseCode
        val stream = if (code in 200..299) conn.inputStream else conn.errorStream
        val respText = stream?.bufferedReader()?.use { it.readText() }.orEmpty()
        val obj = runCatching { JSONObject(respText) }.getOrNull()
        if (code !in 200..299) {
          return@withContext Result.failure(IllegalStateException(obj?.optString("error")?.ifBlank { null } ?: "请求失败（HTTP $code）"))
        }
        Result.success("已清空当前目标（作息节点与时间记录已保留）")
      } finally {
        conn.disconnect()
      }
    } catch (e: Exception) {
      Result.failure(e)
    }
  }

  suspend fun saveGuardrails(
    context: Context,
    driftLimitMin: Int,
    bedtime: String,
    proposalOwner: String,
  ): Result<Unit> = planRequest(
    context,
    "PUT",
    "/sync/v1/guardrails",
    JSONObject()
      .put("driftLimitMin", driftLimitMin.coerceIn(10, 480))
      .put("bedtime", bedtime.trim().ifBlank { "00:00" })
      .put("proposalOwner", proposalOwner.trim().ifBlank { "muse_first" }),
  )

  suspend fun dismissMuseReply(context: Context, scope: String = "today"): Result<Unit> =
    planRequest(context, "DELETE", "/sync/v1/assistant/reply?scope=$scope", null, refreshSummary = false)

  suspend fun say(
    context: Context,
    text: String,
    intent: String = "auto",
    date: String = "",
    scope: String = "today",
  ): Result<SayResult> = withContext(Dispatchers.IO) {
    val cfg = PrefsStore(context).loadPairing()
      ?: return@withContext Result.failure(IllegalStateException("请先登录云端同步账号"))
    var activeUrl = resolveActiveUrl(cfg.urls)
      ?: return@withContext Result.failure(IllegalStateException("无法连接云端服务器"))
    try {
      val body = JSONObject().put("text", text.trim()).put("intent", intent).put("scope", scope)
      if (date.isNotBlank()) body.put("date", date)
      val (code, respText) = try {
        executePlanHttp(activeUrl, cfg.token, "POST", "/sync/v1/say", body)
      } catch (_: IOException) {
        activeUrl = resolveActiveUrl(cfg.urls, forceRefresh = true)
          ?: return@withContext Result.failure(IllegalStateException("无法连接云端服务器"))
        executePlanHttp(activeUrl, cfg.token, "POST", "/sync/v1/say", body)
      }
      val obj = runCatching { JSONObject(respText) }.getOrNull()
      if (code !in 200..299) {
        return@withContext Result.failure(IllegalStateException(obj?.optString("error")?.ifBlank { null } ?: "发送失败（HTTP $code）"))
      }
      invalidateOrbitCache()
      Result.success(
        SayResult(
          intent = obj?.optString("intent").orEmpty(),
          message = obj?.optString("message").orEmpty().ifBlank { "已处理" },
          reply = obj?.optString("reply").orEmpty(),
          model = obj?.optString("model").orEmpty(),
        ),
      )
    } catch (e: Exception) {
      Result.failure(e)
    }
  }

  data class CloudRule(
    val id: String,
    val ruleType: String,
    val matchField: String,
    val pattern: String,
    val label: String,
  )

  suspend fun setPrivacyShield(
    context: Context,
    pattern: String,
    label: String,
    shielded: Boolean,
  ): Result<Unit> = withContext(Dispatchers.IO) {
    val cleanPat = pattern.trim()
    if (cleanPat.isEmpty()) return@withContext Result.success(Unit)
    val prefs = PrefsStore(context)
    val cfg = prefs.loadPairing() ?: return@withContext Result.success(Unit)
    val activeUrl = resolveActiveUrl(cfg.urls)
      ?: return@withContext Result.failure(IllegalStateException("无法连接到同步主机"))
    try {
      if (shielded) {
        val body = JSONObject()
          .put("ruleType", "privacy_skip")
          .put("matchField", "any")
          .put("pattern", cleanPat)
          .put("label", label.trim())
        val (code, respText) = executePlanHttp(activeUrl, cfg.token, "POST", "/sync/v1/rules", body)
        if (code !in 200..299) {
          val err = runCatching { JSONObject(respText).optString("error") }.getOrNull()
          return@withContext Result.failure(IllegalStateException(err?.ifBlank { null } ?: "同步屏蔽规则失败（HTTP $code）"))
        }
      } else {
        val (code, respText) = executePlanHttp(activeUrl, cfg.token, "GET", "/sync/v1/rules", null)
        if (code in 200..299) {
          val arr = JSONObject(respText).optJSONArray("rules") ?: JSONArray()
          val cleanLabel = label.trim()
          for (i in 0 until arr.length()) {
            val r = arr.optJSONObject(i) ?: continue
            if (r.optString("ruleType") != "privacy_skip") continue
            val rPat = r.optString("pattern").trim()
            val id = r.optString("id")
            if (id.isNotEmpty() && (rPat.equals(cleanPat, ignoreCase = true) || (cleanLabel.isNotEmpty() && rPat.equals(cleanLabel, ignoreCase = true)))) {
              executePlanHttp(activeUrl, cfg.token, "DELETE", "/sync/v1/rules/$id", null)
            }
          }
        }
      }
      invalidateOrbitCache()
      pullMergedSummary(activeUrl, cfg.token, prefs, System.currentTimeMillis())
      Result.success(Unit)
    } catch (e: Exception) {
      Result.failure(e)
    }
  }

  suspend fun classifyAI(context: Context): Result<Pair<Int, Int>> = withContext(Dispatchers.IO) {
    val cfg = PrefsStore(context).loadPairing()
      ?: return@withContext Result.failure(IllegalStateException("请先登录云端同步账号"))
    val activeUrl = resolveActiveUrl(cfg.urls)
      ?: return@withContext Result.failure(IllegalStateException("无法连接云端服务器"))
    try {
      val conn = (URL("$activeUrl/sync/v1/classify/ai").openConnection() as HttpURLConnection).apply {
        requestMethod = "POST"
        doOutput = true
        connectTimeout = CONNECT_TIMEOUT_MS
        readTimeout = 60_000
        setRequestProperty("Authorization", "Bearer ${cfg.token}")
        setRequestProperty("Content-Type", "application/json; charset=utf-8")
      }
      try {
        OutputStreamWriter(conn.outputStream, Charsets.UTF_8).use { it.write("{}") }
        val code = conn.responseCode
        val stream = if (code in 200..299) conn.inputStream else conn.errorStream
        val respText = stream?.bufferedReader()?.use { it.readText() }.orEmpty()
        val obj = runCatching { JSONObject(respText) }.getOrNull()
        if (code !in 200..299) {
          return@withContext Result.failure(IllegalStateException(obj?.optString("error")?.ifBlank { null } ?: "归类失败（HTTP $code）"))
        }
        val count = obj?.optJSONArray("classified")?.length() ?: 0
        val spans = obj?.optInt("totalUpdatedSpans", 0) ?: 0
        Result.success(count to spans)
      } finally {
        conn.disconnect()
      }
    } catch (e: Exception) {
      Result.failure(e)
    }
  }
}
