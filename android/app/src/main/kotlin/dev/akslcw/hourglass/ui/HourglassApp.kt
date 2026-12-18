package dev.akslcw.hourglass.ui

import android.content.Intent
import android.provider.Settings
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import com.journeyapps.barcodescanner.ScanContract
import com.journeyapps.barcodescanner.ScanOptions
import dev.akslcw.hourglass.data.AppUsageSummary
import dev.akslcw.hourglass.data.PairingConfig
import dev.akslcw.hourglass.data.PrefsStore
import dev.akslcw.hourglass.data.SyncClient
import dev.akslcw.hourglass.data.SyncOutcome
import dev.akslcw.hourglass.data.UsageCollector
import dev.akslcw.hourglass.work.SyncWorker
import kotlinx.coroutines.launch
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

private val BgCanvas = Color(0xFFF6F7FB)
private val CardSurface = Color(0xFFFFFFFF)
private val InkPrimary = Color(0xFF141824)
private val InkMuted = Color(0xFF6B7280)
private val AccentBlue = Color(0xFF3B63F6)
private val SuccessGreen = Color(0xFF16A34A)
private val WarnAmber = Color(0xFFD97706)

@Composable
fun HourglassApp() {
  val context = LocalContext.current
  val lifecycleOwner = LocalLifecycleOwner.current
  val scope = rememberCoroutineScope()
  val prefs = remember { PrefsStore(context) }

  var hasUsageAccess by remember { mutableStateOf(UsageCollector.hasUsageAccess(context)) }
  var pairing by remember { mutableStateOf<PairingConfig?>(prefs.loadPairing()) }
  var lastSyncedAt by remember { mutableLongStateOf(prefs.lastSyncedAt()) }
  var lastStatus by remember { mutableStateOf(prefs.lastSyncStatus()) }
  var todayTotalMs by remember { mutableLongStateOf(0L) }
  var todayApps by remember { mutableStateOf<List<AppUsageSummary>>(emptyList()) }
  var syncing by remember { mutableStateOf(false) }
  var feedback by remember { mutableStateOf<String?>(null) }
  var showManualDialog by remember { mutableStateOf(false) }
  var showAllApps by remember { mutableStateOf(false) }

  fun refreshLocal() {
    hasUsageAccess = UsageCollector.hasUsageAccess(context)
    pairing = prefs.loadPairing()
    lastSyncedAt = prefs.lastSyncedAt()
    lastStatus = prefs.lastSyncStatus()
    if (hasUsageAccess) {
      val (total, apps) = UsageCollector.todaySummary(context, prefs.excludedPackages())
      todayTotalMs = total
      todayApps = apps
    } else {
      todayTotalMs = 0L
      todayApps = emptyList()
    }
  }

  fun triggerSync() {
    if (syncing) return
    syncing = true
    feedback = null
    scope.launch {
      when (val outcome = SyncClient.syncNow(context)) {
        is SyncOutcome.Success -> {
          feedback = if (outcome.accepted > 0) "同步完成，已上传 ${outcome.accepted} 条记录" else "已是最新，无需补传"
        }
        is SyncOutcome.Offline -> feedback = outcome.reason
        is SyncOutcome.NeedsSetup -> feedback = outcome.reason
      }
      refreshLocal()
      syncing = false
    }
  }

  fun applyPairingRaw(raw: String) {
    PrefsStore.parsePairingPayload(raw)
      .onSuccess { cfg ->
        prefs.savePairing(cfg)
        SyncWorker.schedule(context)
        pairing = cfg
        feedback = "已配对电脑「${cfg.hostName}」"
        if (hasUsageAccess) triggerSync()
      }
      .onFailure { err ->
        feedback = err.message ?: "配对码格式无效"
      }
  }

  val qrLauncher = rememberLauncherForActivityResult(ScanContract()) { result ->
    val contents = result.contents ?: return@rememberLauncherForActivityResult
    applyPairingRaw(contents)
  }

  DisposableEffect(lifecycleOwner) {
    val obs = LifecycleEventObserver { _, event ->
      if (event == Lifecycle.Event.ON_RESUME) {
        refreshLocal()
      }
    }
    lifecycleOwner.lifecycle.addObserver(obs)
    onDispose { lifecycleOwner.lifecycle.removeObserver(obs) }
  }

  LaunchedEffect(pairing, hasUsageAccess) {
    if (pairing != null && hasUsageAccess) {
      SyncWorker.schedule(context)
    }
  }

  Scaffold(
    containerColor = BgCanvas,
  ) { innerPadding ->
    Column(
      modifier = Modifier
        .fillMaxSize()
        .padding(innerPadding)
        .verticalScroll(rememberScrollState())
        .padding(horizontal = 20.dp, vertical = 20.dp),
      verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
      // Calm Header
      Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
      ) {
        Column {
          Text(
            text = "沙漏",
            fontSize = 26.sp,
            fontWeight = FontWeight.ExtraBold,
            color = InkPrimary,
          )
          Text(
            text = "局域网轻伴侣",
            fontSize = 13.sp,
            color = InkMuted,
          )
        }

        val badgeColor = if (pairing != null && hasUsageAccess) SuccessGreen else WarnAmber
        val badgeText = when {
          pairing == null -> "未配对"
          !hasUsageAccess -> "待授权"
          else -> "已连 ${pairing!!.hostName}"
        }
        Surface(
          shape = RoundedCornerShape(999.dp),
          color = badgeColor.copy(alpha = 0.12f),
        ) {
          Row(
            modifier = Modifier.padding(horizontal = 12.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
          ) {
            Box(
              modifier = Modifier
                .size(7.dp)
                .clip(CircleShape)
                .background(badgeColor),
            )
            Text(
              text = badgeText,
              fontSize = 12.5.sp,
              fontWeight = FontWeight.SemiBold,
              color = badgeColor,
            )
          }
        }
      }

      // Hero Today Screen Time Card
      Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(22.dp),
        color = CardSurface,
        tonalElevation = 0.dp,
      ) {
        Column(
          modifier = Modifier.padding(22.dp),
          verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
          Text("本机今日屏幕时间", fontSize = 13.sp, color = InkMuted, fontWeight = FontWeight.Medium)
          Text(
            text = if (hasUsageAccess) formatDuration(todayTotalMs) else "等待授权",
            fontSize = 36.sp,
            fontWeight = FontWeight.ExtraBold,
            color = InkPrimary,
          )
          val subline = when {
            !hasUsageAccess -> "授权系统「使用情况访问」后自动统计，无需后台常驻耗电。"
            pairing == null -> "配对电脑后，回家连上 Wi-Fi 自动补传电脑关机期间的记录。"
            lastSyncedAt > 0L -> "上次同步：${formatClock(lastSyncedAt)} · ${lastStatus.ifEmpty { "正常" }}"
            else -> "已就绪，点击下方按钮立即同步到「${pairing!!.hostName}」。"
          }
          Text(subline, fontSize = 13.sp, color = InkMuted, lineHeight = 19.sp)

          if (feedback != null) {
            Text(
              text = feedback!!,
              fontSize = 13.sp,
              color = AccentBlue,
              fontWeight = FontWeight.Medium,
            )
          }

          if (pairing != null && hasUsageAccess) {
            Spacer(Modifier.height(4.dp))
            Row(
              modifier = Modifier.fillMaxWidth(),
              horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
              Button(
                onClick = { triggerSync() },
                enabled = !syncing,
                modifier = Modifier.weight(1f),
                shape = RoundedCornerShape(14.dp),
                colors = ButtonDefaults.buttonColors(containerColor = AccentBlue),
              ) {
                Text(if (syncing) "同步中…" else "立即同步到电脑")
              }
            }
          }
        }
      }

      // Step 1: Usage Access Permission Card (shown until granted)
      if (!hasUsageAccess) {
        Surface(
          modifier = Modifier.fillMaxWidth(),
          shape = RoundedCornerShape(20.dp),
          color = CardSurface,
        ) {
          Column(
            modifier = Modifier.padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
          ) {
            Text("第一步 · 开启使用情况访问权限", fontSize = 15.5.sp, fontWeight = FontWeight.Bold, color = InkPrimary)
            Text(
              "沙漏通过 Android 系统原生接口读取应用使用记录，不保活、不截屏、不读取聊天内容。",
              fontSize = 13.sp,
              color = InkMuted,
              lineHeight = 19.sp,
            )
            Button(
              onClick = {
                context.startActivity(Intent(Settings.ACTION_USAGE_ACCESS_SETTINGS).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
              },
              shape = RoundedCornerShape(14.dp),
              colors = ButtonDefaults.buttonColors(containerColor = AccentBlue),
            ) {
              Text("去系统设置开启")
            }
          }
        }
      }

      // Step 2: Pairing Card (shown when not paired)
      if (pairing == null) {
        Surface(
          modifier = Modifier.fillMaxWidth(),
          shape = RoundedCornerShape(20.dp),
          color = CardSurface,
        ) {
          Column(
            modifier = Modifier.padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
          ) {
            Text("配对电脑端沙漏", fontSize = 15.5.sp, fontWeight = FontWeight.Bold, color = InkPrimary)
            Text(
              "在电脑打开沙漏 →「设置」→「多设备同步（局域网）」→ 点击「添加 Android 手机 / 平板」生成二维码。",
              fontSize = 13.sp,
              color = InkMuted,
              lineHeight = 19.sp,
            )
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
              Button(
                onClick = {
                  val opts = ScanOptions().apply {
                    setDesiredBarcodeFormats(ScanOptions.QR_CODE)
                    setPrompt("扫描电脑端沙漏的配对二维码")
                    setBeepEnabled(false)
                    setOrientationLocked(true)
                  }
                  qrLauncher.launch(opts)
                },
                shape = RoundedCornerShape(14.dp),
                colors = ButtonDefaults.buttonColors(containerColor = AccentBlue),
              ) {
                Text("扫码配对")
              }
              FilledTonalButton(
                onClick = { showManualDialog = true },
                shape = RoundedCornerShape(14.dp),
              ) {
                Text("粘贴配对码")
              }
            }
          }
        }
      }

      // Today's App List + One-Tap Privacy Exclude
      if (hasUsageAccess && todayApps.isNotEmpty()) {
        Surface(
          modifier = Modifier.fillMaxWidth(),
          shape = RoundedCornerShape(20.dp),
          color = CardSurface,
        ) {
          Column(
            modifier = Modifier.padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
          ) {
            Row(
              modifier = Modifier.fillMaxWidth(),
              horizontalArrangement = Arrangement.SpaceBetween,
              verticalAlignment = Alignment.CenterVertically,
            ) {
              Column {
                Text("今日应用与隐私过滤", fontSize = 15.5.sp, fontWeight = FontWeight.Bold, color = InkPrimary)
                Text("关闭开关即可禁止该应用上传到电脑", fontSize = 12.sp, color = InkMuted)
              }
            }

            val visible = if (showAllApps) todayApps else todayApps.take(6)
            visible.forEachIndexed { idx, app ->
              if (idx > 0) HorizontalDivider(color = BgCanvas)
              Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
              ) {
                Column(modifier = Modifier.weight(1f).padding(end = 12.dp)) {
                  Text(
                    text = app.label,
                    fontSize = 14.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = if (app.excluded) InkMuted else InkPrimary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                  )
                  Text(
                    text = "${categoryLabel(app.category)} · ${formatDuration(app.durationMs)}" +
                      if (app.excluded) " · 已屏蔽上传" else "",
                    fontSize = 12.sp,
                    color = InkMuted,
                  )
                }
                Switch(
                  checked = !app.excluded,
                  onCheckedChange = {
                    prefs.toggleExcludedPackage(app.packageName)
                    refreshLocal()
                  },
                )
              }
            }

            if (todayApps.size > 6) {
              TextButton(
                onClick = { showAllApps = !showAllApps },
                modifier = Modifier.align(Alignment.CenterHorizontally),
              ) {
                Text(if (showAllApps) "收起" else "查看全部 ${todayApps.size} 个应用")
              }
            }
          }
        }
      }

      // Paired Device Info Footer
      if (pairing != null) {
        Surface(
          modifier = Modifier.fillMaxWidth(),
          shape = RoundedCornerShape(20.dp),
          color = CardSurface,
        ) {
          Column(
            modifier = Modifier.padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
          ) {
            Text("同步设置", fontSize = 15.sp, fontWeight = FontWeight.Bold, color = InkPrimary)
            Text("当前设备：${pairing!!.deviceName}", fontSize = 13.sp, color = InkMuted)
            Text("目标主机：${pairing!!.hostName}（${pairing!!.urls.firstOrNull().orEmpty()}）", fontSize = 13.sp, color = InkMuted)
            Text("后台策略：连上 Wi-Fi 时每 15 分钟自动静默补传，电脑关机时本地保留游标不丢数据。", fontSize = 12.5.sp, color = InkMuted, lineHeight = 18.sp)
            Spacer(Modifier.height(4.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
              OutlinedButton(
                onClick = { showManualDialog = true },
                shape = RoundedCornerShape(12.dp),
              ) {
                Text("更新配对码")
              }
              TextButton(
                onClick = {
                  SyncWorker.cancel(context)
                  prefs.clearPairing()
                  feedback = "已解除配对"
                  refreshLocal()
                },
              ) {
                Text("解除配对", color = Color(0xFFDC2626))
              }
            }
          }
        }
      }
    }
  }

  if (showManualDialog) {
    var draft by remember { mutableStateOf("") }
    AlertDialog(
      onDismissRequest = { showManualDialog = false },
      title = { Text("粘贴配对码") },
      text = {
        OutlinedTextField(
          value = draft,
          onValueChange = { draft = it },
          label = { Text("电脑端复制的 JSON 配对码") },
          minLines = 3,
          maxLines = 6,
        )
      },
      confirmButton = {
        Button(
          onClick = {
            showManualDialog = false
            applyPairingRaw(draft)
          },
          enabled = draft.trim().startsWith("{"),
        ) {
          Text("确认配对")
        }
      },
      dismissButton = {
        TextButton(onClick = { showManualDialog = false }) {
          Text("取消")
        }
      },
    )
  }
}

private fun formatDuration(ms: Long): String {
  val totalMin = (ms / 60_000L).coerceAtLeast(0L)
  if (totalMin <= 0L) return "不到 1 分钟"
  val h = totalMin / 60L
  val m = totalMin % 60L
  return when {
    h > 0L && m > 0L -> "${h}小时 ${m}分"
    h > 0L -> "${h}小时"
    else -> "${m}分钟"
  }
}

private fun formatClock(ts: Long): String {
  return SimpleDateFormat("HH:mm", Locale.getDefault()).format(Date(ts))
}

private fun categoryLabel(cat: String): String = when (cat) {
  "work" -> "工作"
  "study" -> "学习"
  "leisure" -> "娱乐"
  "social" -> "社交"
  "tools" -> "工具"
  else -> "其他"
}
