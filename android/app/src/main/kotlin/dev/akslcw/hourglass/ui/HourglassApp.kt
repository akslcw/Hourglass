package dev.akslcw.hourglass.ui

import android.content.Intent
import android.provider.Settings
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.graphics.drawable.toBitmap
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import com.journeyapps.barcodescanner.ScanContract
import com.journeyapps.barcodescanner.ScanOptions
import dev.akslcw.hourglass.data.AppUsageSummary
import dev.akslcw.hourglass.data.LocalLifeEntry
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
import java.util.TimeZone
import java.util.UUID

// Design tokens aligned with DESIGN.md (Airy Modern Personal App)
private val CanvasBg = Color(0xFFF5F6F8)
private val SurfaceWhite = Color(0xFFFFFFFF)
private val SurfaceSubtle = Color(0xFFF0F2F6)
private val BorderHairline = Color(0xFFE6EAF2)
private val InkPrimary = Color(0xFF12161F)
private val InkSecondary = Color(0xFF3B4252)
private val InkMuted = Color(0xFF626B7C)
private val AccentBlue = Color(0xFF3B63F6)
private val StatusGreen = Color(0xFF16A34A)
private val StatusAmber = Color(0xFFD97706)
private val StatusRed = Color(0xFFDC2626)

private data class LifePreset(val category: String, val label: String, val defaultMin: Int)

private val LIFE_PRESETS = listOf(
  LifePreset("exercise", "运动", 45),
  LifePreset("meal", "吃饭", 30),
  LifePreset("commute", "外出", 40),
  LifePreset("reading", "阅读", 30),
  LifePreset("rest", "休息", 20),
  LifePreset("sleep", "睡觉", 120),
)

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun HourglassApp() {
  val context = LocalContext.current
  val lifecycleOwner = LocalLifecycleOwner.current
  val scope = rememberCoroutineScope()
  val prefs = remember { PrefsStore(context) }

  var selectedTab by remember { mutableIntStateOf(0) } // 0 = 今天, 1 = 同步
  var hasUsageAccess by remember { mutableStateOf(UsageCollector.hasUsageAccess(context)) }
  var pairing by remember { mutableStateOf<PairingConfig?>(prefs.loadPairing()) }
  var lastSyncedAt by remember { mutableLongStateOf(prefs.lastSyncedAt()) }
  var lastStatus by remember { mutableStateOf(prefs.lastSyncStatus()) }
  var todayTotalMs by remember { mutableLongStateOf(0L) }
  var todayApps by remember { mutableStateOf<List<AppUsageSummary>>(emptyList()) }
  var todayLife by remember { mutableStateOf<List<LocalLifeEntry>>(emptyList()) }
  var excludedPkgs by remember { mutableStateOf(prefs.excludedPackages()) }
  var syncing by remember { mutableStateOf(false) }
  var bannerMsg by remember { mutableStateOf<String?>(null) }
  var bannerIsError by remember { mutableStateOf(false) }

  var showManualDialog by remember { mutableStateOf(false) }
  var showAllApps by remember { mutableStateOf(false) }
  var selectedAppForSheet by remember { mutableStateOf<AppUsageSummary?>(null) }
  var selectedLifePreset by remember { mutableStateOf<LifePreset?>(null) }

  val iconCache = remember { mutableMapOf<String, ImageBitmap?>() }
  fun appIcon(pkg: String): ImageBitmap? {
    return iconCache.getOrPut(pkg) {
      runCatching {
        context.packageManager.getApplicationIcon(pkg).toBitmap(width = 96, height = 96).asImageBitmap()
      }.getOrNull()
    }
  }

  fun refreshLocal() {
    hasUsageAccess = UsageCollector.hasUsageAccess(context)
    pairing = prefs.loadPairing()
    lastSyncedAt = prefs.lastSyncedAt()
    lastStatus = prefs.lastSyncStatus()
    excludedPkgs = prefs.excludedPackages()
    val dayStart = UsageCollector.physiologicalTodayStartMs()
    todayLife = prefs.lifeEntries().filter { it.endedAt >= dayStart }
    if (hasUsageAccess) {
      val (total, apps) = UsageCollector.todaySummary(context, excludedPkgs)
      todayTotalMs = total
      todayApps = apps
    } else {
      todayTotalMs = 0L
      todayApps = emptyList()
    }
  }

  fun triggerSync(quiet: Boolean = false) {
    if (syncing) return
    syncing = true
    if (!quiet) bannerMsg = null
    scope.launch {
      when (val outcome = SyncClient.syncNow(context)) {
        is SyncOutcome.Success -> {
          bannerIsError = false
          if (!quiet) {
            bannerMsg = if (outcome.accepted > 0) "已同步 ${outcome.accepted} 条记录到电脑" else "已是最新"
          }
        }
        is SyncOutcome.Offline -> {
          bannerIsError = true
          if (!quiet) bannerMsg = outcome.reason
        }
        is SyncOutcome.NeedsSetup -> {
          bannerIsError = true
          if (!quiet) bannerMsg = outcome.reason
        }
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
        bannerIsError = false
        bannerMsg = "已配对「${cfg.hostName}」，正在尝试首次同步…"
        if (hasUsageAccess) triggerSync()
      }
      .onFailure { err ->
        bannerIsError = true
        bannerMsg = err.message ?: "配对码格式无效"
      }
  }

  val qrLauncher = rememberLauncherForActivityResult(ScanContract()) { result ->
    val contents = result.contents ?: return@rememberLauncherForActivityResult
    applyPairingRaw(contents)
  }

  fun launchQrScan() {
    val opts = ScanOptions().apply {
      setDesiredBarcodeFormats(ScanOptions.QR_CODE)
      setPrompt("扫描电脑端沙漏的配对二维码")
      setBeepEnabled(false)
      setOrientationLocked(true)
    }
    qrLauncher.launch(opts)
  }

  DisposableEffect(lifecycleOwner) {
    val obs = LifecycleEventObserver { _, event ->
      if (event == Lifecycle.Event.ON_RESUME) refreshLocal()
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
    containerColor = CanvasBg,
    bottomBar = {
      BottomNavBar(
        selectedTab = selectedTab,
        needsSyncSetup = pairing == null,
        onSelect = { selectedTab = it },
      )
    },
  ) { innerPadding ->
    Column(
      modifier = Modifier
        .fillMaxSize()
        .padding(innerPadding)
        .verticalScroll(rememberScrollState())
        .padding(horizontal = 20.dp, vertical = 18.dp),
      verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
      if (selectedTab == 0) {
        TodayTab(
          hasUsageAccess = hasUsageAccess,
          pairing = pairing,
          lastSyncedAt = lastSyncedAt,
          syncing = syncing,
          bannerMsg = bannerMsg,
          bannerIsError = bannerIsError,
          todayTotalMs = todayTotalMs,
          todayApps = todayApps,
          todayLife = todayLife,
          showAllApps = showAllApps,
          appIcon = ::appIcon,
          onToggleShowAll = { showAllApps = !showAllApps },
          onTapSyncPill = {
            if (pairing == null) selectedTab = 1 else triggerSync()
          },
          onRequestUsageAccess = {
            context.startActivity(
              Intent(Settings.ACTION_USAGE_ACCESS_SETTINGS).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
            )
          },
          onPickLifePreset = { selectedLifePreset = it },
          onTapApp = { selectedAppForSheet = it },
          onDeleteLife = { entry ->
            prefs.removeLifeEntry(entry.id)
            refreshLocal()
          },
        )
      } else {
        SyncTab(
          pairing = pairing,
          hasUsageAccess = hasUsageAccess,
          lastSyncedAt = lastSyncedAt,
          lastStatus = lastStatus,
          syncing = syncing,
          bannerMsg = bannerMsg,
          bannerIsError = bannerIsError,
          excludedPackages = excludedPkgs,
          todayApps = todayApps,
          onSyncNow = { triggerSync() },
          onScanQr = ::launchQrScan,
          onPasteCode = { showManualDialog = true },
          onRestoreExcluded = { pkg ->
            prefs.toggleExcludedPackage(pkg)
            refreshLocal()
          },
          onUnpair = {
            SyncWorker.cancel(context)
            prefs.clearPairing()
            bannerIsError = false
            bannerMsg = "已解除配对"
            refreshLocal()
          },
        )
      }
    }
  }

  // Bottom Sheet: Quick Offline Life Entry
  selectedLifePreset?.let { preset ->
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    var minutes by remember(preset) { mutableIntStateOf(preset.defaultMin) }
    var note by remember(preset) { mutableStateOf("") }

    ModalBottomSheet(
      onDismissRequest = { selectedLifePreset = null },
      sheetState = sheetState,
      containerColor = SurfaceWhite,
    ) {
      Column(
        modifier = Modifier
          .fillMaxWidth()
          .padding(horizontal = 24.dp)
          .padding(bottom = 32.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
      ) {
        Row(
          verticalAlignment = Alignment.CenterVertically,
          horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
          Box(
            modifier = Modifier
              .size(10.dp)
              .clip(CircleShape)
              .background(categoryColor(preset.category)),
          )
          Text(
            text = "记一笔 · ${preset.label}",
            fontSize = 19.sp,
            fontWeight = FontWeight.Bold,
            color = InkPrimary,
          )
        }

        Text("大概持续了多久？", fontSize = 13.sp, color = InkMuted)

        Row(
          modifier = Modifier.fillMaxWidth(),
          horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
          listOf(15, 30, 60, 120).forEach { m ->
            val active = minutes == m
            Surface(
              modifier = Modifier
                .weight(1f)
                .clip(RoundedCornerShape(12.dp))
                .clickable { minutes = m },
              shape = RoundedCornerShape(12.dp),
              color = if (active) InkPrimary else SurfaceSubtle,
            ) {
              Box(
                modifier = Modifier.padding(vertical = 10.dp),
                contentAlignment = Alignment.Center,
              ) {
                Text(
                  text = if (m >= 60) "${m / 60}小时" else "${m}分",
                  fontSize = 13.5.sp,
                  fontWeight = FontWeight.SemiBold,
                  color = if (active) SurfaceWhite else InkSecondary,
                )
              }
            }
          }
        }

        OutlinedTextField(
          value = note,
          onValueChange = { note = it },
          modifier = Modifier.fillMaxWidth(),
          placeholder = { Text("补一句备注（可选，如：跑了 5 公里）", fontSize = 14.sp) },
          singleLine = true,
          shape = RoundedCornerShape(14.dp),
        )

        Button(
          onClick = {
            val end = System.currentTimeMillis()
            val start = end - minutes * 60_000L
            val tzOffset = TimeZone.getDefault().getOffset(end) / 60_000
            val entry = LocalLifeEntry(
              id = "life-and-${UUID.randomUUID().toString().take(12)}",
              startedAt = start,
              endedAt = end,
              category = preset.category,
              title = note.trim().ifEmpty { preset.label },
              note = note.trim(),
              tzOffsetMin = tzOffset,
              synced = false,
            )
            prefs.addLifeEntry(entry)
            selectedLifePreset = null
            refreshLocal()
            if (pairing != null) {
              triggerSync(quiet = true)
              bannerIsError = false
              bannerMsg = "已记下「${entry.title}」，连上局域网会自动同步到电脑"
            } else {
              bannerIsError = false
              bannerMsg = "已记下「${entry.title}」"
            }
          },
          modifier = Modifier
            .fillMaxWidth()
            .height(48.dp),
          shape = RoundedCornerShape(999.dp),
          colors = ButtonDefaults.buttonColors(containerColor = AccentBlue),
        ) {
          Text("记下", fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
        }
      }
    }
  }

  // Bottom Sheet: App Action (Clean privacy toggle without cluttering main screen)
  selectedAppForSheet?.let { app ->
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    ModalBottomSheet(
      onDismissRequest = { selectedAppForSheet = null },
      sheetState = sheetState,
      containerColor = SurfaceWhite,
    ) {
      Column(
        modifier = Modifier
          .fillMaxWidth()
          .padding(horizontal = 24.dp)
          .padding(bottom = 32.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
      ) {
        Row(
          verticalAlignment = Alignment.CenterVertically,
          horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
          AppIconBox(icon = appIcon(app.packageName), fallback = app.label)
          Column {
            Text(app.label, fontSize = 18.sp, fontWeight = FontWeight.Bold, color = InkPrimary)
            Text(
              "${categoryLabel(app.category)} · 今日 ${formatDuration(app.durationMs)}",
              fontSize = 13.sp,
              color = InkMuted,
            )
          }
        }

        Button(
          onClick = {
            prefs.toggleExcludedPackage(app.packageName)
            selectedAppForSheet = null
            refreshLocal()
            bannerIsError = false
            bannerMsg = if (app.excluded) "已恢复同步「${app.label}」" else "已屏蔽「${app.label}」，后续不再上传"
          },
          modifier = Modifier
            .fillMaxWidth()
            .height(48.dp),
          shape = RoundedCornerShape(999.dp),
          colors = ButtonDefaults.buttonColors(
            containerColor = if (app.excluded) AccentBlue else SurfaceSubtle,
            contentColor = if (app.excluded) SurfaceWhite else StatusRed,
          ),
        ) {
          Text(
            text = if (app.excluded) "恢复上传到电脑" else "不上传此应用到电脑",
            fontSize = 15.sp,
            fontWeight = FontWeight.SemiBold,
          )
        }
      }
    }
  }

  if (showManualDialog) {
    var draft by remember { mutableStateOf("") }
    AlertDialog(
      onDismissRequest = { showManualDialog = false },
      containerColor = SurfaceWhite,
      title = { Text("粘贴配对码", fontWeight = FontWeight.Bold) },
      text = {
        OutlinedTextField(
          value = draft,
          onValueChange = { draft = it },
          placeholder = { Text("粘贴电脑端复制的配对码") },
          minLines = 3,
          maxLines = 6,
          shape = RoundedCornerShape(12.dp),
        )
      },
      confirmButton = {
        Button(
          onClick = {
            showManualDialog = false
            applyPairingRaw(draft)
          },
          enabled = draft.trim().startsWith("{"),
          colors = ButtonDefaults.buttonColors(containerColor = AccentBlue),
        ) {
          Text("确认")
        }
      },
      dismissButton = {
        TextButton(onClick = { showManualDialog = false }) { Text("取消") }
      },
    )
  }
}

@Composable
private fun TodayTab(
  hasUsageAccess: Boolean,
  pairing: PairingConfig?,
  lastSyncedAt: Long,
  syncing: Boolean,
  bannerMsg: String?,
  bannerIsError: Boolean,
  todayTotalMs: Long,
  todayApps: List<AppUsageSummary>,
  todayLife: List<LocalLifeEntry>,
  showAllApps: Boolean,
  appIcon: (String) -> ImageBitmap?,
  onToggleShowAll: () -> Unit,
  onTapSyncPill: () -> Unit,
  onRequestUsageAccess: () -> Unit,
  onPickLifePreset: (LifePreset) -> Unit,
  onTapApp: (AppUsageSummary) -> Unit,
  onDeleteLife: (LocalLifeEntry) -> Unit,
) {
  val dateLabel = remember {
    SimpleDateFormat("M月d日 EEEE", Locale.SIMPLIFIED_CHINESE).format(Date())
  }

  // Calm Header
  Row(
    modifier = Modifier.fillMaxWidth(),
    horizontalArrangement = Arrangement.SpaceBetween,
    verticalAlignment = Alignment.CenterVertically,
  ) {
    Column {
      Text(
        text = "今天",
        fontSize = 26.sp,
        fontWeight = FontWeight.ExtraBold,
        letterSpacing = (-0.5).sp,
        color = InkPrimary,
      )
      Text(text = dateLabel, fontSize = 13.sp, color = InkMuted)
    }

    // Honest Sync Status Pill (tappable)
    val (pillColor, pillText) = when {
      syncing -> AccentBlue to "同步中…"
      pairing == null -> InkMuted to "未配对"
      lastSyncedAt > 0L -> StatusGreen to "已同步 ${formatClock(lastSyncedAt)}"
      else -> StatusAmber to "待同步"
    }
    Surface(
      modifier = Modifier
        .clip(RoundedCornerShape(999.dp))
        .clickable { onTapSyncPill() },
      shape = RoundedCornerShape(999.dp),
      color = pillColor.copy(alpha = 0.11f),
    ) {
      Row(
        modifier = Modifier.padding(horizontal = 13.dp, vertical = 7.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp),
      ) {
        Box(
          modifier = Modifier
            .size(7.dp)
            .clip(CircleShape)
            .background(pillColor),
        )
        Text(
          text = pillText,
          fontSize = 12.5.sp,
          fontWeight = FontWeight.SemiBold,
          color = pillColor,
        )
      }
    }
  }

  if (bannerMsg != null) {
    Surface(
      modifier = Modifier.fillMaxWidth(),
      shape = RoundedCornerShape(14.dp),
      color = if (bannerIsError) StatusAmber.copy(alpha = 0.10f) else AccentBlue.copy(alpha = 0.08f),
    ) {
      Text(
        text = bannerMsg,
        modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
        fontSize = 13.sp,
        fontWeight = FontWeight.Medium,
        color = if (bannerIsError) StatusAmber else AccentBlue,
      )
    }
  }

  if (!hasUsageAccess) {
    // Clean single-focus onboarding card
    Surface(
      modifier = Modifier.fillMaxWidth(),
      shape = RoundedCornerShape(24.dp),
      color = SurfaceWhite,
      border = BorderStroke(1.dp, BorderHairline),
    ) {
      Column(
        modifier = Modifier.padding(24.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
      ) {
        Text("开启系统使用统计", fontSize = 18.sp, fontWeight = FontWeight.Bold, color = InkPrimary)
        Text(
          "授权后自动汇总本机屏幕时间，不常驻后台、不读消息内容。",
          fontSize = 14.sp,
          color = InkMuted,
          lineHeight = 21.sp,
        )
        Spacer(Modifier.height(4.dp))
        Button(
          onClick = onRequestUsageAccess,
          modifier = Modifier
            .fillMaxWidth()
            .height(48.dp),
          shape = RoundedCornerShape(999.dp),
          colors = ButtonDefaults.buttonColors(containerColor = AccentBlue),
        ) {
          Text("前往系统设置开启", fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
        }
      }
    }
    return
  }

  // 1. Hero Screen-Time + Category Distribution Card
  val activeApps = remember(todayApps) { todayApps.filterNot { it.excluded } }
  val catBreakdown = remember(activeApps) {
    activeApps
      .groupBy { it.category }
      .mapValues { (_, list) -> list.sumOf { it.durationMs } }
      .entries
      .sortedByDescending { it.value }
  }

  Surface(
    modifier = Modifier.fillMaxWidth(),
    shape = RoundedCornerShape(24.dp),
    color = SurfaceWhite,
    border = BorderStroke(1.dp, BorderHairline),
  ) {
    Column(
      modifier = Modifier.padding(22.dp),
      verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
      Text("本机屏幕活跃", fontSize = 13.sp, fontWeight = FontWeight.Medium, color = InkMuted)

      Text(
        text = formatDuration(todayTotalMs),
        fontSize = 36.sp,
        fontWeight = FontWeight.ExtraBold,
        letterSpacing = (-1.0).sp,
        color = InkPrimary,
      )

      if (todayTotalMs > 0L && catBreakdown.isNotEmpty()) {
        // Sleek rounded horizontal category bar
        Row(
          modifier = Modifier
            .fillMaxWidth()
            .height(10.dp)
            .clip(RoundedCornerShape(999.dp))
            .background(SurfaceSubtle),
          horizontalArrangement = Arrangement.spacedBy(2.dp),
        ) {
          catBreakdown.forEach { (cat, dur) ->
            val weight = (dur.toFloat() / todayTotalMs.toFloat()).coerceAtLeast(0.03f)
            Box(
              modifier = Modifier
                .weight(weight)
                .fillMaxHeight()
                .clip(RoundedCornerShape(999.dp))
                .background(categoryColor(cat)),
            )
          }
        }

        // Compact category legend
        Row(
          modifier = Modifier
            .fillMaxWidth()
            .horizontalScroll(rememberScrollState()),
          horizontalArrangement = Arrangement.spacedBy(14.dp),
        ) {
          catBreakdown.take(4).forEach { (cat, dur) ->
            Row(
              verticalAlignment = Alignment.CenterVertically,
              horizontalArrangement = Arrangement.spacedBy(5.dp),
            ) {
              Box(
                modifier = Modifier
                  .size(7.dp)
                  .clip(CircleShape)
                  .background(categoryColor(cat)),
              )
              Text(
                text = "${categoryLabel(cat)} ${formatDurationShort(dur)}",
                fontSize = 12.5.sp,
                color = InkSecondary,
                fontWeight = FontWeight.Medium,
              )
            }
          }
        }
      }
    }
  }

  // 2. Quick Offline Life Strip (出门随手记)
  Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
    Text(
      text = "离屏随手记",
      fontSize = 13.5.sp,
      fontWeight = FontWeight.SemiBold,
      color = InkMuted,
      modifier = Modifier.padding(start = 4.dp),
    )

    Row(
      modifier = Modifier
        .fillMaxWidth()
        .horizontalScroll(rememberScrollState()),
      horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
      LIFE_PRESETS.forEach { preset ->
        Surface(
          modifier = Modifier
            .clip(RoundedCornerShape(999.dp))
            .clickable { onPickLifePreset(preset) },
          shape = RoundedCornerShape(999.dp),
          color = SurfaceWhite,
          border = BorderStroke(1.dp, BorderHairline),
        ) {
          Row(
            modifier = Modifier.padding(horizontal = 14.dp, vertical = 9.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
          ) {
            Box(
              modifier = Modifier
                .size(7.dp)
                .clip(CircleShape)
                .background(categoryColor(preset.category)),
            )
            Text(
              text = preset.label,
              fontSize = 13.5.sp,
              fontWeight = FontWeight.SemiBold,
              color = InkPrimary,
            )
          }
        }
      }
    }

    if (todayLife.isNotEmpty()) {
      Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(20.dp),
        color = SurfaceWhite,
        border = BorderStroke(1.dp, BorderHairline),
      ) {
        Column(modifier = Modifier.padding(horizontal = 16.dp, vertical = 6.dp)) {
          todayLife.forEachIndexed { idx, entry ->
            if (idx > 0) HorizontalDivider(color = CanvasBg)
            Row(
              modifier = Modifier
                .fillMaxWidth()
                .padding(vertical = 11.dp),
              horizontalArrangement = Arrangement.SpaceBetween,
              verticalAlignment = Alignment.CenterVertically,
            ) {
              Row(
                modifier = Modifier.weight(1f),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
              ) {
                Box(
                  modifier = Modifier
                    .size(8.dp)
                    .clip(CircleShape)
                    .background(categoryColor(entry.category)),
                )
                Column {
                  Text(entry.title, fontSize = 14.5.sp, fontWeight = FontWeight.SemiBold, color = InkPrimary)
                  Text(
                    text = "${formatClock(entry.startedAt)}–${formatClock(entry.endedAt)} · " +
                      if (entry.synced) "已同步" else "待回传电脑",
                    fontSize = 12.sp,
                    color = InkMuted,
                  )
                }
              }
              Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
              ) {
                Text(
                  text = formatDurationShort(entry.endedAt - entry.startedAt),
                  fontSize = 13.5.sp,
                  fontWeight = FontWeight.SemiBold,
                  color = InkSecondary,
                )
                if (!entry.synced) {
                  Text(
                    text = "删",
                    fontSize = 12.sp,
                    color = InkMuted,
                    modifier = Modifier
                      .clip(RoundedCornerShape(8.dp))
                      .clickable { onDeleteLife(entry) }
                      .padding(horizontal = 6.dp, vertical = 4.dp),
                  )
                }
              }
            }
          }
        }
      }
    }
  }

  // 3. Clean App Usage Ranking (Real icons + proportional bars, zero switches!)
  if (activeApps.isNotEmpty()) {
    val maxDur = activeApps.first().durationMs.coerceAtLeast(1L)
    val visible = if (showAllApps) activeApps else activeApps.take(6)

    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
      Row(
        modifier = Modifier
          .fillMaxWidth()
          .padding(horizontal = 4.dp),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
      ) {
        Text("应用使用", fontSize = 13.5.sp, fontWeight = FontWeight.SemiBold, color = InkMuted)
        Text("轻点可屏蔽上传", fontSize = 12.sp, color = InkMuted)
      }

      Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(22.dp),
        color = SurfaceWhite,
        border = BorderStroke(1.dp, BorderHairline),
      ) {
        Column(modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp)) {
          visible.forEachIndexed { idx, app ->
            if (idx > 0) HorizontalDivider(color = CanvasBg)
            val ratio = (app.durationMs.toFloat() / maxDur.toFloat()).coerceIn(0.06f, 1f)
            Row(
              modifier = Modifier
                .fillMaxWidth()
                .clickable { onTapApp(app) }
                .padding(vertical = 12.dp),
              verticalAlignment = Alignment.CenterVertically,
              horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
              AppIconBox(icon = appIcon(app.packageName), fallback = app.label)
              Column(
                modifier = Modifier.weight(1f),
                verticalArrangement = Arrangement.spacedBy(5.dp),
              ) {
                Row(
                  modifier = Modifier.fillMaxWidth(),
                  horizontalArrangement = Arrangement.SpaceBetween,
                  verticalAlignment = Alignment.CenterVertically,
                ) {
                  Text(
                    text = app.label,
                    fontSize = 14.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = InkPrimary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f).padding(end = 8.dp),
                  )
                  Text(
                    text = formatDurationShort(app.durationMs),
                    fontSize = 13.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = InkSecondary,
                  )
                }
                Box(
                  modifier = Modifier
                    .fillMaxWidth()
                    .height(4.dp)
                    .clip(RoundedCornerShape(999.dp))
                    .background(SurfaceSubtle),
                ) {
                  Box(
                    modifier = Modifier
                      .fillMaxWidth(ratio)
                      .fillMaxHeight()
                      .clip(RoundedCornerShape(999.dp))
                      .background(categoryColor(app.category)),
                  )
                }
              }
            }
          }

          if (activeApps.size > 6) {
            TextButton(
              onClick = onToggleShowAll,
              modifier = Modifier.align(Alignment.CenterHorizontally),
            ) {
              Text(
                text = if (showAllApps) "收起" else "展开全部 ${activeApps.size} 个应用",
                color = AccentBlue,
                fontWeight = FontWeight.SemiBold,
              )
            }
          }
        }
      }
    }
  }
}

@Composable
private fun SyncTab(
  pairing: PairingConfig?,
  hasUsageAccess: Boolean,
  lastSyncedAt: Long,
  lastStatus: String,
  syncing: Boolean,
  bannerMsg: String?,
  bannerIsError: Boolean,
  excludedPackages: Set<String>,
  todayApps: List<AppUsageSummary>,
  onSyncNow: () -> Unit,
  onScanQr: () -> Unit,
  onPasteCode: () -> Unit,
  onRestoreExcluded: (String) -> Unit,
  onUnpair: () -> Unit,
) {
  Text(
    text = "同步与隐私",
    fontSize = 26.sp,
    fontWeight = FontWeight.ExtraBold,
    letterSpacing = (-0.5).sp,
    color = InkPrimary,
  )

  if (bannerMsg != null) {
    Surface(
      modifier = Modifier.fillMaxWidth(),
      shape = RoundedCornerShape(14.dp),
      color = if (bannerIsError) StatusAmber.copy(alpha = 0.10f) else AccentBlue.copy(alpha = 0.08f),
    ) {
      Text(
        text = bannerMsg,
        modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
        fontSize = 13.sp,
        fontWeight = FontWeight.Medium,
        color = if (bannerIsError) StatusAmber else AccentBlue,
      )
    }
  }

  // Pairing / Host Card
  Surface(
    modifier = Modifier.fillMaxWidth(),
    shape = RoundedCornerShape(22.dp),
    color = SurfaceWhite,
    border = BorderStroke(1.dp, BorderHairline),
  ) {
    Column(
      modifier = Modifier.padding(20.dp),
      verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
      if (pairing == null) {
        Text("连接电脑端沙漏", fontSize = 16.5.sp, fontWeight = FontWeight.Bold, color = InkPrimary)
        Text(
          "在电脑端「设置 → 多设备同步」生成二维码，扫码后同一 Wi-Fi 下自动补传。",
          fontSize = 13.5.sp,
          color = InkMuted,
          lineHeight = 20.sp,
        )
        Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
          Button(
            onClick = onScanQr,
            modifier = Modifier.weight(1f).height(46.dp),
            shape = RoundedCornerShape(999.dp),
            colors = ButtonDefaults.buttonColors(containerColor = AccentBlue),
          ) {
            Text("扫码配对", fontWeight = FontWeight.SemiBold)
          }
          FilledTonalButton(
            onClick = onPasteCode,
            modifier = Modifier.height(46.dp),
            shape = RoundedCornerShape(999.dp),
          ) {
            Text("粘贴配对码")
          }
        }
      } else {
        Row(
          modifier = Modifier.fillMaxWidth(),
          horizontalArrangement = Arrangement.SpaceBetween,
          verticalAlignment = Alignment.CenterVertically,
        ) {
          Column {
            Text(pairing.hostName, fontSize = 18.sp, fontWeight = FontWeight.Bold, color = InkPrimary)
            Text(pairing.urls.firstOrNull().orEmpty(), fontSize = 12.5.sp, color = InkMuted)
          }
          Surface(
            shape = RoundedCornerShape(999.dp),
            color = SurfaceSubtle,
          ) {
            Text(
              text = pairing.deviceName,
              modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp),
              fontSize = 12.sp,
              fontWeight = FontWeight.SemiBold,
              color = InkSecondary,
            )
          }
        }

        val syncLine = if (lastSyncedAt > 0L) {
          "上次同步 ${formatClock(lastSyncedAt)} · ${lastStatus.ifEmpty { "正常" }}"
        } else {
          lastStatus.ifEmpty { "尚未完成首次同步" }
        }
        Text(syncLine, fontSize = 13.sp, color = InkMuted)

        Button(
          onClick = onSyncNow,
          enabled = !syncing && hasUsageAccess,
          modifier = Modifier
            .fillMaxWidth()
            .height(46.dp),
          shape = RoundedCornerShape(999.dp),
          colors = ButtonDefaults.buttonColors(containerColor = AccentBlue),
        ) {
          Text(if (syncing) "正在同步…" else "立即同步到电脑", fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
        }

        Row(
          modifier = Modifier.fillMaxWidth(),
          horizontalArrangement = Arrangement.SpaceBetween,
        ) {
          TextButton(onClick = onScanQr) { Text("重新扫码", color = InkSecondary) }
          TextButton(onClick = onPasteCode) { Text("粘贴配对码", color = InkSecondary) }
          TextButton(onClick = onUnpair) { Text("解除配对", color = StatusRed) }
        }
      }
    }
  }

  // Excluded Privacy Apps Card
  Surface(
    modifier = Modifier.fillMaxWidth(),
    shape = RoundedCornerShape(22.dp),
    color = SurfaceWhite,
    border = BorderStroke(1.dp, BorderHairline),
  ) {
    Column(
      modifier = Modifier.padding(20.dp),
      verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
      Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
      ) {
        Text("隐私屏蔽列表", fontSize = 16.sp, fontWeight = FontWeight.Bold, color = InkPrimary)
        Text("${excludedPackages.size} 项", fontSize = 12.5.sp, color = InkMuted)
      }

      if (excludedPackages.isEmpty()) {
        Text("暂无屏蔽应用，可在「今天」页轻点任意应用添加屏蔽。", fontSize = 13.sp, color = InkMuted)
      } else {
        val labelByPkg = remember(todayApps) { todayApps.associate { it.packageName to it.label } }
        excludedPackages.sorted().forEachIndexed { idx, pkg ->
          if (idx > 0) HorizontalDivider(color = CanvasBg)
          Row(
            modifier = Modifier
              .fillMaxWidth()
              .padding(vertical = 6.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
          ) {
            Column(modifier = Modifier.weight(1f).padding(end = 8.dp)) {
              Text(
                text = labelByPkg[pkg] ?: pkg.substringAfterLast('.'),
                fontSize = 14.sp,
                fontWeight = FontWeight.Medium,
                color = InkPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
              )
              Text(pkg, fontSize = 11.5.sp, color = InkMuted, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            OutlinedButton(
              onClick = { onRestoreExcluded(pkg) },
              shape = RoundedCornerShape(999.dp),
            ) {
              Text("恢复", fontSize = 12.5.sp)
            }
          }
        }
      }
    }
  }
}

@Composable
private fun AppIconBox(icon: ImageBitmap?, fallback: String) {
  if (icon != null) {
    Image(
      bitmap = icon,
      contentDescription = null,
      modifier = Modifier
        .size(38.dp)
        .clip(RoundedCornerShape(10.dp)),
    )
  } else {
    Box(
      modifier = Modifier
        .size(38.dp)
        .clip(RoundedCornerShape(10.dp))
        .background(SurfaceSubtle),
      contentAlignment = Alignment.Center,
    ) {
      Text(
        text = fallback.take(1).uppercase(),
        fontSize = 15.sp,
        fontWeight = FontWeight.Bold,
        color = InkSecondary,
      )
    }
  }
}

@Composable
private fun BottomNavBar(
  selectedTab: Int,
  needsSyncSetup: Boolean,
  onSelect: (Int) -> Unit,
) {
  Surface(
    color = SurfaceWhite,
    border = BorderStroke(1.dp, BorderHairline),
  ) {
    Row(
      modifier = Modifier
        .fillMaxWidth()
        .navigationBarsPadding()
        .padding(horizontal = 24.dp, vertical = 10.dp),
      horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
      NavPill(
        label = "今天",
        active = selectedTab == 0,
        showDot = false,
        modifier = Modifier.weight(1f),
        onClick = { onSelect(0) },
      )
      NavPill(
        label = "同步",
        active = selectedTab == 1,
        showDot = needsSyncSetup,
        modifier = Modifier.weight(1f),
        onClick = { onSelect(1) },
      )
    }
  }
}

@Composable
private fun NavPill(
  label: String,
  active: Boolean,
  showDot: Boolean,
  modifier: Modifier = Modifier,
  onClick: () -> Unit,
) {
  Surface(
    modifier = modifier
      .clip(RoundedCornerShape(999.dp))
      .clickable { onClick() },
    shape = RoundedCornerShape(999.dp),
    color = if (active) InkPrimary else Color.Transparent,
  ) {
    Row(
      modifier = Modifier.padding(vertical = 10.dp),
      horizontalArrangement = Arrangement.Center,
      verticalAlignment = Alignment.CenterVertically,
    ) {
      Text(
        text = label,
        fontSize = 14.5.sp,
        fontWeight = FontWeight.SemiBold,
        color = if (active) SurfaceWhite else InkMuted,
      )
      if (showDot && !active) {
        Spacer(Modifier.width(6.dp))
        Box(
          modifier = Modifier
            .size(6.dp)
            .clip(CircleShape)
            .background(StatusAmber),
        )
      }
    }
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

private fun formatDurationShort(ms: Long): String {
  val totalMin = (ms / 60_000L).coerceAtLeast(0L)
  if (totalMin <= 0L) return "<1m"
  val h = totalMin / 60L
  val m = totalMin % 60L
  return when {
    h > 0L && m > 0L -> "${h}h ${m}m"
    h > 0L -> "${h}h"
    else -> "${m}m"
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
  "meal" -> "吃饭"
  "exercise" -> "运动"
  "commute" -> "外出"
  "reading" -> "阅读"
  "rest" -> "休息"
  "sleep" -> "睡眠"
  else -> "其他"
}

private fun categoryColor(cat: String): Color = when (cat) {
  "work" -> Color(0xFF3B63F6)
  "study" -> Color(0xFF0EA5A4)
  "leisure" -> Color(0xFFF45D48)
  "social" -> Color(0xFF9B6BFF)
  "tools" -> Color(0xFF64748B)
  "meal" -> Color(0xFFF59E0B)
  "exercise" -> Color(0xFF16A34A)
  "commute" -> Color(0xFF8B6F5C)
  "reading" -> Color(0xFF0284C7)
  "rest" -> Color(0xFF52B788)
  "sleep" -> Color(0xFF4F46E5)
  else -> Color(0xFF94A3B8)
}
