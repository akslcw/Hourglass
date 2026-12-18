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
