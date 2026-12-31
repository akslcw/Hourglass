package dev.akslcw.hourglass.data

import android.content.Context
import org.json.JSONArray
import org.json.JSONObject

data class PairingConfig(
  val urls: List<String>,
  val token: String,
  val deviceId: String,
  val deviceName: String,
  val platform: String,
  val hostName: String,
)

data class LocalLifeEntry(
  val id: String,
  val startedAt: Long,
  val endedAt: Long,
  val category: String,
  val title: String,
  val note: String,
  val tzOffsetMin: Int,
  val synced: Boolean,
)

data class MergedDeviceTotal(
  val deviceId: String,
  val deviceName: String,
  val platform: String,
  val durationMs: Long,
)

data class MergedCategoryTotal(
  val category: String,
  val durationMs: Long,
)

data class MergedSession(
  val id: String,
  val startedAt: Long,
  val endedAt: Long,
  val durationMs: Long,
  val deviceName: String,
  val devicePlatform: String,
  val title: String,
  val project: String,
  val site: String,
  val taskCode: String,
)

data class MergedAppModule(
  val key: String,
  val label: String,
  val category: String,
  val primaryApp: String,
  val totalMs: Long,
  val sessionCount: Int,
  val devices: List<MergedDeviceTotal>,
  val sessions: List<MergedSession>,
)

data class PlanChecklistItem(
  val id: String,
  val text: String,
  val done: Boolean,
)

data class MergedPlanTask(
  val id: String,
  val code: String,
  val groupName: String,
  val deadline: String,
  val title: String,
  val targetDailyMin: Int,
  val status: String,
  val checklist: List<PlanChecklistItem>,
)

data class MergedPlan(
  val title: String,
  val guardrail: String,
  val tasks: List<MergedPlanTask>,
)

data class OfflineGap(
  val id: String,
  val startedAt: Long,
  val endedAt: Long,
  val durationMs: Long,
  val suggestedCategory: String,
  val suggestedLabel: String,
  val suggestedReason: String,
)

data class MergedSummary(
  val date: String,
  val dayStartAt: Long,
  val dayEndAt: Long,
  val activeMs: Long,
  val fetchedAt: Long,
  val deviceTotals: List<MergedDeviceTotal>,
  val categoryTotals: List<MergedCategoryTotal>,
  val appModules: List<MergedAppModule>,
  val plan: MergedPlan? = null,
  val offlineGaps: List<OfflineGap> = emptyList(),
)

class PrefsStore(context: Context) {
  private val prefs = context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

  fun loadPairing(): PairingConfig? {
    val token = prefs.getString(KEY_TOKEN, "")?.trim().orEmpty()
    val deviceId = prefs.getString(KEY_DEVICE_ID, "")?.trim().orEmpty()
    val urlsRaw = prefs.getString(KEY_URLS, "[]") ?: "[]"
    if (token.isEmpty() || deviceId.isEmpty()) return null
    val urls = mutableListOf<String>()
    runCatching {
      val arr = JSONArray(urlsRaw)
      for (i in 0 until arr.length()) {
        val u = arr.optString(i).trim().trimEnd('/')
        if (u.startsWith("http://") || u.startsWith("https://")) urls.add(u)
      }
    }
    if (urls.isEmpty()) return null
    return PairingConfig(
      urls = urls,
      token = token,
      deviceId = deviceId,
      deviceName = prefs.getString(KEY_DEVICE_NAME, "Android") ?: "Android",
      platform = prefs.getString(KEY_PLATFORM, "android") ?: "android",
      hostName = prefs.getString(KEY_HOST_NAME, "电脑") ?: "电脑",
    )
  }

  fun savePairing(cfg: PairingConfig) {
    val arr = JSONArray()
    cfg.urls.forEach { arr.put(it.trimEnd('/')) }
    prefs.edit()
      .putString(KEY_URLS, arr.toString())
      .putString(KEY_TOKEN, cfg.token)
      .putString(KEY_DEVICE_ID, cfg.deviceId)
      .putString(KEY_DEVICE_NAME, cfg.deviceName)
      .putString(KEY_PLATFORM, cfg.platform)
      .putString(KEY_HOST_NAME, cfg.hostName)
      .apply()
  }

  fun getOrCreateStableDeviceId(): String {
    val existing = prefs.getString("stable_device_id", null)?.trim()
    if (!existing.isNullOrEmpty()) return existing
    val paired = prefs.getString(KEY_DEVICE_ID, null)?.trim()
    val chosen = if (!paired.isNullOrEmpty()) paired else java.util.UUID.randomUUID().toString()
    prefs.edit().putString("stable_device_id", chosen).apply()
    return chosen
  }

  fun clearPairing() {
    prefs.edit()
      .remove(KEY_URLS)
      .remove(KEY_TOKEN)
      .remove(KEY_DEVICE_ID)
      .remove(KEY_DEVICE_NAME)
      .remove(KEY_PLATFORM)
      .remove(KEY_HOST_NAME)
      .remove(KEY_LAST_SYNCED_AT)
      .remove(KEY_LAST_SYNC_STATUS)
      .remove(KEY_LAST_SYNC_COUNT)
      .apply()
  }

  fun lastSyncedAt(): Long = prefs.getLong(KEY_LAST_SYNCED_AT, 0L)

  fun setLastSyncResult(syncedAtMs: Long, status: String, count: Int) {
    val editor = prefs.edit()
      .putString(KEY_LAST_SYNC_STATUS, status)
      .putInt(KEY_LAST_SYNC_COUNT, count)
    if (syncedAtMs > 0L) {
      editor.putLong(KEY_LAST_SYNCED_AT, syncedAtMs)
    }
    editor.apply()
  }

  fun lastSyncStatus(): String = prefs.getString(KEY_LAST_SYNC_STATUS, "") ?: ""
  fun lastSyncCount(): Int = prefs.getInt(KEY_LAST_SYNC_COUNT, 0)

  fun excludedPackages(): Set<String> {
    val saved = prefs.getStringSet(KEY_EXCLUDED_PKGS, null)
    return saved?.toSet() ?: DEFAULT_EXCLUDED
  }

  fun toggleExcludedPackage(pkg: String) {
    val cur = excludedPackages().toMutableSet()
    if (!cur.add(pkg)) cur.remove(pkg)
    prefs.edit().putStringSet(KEY_EXCLUDED_PKGS, cur).apply()
  }

  fun setExcludedPackage(pkg: String, excluded: Boolean) {
    val clean = pkg.trim()
    if (clean.isEmpty()) return
    val cur = excludedPackages().toMutableSet()
    if (excluded) cur.add(clean) else cur.remove(clean)
    prefs.edit().putStringSet(KEY_EXCLUDED_PKGS, cur).apply()
  }

  fun mergeCloudExcludedPackages(pkgs: Set<String>) {
    if (pkgs.isEmpty()) return
    val cur = excludedPackages().toMutableSet()
    if (cur.addAll(pkgs)) {
      prefs.edit().putStringSet(KEY_EXCLUDED_PKGS, cur).apply()
    }
  }

  fun lifeEntries(): List<LocalLifeEntry> {
    val raw = prefs.getString(KEY_LIFE_ENTRIES, "[]") ?: "[]"
    val out = mutableListOf<LocalLifeEntry>()
    runCatching {
      val arr = JSONArray(raw)
      for (i in 0 until arr.length()) {
        val o = arr.optJSONObject(i) ?: continue
        out.add(
          LocalLifeEntry(
            id = o.optString("id"),
            startedAt = o.optLong("startedAt"),
            endedAt = o.optLong("endedAt"),
            category = o.optString("category", "other"),
            title = o.optString("title"),
            note = o.optString("note"),
            tzOffsetMin = o.optInt("tzOffsetMin", 0),
            synced = o.optBoolean("synced", false),
          ),
        )
      }
    }
    return out.sortedByDescending { it.startedAt }
  }

  fun addLifeEntry(entry: LocalLifeEntry) {
    val cutoff = System.currentTimeMillis() - 14L * 24 * 60 * 60 * 1000L
    val list = lifeEntries().filter { it.endedAt >= cutoff }.toMutableList()
    list.add(0, entry)
    saveLifeEntries(list)
  }

  fun markLifeEntriesSynced(ids: Set<String>) {
    if (ids.isEmpty()) return
    val updated = lifeEntries().map { if (it.id in ids) it.copy(synced = true) else it }
    saveLifeEntries(updated)
  }

  fun removeLifeEntry(id: String) {
    saveLifeEntries(lifeEntries().filterNot { it.id == id })
  }

  fun saveMergedSummary(rawJson: String, fetchedAtMs: Long) {
    prefs.edit()
      .putString(KEY_MERGED_SUMMARY_JSON, rawJson)
      .putLong(KEY_MERGED_SUMMARY_AT, fetchedAtMs)
      .apply()
  }

  fun loadMergedSummary(): MergedSummary? {
    val raw = prefs.getString(KEY_MERGED_SUMMARY_JSON, null) ?: return null
    val fetchedAt = prefs.getLong(KEY_MERGED_SUMMARY_AT, 0L)
    return runCatching { parseMergedSummary(raw, fetchedAt) }.getOrNull()
  }

  private fun parseMergedSummary(raw: String, fetchedAt: Long): MergedSummary? {
    val root = JSONObject(raw)
    val tl = root.optJSONObject("timeline") ?: return null
    val date = tl.optString("date")
    if (date.isEmpty()) return null
    val dayStartAt = tl.optLong("dayStartAt", 0L)
    val dayEndAt = tl.optLong("dayEndAt", 0L)
    val activeMs = tl.optLong("activeMs", 0L)

    val devTotals = mutableListOf<MergedDeviceTotal>()
    val devArr = tl.optJSONArray("deviceTotals")
    if (devArr != null) {
      for (i in 0 until devArr.length()) {
        val o = devArr.optJSONObject(i) ?: continue
        devTotals.add(
          MergedDeviceTotal(
            deviceId = o.optString("deviceId"),
            deviceName = o.optString("deviceName"),
            platform = o.optString("platform"),
            durationMs = o.optLong("durationMs"),
          ),
        )
      }
    }

    val catTotals = mutableListOf<MergedCategoryTotal>()
    val catArr = tl.optJSONArray("totals")
    if (catArr != null) {
      for (i in 0 until catArr.length()) {
        val o = catArr.optJSONObject(i) ?: continue
        catTotals.add(
          MergedCategoryTotal(
            category = o.optString("category", "other"),
            durationMs = o.optLong("durationMs"),
          ),
        )
      }
    }

    val modules = mutableListOf<MergedAppModule>()
    val appArr = tl.optJSONArray("appSummaries")
    if (appArr != null) {
      for (i in 0 until appArr.length()) {
        val o = appArr.optJSONObject(i) ?: continue
        val mDevs = mutableListOf<MergedDeviceTotal>()
        val mdArr = o.optJSONArray("devices")
        if (mdArr != null) {
          for (j in 0 until mdArr.length()) {
            val d = mdArr.optJSONObject(j) ?: continue
            mDevs.add(
              MergedDeviceTotal(
                deviceId = d.optString("deviceId"),
                deviceName = d.optString("deviceName"),
                platform = d.optString("platform"),
                durationMs = d.optLong("durationMs"),
              ),
            )
          }
        }
        val mSess = mutableListOf<MergedSession>()
        val msArr = o.optJSONArray("segments")
        if (msArr != null) {
          for (j in 0 until msArr.length()) {
            val s = msArr.optJSONObject(j) ?: continue
            mSess.add(
              MergedSession(
                id = s.optString("id"),
                startedAt = s.optLong("startedAt"),
                endedAt = s.optLong("endedAt"),
                durationMs = s.optLong("durationMs"),
                deviceName = s.optString("deviceName"),
                devicePlatform = s.optString("devicePlatform"),
                title = s.optString("title"),
                project = s.optString("project"),
                site = s.optString("site"),
                taskCode = s.optString("taskCode"),
              ),
            )
          }
        }
        modules.add(
          MergedAppModule(
            key = o.optString("key"),
            label = o.optString("label"),
            category = o.optString("category", "other"),
            primaryApp = o.optString("primaryApp"),
            totalMs = o.optLong("totalMs"),
            sessionCount = o.optInt("sessionCount", mSess.size),
            devices = mDevs,
            sessions = mSess,
          ),
        )
      }
    }

    val planObj = root.optJSONObject("plan")
    val mergedPlan = if (planObj != null) {
      val meta = planObj.optJSONObject("plan")
      val pTasks = mutableListOf<MergedPlanTask>()
      val tArr = planObj.optJSONArray("tasks")
      if (tArr != null) {
        for (i in 0 until tArr.length()) {
          val t = tArr.optJSONObject(i) ?: continue
          val chk = mutableListOf<PlanChecklistItem>()
          val cArr = t.optJSONArray("checklist")
          if (cArr != null) {
            for (j in 0 until cArr.length()) {
              val c = cArr.optJSONObject(j) ?: continue
              chk.add(
                PlanChecklistItem(
                  id = c.optString("id"),
                  text = c.optString("text"),
                  done = c.optBoolean("done", false),
                ),
              )
            }
          }
          pTasks.add(
            MergedPlanTask(
              id = t.optString("id"),
              code = t.optString("code"),
              groupName = t.optString("groupName").trim().ifEmpty { "阶段任务" },
              deadline = t.optString("deadline").trim(),
              title = t.optString("title"),
              targetDailyMin = t.optInt("targetDailyMin", 60),
              status = t.optString("status", "active"),
              checklist = chk,
            ),
          )
        }
      }
      MergedPlan(
        title = meta?.optString("title")?.ifEmpty { "阶段计划" } ?: "阶段计划",
        guardrail = meta?.optString("guardrail").orEmpty(),
        tasks = pTasks,
      )
    } else {
      null
    }

    val gaps = mutableListOf<OfflineGap>()
    val segArr = tl.optJSONArray("segments")
    if (segArr != null) {
      for (i in segArr.length() - 1 downTo 0) {
        val s = segArr.optJSONObject(i) ?: continue
        if (s.optString("kind") != "offline") continue
        val dur = s.optLong("durationMs", 0L)
        if (dur < 15 * 60_000L) continue
        val sug = s.optJSONObject("suggestion")
        gaps.add(
          OfflineGap(
            id = s.optString("id"),
            startedAt = s.optLong("startedAt"),
            endedAt = s.optLong("endedAt"),
            durationMs = dur,
            suggestedCategory = sug?.optString("category")?.ifEmpty { "study" } ?: "study",
            suggestedLabel = sug?.optString("label").orEmpty(),
            suggestedReason = sug?.optString("reason").orEmpty(),
          ),
        )
      }
    }

    return MergedSummary(
      date = date,
      dayStartAt = dayStartAt,
      dayEndAt = dayEndAt,
      activeMs = activeMs,
      fetchedAt = fetchedAt,
      deviceTotals = devTotals,
      categoryTotals = catTotals,
      appModules = modules,
      plan = mergedPlan,
      offlineGaps = gaps,
    )
  }

  private fun saveLifeEntries(list: List<LocalLifeEntry>) {
    val arr = JSONArray()
    for (e in list) {
      arr.put(
        JSONObject()
          .put("id", e.id)
          .put("startedAt", e.startedAt)
          .put("endedAt", e.endedAt)
          .put("category", e.category)
          .put("title", e.title)
          .put("note", e.note)
          .put("tzOffsetMin", e.tzOffsetMin)
          .put("synced", e.synced),
      )
    }
    prefs.edit().putString(KEY_LIFE_ENTRIES, arr.toString()).apply()
  }

  companion object {
    private const val PREFS_NAME = "hourglass_companion"
    private const val KEY_URLS = "urls"
    private const val KEY_TOKEN = "token"
    private const val KEY_DEVICE_ID = "device_id"
    private const val KEY_DEVICE_NAME = "device_name"
    private const val KEY_PLATFORM = "platform"
    private const val KEY_HOST_NAME = "host_name"
    private const val KEY_LAST_SYNCED_AT = "last_synced_at"
    private const val KEY_LAST_SYNC_STATUS = "last_sync_status"
    private const val KEY_LAST_SYNC_COUNT = "last_sync_count"
    private const val KEY_EXCLUDED_PKGS = "excluded_pkgs"
    private const val KEY_LIFE_ENTRIES = "life_entries"
    private const val KEY_MERGED_SUMMARY_JSON = "merged_summary_json"
    private const val KEY_MERGED_SUMMARY_AT = "merged_summary_at"

    val DEFAULT_EXCLUDED: Set<String> = setOf(
      "com.x8bit.bitwarden",
      "com.onepassword.android",
      "keepass2android.keepass2android",
      "com.eg.android.AlipayGphone",
    )

    fun parsePairingPayload(raw: String): Result<PairingConfig> = runCatching {
      val obj = JSONObject(raw.trim())
      val token = obj.optString("token").trim()
      val deviceId = obj.optString("deviceId").trim()
      require(token.startsWith("hg_") && token.length > 10) { "配对码缺少有效密钥" }
      require(deviceId.isNotEmpty()) { "配对码缺少设备 ID" }

      val urls = mutableListOf<String>()
      val primary = obj.optString("url").trim().trimEnd('/')
      if (primary.startsWith("http://") || primary.startsWith("https://")) {
        urls.add(primary)
      }
      val arr = obj.optJSONArray("urls")
      if (arr != null) {
        for (i in 0 until arr.length()) {
          val u = arr.optString(i).trim().trimEnd('/')
          if ((u.startsWith("http://") || u.startsWith("https://")) && u !in urls) {
            urls.add(u)
          }
        }
      }
      require(urls.isNotEmpty()) { "配对码未包含有效的局域网地址" }

      PairingConfig(
        urls = urls,
        token = token,
        deviceId = deviceId,
        deviceName = obj.optString("deviceName").ifBlank { "Android" },
        platform = obj.optString("platform").ifBlank { "android" },
        hostName = obj.optString("hostName").ifBlank { "电脑" },
      )
    }
  }
}
