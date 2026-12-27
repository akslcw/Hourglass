package dev.akslcw.hourglass.data

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.provider.Settings
import androidx.core.content.FileProvider
import dev.akslcw.hourglass.BuildConfig
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.File
import java.io.FileOutputStream
import java.net.HttpURLConnection
import java.net.URL
import java.security.MessageDigest

data class AppUpdateInfo(
  val versionCode: Int,
  val versionName: String,
  val notes: String,
  val sha256: String,
  val size: Long,
  val downloadUrl: String,
  val baseUrl: String,
)

object AppUpdater {
  private const val CONNECT_TIMEOUT_MS = 6000
  private const val READ_TIMEOUT_MS = 90000

  suspend fun checkUpdate(context: Context): Result<AppUpdateInfo?> = withContext(Dispatchers.IO) {
    val prefs = PrefsStore(context)
    val cfg = prefs.loadPairing() ?: return@withContext Result.success(null)
    val activeUrl = SyncClient.pingHost(cfg.urls).getOrNull()?.first
      ?: return@withContext Result.failure(IllegalStateException("无法连接同步服务器"))

    try {
      val conn = (URL("$activeUrl/sync/v1/android/latest").openConnection() as HttpURLConnection).apply {
        requestMethod = "GET"
        connectTimeout = CONNECT_TIMEOUT_MS
        readTimeout = READ_TIMEOUT_MS
        setRequestProperty("Authorization", "Bearer ${cfg.token}")
      }
      try {
        if (conn.responseCode !in 200..299) {
          return@withContext Result.success(null)
        }
        val body = conn.inputStream.bufferedReader().use { it.readText() }
        val obj = JSONObject(body)
        if (!obj.optBoolean("available", false)) {
          return@withContext Result.success(null)
        }
        val remoteCode = obj.optInt("versionCode", 0)
        if (remoteCode <= BuildConfig.VERSION_CODE) {
          return@withContext Result.success(null)
        }
        Result.success(
          AppUpdateInfo(
            versionCode = remoteCode,
            versionName = obj.optString("versionName", remoteCode.toString()),
            notes = obj.optString("notes", ""),
            sha256 = obj.optString("sha256", ""),
            size = obj.optLong("size", 0L),
            downloadUrl = obj.optString("downloadUrl", "/sync/v1/android/apk"),
            baseUrl = activeUrl,
          ),
        )
      } finally {
        conn.disconnect()
      }
    } catch (e: Exception) {
      Result.failure(e)
    }
  }

  suspend fun downloadApk(
    context: Context,
    info: AppUpdateInfo,
    onProgress: (Float) -> Unit,
  ): Result<File> = withContext(Dispatchers.IO) {
    val cfg = PrefsStore(context).loadPairing()
      ?: return@withContext Result.failure(IllegalStateException("未登录同步账号"))

    val urlStr = if (info.downloadUrl.startsWith("http")) info.downloadUrl else "${info.baseUrl}${info.downloadUrl}"
    val dir = File(context.cacheDir, "updates").apply { mkdirs() }
    dir.listFiles()?.forEach { f ->
      if (f.isFile && (f.name.endsWith(".apk") || f.name.endsWith(".part"))) {
        f.delete()
      }
    }
    val outFile = File(dir, "hourglass-v${info.versionCode}-${System.currentTimeMillis()}.apk")
    val tmpFile = File(dir, "hourglass-v${info.versionCode}.apk.part")

    try {
      val conn = (URL(urlStr).openConnection() as HttpURLConnection).apply {
        requestMethod = "GET"
        connectTimeout = CONNECT_TIMEOUT_MS
        readTimeout = READ_TIMEOUT_MS
        setRequestProperty("Authorization", "Bearer ${cfg.token}")
      }
      try {
        val code = conn.responseCode
        if (code !in 200..299) {
          return@withContext Result.failure(IllegalStateException("下载失败（HTTP $code）"))
        }
        val totalBytes = conn.contentLengthLong.takeIf { it > 0 } ?: info.size
        val digest = MessageDigest.getInstance("SHA-256")
        var downloaded = 0L
        conn.inputStream.use { input ->
          FileOutputStream(tmpFile).use { output ->
            val buf = ByteArray(16 * 1024)
            while (true) {
              val n = input.read(buf)
              if (n <= 0) break
              output.write(buf, 0, n)
              digest.update(buf, 0, n)
              downloaded += n
              if (totalBytes > 0) {
                onProgress((downloaded.toFloat() / totalBytes.toFloat()).coerceIn(0f, 1f))
              }
            }
          }
        }
        if (info.sha256.isNotBlank()) {
          val got = digest.digest().joinToString("") { "%02x".format(it) }
          if (!got.equals(info.sha256.trim(), ignoreCase = true)) {
            tmpFile.delete()
            return@withContext Result.failure(IllegalStateException("安装包校验失败，请重试"))
          }
        }
        if (outFile.exists()) outFile.delete()
        if (!tmpFile.renameTo(outFile)) {
          tmpFile.copyTo(outFile, overwrite = true)
          tmpFile.delete()
        }
        onProgress(1f)
        Result.success(outFile)
      } finally {
        conn.disconnect()
      }
    } catch (e: Exception) {
      tmpFile.delete()
      Result.failure(e)
    }
  }

  fun launchInstaller(context: Context, apkFile: File): Result<Unit> = runCatching {
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O && !context.packageManager.canRequestPackageInstalls()) {
      val permIntent = Intent(
        Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
        Uri.parse("package:${context.packageName}"),
      ).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
      context.startActivity(permIntent)
      throw IllegalStateException("请先允许「沙漏」安装应用，授权后再点一次更新即可")
    }
    val uri = FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", apkFile)
    val intent = Intent(Intent.ACTION_VIEW).apply {
      setDataAndType(uri, "application/vnd.android.package-archive")
      addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
      addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
      addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP)
    }
    context.startActivity(intent)
  }
}
