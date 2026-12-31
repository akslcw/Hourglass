package dev.akslcw.hourglass.ui

import android.content.Intent
import android.content.res.Configuration
import android.provider.Settings
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.SizeTransform
import androidx.compose.animation.core.FastOutLinearInEasing
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.graphics.drawable.toBitmap
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import com.journeyapps.barcodescanner.ScanContract
import com.journeyapps.barcodescanner.ScanOptions
import dev.akslcw.hourglass.BuildConfig
import dev.akslcw.hourglass.data.AppUpdateInfo
import dev.akslcw.hourglass.data.AppUpdater
import dev.akslcw.hourglass.data.AppUsageSummary
import dev.akslcw.hourglass.data.LocalLifeEntry
import dev.akslcw.hourglass.data.MergedAppModule
import dev.akslcw.hourglass.data.MergedCategoryTotal
import dev.akslcw.hourglass.data.MergedDeviceTotal
import dev.akslcw.hourglass.data.MergedPlanTask
import dev.akslcw.hourglass.data.MergedSession
import dev.akslcw.hourglass.data.MergedSummary
import dev.akslcw.hourglass.data.OfflineGap
import dev.akslcw.hourglass.data.PairingConfig
import dev.akslcw.hourglass.data.PlanChecklistItem
import dev.akslcw.hourglass.data.PrefsStore
import dev.akslcw.hourglass.data.SyncClient
import dev.akslcw.hourglass.data.SyncOutcome
import dev.akslcw.hourglass.data.UsageCollector
import dev.akslcw.hourglass.work.SyncWorker
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.TimeZone
import java.util.UUID

// ── Horological Minimalism: Alabaster Light & Obsidian Charcoal Dark ──
private data class HgColors(
  val canvas: Color,
  val surface: Color,
  val surfaceWarm: Color,
  val pill: Color,
  val hairline: Color,
  val inkPrimary: Color,
  val inkSecondary: Color,
  val inkMuted: Color,
  val accent: Color,
  val ok: Color,
  val warn: Color,
  val danger: Color,
  val dockBg: Color,
  val dockActiveBg: Color,
  val dockActiveInk: Color,
  val dockInactiveInk: Color,
)

private val LightHgColors = HgColors(
  canvas = Color(0xFFF6F7F9),
  surface = Color(0xFFFFFFFF),
  surfaceWarm = Color(0xFFF5F6F8),
  pill = Color(0xFFF1F3F6),
  hairline = Color(0xFFE6E8EC),
  inkPrimary = Color(0xFF141619),
  inkSecondary = Color(0xFF374151),
  inkMuted = Color(0xFF6B7280),
  accent = Color(0xFF2563EB),
  ok = Color(0xFF10B981),
  warn = Color(0xFFD97706),
  danger = Color(0xFFE5484D),
  dockBg = Color(0xFFFFFFFF),
  dockActiveBg = Color(0x172563EB),
  dockActiveInk = Color(0xFF2563EB),
  dockInactiveInk = Color(0xFF6B7280),
)

private val DarkHgColors = HgColors(
  canvas = Color(0xFF0D0F12),
  surface = Color(0xFF14171C),
  surfaceWarm = Color(0xFF111317),
  pill = Color(0xFF1C2027),
  hairline = Color(0x17FFFFFF),
  inkPrimary = Color(0xFFF3F5F8),
  inkSecondary = Color(0xFFD5DBE5),
  inkMuted = Color(0xFF848C9B),
  accent = Color(0xFF3B82F6),
  ok = Color(0xFF34D399),
  warn = Color(0xFFF59E0B),
  danger = Color(0xFFE5484D),
  dockBg = Color(0xFF111317),
  dockActiveBg = Color(0x223B82F6),
  dockActiveInk = Color(0xFF60A5FA),
  dockInactiveInk = Color(0xFF848C9B),
)

private val LocalHgColors = staticCompositionLocalOf { LightHgColors }

private val CanvasSand: Color @Composable get() = LocalHgColors.current.canvas
private val SurfaceIvory: Color @Composable get() = LocalHgColors.current.surface
private val SurfaceWarmTint: Color @Composable get() = LocalHgColors.current.surfaceWarm
private val SurfacePill: Color @Composable get() = LocalHgColors.current.pill
private val HairlineWarm: Color @Composable get() = LocalHgColors.current.hairline
private val InkEspresso: Color @Composable get() = LocalHgColors.current.inkPrimary
private val InkStone: Color @Composable get() = LocalHgColors.current.inkSecondary
private val InkSand: Color @Composable get() = LocalHgColors.current.inkMuted
private val SandAccent: Color @Composable get() = LocalHgColors.current.accent
private val SageOk: Color @Composable get() = LocalHgColors.current.ok
private val OchreWarn: Color @Composable get() = LocalHgColors.current.warn
private val RustDanger: Color @Composable get() = LocalHgColors.current.danger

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
  val dark = isSystemInDarkTheme()
  CompositionLocalProvider(LocalHgColors provides if (dark) DarkHgColors else LightHgColors) {
    HourglassAppContent()
  }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun HourglassAppContent() {
  val context = LocalContext.current
  val lifecycleOwner = LocalLifecycleOwner.current
  val scope = rememberCoroutineScope()
  val prefs = remember { PrefsStore(context) }

  var selectedTab by remember { mutableIntStateOf(0) }
  var hasUsageAccess by remember { mutableStateOf(UsageCollector.hasUsageAccess(context)) }
  var pairing by remember { mutableStateOf<PairingConfig?>(prefs.loadPairing()) }
  var lastSyncedAt by remember { mutableLongStateOf(prefs.lastSyncedAt()) }
  var lastStatus by remember { mutableStateOf(prefs.lastSyncStatus()) }
  var todayTotalMs by remember { mutableLongStateOf(0L) }
  var todayApps by remember { mutableStateOf<List<AppUsageSummary>>(emptyList()) }
  var localModules by remember { mutableStateOf<List<MergedAppModule>>(emptyList()) }
  var mergedSummary by remember { mutableStateOf<MergedSummary?>(prefs.loadMergedSummary()) }
  var scopeAllDevices by remember { mutableStateOf(true) }
  var todayLife by remember { mutableStateOf<List<LocalLifeEntry>>(emptyList()) }
  var excludedPkgs by remember { mutableStateOf(prefs.excludedPackages()) }
  var syncing by remember { mutableStateOf(false) }
  var bannerMsg by remember { mutableStateOf<String?>(null) }
  var bannerIsError by remember { mutableStateOf(false) }

  var showManualDialog by remember { mutableStateOf(false) }
  var showAddTaskDialog by remember { mutableStateOf(false) }
  var showAddShieldSheet by remember { mutableStateOf(false) }
  val todayListState = rememberLazyListState()
  val reviewListState = rememberLazyListState()
  val goalsListState = rememberLazyListState()
  val settingsListState = rememberLazyListState()
  var showImportPlanDialog by remember { mutableStateOf(false) }
  var orbitRefreshTick by remember { mutableIntStateOf(0) }
  var showAllApps by remember { mutableStateOf(false) }
  var selectedModuleForSheet by remember { mutableStateOf<MergedAppModule?>(null) }
  var selectedLifePreset by remember { mutableStateOf<LifePreset?>(null) }
  var selectedOfflineGap by remember { mutableStateOf<OfflineGap?>(null) }
  var availableUpdate by remember { mutableStateOf<AppUpdateInfo?>(null) }
  var downloadingUpdate by remember { mutableStateOf(false) }
  var updateProgress by remember { mutableStateOf(0f) }

  val iconCache = remember { mutableMapOf<String, ImageBitmap?>() }
  fun appIcon(pkg: String): ImageBitmap? {
    if (pkg.isBlank() || !pkg.contains('.')) return null
    return iconCache.getOrPut(pkg) {
      runCatching {
        context.packageManager.getApplicationIcon(pkg).toBitmap(width = 96, height = 96).asImageBitmap()
      }.getOrNull()
    }
  }

  fun refreshSummaryOnly() {
    scope.launch(Dispatchers.IO) {
      val loaded = prefs.loadMergedSummary()
      withContext(Dispatchers.Main) {
        mergedSummary = loaded
      }
    }
  }

  fun refreshLocal() {
    scope.launch(Dispatchers.IO) {
      val access = UsageCollector.hasUsageAccess(context)
      val loadedPairing = prefs.loadPairing()
      val loadedSyncedAt = prefs.lastSyncedAt()
      val loadedStatus = prefs.lastSyncStatus()
      val loadedExcluded = prefs.excludedPackages()
      val loadedMerged = prefs.loadMergedSummary()
      val dayStart = UsageCollector.physiologicalTodayStartMs()
      val loadedLife = prefs.lifeEntries().filter { it.endedAt >= dayStart }
      val total: Long
      val apps: List<AppUsageSummary>
      val mods: List<MergedAppModule>
      if (access) {
        val sum = UsageCollector.todaySummary(context, loadedExcluded)
        total = sum.first
        apps = sum.second
        mods = UsageCollector.todayLocalModules(context, loadedExcluded, loadedPairing?.deviceName ?: "本机").second
      } else {
        total = 0L
        apps = emptyList()
        mods = emptyList()
      }
      withContext(Dispatchers.Main) {
        hasUsageAccess = access
        pairing = loadedPairing
        lastSyncedAt = loadedSyncedAt
        lastStatus = loadedStatus
        excludedPkgs = loadedExcluded
        mergedSummary = loadedMerged
        todayLife = loadedLife
        todayTotalMs = total
        todayApps = apps
        localModules = mods
      }
    }
  }

  fun toggleTaskOptimistic(task: MergedPlanTask) {
    val prev = mergedSummary ?: return
    val prevPlan = prev.plan ?: return
    val nextStatus = if (task.status == "done") "active" else "done"
    mergedSummary = prev.copy(
      plan = prevPlan.copy(
        tasks = prevPlan.tasks.map { if (it.id == task.id) it.copy(status = nextStatus) else it },
      ),
    )
    scope.launch {
      SyncClient.togglePlanTaskStatus(context, task.id, nextStatus)
        .onSuccess { refreshSummaryOnly() }
        .onFailure { err ->
          mergedSummary = prev
          bannerIsError = true
          bannerMsg = err.message ?: "更新任务失败"
        }
    }
  }

  fun updateChecklistOptimistic(task: MergedPlanTask, items: List<PlanChecklistItem>) {
    val prev = mergedSummary ?: return
    val prevPlan = prev.plan ?: return
    mergedSummary = prev.copy(
      plan = prevPlan.copy(
        tasks = prevPlan.tasks.map { if (it.id == task.id) it.copy(checklist = items) else it },
      ),
    )
    scope.launch {
      SyncClient.updatePlanTaskChecklist(context, task.id, items)
        .onSuccess { refreshSummaryOnly() }
        .onFailure { err ->
          mergedSummary = prev
          bannerIsError = true
          bannerMsg = err.message ?: "更新子任务失败"
        }
    }
  }

  fun runPlanAction(successMsg: String? = null, block: suspend () -> Result<Unit>) {
    scope.launch {
      syncing = true
      val res = block()
      syncing = false
      res.onSuccess {
        bannerIsError = false
        if (successMsg != null) bannerMsg = successMsg
        refreshLocal()
      }.onFailure { err ->
        bannerIsError = true
        bannerMsg = err.message ?: "操作失败"
      }
    }
  }

  fun setAppShielded(pattern: String, label: String, shield: Boolean) {
    val cleanPat = pattern.trim()
    if (cleanPat.isEmpty()) return
    val displayLabel = label.trim().ifEmpty { cleanPat.substringAfterLast('.') }
    prefs.setExcludedPackage(cleanPat, shield)
    excludedPkgs = prefs.excludedPackages()
    bannerIsError = false
    bannerMsg = if (shield) "已隐私屏蔽「$displayLabel」（三端不再展示，可在设置恢复）" else "已恢复展示「$displayLabel」"
    refreshLocal()
    if (pairing != null) {
      scope.launch {
        SyncClient.setPrivacyShield(context, cleanPat, displayLabel, shield)
          .onSuccess {
            refreshSummaryOnly()
            orbitRefreshTick++
          }
          .onFailure { err ->
            bannerIsError = true
            bannerMsg = err.message ?: "云端规则同步失败，已先在本机生效"
          }
      }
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
      orbitRefreshTick++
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
        bannerMsg = "已配对「${cfg.hostName}」，正在首次同步…"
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

  fun checkUpdateNow(showLatestToast: Boolean = false) {
    if (pairing == null) return
    scope.launch {
      val res = AppUpdater.checkUpdate(context)
      res.onSuccess { info ->
        availableUpdate = info
        if (info == null && showLatestToast) {
          bannerIsError = false
          bannerMsg = "当前已是最新版本 v${BuildConfig.VERSION_NAME}"
        }
      }.onFailure { err ->
        if (showLatestToast) {
          bannerIsError = true
          bannerMsg = "检查更新失败：${err.message ?: "网络异常"}"
        }
      }
    }
  }

  fun startUpdateInstall(info: AppUpdateInfo) {
    if (downloadingUpdate) return
    scope.launch {
      downloadingUpdate = true
      updateProgress = 0f
      val dl = AppUpdater.downloadApk(context, info) { p -> updateProgress = p }
      downloadingUpdate = false
      dl.onSuccess { file ->
        val launchRes = AppUpdater.launchInstaller(context, file)
        launchRes.onFailure { err ->
          bannerIsError = true
          bannerMsg = err.message ?: "无法启动安装器"
        }
      }.onFailure { err ->
        bannerIsError = true
        bannerMsg = err.message ?: "下载更新失败"
      }
    }
  }

  LaunchedEffect(pairing) {
    if (pairing != null) {
      checkUpdateNow(showLatestToast = false)
    }
  }

  LaunchedEffect(bannerMsg, bannerIsError) {
    if (bannerMsg != null && !bannerIsError) {
      delay(4000L)
      bannerMsg = null
    }
  }

  val isTablet = LocalConfiguration.current.screenWidthDp >= 600

  Scaffold(containerColor = CanvasSand) { innerPadding ->
    Row(
      modifier = Modifier
        .fillMaxSize()
        .padding(innerPadding),
    ) {
      if (isTablet) {
        PadNavigationRail(
          selectedTab = selectedTab,
          onSelect = { selectedTab = it },
          onQuickAdd = { selectedTab = 0 },
        )
      }
      Box(
        modifier = Modifier
          .weight(1f)
          .fillMaxHeight(),
      ) {
      val contentBoxModifier = Modifier
        .fillMaxSize()
        .widthIn(max = if (isTablet) 960.dp else 680.dp)
        .align(Alignment.TopCenter)

      AnimatedContent(
        targetState = selectedTab,
        modifier = Modifier.fillMaxSize(),
        label = "peer-tab-switch",
        transitionSpec = {
          val dir = if (targetState >= initialState) 1 else -1
          (fadeIn(animationSpec = tween(170, easing = FastOutSlowInEasing)) +
            slideInHorizontally(animationSpec = tween(170, easing = FastOutSlowInEasing)) { fullWidth -> dir * (fullWidth / 28) })
            .togetherWith(
              fadeOut(animationSpec = tween(110, easing = FastOutLinearInEasing)) +
                slideOutHorizontally(animationSpec = tween(140, easing = FastOutLinearInEasing)) { fullWidth -> -dir * (fullWidth / 36) },
            )
            .using(SizeTransform(clip = false))
        },
      ) { tab ->
        val tabCanvas = CanvasSand
        val tabSurface = SurfaceIvory
        val tabSurfaceWarm = SurfacePill
        val tabHairline = HairlineWarm
        val tabInkPrimary = InkEspresso
        val tabInkSecondary = InkStone
        val tabInkMuted = InkSand
        val tabAccent = SandAccent
        val tabSage = SageOk
        val tabWarn = OchreWarn
        val tabDanger = RustDanger

        Box(modifier = Modifier.fillMaxSize()) {
          when (tab) {
            2 -> {
              LazyColumn(
                state = goalsListState,
                modifier = contentBoxModifier,
                contentPadding = PaddingValues(start = 18.dp, end = 18.dp, top = 20.dp, bottom = 128.dp),
                verticalArrangement = Arrangement.spacedBy(16.dp),
              ) {
                item(key = "goals-topbar") {
                  Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                  ) {
                    Text(
                      text = "蓝图",
                      fontSize = 26.sp,
                      fontWeight = FontWeight.Bold,
                      letterSpacing = (-0.6).sp,
                      color = tabInkPrimary,
                    )
                    Surface(
                      modifier = Modifier
                        .clip(RoundedCornerShape(999.dp))
                        .clickable {
                          if (pairing == null) selectedTab = 3 else triggerSync()
                        },
                      shape = RoundedCornerShape(999.dp),
                      color = tabSurface,
                      border = BorderStroke(1.dp, tabHairline),
                    ) {
                      val dotColor = when {
                        syncing -> tabAccent
                        pairing == null -> tabInkMuted
                        lastSyncedAt > 0L -> tabSage
                        else -> tabWarn
                      }
                      Row(
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                      ) {
                        Box(modifier = Modifier.size(6.dp).clip(CircleShape).background(dotColor))
                        Text(
                          text = if (syncing) "同步中" else if (pairing == null) "登录" else "刷新",
                          fontSize = 11.5.sp,
                          fontWeight = FontWeight.Medium,
                          color = tabInkSecondary,
                        )
                      }
                    }
                  }
                }

                item(key = "goals-orbit-header") {
                  GoalsOrbitHeader(
                    refreshKey = orbitRefreshTick,
                    canvasColor = tabCanvas,
                    surfaceColor = tabSurface,
                    hairlineColor = tabHairline,
                    inkPrimary = tabInkPrimary,
                    inkMuted = tabInkMuted,
                    accentColor = tabAccent,
                    dangerColor = tabDanger,
                    onChanged = {
                      orbitRefreshTick++
                      triggerSync(quiet = true)
                    },
                  )
                }

                planTabItems(
                  pairing = pairing,
                  plan = mergedSummary?.plan,
                  onOpenSettings = { selectedTab = 3 },
                  onOpenAddDialog = { showAddTaskDialog = true },
                  onOpenImportDialog = { showImportPlanDialog = true },
                  onToggleTask = { task -> toggleTaskOptimistic(task) },
                  onUpdateChecklist = { task, items -> updateChecklistOptimistic(task, items) },
                  onDeleteTask = { task ->
                    runPlanAction("已删除任务") { SyncClient.deletePlanTask(context, task.id) }
                  },
                  surfaceColor = tabSurface,
                  surfaceWarmColor = tabSurfaceWarm,
                  hairlineColor = tabHairline,
                  inkPrimary = tabInkPrimary,
                  inkSecondary = tabInkSecondary,
                  inkMuted = tabInkMuted,
                  accentColor = tabAccent,
                )
              }
            }

            3 -> {
              LazyColumn(
                state = settingsListState,
                modifier = contentBoxModifier,
                contentPadding = PaddingValues(start = 20.dp, end = 20.dp, top = 20.dp, bottom = 128.dp),
                verticalArrangement = Arrangement.spacedBy(16.dp),
              ) {
                item(key = "settings-header") {
                  Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                  ) {
                    Text(
                      text = "设置",
                      fontSize = 26.sp,
                      fontWeight = FontWeight.Bold,
                      letterSpacing = (-0.6).sp,
                      color = tabInkPrimary,
                    )
                    Surface(
                      shape = RoundedCornerShape(999.dp),
                      color = tabSurface,
                      border = BorderStroke(1.dp, tabHairline),
                    ) {
                      Text(
                        text = "v${BuildConfig.VERSION_NAME}",
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp),
                        fontSize = 11.5.sp,
                        fontWeight = FontWeight.Medium,
                        color = tabInkMuted,
                      )
                    }
                  }
                }

                availableUpdate?.let { upd ->
                  item(key = "settings-ota-banner") {
                    Surface(
                      modifier = Modifier.fillMaxWidth(),
                      shape = RoundedCornerShape(18.dp),
                      color = tabAccent.copy(alpha = 0.13f),
                      border = BorderStroke(1.dp, tabAccent.copy(alpha = 0.45f)),
                    ) {
                      Row(
                        modifier = Modifier
                          .fillMaxWidth()
                          .padding(horizontal = 16.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                      ) {
                        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                          Text(
                            text = "发现新版本 v${upd.versionName}",
                            fontSize = 14.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = tabInkPrimary,
                          )
                          if (upd.notes.isNotBlank()) {
                            Text(
                              text = upd.notes,
                              fontSize = 12.sp,
                              color = tabInkSecondary,
                              maxLines = 2,
                              overflow = TextOverflow.Ellipsis,
                            )
                          }
                        }
                        Button(
                          onClick = { startUpdateInstall(upd) },
                          enabled = !downloadingUpdate,
                          shape = RoundedCornerShape(999.dp),
                          colors = ButtonDefaults.buttonColors(containerColor = tabAccent, contentColor = Color.White),
                        ) {
                          Text(
                            text = if (downloadingUpdate) "${(updateProgress * 100).toInt()}%" else "立即更新",
                            fontSize = 12.sp,
                            fontWeight = FontWeight.Medium,
                          )
                        }
                      }
                    }
                  }
                }

                item(key = "settings-guardrails") {
                  GuardrailsSettingsCard(
                    onSaved = {
                      orbitRefreshTick++
                      bannerIsError = false
                      bannerMsg = "红线与草案策略已保存"
                    },
                  )
                }

                item(key = "settings-sync") {
                  Column(verticalArrangement = Arrangement.spacedBy(16.dp)) {
                    SyncTab(
                      pairing = pairing,
                      hasUsageAccess = hasUsageAccess,
                      lastSyncedAt = lastSyncedAt,
                      lastStatus = lastStatus,
                      syncing = syncing,
                      excludedPackages = excludedPkgs,
                      todayApps = todayApps,
                      onSyncNow = { triggerSync() },
                      onCheckUpdate = { checkUpdateNow(showLatestToast = true) },
                      onAccountLogin = { serverUrl, password, devName, isTabletDev ->
                        scope.launch {
                          syncing = true
                          val plat = if (isTabletDev) "android_tablet" else "android"
                          val res = SyncClient.loginWithAccount(context, serverUrl, password, devName, plat)
                          syncing = false
                          res.onSuccess {
                            bannerIsError = false
                            bannerMsg = "已登录同账号云同步"
                            refreshLocal()
                            triggerSync()
                          }.onFailure { err ->
                            bannerIsError = true
                            bannerMsg = err.message ?: "登录失败"
                          }
                        }
                      },
                      onScanQr = { launchQrScan() },
                      onPasteCode = { showManualDialog = true },
                      onOpenAddShield = { showAddShieldSheet = true },
                      onRestoreExcluded = { pkg ->
                        val lbl = todayApps.firstOrNull { it.packageName == pkg }?.label ?: pkg.substringAfterLast('.')
                        setAppShielded(pkg, lbl, shield = false)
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
            }

            else -> {
              val activeListState = if (tab == 1) reviewListState else todayListState
              LazyColumn(
                state = activeListState,
                modifier = contentBoxModifier,
                contentPadding = PaddingValues(start = 20.dp, end = 20.dp, top = 20.dp, bottom = 128.dp),
                verticalArrangement = Arrangement.spacedBy(20.dp),
              ) {
                availableUpdate?.let { upd ->
                  item(key = "ota-update-banner") {
                    Surface(
                      modifier = Modifier.fillMaxWidth(),
                      shape = RoundedCornerShape(18.dp),
                      color = tabAccent.copy(alpha = 0.13f),
                      border = BorderStroke(1.dp, tabAccent.copy(alpha = 0.45f)),
                    ) {
                      Row(
                        modifier = Modifier
                          .fillMaxWidth()
                          .padding(horizontal = 16.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                      ) {
                        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                          Text(
                            text = "发现新版本 v${upd.versionName}",
                            fontSize = 14.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = tabInkPrimary,
                          )
                          if (upd.notes.isNotBlank()) {
                            Text(
                              text = upd.notes,
                              fontSize = 12.sp,
                              color = tabInkSecondary,
                              maxLines = 2,
                              overflow = TextOverflow.Ellipsis,
                            )
                          }
                        }
                        Button(
                          onClick = { startUpdateInstall(upd) },
                          enabled = !downloadingUpdate,
                          shape = RoundedCornerShape(999.dp),
                          colors = ButtonDefaults.buttonColors(containerColor = tabAccent, contentColor = Color.White),
                        ) {
                          Text(
                            text = if (downloadingUpdate) "${(updateProgress * 100).toInt()}%" else "立即更新",
                            fontSize = 12.sp,
                            fontWeight = FontWeight.Medium,
                          )
                        }
                      }
                    }
                  }
                }

                when (tab) {
                  0 -> {
                    item(key = "today-header") {
                      Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                      ) {
                        Text(
                          text = "今天",
                          fontSize = 26.sp,
                          fontWeight = FontWeight.Bold,
                          letterSpacing = (-0.6).sp,
                          color = tabInkPrimary,
                        )
                        Surface(
                          modifier = Modifier
                            .clip(RoundedCornerShape(999.dp))
                            .clickable {
                              if (pairing == null) selectedTab = 3 else triggerSync()
                            },
                          shape = RoundedCornerShape(999.dp),
                          color = tabSurface,
                          border = BorderStroke(1.dp, tabHairline),
                        ) {
                          val dotColor = when {
                            syncing -> tabAccent
                            pairing == null -> tabInkMuted
                            lastSyncedAt > 0L -> tabSage
                            else -> tabWarn
                          }
                          Row(
                            modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                          ) {
                            Box(modifier = Modifier.size(6.dp).clip(CircleShape).background(dotColor))
                            Text(
                              text = if (syncing) "同步中" else if (pairing == null) "登录" else formatClock(lastSyncedAt).ifEmpty { "同步" },
                              fontSize = 11.5.sp,
                              fontWeight = FontWeight.Medium,
                              color = tabInkSecondary,
                            )
                          }
                        }
                      }
                    }
                    item(key = "today-orbit-section") {
                      OrbitSection(
                        refreshKey = orbitRefreshTick to lastSyncedAt,
                        canvasColor = tabCanvas,
                        surfaceColor = tabSurface,
                        hairlineColor = tabHairline,
                        inkPrimary = tabInkPrimary,
                        inkMuted = tabInkMuted,
                        accentColor = tabAccent,
                        okColor = tabSage,
                        dangerColor = tabDanger,
                        fallbackActiveMs = todayTotalMs,
                        onOpenReview = { selectedTab = 1 },
                        onOpenGoals = { selectedTab = 2 },
                        onSyncNeeded = { triggerSync(quiet = true) },
                      )
                    }
                  }
                  1 -> {
                    item(key = "review-tab") {
                      TodayTab(
                        hasUsageAccess = hasUsageAccess,
                        pairing = pairing,
                        lastSyncedAt = lastSyncedAt,
                        syncing = syncing,
                        todayTotalMs = todayTotalMs,
                        localModules = localModules,
                        mergedSummary = mergedSummary,
                        excludedPackages = excludedPkgs,
                        scopeAllDevices = scopeAllDevices && mergedSummary != null,
                        todayLife = todayLife,
                        showAllApps = showAllApps,
                        appIcon = ::appIcon,
                        onToggleScope = { scopeAllDevices = it },
                        onToggleShowAll = { showAllApps = !showAllApps },
                        onTapSyncPill = {
                          if (pairing == null) selectedTab = 3 else triggerSync()
                        },
                        onOpenPlanTab = { selectedTab = 2 },
                        onTogglePlanTask = { task ->
                          val next = if (task.status == "done") "active" else "done"
                          runPlanAction { SyncClient.togglePlanTaskStatus(context, task.id, next) }
                        },
                        onRequestUsageAccess = {
                          context.startActivity(
                            Intent(Settings.ACTION_USAGE_ACCESS_SETTINGS).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
                          )
                        },
                        onPickLifePreset = { selectedLifePreset = it },
                        onPickOfflineGap = { selectedOfflineGap = it },
                        onTapModule = { selectedModuleForSheet = it },
                        onDeleteLife = { entry ->
                          prefs.removeLifeEntry(entry.id)
                          refreshLocal()
                        },
                        onClassifyAI = {
                          scope.launch {
                            syncing = true
                            SyncClient.classifyAI(context)
                              .onSuccess { (cnt, spans) ->
                                bannerIsError = false
                                bannerMsg = if (cnt > 0) "AI 已归类 $cnt 个应用（刷新 $spans 条记录）" else "未发现需要重新归类的应用"
                                triggerSync(quiet = true)
                              }
                              .onFailure { err ->
                                bannerIsError = true
                                bannerMsg = err.message ?: "AI 归类失败"
                              }
                            syncing = false
                          }
                        },
                      )
                    }
                  }
                  else -> Unit
                }
              }
            }
          }
        }
      }

      // Always-visible floating banner toast (visible even when scrolled down)
      bannerMsg?.let { msg ->
        Surface(
          modifier = Modifier
            .align(Alignment.TopCenter)
            .padding(top = 12.dp, start = 20.dp, end = 20.dp)
            .widthIn(max = 560.dp)
            .shadow(6.dp, RoundedCornerShape(999.dp))
            .clip(RoundedCornerShape(999.dp))
            .clickable { bannerMsg = null },
          shape = RoundedCornerShape(999.dp),
          color = if (bannerIsError) RustDanger else InkEspresso,
        ) {
          Text(
            text = msg,
            modifier = Modifier.padding(horizontal = 16.dp, vertical = 9.dp),
            fontSize = 12.5.sp,
            fontWeight = FontWeight.Medium,
            color = Color.White,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
          )
        }
      }

      PlanTabDialogs(
        showAddDialog = showAddTaskDialog,
        showImportDialog = showImportPlanDialog,
        onDismissAdd = { showAddTaskDialog = false },
        onDismissImport = { showImportPlanDialog = false },
        onCreateTask = { title, group, deadline, mins ->
          runPlanAction("已添加计划任务") {
            SyncClient.createPlanTask(context, title, group, deadline, mins)
          }
        },
        onImportMarkdown = { text, replace ->
          runPlanAction("已导入计划") { SyncClient.importPlanMarkdown(context, text, replace) }
        },
        surfaceColor = SurfaceIvory,
        inkPrimary = InkEspresso,
        inkMuted = InkSand,
        accentColor = SandAccent,
      )

      // Phone Bottom Navigation Bar (hidden on Pad where left Navigation Rail is shown)
      if (!isTablet) {
        FloatingCapsuleDock(
          selectedTab = selectedTab,
          needsSyncSetup = pairing == null,
          onSelect = { selectedTab = it },
          modifier = Modifier
            .align(Alignment.BottomCenter)
            .navigationBarsPadding()
            .padding(bottom = 14.dp),
        )
      }
      }
    }
  }

  // Offline Gap Completion Sheet (tap any detected offline gap to fill in & sync across devices)
  selectedOfflineGap?.let { gap ->
    val gapSheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    var chosenCat by remember(gap.id) { mutableStateOf(gap.suggestedCategory.ifEmpty { "study" }) }
    var customTitle by remember(gap.id) { mutableStateOf(gap.suggestedLabel.ifEmpty { "纸质自习" }) }
    val presets = listOf(
      "study" to "纸质自习",
      "meal" to "吃饭",
      "sleep" to "午休",
      "exercise" to "运动",
      "commute" to "外出",
      "other" to "休息",
    )

    ModalBottomSheet(
      onDismissRequest = { selectedOfflineGap = null },
      sheetState = gapSheetState,
      containerColor = CanvasSand,
    ) {
      Column(
        modifier = Modifier
          .fillMaxWidth()
          .navigationBarsPadding()
          .imePadding()
          .padding(horizontal = 22.dp)
          .padding(bottom = 26.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
      ) {
        Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
          Text("补全离开屏幕时段", fontSize = 18.sp, fontWeight = FontWeight.Bold, color = InkEspresso)
          Text(
            text = "${formatClock(gap.startedAt)} – ${formatClock(gap.endedAt)} · ${formatDurationShort(gap.durationMs)}" +
              if (gap.suggestedReason.isNotBlank()) "（${gap.suggestedReason}）" else "",
            fontSize = 12.5.sp,
            color = InkSand,
          )
        }

        Row(
          modifier = Modifier
            .fillMaxWidth()
            .horizontalScroll(rememberScrollState()),
          horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
          presets.forEach { (cat, lbl) ->
            val active = customTitle == lbl && chosenCat == cat
            Surface(
              modifier = Modifier
                .clip(RoundedCornerShape(999.dp))
                .clickable {
                  chosenCat = cat
                  customTitle = lbl
                },
              shape = RoundedCornerShape(999.dp),
              color = if (active) InkEspresso else SurfaceIvory,
              border = BorderStroke(1.dp, if (active) InkEspresso else HairlineWarm),
            ) {
              Text(
                text = lbl,
                fontSize = 13.sp,
                fontWeight = FontWeight.Medium,
                color = if (active) SurfaceIvory else InkEspresso,
                modifier = Modifier.padding(horizontal = 14.dp, vertical = 8.dp),
              )
            }
          }
        }

        OutlinedTextField(
          value = customTitle,
          onValueChange = { customTitle = it },
          label = { Text("自定义内容（如：行测资料分析刷题 / 午饭）") },
          singleLine = true,
          colors = OutlinedTextFieldDefaults.colors(
            focusedBorderColor = SandAccent,
            unfocusedBorderColor = HairlineWarm,
            focusedTextColor = InkEspresso,
            unfocusedTextColor = InkEspresso,
            focusedLabelColor = SandAccent,
            unfocusedLabelColor = InkSand,
            cursorColor = SandAccent,
          ),
          shape = RoundedCornerShape(14.dp),
          modifier = Modifier.fillMaxWidth(),
        )

        Button(
          onClick = {
            val titleToSave = customTitle.trim().ifEmpty { "离屏活动" }
            selectedOfflineGap = null
            runPlanAction("已补全：$titleToSave") {
              SyncClient.createCloudLifeEntry(context, gap.startedAt, gap.endedAt, chosenCat, titleToSave)
            }
          },
          modifier = Modifier.fillMaxWidth().height(48.dp),
          shape = RoundedCornerShape(999.dp),
          colors = ButtonDefaults.buttonColors(containerColor = SandAccent, contentColor = Color.White),
        ) {
          Text("确认补全并同步三端", fontSize = 14.5.sp, fontWeight = FontWeight.Medium)
        }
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
      containerColor = SurfaceIvory,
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
            fontWeight = FontWeight.SemiBold,
            color = InkEspresso,
          )
        }

        Text("持续时长", fontSize = 13.sp, color = InkSand)

        Row(
          modifier = Modifier.fillMaxWidth(),
          horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
          listOf(15, 30, 60, 120).forEach { m ->
            val active = minutes == m
            Surface(
              modifier = Modifier
                .weight(1f)
                .clip(RoundedCornerShape(14.dp))
                .clickable { minutes = m },
              shape = RoundedCornerShape(14.dp),
              color = if (active) InkEspresso else SurfacePill,
            ) {
              Box(
                modifier = Modifier.padding(vertical = 11.dp),
                contentAlignment = Alignment.Center,
              ) {
                Text(
                  text = if (m >= 60) "${m / 60}小时" else "${m}分",
                  fontSize = 13.5.sp,
                  fontWeight = FontWeight.Medium,
                  color = if (active) SurfaceIvory else InkStone,
                )
              }
            }
          }
        }

        OutlinedTextField(
          value = note,
          onValueChange = { note = it },
          modifier = Modifier.fillMaxWidth(),
          placeholder = { Text("补一句备注（可选）", fontSize = 14.sp, color = InkSand) },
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
              bannerMsg = "已记下「${entry.title}」，连上 Wi-Fi 自动回传"
            } else {
              bannerIsError = false
              bannerMsg = "已记下「${entry.title}」"
            }
          },
          modifier = Modifier
            .fillMaxWidth()
            .height(50.dp),
          shape = RoundedCornerShape(999.dp),
          colors = ButtonDefaults.buttonColors(containerColor = InkEspresso, contentColor = SurfaceIvory),
        ) {
          Text("记下", fontSize = 15.sp, fontWeight = FontWeight.Medium)
        }
      }
    }
  }

  // Bottom Sheet: Module Detail + 24h Timeline + Session Breakdown + Privacy Toggle
  selectedModuleForSheet?.let { mod ->
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val dayStart = mergedSummary?.dayStartAt?.takeIf { it > 0L } ?: UsageCollector.physiologicalTodayStartMs()
    val dayEnd = mergedSummary?.dayEndAt?.takeIf { it > dayStart } ?: (dayStart + 24L * 3_600_000L)
    val activeDayTotal = if (scopeAllDevices && mergedSummary != null) mergedSummary!!.activeMs else todayTotalMs
    val sharePct = if (activeDayTotal > 0L) ((mod.totalMs * 100L) / activeDayTotal).coerceIn(0L, 100L) else 0L
    val catColor = categoryColor(mod.category)
    val targetPattern = mod.primaryApp.ifBlank { mod.label }.trim()
    val canBlockApp = targetPattern.isNotEmpty()
    val isExcluded = canBlockApp && (targetPattern in excludedPkgs)
    val sessionsDesc = remember(mod) { mod.sessions.sortedByDescending { it.startedAt } }

    ModalBottomSheet(
      onDismissRequest = { selectedModuleForSheet = null },
      sheetState = sheetState,
      containerColor = SurfaceIvory,
    ) {
      Column(
        modifier = Modifier
          .fillMaxWidth()
          .verticalScroll(rememberScrollState())
          .padding(horizontal = 24.dp)
          .padding(bottom = 32.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
      ) {
        // 1. Detail Overview
        Row(
          verticalAlignment = Alignment.CenterVertically,
          horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
          AppIconBox(icon = appIcon(mod.primaryApp), fallback = mod.label, tint = catColor)
          Column(modifier = Modifier.weight(1f)) {
            Text(mod.label, fontSize = 19.sp, fontWeight = FontWeight.SemiBold, color = InkEspresso)
            Text(
              "${categoryLabel(mod.category)} · 共 ${mod.sessionCount} 段 · 占今日 ${sharePct}%",
              fontSize = 12.5.sp,
              color = InkSand,
            )
          }
          Text(
            text = formatDurationShort(mod.totalMs),
            fontSize = 18.sp,
            fontWeight = FontWeight.Bold,
            color = InkEspresso,
          )
        }

        // Per-device breakdown chips
        if (mod.devices.isNotEmpty()) {
          Row(
            modifier = Modifier
              .fillMaxWidth()
              .horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
          ) {
            mod.devices.forEach { d ->
              Surface(
                shape = RoundedCornerShape(999.dp),
                color = SurfacePill,
              ) {
                Text(
                  text = "${d.deviceName.ifEmpty { if (d.platform.startsWith("android")) "Android" else "电脑" }} ${formatDurationShort(d.durationMs)}",
                  modifier = Modifier.padding(horizontal = 12.dp, vertical = 5.dp),
                  fontSize = 12.sp,
                  fontWeight = FontWeight.Medium,
                  color = InkStone,
                )
              }
            }
          }
        }

        // 2. Module 24h Distribution Timeline
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
          Text("今日分布时间轴", fontSize = 12.5.sp, fontWeight = FontWeight.Medium, color = InkSand)
          val trackBg = SurfacePill
          Canvas(
            modifier = Modifier
              .fillMaxWidth()
              .height(12.dp)
              .clip(RoundedCornerShape(999.dp))
              .background(trackBg),
          ) {
            val span = (dayEnd - dayStart).coerceAtLeast(1L).toFloat()
            mod.sessions.forEach { s ->
              val l = ((s.startedAt - dayStart).toFloat() / span).coerceIn(0f, 1f) * size.width
              val r = ((s.endedAt - dayStart).toFloat() / span).coerceIn(0f, 1f) * size.width
              val w = (r - l).coerceAtLeast(3.dp.toPx())
              drawRoundRect(
                color = catColor,
                topLeft = Offset(l, 0f),
                size = androidx.compose.ui.geometry.Size(w, size.height),
                cornerRadius = androidx.compose.ui.geometry.CornerRadius(4.dp.toPx(), 4.dp.toPx()),
              )
            }
          }
          Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
          ) {
            listOf("04:00", "10:00", "16:00", "22:00", "04:00").forEach { tick ->
              Text(tick, fontSize = 11.sp, color = InkSand)
            }
          }
        }

        // 3. Session Breakdown List
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
          Text("使用明细（${sessionsDesc.size} 条）", fontSize = 12.5.sp, fontWeight = FontWeight.Medium, color = InkSand)
          Surface(
            modifier = Modifier
              .fillMaxWidth()
              .heightIn(max = 240.dp),
            shape = RoundedCornerShape(18.dp),
            color = CanvasSand,
            border = BorderStroke(1.dp, HairlineWarm),
          ) {
            Column(
              modifier = Modifier
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 14.dp, vertical = 4.dp),
            ) {
              sessionsDesc.forEachIndexed { idx, s ->
                if (idx > 0) HorizontalDivider(color = HairlineWarm)
                Row(
                  modifier = Modifier
                    .fillMaxWidth()
                    .padding(vertical = 10.dp),
                  horizontalArrangement = Arrangement.SpaceBetween,
                  verticalAlignment = Alignment.CenterVertically,
                ) {
                  Column(modifier = Modifier.weight(1f).padding(end = 10.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    Text(
                      text = "${formatClock(s.startedAt)} – ${formatClock(s.endedAt)}" +
                        if (s.deviceName.isNotEmpty()) " · ${s.deviceName}" else "",
                      fontSize = 13.5.sp,
                      fontWeight = FontWeight.Medium,
                      color = InkEspresso,
                    )
                    val detailSub = s.project.ifEmpty { s.site.ifEmpty { s.title } }
                    if (detailSub.isNotEmpty()) {
                      Text(
                        text = detailSub,
                        fontSize = 12.sp,
                        color = InkSand,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                      )
                    }
                  }
                  Text(
                    text = formatDurationShort(s.durationMs),
                    fontSize = 13.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = InkStone,
                  )
                }
              }
            }
          }
        }

        if (canBlockApp) {
          Button(
            onClick = {
              selectedModuleForSheet = null
              setAppShielded(targetPattern, mod.label, shield = !isExcluded)
            },
            modifier = Modifier
              .fillMaxWidth()
              .height(48.dp),
            shape = RoundedCornerShape(999.dp),
            colors = ButtonDefaults.buttonColors(
              containerColor = if (isExcluded) InkEspresso else SurfacePill,
              contentColor = if (isExcluded) SurfaceIvory else RustDanger,
            ),
          ) {
            Text(
              text = if (isExcluded) "取消隐私屏蔽" else "隐私屏蔽（三端隐藏）",
              fontSize = 14.5.sp,
              fontWeight = FontWeight.Medium,
            )
          }
        }
      }
    }
  }

  // Transient Sheet: Pick apps to add to Privacy Shield directly from Settings
  if (showAddShieldSheet) {
    val shieldSheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val candidates = remember(todayApps, mergedSummary, excludedPkgs) {
      val map = LinkedHashMap<String, Pair<String, String>>() // pattern -> (label, category)
      todayApps.forEach { a ->
        if (a.packageName.isNotBlank() && a.packageName !in excludedPkgs) {
          map[a.packageName] = a.label to a.category
        }
      }
      mergedSummary?.appModules.orEmpty().forEach { m ->
        val pat = m.primaryApp.ifBlank { m.label }.trim()
        if (pat.isNotEmpty() && pat !in excludedPkgs && pat !in map) {
          map[pat] = m.label to m.category
        }
      }
      map.entries.toList()
    }

    ModalBottomSheet(
      onDismissRequest = { showAddShieldSheet = false },
      sheetState = shieldSheetState,
      containerColor = SurfaceIvory,
    ) {
      Column(
        modifier = Modifier
          .fillMaxWidth()
          .navigationBarsPadding()
          .padding(horizontal = 22.dp)
          .padding(bottom = 26.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
      ) {
        Text("选择要屏蔽的应用", fontSize = 18.sp, fontWeight = FontWeight.Bold, color = InkEspresso)
        Text("屏蔽后将同步到三端，立即从账本与偏航统计中隐藏，可随时恢复。", fontSize = 12.5.sp, color = InkSand)

        if (candidates.isEmpty()) {
          Text(
            text = "今日暂无可添加的应用记录，也可以在「账本」页轻点任意应用进行屏蔽。",
            fontSize = 13.sp,
            color = InkSand,
            modifier = Modifier.padding(vertical = 12.dp),
          )
        } else {
          Surface(
            modifier = Modifier
              .fillMaxWidth()
              .heightIn(max = 360.dp),
            shape = RoundedCornerShape(18.dp),
            color = CanvasSand,
            border = BorderStroke(1.dp, HairlineWarm),
          ) {
            Column(
              modifier = Modifier
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 14.dp, vertical = 4.dp),
            ) {
              candidates.forEachIndexed { idx, (pat, meta) ->
                if (idx > 0) HorizontalDivider(color = HairlineWarm)
                Row(
                  modifier = Modifier
                    .fillMaxWidth()
                    .padding(vertical = 10.dp),
                  horizontalArrangement = Arrangement.SpaceBetween,
                  verticalAlignment = Alignment.CenterVertically,
                ) {
                  Column(modifier = Modifier.weight(1f).padding(end = 10.dp)) {
                    Text(meta.first, fontSize = 14.sp, fontWeight = FontWeight.Medium, color = InkEspresso, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    Text(pat, fontSize = 11.5.sp, color = InkSand, maxLines = 1, overflow = TextOverflow.Ellipsis)
                  }
                  Surface(
                    modifier = Modifier
                      .clip(RoundedCornerShape(999.dp))
                      .clickable {
                        setAppShielded(pat, meta.first, shield = true)
                      },
                    shape = RoundedCornerShape(999.dp),
                    color = RustDanger.copy(alpha = 0.12f),
                  ) {
                    Text(
                      text = "屏蔽",
                      modifier = Modifier.padding(horizontal = 14.dp, vertical = 6.dp),
                      fontSize = 12.5.sp,
                      fontWeight = FontWeight.Medium,
                      color = RustDanger,
                    )
                  }
                }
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
      containerColor = SurfaceIvory,
      title = { Text("粘贴配对码", fontWeight = FontWeight.SemiBold, color = InkEspresso) },
      text = {
        OutlinedTextField(
          value = draft,
          onValueChange = { draft = it },
          placeholder = { Text("粘贴电脑端复制的配对码", color = InkSand) },
          minLines = 3,
          maxLines = 6,
          shape = RoundedCornerShape(14.dp),
        )
      },
      confirmButton = {
        Button(
          onClick = {
            showManualDialog = false
            applyPairingRaw(draft)
          },
          enabled = draft.trim().startsWith("{"),
          colors = ButtonDefaults.buttonColors(containerColor = InkEspresso, contentColor = SurfaceIvory),
        ) {
          Text("确认")
        }
      },
      dismissButton = {
        TextButton(onClick = { showManualDialog = false }) { Text("取消", color = InkStone) }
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
  todayTotalMs: Long,
  localModules: List<MergedAppModule>,
  mergedSummary: MergedSummary?,
  excludedPackages: Set<String> = emptySet(),
  scopeAllDevices: Boolean,
  todayLife: List<LocalLifeEntry>,
  showAllApps: Boolean,
  appIcon: (String) -> ImageBitmap?,
  onToggleScope: (Boolean) -> Unit,
  onToggleShowAll: () -> Unit,
  onTapSyncPill: () -> Unit,
  onOpenPlanTab: () -> Unit,
  onTogglePlanTask: (MergedPlanTask) -> Unit,
  onRequestUsageAccess: () -> Unit,
  onPickLifePreset: (LifePreset) -> Unit,
  onPickOfflineGap: (OfflineGap) -> Unit = {},
  onTapModule: (MergedAppModule) -> Unit,
  onDeleteLife: (LocalLifeEntry) -> Unit,
  onClassifyAI: () -> Unit = {},
) {
  val dateLabel = remember {
    SimpleDateFormat("M月d日 · EEEE", Locale.SIMPLIFIED_CHINESE).format(Date())
  }

  // Editorial Header (compact single row)
  Row(
    modifier = Modifier.fillMaxWidth(),
    horizontalArrangement = Arrangement.SpaceBetween,
    verticalAlignment = Alignment.CenterVertically,
  ) {
    Row(
      verticalAlignment = Alignment.Bottom,
      horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
      Text(
        text = "账本",
        fontSize = 26.sp,
        fontWeight = FontWeight.Bold,
        letterSpacing = (-0.6).sp,
        color = InkEspresso,
      )
      Text(
        text = dateLabel,
        fontSize = 12.5.sp,
        color = InkSand,
        modifier = Modifier.padding(bottom = 3.dp),
      )
    }

    val dotColor = when {
      syncing -> SandAccent
      pairing == null -> InkSand
      lastSyncedAt > 0L -> SageOk
      else -> OchreWarn
    }
    Surface(
      modifier = Modifier
        .clip(RoundedCornerShape(999.dp))
        .clickable { onTapSyncPill() },
      shape = RoundedCornerShape(999.dp),
      color = SurfaceIvory,
      border = BorderStroke(1.dp, HairlineWarm),
    ) {
      Row(
        modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp),
      ) {
        Box(
          modifier = Modifier
            .size(6.dp)
            .clip(CircleShape)
            .background(dotColor),
        )
        Text(
          text = if (syncing) "同步中" else if (pairing == null) "登录" else formatClock(lastSyncedAt).ifEmpty { "同步" },
          fontSize = 11.5.sp,
          fontWeight = FontWeight.Medium,
          color = InkStone,
        )
      }
    }
  }

  if (!hasUsageAccess) {
    Surface(
      modifier = Modifier.fillMaxWidth(),
      shape = RoundedCornerShape(26.dp),
      color = SurfaceIvory,
      border = BorderStroke(1.dp, HairlineWarm),
    ) {
      Column(
        modifier = Modifier.padding(24.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
      ) {
        HourglassEmblem(progress = 0.35f, modifier = Modifier.size(34.dp))
        Text("开启系统使用统计", fontSize = 19.sp, fontWeight = FontWeight.SemiBold, color = InkEspresso)
        Text(
          "授权后自动汇总本机屏幕时间，不常驻后台、不读消息内容。",
          fontSize = 14.sp,
          color = InkStone,
          lineHeight = 21.sp,
        )
        Button(
          onClick = onRequestUsageAccess,
          modifier = Modifier
            .fillMaxWidth()
            .height(50.dp),
          shape = RoundedCornerShape(999.dp),
          colors = ButtonDefaults.buttonColors(containerColor = InkEspresso, contentColor = SurfaceIvory),
        ) {
          Text("前往系统设置开启", fontSize = 15.sp, fontWeight = FontWeight.Medium)
        }
      }
    }
    return
  }

  val displayTotalMs = if (scopeAllDevices && mergedSummary != null) mergedSummary.activeMs else todayTotalMs
  val displayModules = remember(scopeAllDevices, mergedSummary, localModules, excludedPackages) {
    val base = if (scopeAllDevices && mergedSummary != null) mergedSummary.appModules else localModules
    if (excludedPackages.isEmpty()) base else base.filterNot { m ->
      val pat = m.primaryApp.ifBlank { m.label }.trim()
      pat in excludedPackages || m.label in excludedPackages
    }
  }
  val catBreakdown: List<Pair<String, Long>> = remember(scopeAllDevices, mergedSummary, localModules) {
    if (scopeAllDevices && mergedSummary != null && mergedSummary.categoryTotals.isNotEmpty()) {
      mergedSummary.categoryTotals
        .filter { it.durationMs > 0L }
        .sortedByDescending { it.durationMs }
        .map { it.category to it.durationMs }
    } else {
      localModules
        .groupBy { it.category }
        .mapValues { (_, list) -> list.sumOf { it.totalMs } }
        .entries
        .sortedByDescending { it.value }
        .map { it.key to it.value }
    }
  }

  // 1. Clean Unboxed Hero Directly on Canvas (compact, high-clarity, no nested boxes)
  Column(
    modifier = Modifier
      .fillMaxWidth()
      .padding(horizontal = 2.dp),
    verticalArrangement = Arrangement.spacedBy(10.dp),
  ) {
    Row(
      modifier = Modifier.fillMaxWidth(),
      horizontalArrangement = Arrangement.SpaceBetween,
      verticalAlignment = Alignment.Bottom,
    ) {
      HeroDurationText(ms = displayTotalMs)
      if (mergedSummary != null) {
        Surface(
          shape = RoundedCornerShape(999.dp),
          color = SurfacePill,
        ) {
          Row(modifier = Modifier.padding(2.dp)) {
            listOf(true to "全设备", false to "本机").forEach { (isAll, label) ->
              val active = scopeAllDevices == isAll
              Surface(
                modifier = Modifier
                  .clip(RoundedCornerShape(999.dp))
                  .clickable { onToggleScope(isAll) },
                shape = RoundedCornerShape(999.dp),
                color = if (active) SurfaceIvory else Color.Transparent,
              ) {
                Text(
                  text = label,
                  modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
                  fontSize = 11.5.sp,
                  fontWeight = if (active) FontWeight.SemiBold else FontWeight.Normal,
                  color = if (active) InkEspresso else InkSand,
                )
              }
            }
          }
        }
      }
    }

    if (scopeAllDevices && mergedSummary != null && mergedSummary.deviceTotals.size > 1) {
      Text(
        text = mergedSummary.deviceTotals.joinToString("  ·  ") { d ->
          val name = d.deviceName.ifEmpty { if (d.platform.startsWith("android")) "Android" else "电脑" }
          "$name ${formatDurationShort(d.durationMs)}"
        },
        fontSize = 12.sp,
        color = InkSand,
        maxLines = 1,
        overflow = TextOverflow.Ellipsis,
      )
    }

    if (displayTotalMs > 0L && catBreakdown.isNotEmpty()) {
      Row(
        modifier = Modifier
          .fillMaxWidth()
          .height(6.dp)
          .clip(RoundedCornerShape(999.dp))
          .background(SurfacePill),
        horizontalArrangement = Arrangement.spacedBy(2.dp),
      ) {
        catBreakdown.forEach { (cat, dur) ->
          val weight = (dur.toFloat() / displayTotalMs.toFloat()).coerceAtLeast(0.04f)
          Box(
            modifier = Modifier
              .weight(weight)
              .fillMaxHeight()
              .clip(RoundedCornerShape(999.dp))
              .background(categoryColor(cat)),
          )
        }
      }
    }
  }

  // 1.4 AI Classify "Other" chip (only in Review tab when uncategorized apps exist)
  if (catBreakdown.any { it.first == "other" && it.second >= 5 * 60_000L }) {
    Surface(
      modifier = Modifier
        .clip(RoundedCornerShape(999.dp))
        .clickable { onClassifyAI() },
      shape = RoundedCornerShape(999.dp),
      color = SandAccent.copy(alpha = 0.14f),
      border = BorderStroke(1.dp, SandAccent.copy(alpha = 0.45f)),
    ) {
      Text(
        text = "AI 归类「其他」应用",
        modifier = Modifier.padding(horizontal = 12.dp, vertical = 6.dp),
        fontSize = 12.sp,
        fontWeight = FontWeight.SemiBold,
        color = SandAccent,
      )
    }
  }

  // 1.5 Compact Today Focus Strip (top 2 tasks, directly tappable)
  TodayFocusStrip(
    plan = mergedSummary?.plan,
    onToggleTask = onTogglePlanTask,
    onOpenPlanTab = onOpenPlanTab,
    surfaceColor = SurfaceIvory,
    hairlineColor = HairlineWarm,
    inkPrimary = InkEspresso,
    inkMuted = InkSand,
    accentColor = SandAccent,
  )

  // 2. Refined Duration-Sorted Module Ranking (first screen priority; tap any row for Detail + Timeline)
  if (displayModules.isNotEmpty()) {
    val maxDur = displayModules.first().totalMs.coerceAtLeast(1L)
    val visible = if (showAllApps) displayModules else displayModules.take(6)

    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
      Row(
        modifier = Modifier
          .fillMaxWidth()
          .padding(horizontal = 2.dp),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
      ) {
        Text(
          text = "使用排行",
          fontSize = 12.5.sp,
          fontWeight = FontWeight.Medium,
          color = InkSand,
          letterSpacing = 0.4.sp,
        )
        Text("轻点查看时间轴与明细", fontSize = 11.5.sp, color = InkSand)
      }

      Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(22.dp),
        color = SurfaceIvory,
        border = BorderStroke(1.dp, HairlineWarm),
      ) {
        Column(modifier = Modifier.padding(horizontal = 16.dp, vertical = 6.dp)) {
          visible.forEachIndexed { idx, mod ->
            if (idx > 0) HorizontalDivider(color = CanvasSand)
            val ratio = (mod.totalMs.toFloat() / maxDur.toFloat()).coerceIn(0.06f, 1f)
            val catColor = categoryColor(mod.category)
            Row(
              modifier = Modifier
                .fillMaxWidth()
                .clickable { onTapModule(mod) }
                .padding(vertical = 11.dp),
              verticalAlignment = Alignment.CenterVertically,
              horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
              AppIconBox(icon = appIcon(mod.primaryApp), fallback = mod.label, tint = catColor)
              Column(
                modifier = Modifier.weight(1f),
                verticalArrangement = Arrangement.spacedBy(5.dp),
              ) {
                Row(
                  modifier = Modifier.fillMaxWidth(),
                  horizontalArrangement = Arrangement.SpaceBetween,
                  verticalAlignment = Alignment.CenterVertically,
                ) {
                  Row(
                    modifier = Modifier.weight(1f).padding(end = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                  ) {
                    Text(
                      text = mod.label,
                      fontSize = 14.5.sp,
                      fontWeight = FontWeight.Medium,
                      color = InkEspresso,
                      maxLines = 1,
                      overflow = TextOverflow.Ellipsis,
                    )
                    if (scopeAllDevices && mod.devices.size > 1) {
                      Surface(
                        shape = RoundedCornerShape(999.dp),
                        color = SurfacePill,
                      ) {
                        Text(
                          text = "${mod.devices.size}端",
                          modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                          fontSize = 10.sp,
                          fontWeight = FontWeight.Medium,
                          color = InkSand,
                        )
                      }
                    }
                  }
                  Text(
                    text = formatDurationShort(mod.totalMs),
                    fontSize = 13.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = InkStone,
                  )
                }
                Box(
                  modifier = Modifier
                    .fillMaxWidth()
                    .height(3.dp)
                    .clip(RoundedCornerShape(999.dp))
                    .background(SurfacePill),
                ) {
                  Box(
                    modifier = Modifier
                      .fillMaxWidth(ratio)
                      .fillMaxHeight()
                      .clip(RoundedCornerShape(999.dp))
                      .background(catColor),
                  )
                }
              }
            }
          }

          if (displayModules.size > 6) {
            TextButton(
              onClick = onToggleShowAll,
              modifier = Modifier.align(Alignment.CenterHorizontally),
            ) {
              Text(
                text = if (showAllApps) "收起" else "展开全部 ${displayModules.size} 个模块",
                color = SandAccent,
                fontWeight = FontWeight.Medium,
              )
            }
          }
        }
      }
    }
  }

  // 2.5 Detected Offline Gaps (pick any gap to fill in & sync across all devices)
  val offlineGaps = mergedSummary?.offlineGaps.orEmpty()
  if (offlineGaps.isNotEmpty()) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
      Row(
        modifier = Modifier
          .fillMaxWidth()
          .padding(horizontal = 2.dp),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
      ) {
        Text(
          text = "待补全的离屏时段（${offlineGaps.size} 段）",
          fontSize = 12.5.sp,
          fontWeight = FontWeight.Medium,
          color = InkSand,
        )
        Text("轻点任意一段补全", fontSize = 11.5.sp, color = InkSand)
      }

      Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(20.dp),
        color = SurfaceIvory,
        border = BorderStroke(1.dp, HairlineWarm),
      ) {
        Column(modifier = Modifier.padding(horizontal = 16.dp, vertical = 6.dp)) {
          offlineGaps.take(5).forEachIndexed { idx, gap ->
            if (idx > 0) HorizontalDivider(color = CanvasSand)
            Row(
              modifier = Modifier
                .fillMaxWidth()
                .clickable { onPickOfflineGap(gap) }
                .padding(vertical = 11.dp),
              horizontalArrangement = Arrangement.SpaceBetween,
              verticalAlignment = Alignment.CenterVertically,
            ) {
              Column(
                modifier = Modifier.weight(1f).padding(end = 8.dp),
                verticalArrangement = Arrangement.spacedBy(2.dp),
              ) {
                Text(
                  text = "${formatClock(gap.startedAt)} – ${formatClock(gap.endedAt)} · ${formatDurationShort(gap.durationMs)}",
                  fontSize = 13.5.sp,
                  fontWeight = FontWeight.Medium,
                  color = InkEspresso,
                )
                if (gap.suggestedLabel.isNotBlank()) {
                  Text(
                    text = "建议：${gap.suggestedLabel}" + if (gap.suggestedReason.isNotBlank()) " · ${gap.suggestedReason}" else "",
                    fontSize = 11.5.sp,
                    color = InkSand,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                  )
                }
              }
              Surface(
                shape = RoundedCornerShape(999.dp),
                color = SandAccent.copy(alpha = 0.14f),
              ) {
                Text(
                  text = "补全",
                  fontSize = 12.sp,
                  fontWeight = FontWeight.Medium,
                  color = SandAccent,
                  modifier = Modifier.padding(horizontal = 12.dp, vertical = 5.dp),
                )
              }
            }
          }
        }
      }
    }
  }

  // 3. Quick Offline Life Strip (neatly below the main app list)
  Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
    Text(
      text = "离屏随手记",
      fontSize = 12.5.sp,
      fontWeight = FontWeight.Medium,
      color = InkSand,
      letterSpacing = 0.4.sp,
      modifier = Modifier.padding(start = 2.dp),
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
          color = SurfaceIvory,
          border = BorderStroke(1.dp, HairlineWarm),
        ) {
          Row(
            modifier = Modifier.padding(horizontal = 13.dp, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
          ) {
            Box(
              modifier = Modifier
                .size(6.dp)
                .clip(CircleShape)
                .background(categoryColor(preset.category)),
            )
            Text(
              text = preset.label,
              fontSize = 13.sp,
              fontWeight = FontWeight.Medium,
              color = InkEspresso,
            )
          }
        }
      }
    }

    if (todayLife.isNotEmpty()) {
      Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(20.dp),
        color = SurfaceIvory,
        border = BorderStroke(1.dp, HairlineWarm),
      ) {
        Column(modifier = Modifier.padding(horizontal = 16.dp, vertical = 6.dp)) {
          todayLife.forEachIndexed { idx, entry ->
            if (idx > 0) HorizontalDivider(color = CanvasSand)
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
                    .size(7.dp)
                    .clip(CircleShape)
                    .background(categoryColor(entry.category)),
                )
                Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                  Text(entry.title, fontSize = 14.sp, fontWeight = FontWeight.Medium, color = InkEspresso)
                  Text(
                    text = "${formatClock(entry.startedAt)} – ${formatClock(entry.endedAt)} · " +
                      if (entry.synced) "已同步" else "待回传",
                    fontSize = 11.5.sp,
                    color = InkSand,
                  )
                }
              }
              Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
              ) {
                Text(
                  text = formatDurationShort(entry.endedAt - entry.startedAt),
                  fontSize = 13.sp,
                  fontWeight = FontWeight.SemiBold,
                  color = InkStone,
                )
                if (!entry.synced) {
                  Text(
                    text = "删",
                    fontSize = 12.sp,
                    color = InkSand,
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
}

@Composable
private fun SyncTab(
  pairing: PairingConfig?,
  hasUsageAccess: Boolean,
  lastSyncedAt: Long,
  lastStatus: String,
  syncing: Boolean,
  excludedPackages: Set<String>,
  todayApps: List<AppUsageSummary>,
  onSyncNow: () -> Unit,
  onCheckUpdate: () -> Unit = {},
  onAccountLogin: (serverUrl: String, password: String, deviceName: String, isTablet: Boolean) -> Unit,
  onScanQr: () -> Unit,
  onPasteCode: () -> Unit,
  onOpenAddShield: () -> Unit = {},
  onRestoreExcluded: (String) -> Unit,
  onUnpair: () -> Unit,
) {
  val fieldColors = OutlinedTextFieldDefaults.colors(
    focusedBorderColor = SandAccent,
    unfocusedBorderColor = HairlineWarm,
    focusedTextColor = InkEspresso,
    unfocusedTextColor = InkEspresso,
    focusedLabelColor = SandAccent,
    unfocusedLabelColor = InkSand,
    cursorColor = SandAccent,
  )

  Surface(
    modifier = Modifier.fillMaxWidth(),
    shape = RoundedCornerShape(24.dp),
    color = SurfaceIvory,
    border = BorderStroke(1.dp, HairlineWarm),
  ) {
    Column(
      modifier = Modifier.padding(22.dp),
      verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
      if (pairing == null) {
        var serverUrl by remember { mutableStateOf("") }
        var password by remember { mutableStateOf("") }
        var devName by remember { mutableStateOf(android.os.Build.MODEL ?: "Android") }
        var isTablet by remember { mutableStateOf(false) }

        Text("登录我的私人云服务器", fontSize = 17.sp, fontWeight = FontWeight.SemiBold, color = InkEspresso)
        Text(
          "与电脑端、平板端使用同一个服务器地址和口令登录，自动双向同步所有记录与计划。",
          fontSize = 13.sp,
          color = InkStone,
          lineHeight = 19.sp,
        )
        OutlinedTextField(
          value = serverUrl,
          onValueChange = { serverUrl = it },
          label = { Text("服务器地址") },
          singleLine = true,
          colors = fieldColors,
          shape = RoundedCornerShape(14.dp),
          modifier = Modifier.fillMaxWidth(),
        )
        OutlinedTextField(
          value = password,
          onValueChange = { password = it },
          label = { Text("同步口令") },
          singleLine = true,
          colors = fieldColors,
          visualTransformation = androidx.compose.ui.text.input.PasswordVisualTransformation(),
          shape = RoundedCornerShape(14.dp),
          modifier = Modifier.fillMaxWidth(),
        )
        OutlinedTextField(
          value = devName,
          onValueChange = { devName = it },
          label = { Text("本机设备名称") },
          singleLine = true,
          colors = fieldColors,
          shape = RoundedCornerShape(14.dp),
          modifier = Modifier.fillMaxWidth(),
        )
        Row(
          verticalAlignment = Alignment.CenterVertically,
          horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
          listOf(false to "手机", true to "平板").forEach { (tab, lbl) ->
            val sel = isTablet == tab
            Surface(
              modifier = Modifier
                .clip(RoundedCornerShape(999.dp))
                .clickable { isTablet = tab },
              shape = RoundedCornerShape(999.dp),
              color = if (sel) InkEspresso else SurfacePill,
            ) {
              Text(
                text = lbl,
                fontSize = 12.sp,
                color = if (sel) SurfaceIvory else InkEspresso,
                modifier = Modifier.padding(horizontal = 14.dp, vertical = 6.dp),
              )
            }
          }
        }
        Button(
          onClick = { onAccountLogin(serverUrl, password, devName, isTablet) },
          enabled = !syncing && serverUrl.isNotBlank() && password.isNotBlank(),
          modifier = Modifier.fillMaxWidth().height(48.dp),
          shape = RoundedCornerShape(999.dp),
          colors = ButtonDefaults.buttonColors(containerColor = InkEspresso, contentColor = SurfaceIvory),
        ) {
          Text(if (syncing) "正在登录…" else "登录并同步", fontWeight = FontWeight.Medium)
        }
        Row(
          modifier = Modifier.fillMaxWidth(),
          horizontalArrangement = Arrangement.SpaceEvenly,
          verticalAlignment = Alignment.CenterVertically,
        ) {
          TextButton(onClick = onScanQr) {
            Text("扫码配对", fontSize = 12.5.sp, color = SandAccent)
          }
          TextButton(onClick = onPasteCode) {
            Text("粘贴配对码", fontSize = 12.5.sp, color = InkStone)
          }
        }
      } else {
        Row(
          modifier = Modifier.fillMaxWidth(),
          horizontalArrangement = Arrangement.spacedBy(10.dp),
          verticalAlignment = Alignment.CenterVertically,
        ) {
          Column(
            modifier = Modifier.weight(1f),
            verticalArrangement = Arrangement.spacedBy(2.dp),
          ) {
            Text(
              text = "私人云同步中心",
              fontSize = 17.sp,
              fontWeight = FontWeight.SemiBold,
              color = InkEspresso,
              maxLines = 1,
              overflow = TextOverflow.Ellipsis,
            )
            Text(
              text = pairing.urls.firstOrNull().orEmpty(),
              fontSize = 12.sp,
              color = InkSand,
              maxLines = 1,
              overflow = TextOverflow.Ellipsis,
            )
          }
          Surface(
            shape = RoundedCornerShape(999.dp),
            color = SurfacePill,
          ) {
            Text(
              text = pairing.deviceName,
              modifier = Modifier.padding(horizontal = 11.dp, vertical = 5.dp),
              fontSize = 11.5.sp,
              fontWeight = FontWeight.Medium,
              color = InkStone,
              maxLines = 1,
              overflow = TextOverflow.Ellipsis,
            )
          }
        }

        val syncLine = if (lastSyncedAt > 0L) {
          "上次同步 ${formatClock(lastSyncedAt)} · ${lastStatus.ifEmpty { "正常" }}"
        } else {
          lastStatus.ifEmpty { "尚未完成首次同步" }
        }
        Text(syncLine, fontSize = 13.sp, color = InkStone)

        Button(
          onClick = onSyncNow,
          enabled = !syncing && hasUsageAccess,
          modifier = Modifier
            .fillMaxWidth()
            .height(48.dp),
          shape = RoundedCornerShape(999.dp),
          colors = ButtonDefaults.buttonColors(containerColor = InkEspresso, contentColor = SurfaceIvory),
        ) {
          Text(if (syncing) "正在同步…" else "立即同步云端", fontSize = 15.sp, fontWeight = FontWeight.Medium)
        }

        HorizontalDivider(color = CanvasSand)

        Row(
          modifier = Modifier.fillMaxWidth(),
          horizontalArrangement = Arrangement.SpaceBetween,
          verticalAlignment = Alignment.CenterVertically,
        ) {
          Text(
            text = "检查更新（v${BuildConfig.VERSION_NAME}）",
            fontSize = 13.5.sp,
            fontWeight = FontWeight.Medium,
            color = SandAccent,
            modifier = Modifier
              .clip(RoundedCornerShape(8.dp))
              .clickable { onCheckUpdate() }
              .padding(horizontal = 6.dp, vertical = 6.dp),
          )
          Text(
            text = "退出登录",
            fontSize = 13.5.sp,
            fontWeight = FontWeight.Medium,
            color = RustDanger,
            modifier = Modifier
              .clip(RoundedCornerShape(8.dp))
              .clickable { onUnpair() }
              .padding(horizontal = 6.dp, vertical = 6.dp),
          )
        }
      }
    }
  }

  // Quiet Privacy Blocklist Card
  Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
    Row(
      modifier = Modifier
        .fillMaxWidth()
        .padding(horizontal = 2.dp),
      horizontalArrangement = Arrangement.SpaceBetween,
      verticalAlignment = Alignment.CenterVertically,
    ) {
      Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
      ) {
        Text(
          text = "隐私屏蔽",
          fontSize = 12.5.sp,
          fontWeight = FontWeight.Medium,
          color = InkSand,
          letterSpacing = 0.4.sp,
        )
        Text("${excludedPackages.size} 项", fontSize = 12.sp, color = InkSand)
      }
      Surface(
        modifier = Modifier
          .clip(RoundedCornerShape(999.dp))
          .clickable { onOpenAddShield() },
        shape = RoundedCornerShape(999.dp),
        color = SandAccent.copy(alpha = 0.12f),
      ) {
        Text(
          text = "+ 添加",
          modifier = Modifier.padding(horizontal = 12.dp, vertical = 4.dp),
          fontSize = 12.sp,
          fontWeight = FontWeight.Medium,
          color = SandAccent,
        )
      }
    }

    Surface(
      modifier = Modifier.fillMaxWidth(),
      shape = RoundedCornerShape(24.dp),
      color = SurfaceIvory,
      border = BorderStroke(1.dp, HairlineWarm),
    ) {
      Column(modifier = Modifier.padding(horizontal = 18.dp, vertical = 10.dp)) {
        if (excludedPackages.isEmpty()) {
          Text(
            text = "暂无屏蔽应用。可在「账本」页轻点任意应用屏蔽，或点右上角「+ 添加」直接勾选；屏蔽后三端均不再展示。",
            modifier = Modifier.padding(vertical = 10.dp),
            fontSize = 13.sp,
            lineHeight = 19.sp,
            color = InkSand,
          )
        } else {
          val labelByPkg = remember(todayApps) { todayApps.associate { it.packageName to it.label } }
          excludedPackages.sorted().forEachIndexed { idx, pkg ->
            if (idx > 0) HorizontalDivider(color = CanvasSand)
            Row(
              modifier = Modifier
                .fillMaxWidth()
                .padding(vertical = 10.dp),
              horizontalArrangement = Arrangement.SpaceBetween,
              verticalAlignment = Alignment.CenterVertically,
            ) {
              Column(modifier = Modifier.weight(1f).padding(end = 10.dp)) {
                Text(
                  text = labelByPkg[pkg] ?: pkg.substringAfterLast('.'),
                  fontSize = 14.5.sp,
                  fontWeight = FontWeight.Medium,
                  color = InkEspresso,
                  maxLines = 1,
                  overflow = TextOverflow.Ellipsis,
                )
                Text(pkg, fontSize = 11.5.sp, color = InkSand, maxLines = 1, overflow = TextOverflow.Ellipsis)
              }
              Surface(
                modifier = Modifier
                  .clip(RoundedCornerShape(999.dp))
                  .clickable { onRestoreExcluded(pkg) },
                shape = RoundedCornerShape(999.dp),
                color = SurfacePill,
              ) {
                Text(
                  text = "恢复",
                  modifier = Modifier.padding(horizontal = 14.dp, vertical = 6.dp),
                  fontSize = 12.5.sp,
                  fontWeight = FontWeight.Medium,
                  color = InkStone,
                )
              }
            }
          }
        }
      }
    }
  }
}

@Composable
private fun HeroDurationText(ms: Long) {
  val totalMin = (ms / 60_000L).coerceAtLeast(0L)
  val h = totalMin / 60L
  val m = totalMin % 60L
  val annotated = buildAnnotatedString {
    if (totalMin <= 0L) {
      withStyle(SpanStyle(fontSize = 36.sp, fontWeight = FontWeight.SemiBold, color = InkEspresso)) {
        append("< 1")
      }
      withStyle(SpanStyle(fontSize = 16.sp, fontWeight = FontWeight.Normal, color = InkSand)) {
        append(" 分钟")
      }
    } else {
      if (h > 0L) {
        withStyle(SpanStyle(fontSize = 44.sp, fontWeight = FontWeight.SemiBold, color = InkEspresso, letterSpacing = (-1.5).sp)) {
          append(h.toString())
        }
        withStyle(SpanStyle(fontSize = 15.sp, fontWeight = FontWeight.Normal, color = InkSand)) {
          append(" 小时 ")
        }
      }
      if (m > 0L || h == 0L) {
        withStyle(SpanStyle(fontSize = 44.sp, fontWeight = FontWeight.SemiBold, color = InkEspresso, letterSpacing = (-1.5).sp)) {
          append(m.toString())
        }
        withStyle(SpanStyle(fontSize = 15.sp, fontWeight = FontWeight.Normal, color = InkSand)) {
          append(" 分")
        }
      }
    }
  }
  Text(text = annotated)
}

@Composable
private fun HourglassEmblem(progress: Float, modifier: Modifier = Modifier) {
  val strokeInk = InkEspresso
  val sandFill = SandAccent.copy(alpha = 0.42f)
  Canvas(modifier = modifier) {
    val w = size.width
    val h = size.height
    val stroke = Stroke(width = 1.6.dp.toPx(), cap = StrokeCap.Round, join = StrokeJoin.Round)
    val padX = w * 0.14f
    val topY = h * 0.08f
    val botY = h * 0.92f
    val midX = w * 0.5f
    val midY = h * 0.5f

    // Warm sand fill in bottom bulb
    val fillH = (botY - midY) * progress.coerceIn(0.15f, 0.9f)
    val sandTopY = botY - fillH
    val frac = (sandTopY - midY) / (botY - midY)
    val halfSpan = (midX - padX) * frac
    val sandPath = Path().apply {
      moveTo(midX - halfSpan, sandTopY)
      lineTo(midX + halfSpan, sandTopY)
      lineTo(w - padX, botY)
      lineTo(padX, botY)
      close()
    }
    drawPath(sandPath, color = sandFill)

    // Top & bottom caps
    drawLine(strokeInk, Offset(padX * 0.7f, topY), Offset(w - padX * 0.7f, topY), strokeWidth = stroke.width, cap = StrokeCap.Round)
    drawLine(strokeInk, Offset(padX * 0.7f, botY), Offset(w - padX * 0.7f, botY), strokeWidth = stroke.width, cap = StrokeCap.Round)

    // Hourglass outline
    val glass = Path().apply {
      moveTo(padX, topY)
      lineTo(w - padX, topY)
      lineTo(midX, midY)
      lineTo(w - padX, botY)
      lineTo(padX, botY)
      lineTo(midX, midY)
      close()
    }
    drawPath(glass, color = strokeInk, style = stroke)
  }
}

@Composable
private fun AppIconBox(icon: ImageBitmap?, fallback: String, tint: Color) {
  if (icon != null) {
    Image(
      bitmap = icon,
      contentDescription = null,
      modifier = Modifier
        .size(38.dp)
        .clip(RoundedCornerShape(11.dp)),
    )
  } else {
    Box(
      modifier = Modifier
        .size(38.dp)
        .clip(RoundedCornerShape(11.dp))
        .background(tint.copy(alpha = 0.14f)),
      contentAlignment = Alignment.Center,
    ) {
      Text(
        text = fallback.take(1).uppercase(),
        fontSize = 15.sp,
        fontWeight = FontWeight.SemiBold,
        color = tint,
      )
    }
  }
}

@Composable
private fun GuardrailsSettingsCard(
  onSaved: () -> Unit,
) {
  val context = LocalContext.current
  val scope = rememberCoroutineScope()
  val colors = LocalHgColors.current
  var driftLimitText by remember { mutableStateOf("60") }
  var bedtimeText by remember { mutableStateOf("00:00") }
  var proposalOwner by remember { mutableStateOf("muse_first") }
  var busy by remember { mutableStateOf(false) }

  LaunchedEffect(Unit) {
    SyncClient.fetchOrbit(context).onSuccess { snap ->
      if (snap != null) {
        driftLimitText = snap.driftLimitMin.toString()
        bedtimeText = snap.bedtime
        proposalOwner = snap.proposalOwner
      }
    }
  }

  Surface(
    modifier = Modifier.fillMaxWidth(),
    shape = RoundedCornerShape(18.dp),
    color = colors.surface,
    border = BorderStroke(1.dp, colors.hairline),
  ) {
    Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
      Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
      ) {
        Text("红线与草案策略", fontSize = 15.sp, fontWeight = FontWeight.Bold, color = colors.inkPrimary)
        Button(
          onClick = {
            if (busy) return@Button
            busy = true
            val limit = driftLimitText.toIntOrNull() ?: 60
            scope.launch {
              SyncClient.saveGuardrails(context, limit, bedtimeText, proposalOwner).onSuccess { onSaved() }
              busy = false
            }
          },
          enabled = !busy,
          shape = RoundedCornerShape(999.dp),
          contentPadding = PaddingValues(horizontal = 14.dp, vertical = 4.dp),
          colors = ButtonDefaults.buttonColors(containerColor = colors.inkPrimary, contentColor = colors.canvas),
        ) {
          Text(if (busy) "保存中…" else "保存", fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
        }
      }
      Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        OutlinedTextField(
          value = driftLimitText,
          onValueChange = { driftLimitText = it.filter { ch -> ch.isDigit() } },
          modifier = Modifier.weight(1f),
          label = { Text("刷屏上限(分)", fontSize = 11.5.sp) },
          singleLine = true,
          shape = RoundedCornerShape(12.dp),
        )
        OutlinedTextField(
          value = bedtimeText,
          onValueChange = { bedtimeText = it },
          modifier = Modifier.weight(1f),
          label = { Text("放手机时间", fontSize = 11.5.sp) },
          singleLine = true,
          shape = RoundedCornerShape(12.dp),
        )
      }
      Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        listOf("muse_first" to "Muse 优先", "builtin" to "内置立即出", "muse_only" to "只交 Muse").forEach { (key, lbl) ->
          val active = proposalOwner == key
          Surface(
            modifier = Modifier.clip(RoundedCornerShape(999.dp)).clickable { proposalOwner = key },
            shape = RoundedCornerShape(999.dp),
            color = if (active) colors.dockActiveBg else colors.canvas,
            border = BorderStroke(1.dp, if (active) colors.accent else colors.hairline),
          ) {
            Text(
              lbl,
              modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp),
              fontSize = 11.5.sp,
              color = if (active) colors.accent else colors.inkMuted,
            )
          }
        }
      }
    }
  }
}

@Composable
private fun PadNavigationRail(
  selectedTab: Int,
  onSelect: (Int) -> Unit,
  onQuickAdd: () -> Unit,
) {
  val colors = LocalHgColors.current
  Surface(
    modifier = Modifier
      .width(84.dp)
      .fillMaxHeight(),
    color = colors.surfaceWarm,
    border = BorderStroke(1.dp, colors.hairline),
  ) {
    Column(
      modifier = Modifier
        .fillMaxHeight()
        .padding(vertical = 18.dp, horizontal = 8.dp),
      horizontalAlignment = Alignment.CenterHorizontally,
      verticalArrangement = Arrangement.SpaceBetween,
    ) {
      Column(
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(14.dp),
      ) {
        Surface(
          modifier = Modifier.size(40.dp),
          shape = RoundedCornerShape(12.dp),
          color = colors.surface,
          border = BorderStroke(1.dp, colors.hairline),
        ) {
          Box(contentAlignment = Alignment.Center) {
            Text("沙", fontSize = 15.sp, fontWeight = FontWeight.Bold, color = colors.inkPrimary)
          }
        }
        Spacer(Modifier.height(4.dp))
        listOf(0 to "今天", 1 to "账本", 2 to "蓝图", 3 to "设置").forEach { (idx, label) ->
          val active = selectedTab == idx
          Column(
            modifier = Modifier
              .clip(RoundedCornerShape(12.dp))
              .clickable { onSelect(idx) }
              .padding(vertical = 6.dp, horizontal = 6.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(4.dp),
          ) {
            Box(
              modifier = Modifier
                .width(52.dp)
                .height(30.dp)
                .clip(RoundedCornerShape(15.dp))
                .background(if (active) colors.dockActiveBg else Color.Transparent),
              contentAlignment = Alignment.Center,
            ) {
              Text(
                text = when (idx) {
                  0 -> "◷"
                  1 -> "↺"
                  2 -> "◎"
                  else -> "⚙"
                },
                fontSize = 16.sp,
                color = if (active) colors.dockActiveInk else colors.dockInactiveInk,
              )
            }
            Text(
              text = label,
              fontSize = 11.5.sp,
              fontWeight = if (active) FontWeight.SemiBold else FontWeight.Medium,
              color = if (active) colors.inkPrimary else colors.inkMuted,
            )
          }
        }
      }

      Surface(
        modifier = Modifier
          .size(46.dp)
          .clip(RoundedCornerShape(14.dp))
          .clickable { onQuickAdd() },
        shape = RoundedCornerShape(14.dp),
        color = colors.inkPrimary,
      ) {
        Box(contentAlignment = Alignment.Center) {
          Text("+", fontSize = 22.sp, fontWeight = FontWeight.Medium, color = colors.canvas)
        }
      }
    }
  }
}

@Composable
private fun FloatingCapsuleDock(
  selectedTab: Int,
  needsSyncSetup: Boolean,
  onSelect: (Int) -> Unit,
  modifier: Modifier = Modifier,
) {
  val colors = LocalHgColors.current
  Surface(
    modifier = modifier
      .shadow(elevation = 10.dp, shape = RoundedCornerShape(999.dp), ambientColor = Color.Black.copy(alpha = 0.14f), spotColor = Color.Black.copy(alpha = 0.18f)),
    shape = RoundedCornerShape(999.dp),
    color = colors.dockBg,
    border = BorderStroke(1.dp, colors.hairline),
  ) {
    Row(
      modifier = Modifier.padding(horizontal = 6.dp, vertical = 6.dp),
      horizontalArrangement = Arrangement.spacedBy(4.dp),
      verticalAlignment = Alignment.CenterVertically,
    ) {
      DockItem(
        label = "今天",
        active = selectedTab == 0,
        showDot = false,
        onClick = { onSelect(0) },
      )
      DockItem(
        label = "账本",
        active = selectedTab == 1,
        showDot = false,
        onClick = { onSelect(1) },
      )
      DockItem(
        label = "蓝图",
        active = selectedTab == 2,
        showDot = false,
        onClick = { onSelect(2) },
      )
      DockItem(
        label = "设置",
        active = selectedTab == 3,
        showDot = needsSyncSetup,
        onClick = { onSelect(3) },
      )
    }
  }
}

@Composable
private fun DockItem(
  label: String,
  active: Boolean,
  showDot: Boolean,
  onClick: () -> Unit,
) {
  val colors = LocalHgColors.current
  Surface(
    modifier = Modifier
      .clip(RoundedCornerShape(999.dp))
      .clickable { onClick() },
    shape = RoundedCornerShape(999.dp),
    color = if (active) colors.dockActiveBg else Color.Transparent,
  ) {
    Row(
      modifier = Modifier.padding(horizontal = 20.dp, vertical = 10.dp),
      verticalAlignment = Alignment.CenterVertically,
      horizontalArrangement = Arrangement.Center,
    ) {
      Text(
        text = label,
        fontSize = 14.sp,
        fontWeight = if (active) FontWeight.SemiBold else FontWeight.Normal,
        color = if (active) colors.dockActiveInk else colors.dockInactiveInk,
      )
      if (showDot && !active) {
        Spacer(Modifier.width(6.dp))
        Box(
          modifier = Modifier
            .size(6.dp)
            .clip(CircleShape)
            .background(colors.accent),
        )
      }
    }
  }
}

private fun formatDurationPlain(ms: Long): String {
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

// Horological Minimalism harmonic semantic palette (aligned with web/src/categories.ts & DESIGN.md)
private fun categoryColor(cat: String): Color = when (cat) {
  "work" -> Color(0xFF3B82F6)
  "study" -> Color(0xFF10B981)
  "leisure" -> Color(0xFFE5484D)
  "social" -> Color(0xFF8B5CF6)
  "tools" -> Color(0xFF64748B)
  "sleep" -> Color(0xFF6366F1)
  "meal" -> Color(0xFFF59E0B)
  "exercise" -> Color(0xFF22C55E)
  "commute" -> Color(0xFF0EA5E9)
  "reading" -> Color(0xFF14B8A6)
  "rest" -> Color(0xFF94A3B8)
  else -> Color(0xFF71717A)
}

@Preview(name = "今天 · 暖砂版", showBackground = true, widthDp = 390, heightDp = 844)
@Composable
fun TodayTabPreview() {
  CompositionLocalProvider(LocalHgColors provides LightHgColors) {
    TodayTabPreviewBody()
  }
}

@Preview(name = "今天 · 暗夜版", showBackground = true, widthDp = 390, heightDp = 844, uiMode = Configuration.UI_MODE_NIGHT_YES)
@Composable
fun TodayTabDarkPreview() {
  CompositionLocalProvider(LocalHgColors provides DarkHgColors) {
    TodayTabPreviewBody()
  }
}

@Composable
private fun TodayTabPreviewBody() {
  val now = 1797573600000L
  val samplePairing = PairingConfig(
    urls = listOf("http://192.168.5.14:7468"),
    token = "hg_preview",
    deviceId = "dev-9pro",
    deviceName = "9pro",
    platform = "android",
    hostName = "omarchy",
  )
  val sampleModules = listOf(
    MergedAppModule(
      key = "bilibili",
      label = "哔哩哔哩",
      category = "leisure",
      primaryApp = "tv.danmaku.bili",
      totalMs = 80 * 60_000L,
      sessionCount = 4,
      devices = listOf(
        MergedDeviceTotal("dev-9pro", "9pro", "android", 52 * 60_000L),
        MergedDeviceTotal("dev-pc", "omarchy", "linux_hyprland", 28 * 60_000L),
      ),
      sessions = emptyList(),
    ),
    MergedAppModule(
      key = "vscode",
      label = "VS Code",
      category = "work",
      primaryApp = "code",
      totalMs = 64 * 60_000L,
      sessionCount = 3,
      devices = listOf(MergedDeviceTotal("dev-pc", "omarchy", "linux_hyprland", 64 * 60_000L)),
      sessions = emptyList(),
    ),
    MergedAppModule(
      key = "wechat",
      label = "微信",
      category = "social",
      primaryApp = "com.tencent.mm",
      totalMs = 28 * 60_000L,
      sessionCount = 5,
      devices = listOf(MergedDeviceTotal("dev-9pro", "9pro", "android", 28 * 60_000L)),
      sessions = emptyList(),
    ),
    MergedAppModule(
      key = "weread",
      label = "微信读书",
      category = "study",
      primaryApp = "com.tencent.weread",
      totalMs = 22 * 60_000L,
      sessionCount = 2,
      devices = listOf(MergedDeviceTotal("dev-9pro", "9pro", "android", 22 * 60_000L)),
      sessions = emptyList(),
    ),
  )
  val sampleMerged = MergedSummary(
    date = "2026-12-20",
    dayStartAt = now - 10 * 3_600_000L,
    dayEndAt = now + 14 * 3_600_000L,
    activeMs = 194 * 60_000L,
    fetchedAt = now - 5 * 60_000L,
    deviceTotals = listOf(
      MergedDeviceTotal("dev-9pro", "9pro", "android", 102 * 60_000L),
      MergedDeviceTotal("dev-pc", "omarchy", "linux_hyprland", 92 * 60_000L),
    ),
    categoryTotals = listOf(
      MergedCategoryTotal("leisure", 80 * 60_000L),
      MergedCategoryTotal("work", 64 * 60_000L),
      MergedCategoryTotal("social", 28 * 60_000L),
      MergedCategoryTotal("study", 22 * 60_000L),
    ),
    appModules = sampleModules,
  )
  val sampleLife = listOf(
    LocalLifeEntry("life-1", now - 45 * 60_000L, now - 10 * 60_000L, "exercise", "午后慢跑 5 公里", "", 540, true),
  )
  Scaffold(containerColor = CanvasSand) { inner ->
    Box(modifier = Modifier.fillMaxSize().padding(inner)) {
      Column(
        modifier = Modifier
          .fillMaxSize()
          .verticalScroll(rememberScrollState())
          .padding(horizontal = 22.dp)
          .padding(top = 20.dp, bottom = 104.dp),
        verticalArrangement = Arrangement.spacedBy(20.dp),
      ) {
        TodayTab(
          hasUsageAccess = true,
          pairing = samplePairing,
          lastSyncedAt = now - 5 * 60_000L,
          syncing = false,
          todayTotalMs = 102 * 60_000L,
          localModules = sampleModules,
          mergedSummary = sampleMerged,
          scopeAllDevices = true,
          todayLife = sampleLife,
          showAllApps = false,
          appIcon = { null },
          onToggleScope = {},
          onToggleShowAll = {},
          onTapSyncPill = {},
          onOpenPlanTab = {},
          onTogglePlanTask = {},
          onRequestUsageAccess = {},
          onPickLifePreset = {},
          onTapModule = {},
          onDeleteLife = {},
        )
      }
      FloatingCapsuleDock(
        selectedTab = 0,
        needsSyncSetup = false,
        onSelect = {},
        modifier = Modifier.align(Alignment.BottomCenter).padding(bottom = 16.dp),
      )
    }
  }
}

@Preview(name = "同步与隐私 · 暖砂版", showBackground = true, widthDp = 390, heightDp = 844)
@Composable
fun SyncTabPreview() {
  val now = 1797573600000L
  val samplePairing = PairingConfig(
    urls = listOf("http://192.168.5.14:7468"),
    token = "hg_preview",
    deviceId = "dev-9pro",
    deviceName = "9pro",
    platform = "android",
    hostName = "omarchy",
  )
  Scaffold(containerColor = CanvasSand) { inner ->
    Box(modifier = Modifier.fillMaxSize().padding(inner)) {
      Column(
        modifier = Modifier
          .fillMaxSize()
          .verticalScroll(rememberScrollState())
          .padding(horizontal = 22.dp)
          .padding(top = 20.dp, bottom = 104.dp),
        verticalArrangement = Arrangement.spacedBy(20.dp),
      ) {
        SyncTab(
          pairing = samplePairing,
          hasUsageAccess = true,
          lastSyncedAt = now - 5 * 60_000L,
          lastStatus = "已同步 24 条记录",
          syncing = false,
          excludedPackages = setOf("com.x8bit.bitwarden", "com.eg.android.AlipayGphone"),
          todayApps = emptyList(),
          onSyncNow = {},
          onAccountLogin = { _, _, _, _ -> },
          onScanQr = {},
          onPasteCode = {},
          onRestoreExcluded = {},
          onUnpair = {},
        )
      }
      FloatingCapsuleDock(
        selectedTab = 1,
        needsSyncSetup = false,
        onSelect = {},
        modifier = Modifier.align(Alignment.BottomCenter).padding(bottom = 16.dp),
      )
    }
  }
}
