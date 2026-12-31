package dev.akslcw.hourglass.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.akslcw.hourglass.data.SyncClient
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.time.LocalDate
import java.time.LocalTime
import java.time.format.DateTimeFormatter

private fun slotLabelCN(slot: String): String = when (slot) {
  "morning" -> "上午"
  "afternoon" -> "下午"
  "evening" -> "晚间"
  "flex" -> "换脑"
  "habit" -> "小格"
  "todo" -> "待办"
  else -> slot
}

private fun formatDurationCompact(ms: Long): String {
  val totalMin = (ms / 60_000L).coerceAtLeast(0L)
  val h = totalMin / 60L
  val m = totalMin % 60L
  return when {
    h > 0L && m > 0L -> "${h}h${m}m"
    h > 0L -> "${h}h"
    else -> "${m}m"
  }
}

private val SAY_INTENT_OPTIONS = listOf(
  "muse" to "@Muse",
  "change" to "变动",
  "todo" to "待办",
  "block" to "加格",
  "note" to "补记",
  "ask" to "提问",
)

private fun detectSayIntent(raw: String): Pair<String, String> {
  val t = raw.trim()
  return when {
    t.startsWith("@muse", ignoreCase = true) || t.startsWith("muse:", ignoreCase = true) || t.startsWith("muse：", ignoreCase = true) || t.startsWith("找muse", ignoreCase = true) || t.startsWith("喊muse", ignoreCase = true) ->
      "muse" to "@Muse"
    t.startsWith("待办") || t.startsWith("代办") || t.startsWith("记得") || t.startsWith("别忘了") || t.startsWith("todo", ignoreCase = true) ->
      "todo" to "待办"
    t.startsWith("加一格") || t.startsWith("加格") || t.startsWith("补一格") || t.startsWith("排一格") || t.startsWith("新增推进格") || t.startsWith("加个任务") ->
      "block" to "加格"
    t.contains("?") || t.contains("？") || listOf("够吗", "怎么样", "怎么办", "怎么排", "帮我分析", "给我建议", "复盘一下", "进度如何", "为什么").any { t.contains(it) } ->
      "ask" to "提问"
    Regex("\\d{1,2}\\s*[号日]").containsMatchIn(t) ||
      listOf(
        "明天", "后天", "下周", "跨年",
        "推迟", "顺延", "延期", "延后", "取消", "跳过", "暂停",
        "重排", "匀一下", "挪到", "挪一下", "改计划", "改天", "改期", "调一下", "调整", "换到", "帮我排",
        "缓不过来", "有事", "请假", "报备", "不学了", "不做了", "学不动", "休息", "放假", "没空", "太累", "状态不好",
        "周一", "周二", "周三", "周四", "周五", "周六", "周日", "周天",
      ).any { t.contains(it) } ->
      "change" to "变动"
    else -> "note" to "补记"
  }
}

@Composable
fun OrbitSection(
  refreshKey: Any?,
  canvasColor: Color,
  surfaceColor: Color,
  hairlineColor: Color,
  inkPrimary: Color,
  inkMuted: Color,
  accentColor: Color,
  okColor: Color = Color(0xFF10B981),
  dangerColor: Color = Color(0xFFE5484D),
  fallbackActiveMs: Long = 0L,
  onOpenReview: () -> Unit = {},
  onOpenGoals: () -> Unit = {},
  onSyncNeeded: () -> Unit = {},
) {
  val context = LocalContext.current
  val scope = rememberCoroutineScope()

  var snapshot by remember { mutableStateOf<SyncClient.OrbitSnapshot?>(null) }
  var sayText by remember { mutableStateOf("") }
  var manualIntentKey by remember { mutableStateOf<String?>(null) }
  var busy by remember { mutableStateOf(false) }
  var statusMsg by remember { mutableStateOf<String?>(null) }
  var replyText by remember { mutableStateOf<String?>(null) }
  var replyModel by remember { mutableStateOf("") }
  var closedForNight by remember { mutableStateOf(false) }
  var waitingMuse by remember { mutableStateOf(false) }
  var pollJob by remember { mutableStateOf<Job?>(null) }

  fun startMusePoll() {
    pollJob?.cancel()
    val basePropIds = snapshot?.todayProposals?.map { it.id }?.toSet() ?: emptySet()
    val baseReply = snapshot?.todayMuseReply
    val baseBrief = snapshot?.museBrief
    waitingMuse = true
    pollJob = scope.launch {
      repeat(12) {
        delay(5000L)
        val res = SyncClient.fetchOrbit(context)
        val latest = res.getOrNull()
        if (latest != null) {
          snapshot = latest
          val gotProp = latest.todayProposals.any { it.id !in basePropIds }
          val gotReply = !latest.todayMuseReply.isNullOrBlank() && latest.todayMuseReply != baseReply
          val gotBrief = !latest.museBrief.isNullOrBlank() && latest.museBrief != baseBrief
          if (gotProp || gotReply || gotBrief) {
            waitingMuse = false
            return@launch
          }
        }
      }
      waitingMuse = false
    }
  }

  fun reload() {
    scope.launch {
      SyncClient.fetchOrbit(context).onSuccess { snap ->
        snapshot = snap
      }
    }
  }

  fun optimisticToggleBlock(blockId: String, nextStatus: String) {
    val prev = snapshot ?: return
    snapshot = prev.copy(
      dailyBlocks = prev.dailyBlocks.map {
        if (it.id == blockId) it.copy(status = nextStatus) else it
      },
    )
    scope.launch {
      SyncClient.toggleDailyBlock(context, blockId, nextStatus)
        .onFailure {
          snapshot = prev
          statusMsg = it.message ?: "操作失败"
        }
    }
  }

  fun optimisticRemoveOrTriageBlock(blockId: String, newStatus: String?, req: suspend () -> Result<Unit>) {
    val prev = snapshot ?: return
    snapshot = prev.copy(
      dailyBlocks = if (newStatus == null) {
        prev.dailyBlocks.filterNot { it.id == blockId }
      } else {
        prev.dailyBlocks.map { if (it.id == blockId) it.copy(status = newStatus) else it }
      },
    )
    scope.launch {
      req().onFailure {
        snapshot = prev
        statusMsg = it.message ?: "操作失败"
      }
    }
  }

  fun optimisticCompleteTodo(todoId: String) {
    val prev = snapshot ?: return
    snapshot = prev.copy(
      unscheduledTodos = prev.unscheduledTodos.filterNot { it.id == todoId },
    )
    scope.launch {
      SyncClient.toggleDailyBlock(context, todoId, "done")
        .onFailure {
          snapshot = prev
          statusMsg = it.message ?: "操作失败"
        }
    }
  }

  LaunchedEffect(refreshKey) {
    reload()
  }

  val snap = snapshot
  if (snap == null) {
    Surface(
      modifier = Modifier.fillMaxWidth(),
      shape = RoundedCornerShape(20.dp),
      color = surfaceColor,
      border = BorderStroke(1.dp, hairlineColor),
    ) {
      Column(
        modifier = Modifier.padding(18.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
      ) {
        Text("正在连接个人轨道…", fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = inkPrimary)
        Text("登录后即可同步三端日程、待办池、红线与 23:30 对账。", fontSize = 12.5.sp, color = inkMuted)
      }
    }
    return
  }

  val nowTime = LocalTime.now()
  val isNight = (nowTime.hour == 22 && nowTime.minute >= 30) || nowTime.hour >= 23 || nowTime.hour < 4
  val actionable = snap.dailyBlocks.filter { it.status != "reported_off" }
  val doneBlocks = actionable.filter { it.status == "done" }
  val todoBlocks = actionable.filter { it.status != "done" }
  val nowBlock = todoBlocks.firstOrNull()
  val restTodos = if (todoBlocks.size > 1) todoBlocks.drop(1) else emptyList()
  val eventAnchor = snap.anchors.firstOrNull { it.kind == "event" }
  val firstProposal = snap.todayProposals.firstOrNull()
  val activeDisplayMs = if (snap.activeMs > 0L) snap.activeMs else fallbackActiveMs
  val autoIntent = detectSayIntent(sayText)
  val activeIntentKey = manualIntentKey ?: autoIntent.first
  val activeIntentLabel = SAY_INTENT_OPTIONS.firstOrNull { it.first == activeIntentKey }?.second ?: autoIntent.second

  val dateLabel = remember(snap.date) {
    runCatching {
      val d = LocalDate.parse(snap.date)
      val wd = listOf("", "周一", "周二", "周三", "周四", "周五", "周六", "周日")[d.dayOfWeek.value]
      "${d.monthValue}月${d.dayOfMonth}日 $wd"
    }.getOrDefault(snap.date)
  }

  Column(
    modifier = Modifier.fillMaxWidth(),
    verticalArrangement = Arrangement.spacedBy(12.dp),
  ) {
    // 1. Horological Summary Card (Apple Watch 3-Ring Dial + 2x2 Metrics + 04:00–04:00 Bar)
    val driftRatio = (snap.driftMin.toFloat() / snap.driftLimitMin.coerceAtLeast(1).toFloat()).coerceIn(0f, 1f)
    val taskRatio = if (actionable.isEmpty()) 0f else (doneBlocks.size.toFloat() / actionable.size.toFloat()).coerceIn(0f, 1f)
    val focusRatio = (activeDisplayMs.toFloat() / (6f * 60f * 60f * 1000f)).coerceIn(0f, 1f)
    val okGreen = okColor
    val nowMinutesSince4 = (((nowTime.hour - 4 + 24) % 24) * 60 + nowTime.minute).coerceIn(0, 1440)
    val nowFraction = (nowMinutesSince4 / 1440f).coerceIn(0.02f, 0.98f)

    Surface(
      modifier = Modifier
        .fillMaxWidth()
        .clip(RoundedCornerShape(18.dp))
        .clickable { onOpenReview() },
      shape = RoundedCornerShape(18.dp),
      color = surfaceColor,
      border = BorderStroke(1.dp, hairlineColor),
    ) {
      Column(
        modifier = Modifier.padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
      ) {
        Row(
          modifier = Modifier.fillMaxWidth(),
          verticalAlignment = Alignment.CenterVertically,
          horizontalArrangement = Arrangement.spacedBy(16.dp),
        ) {
          Canvas(modifier = Modifier.size(76.dp)) {
            val strokePx = 6.5.dp.toPx()
            val rings = listOf(
              Triple(dangerColor, driftRatio, 0f),
              Triple(okGreen, taskRatio, strokePx + 3.dp.toPx()),
              Triple(accentColor, focusRatio, (strokePx + 3.dp.toPx()) * 2f),
            )
            rings.forEach { (col, ratio, inset) ->
              val topLeft = Offset(inset + strokePx / 2f, inset + strokePx / 2f)
              val diameter = (size.minDimension - (inset * 2f) - strokePx).coerceAtLeast(8f)
              val arcSize = Size(diameter, diameter)
              drawArc(
                color = col.copy(alpha = 0.16f),
                startAngle = -90f,
                sweepAngle = 360f,
                useCenter = false,
                topLeft = topLeft,
                size = arcSize,
                style = Stroke(width = strokePx, cap = StrokeCap.Round),
              )
              drawArc(
                color = col,
                startAngle = -90f,
                sweepAngle = (ratio * 360f).coerceAtLeast(12f),
                useCenter = false,
                topLeft = topLeft,
                size = arcSize,
                style = Stroke(width = strokePx, cap = StrokeCap.Round),
              )
            }
          }

          Column(
            modifier = Modifier.weight(1f),
            verticalArrangement = Arrangement.spacedBy(8.dp),
          ) {
            Row(
              modifier = Modifier.fillMaxWidth(),
              horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
              Column(modifier = Modifier.weight(1f)) {
                Text("专注", fontSize = 11.5.sp, color = inkMuted)
                Text(formatDurationCompact(activeDisplayMs), fontSize = 15.sp, fontWeight = FontWeight.Bold, color = inkPrimary)
              }
              Column(modifier = Modifier.weight(1f)) {
                Text("推进", fontSize = 11.5.sp, color = inkMuted)
                Text("${doneBlocks.size}/${actionable.size} 格", fontSize = 15.sp, fontWeight = FontWeight.Bold, color = inkPrimary)
              }
            }
            Row(
              modifier = Modifier.fillMaxWidth(),
              horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
              Column(modifier = Modifier.weight(1f)) {
                Text("偏航", fontSize = 11.5.sp, color = inkMuted)
                Text(
                  "${snap.driftMin}/${snap.driftLimitMin}m",
                  fontSize = 15.sp,
                  fontWeight = FontWeight.Bold,
                  color = if (snap.driftExceeded) dangerColor else inkPrimary,
                )
              }
              Column(modifier = Modifier.weight(1f)) {
                Text("起床", fontSize = 11.5.sp, color = inkMuted)
                Text(
                  snap.wakeClock.ifBlank { "--:--" },
                  fontSize = 15.sp,
                  fontWeight = FontWeight.Bold,
                  color = if (snap.wakeExceeded) dangerColor else inkPrimary,
                )
              }
            }
          }
        }

        HorizontalDivider(color = hairlineColor)

        Column(verticalArrangement = Arrangement.spacedBy(5.dp)) {
          Canvas(
            modifier = Modifier
              .fillMaxWidth()
              .height(22.dp),
          ) {
            drawRoundRect(
              color = hairlineColor.copy(alpha = 0.65f),
              cornerRadius = androidx.compose.ui.geometry.CornerRadius(6.dp.toPx(), 6.dp.toPx()),
              size = size,
            )
            val fillW = (size.width * focusRatio * nowFraction).coerceAtLeast(8.dp.toPx())
            drawRoundRect(
              color = accentColor.copy(alpha = 0.85f),
              topLeft = Offset(size.width * 0.18f, 3.dp.toPx()),
              size = Size(fillW.coerceAtMost(size.width * (nowFraction - 0.18f).coerceAtLeast(0.05f)), size.height - 6.dp.toPx()),
              cornerRadius = androidx.compose.ui.geometry.CornerRadius(4.dp.toPx(), 4.dp.toPx()),
            )
            val needleX = size.width * nowFraction
            drawLine(
              color = dangerColor,
              start = Offset(needleX, -2.dp.toPx()),
              end = Offset(needleX, size.height + 2.dp.toPx()),
              strokeWidth = 2.dp.toPx(),
            )
          }
          Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
          ) {
            listOf("04", "08", "12", "16", "20", "00", "04").forEach { tick ->
              Text(tick, fontSize = 10.5.sp, color = inkMuted)
            }
          }
        }
      }
    }

    // 1.1 Single-line Status Strip (Date + Progress/Anchor + Live Drift Redline)
    Row(
      modifier = Modifier
        .fillMaxWidth()
        .padding(horizontal = 2.dp),
      horizontalArrangement = Arrangement.SpaceBetween,
      verticalAlignment = Alignment.CenterVertically,
    ) {
      Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
        Row(
          verticalAlignment = Alignment.CenterVertically,
          horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
          Text(dateLabel, fontSize = 14.sp, fontWeight = FontWeight.Bold, color = inkPrimary)
          Text("·", fontSize = 13.sp, color = inkMuted)
          when {
            actionable.isNotEmpty() -> Text(
              "已挪 ${doneBlocks.size}/${actionable.size} 格",
              fontSize = 12.5.sp,
              color = inkMuted,
            )
            eventAnchor?.passedToday == true && !eventAnchor.hasTodayScore -> Text(
              "${eventAnchor.title}已结束 · 记成绩 ›",
              fontSize = 12.5.sp,
              fontWeight = FontWeight.SemiBold,
              color = accentColor,
              modifier = Modifier.clickable { onOpenGoals() },
            )
            eventAnchor?.daysUntil != null -> Text(
              "距${eventAnchor.title} ${if (eventAnchor.daysUntil == 0) "今天" else "${eventAnchor.daysUntil} 天"}",
              fontSize = 12.5.sp,
              color = inkMuted,
            )
            else -> Text("待排格", fontSize = 12.5.sp, color = inkMuted)
          }
        }
      }

      Surface(
        shape = RoundedCornerShape(999.dp),
        color = if (snap.driftExceeded) dangerColor.copy(alpha = 0.16f) else surfaceColor,
        border = BorderStroke(1.dp, if (snap.driftExceeded) dangerColor.copy(alpha = 0.45f) else hairlineColor),
      ) {
        Text(
          text = "刷屏 ${snap.driftMin}m/${snap.driftLimitMin}m",
          modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
          fontSize = 11.5.sp,
          fontWeight = FontWeight.SemiBold,
          color = if (snap.driftExceeded) dangerColor else inkMuted,
        )
      }
    }

    // 1.4 Waiting for Muse 60s zero-traffic auto-poll indicator
    if (waitingMuse) {
      Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(14.dp),
        color = accentColor.copy(alpha = 0.10f),
        border = BorderStroke(1.dp, accentColor.copy(alpha = 0.30f)),
      ) {
        Row(
          modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
          verticalAlignment = Alignment.CenterVertically,
          horizontalArrangement = Arrangement.SpaceBetween,
        ) {
          Text(
            "已交给 Muse，正在等待响应（约 30 秒）…",
            fontSize = 12.5.sp,
            color = inkPrimary,
            modifier = Modifier.weight(1f),
          )
          Text(
            "停止",
            fontSize = 12.sp,
            fontWeight = FontWeight.SemiBold,
            color = accentColor,
            modifier = Modifier.clickable {
              pollJob?.cancel()
              waitingMuse = false
            },
          )
        }
      }
    }

    // 1.45 In-Place Today Muse Reply / Follow-up Card
    if (!snap.todayMuseReply.isNullOrBlank()) {
      Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(18.dp),
        color = accentColor.copy(alpha = 0.10f),
        border = BorderStroke(1.dp, accentColor.copy(alpha = 0.35f)),
      ) {
        Column(
          modifier = Modifier.padding(horizontal = 15.dp, vertical = 12.dp),
          verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
          Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
          ) {
            Text(
              text = "${snap.todayMuseReplyAuthor} 回信",
              fontSize = 12.sp,
              fontWeight = FontWeight.Bold,
              color = accentColor,
            )
            Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
              Text(
                text = "回复",
                fontSize = 12.sp,
                fontWeight = FontWeight.SemiBold,
                color = accentColor,
                modifier = Modifier.clickable { manualIntentKey = "muse" },
              )
              Text(
                text = "知道了",
                fontSize = 12.sp,
                color = inkMuted,
                modifier = Modifier.clickable {
                  scope.launch {
                    SyncClient.dismissMuseReply(context, "today").onSuccess {
                      snapshot = snapshot?.copy(todayMuseReply = null)
                    }
                  }
                },
              )
            }
          }
          Text(
            text = snap.todayMuseReply,
            fontSize = 13.5.sp,
            lineHeight = 20.sp,
            color = inkPrimary,
          )
        }
      }
    }

    // 1.5 Pinned Muse Commander Directive ("Muse 今日主线")
    if (!snap.museBrief.isNullOrBlank()) {
      Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(20.dp),
        color = accentColor.copy(alpha = 0.09f),
        border = BorderStroke(1.dp, accentColor.copy(alpha = 0.35f)),
      ) {
        Column(
          modifier = Modifier.padding(horizontal = 15.dp, vertical = 12.dp),
          verticalArrangement = Arrangement.spacedBy(4.dp),
        ) {
          Text(
            text = "✦ ${snap.museBriefAuthor.uppercase()} 今日主线",
            fontSize = 11.sp,
            fontWeight = FontWeight.Bold,
            color = accentColor,
          )
          Text(
            text = snap.museBrief,
            fontSize = 13.5.sp,
            lineHeight = 20.sp,
            color = inkPrimary,
          )
        }
      }
    }

    // 2. Night Reconcile Mode (auto 22:30 - 04:00)
    if (isNight && closedForNight) {
      Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(22.dp),
        color = surfaceColor,
        border = BorderStroke(1.dp, hairlineColor),
      ) {
        Column(
          modifier = Modifier
            .fillMaxWidth()
            .padding(vertical = 28.dp, horizontal = 20.dp),
          horizontalAlignment = Alignment.CenterHorizontally,
          verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
          Text("今天已收工", fontSize = 17.sp, fontWeight = FontWeight.Bold, color = inkPrimary)
          Text("明天 ${snap.wakeTargetClock} 见。", fontSize = 13.5.sp, color = inkMuted)
          if (nowTime.hour in 0..3) {
            Text("已过 ${snap.bedtime}，放下手机早点睡。", fontSize = 12.5.sp, color = dangerColor)
          }
          OutlinedButton(
            onClick = { closedForNight = false },
            shape = RoundedCornerShape(999.dp),
            border = BorderStroke(1.dp, hairlineColor),
          ) {
            Text("再看一下", fontSize = 12.sp, color = inkMuted)
          }
        }
      }
    } else if (isNight) {
      // Unfinished blocks triage
      Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(20.dp),
        color = surfaceColor,
        border = BorderStroke(1.dp, hairlineColor),
      ) {
        Column(modifier = Modifier.padding(15.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
          Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            Text("今晚对账 · ${doneBlocks.size}/${actionable.size} 格", fontSize = 13.5.sp, fontWeight = FontWeight.Bold, color = inkPrimary)
            Text("23:30 锚点", fontSize = 11.5.sp, color = inkMuted)
          }
          if (todoBlocks.isEmpty()) {
            Text("今天的推进格已全部清完。", fontSize = 13.sp, color = inkMuted)
          } else {
            val tomorrow = LocalDate.now().plusDays(1).format(DateTimeFormatter.ISO_LOCAL_DATE)
            todoBlocks.forEach { blk ->
              Column(
                modifier = Modifier
                  .fillMaxWidth()
                  .clip(RoundedCornerShape(12.dp))
                  .background(canvasColor)
                  .padding(11.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
              ) {
                Text(blk.title, fontSize = 13.5.sp, fontWeight = FontWeight.Medium, color = inkPrimary)
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                  MiniActionChip("顺延明天", hairlineColor, surfaceColor, inkPrimary) {
                    optimisticRemoveOrTriageBlock(blk.id, null) {
                      SyncClient.triageDailyBlock(context, blk.id, "carried", tomorrow)
                    }
                  }
                  MiniActionChip("报备", hairlineColor, surfaceColor, inkPrimary) {
                    optimisticRemoveOrTriageBlock(blk.id, "reported_off") {
                      SyncClient.triageDailyBlock(context, blk.id, "reported_off")
                    }
                  }
                  MiniActionChip("删掉", hairlineColor, surfaceColor, inkMuted) {
                    optimisticRemoveOrTriageBlock(blk.id, null) {
                      SyncClient.deleteDailyBlock(context, blk.id)
                    }
                  }
                }
              }
            }
          }
        }
      }

      // Truth summary card
      Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(20.dp),
        color = surfaceColor,
        border = BorderStroke(1.dp, hairlineColor),
      ) {
        Row(
          modifier = Modifier
            .fillMaxWidth()
            .padding(15.dp),
          horizontalArrangement = Arrangement.SpaceBetween,
        ) {
          Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text("全设备屏幕", fontSize = 11.5.sp, color = inkMuted)
            Text(formatDurationCompact(activeDisplayMs), fontSize = 14.5.sp, fontWeight = FontWeight.Bold, color = inkPrimary)
          }
          Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text("刷屏红线", fontSize = 11.5.sp, color = inkMuted)
            Text(
              "${snap.driftMin}/${snap.driftLimitMin}m",
              fontSize = 14.5.sp,
              fontWeight = FontWeight.Bold,
              color = if (snap.driftExceeded) dangerColor else inkPrimary,
            )
          }
          Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text("今日起床", fontSize = 11.5.sp, color = inkMuted)
            Text(
              snap.wakeClock.ifBlank { "--:--" },
              fontSize = 14.5.sp,
              fontWeight = FontWeight.Bold,
              color = if (snap.wakeExceeded) dangerColor else inkPrimary,
            )
          }
        }
      }

      if (!snap.todayReview.isNullOrBlank()) {
        Surface(
          modifier = Modifier.fillMaxWidth(),
          shape = RoundedCornerShape(20.dp),
          color = surfaceColor,
          border = BorderStroke(1.dp, hairlineColor),
        ) {
          Column(modifier = Modifier.padding(15.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text("导师对账", fontSize = 12.sp, fontWeight = FontWeight.Bold, color = inkMuted)
            Text(snap.todayReview, fontSize = 13.sp, lineHeight = 19.sp, color = inkPrimary)
          }
        }
      }

      Button(
        onClick = { closedForNight = true },
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(999.dp),
        colors = ButtonDefaults.buttonColors(containerColor = inkPrimary, contentColor = surfaceColor),
      ) {
        Text("收工", fontSize = 14.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.padding(vertical = 4.dp))
      }
    } else {
      // 3. Pending Proposal Preview Card (Morning Start / Rebalance)
      if (firstProposal != null) {
        Surface(
          modifier = Modifier.fillMaxWidth(),
          shape = RoundedCornerShape(22.dp),
          color = accentColor.copy(alpha = 0.11f),
          border = BorderStroke(1.dp, accentColor.copy(alpha = 0.45f)),
        ) {
          Column(
            modifier = Modifier.padding(15.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
          ) {
            Text(
              text = "${firstProposal.author} 草案（待确认）",
              fontSize = 12.5.sp,
              fontWeight = FontWeight.Bold,
              color = accentColor,
            )
            Text(
              text = firstProposal.summary,
              fontSize = 13.5.sp,
              lineHeight = 20.sp,
              color = inkPrimary,
            )
            if (firstProposal.previewBlocks.isNotEmpty()) {
              Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                firstProposal.previewBlocks.forEach { pb ->
                  Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                  ) {
                    Surface(
                      shape = RoundedCornerShape(999.dp),
                      color = accentColor.copy(alpha = 0.18f),
                    ) {
                      Text(
                        slotLabelCN(pb.slot),
                        modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp),
                        fontSize = 11.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = accentColor,
                      )
                    }
                    Text(
                      pb.title,
                      modifier = Modifier.weight(1f),
                      fontSize = 13.sp,
                      color = inkPrimary,
                      maxLines = 1,
                      overflow = TextOverflow.Ellipsis,
                    )
                    if (pb.targetMin > 0) {
                      Text("${pb.targetMin}m", fontSize = 11.5.sp, color = inkMuted)
                    }
                  }
                }
              }
            }
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
              Button(
                onClick = {
                  if (busy) return@Button
                  busy = true
                  scope.launch {
                    SyncClient.applyProposal(context, firstProposal.id)
                      .onSuccess {
                        statusMsg = "草案已应用到轨道"
                        reload()
                        onSyncNeeded()
                      }
                      .onFailure { statusMsg = it.message }
                    busy = false
                  }
                },
                enabled = !busy,
                shape = RoundedCornerShape(999.dp),
                contentPadding = PaddingValues(horizontal = 16.dp, vertical = 7.dp),
                colors = ButtonDefaults.buttonColors(containerColor = accentColor, contentColor = Color.White),
              ) {
                Text("确认并应用", fontSize = 12.5.sp, fontWeight = FontWeight.SemiBold)
              }
              OutlinedButton(
                onClick = {
                  if (busy) return@OutlinedButton
                  busy = true
                  scope.launch {
                    SyncClient.rejectProposal(context, firstProposal.id).onSuccess { reload() }
                    busy = false
                  }
                },
                enabled = !busy,
                shape = RoundedCornerShape(999.dp),
                contentPadding = PaddingValues(horizontal = 14.dp, vertical = 7.dp),
                border = BorderStroke(1.dp, hairlineColor),
              ) {
                Text("暂不", fontSize = 12.5.sp, color = inkMuted)
              }
            }
          }
        }
      }

      // 4. Elevated "现在" Focus Card (or Empty-State "帮我排今天")
      if (nowBlock != null) {
        Surface(
          modifier = Modifier.fillMaxWidth(),
          shape = RoundedCornerShape(22.dp),
          color = surfaceColor,
          border = BorderStroke(1.dp, hairlineColor),
        ) {
          Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Row(
              modifier = Modifier.fillMaxWidth(),
              horizontalArrangement = Arrangement.SpaceBetween,
              verticalAlignment = Alignment.CenterVertically,
            ) {
              Surface(
                shape = RoundedCornerShape(999.dp),
                color = accentColor.copy(alpha = 0.14f),
              ) {
                Text(
                  text = slotLabelCN(nowBlock.slot),
                  modifier = Modifier.padding(horizontal = 9.dp, vertical = 3.dp),
                  fontSize = 11.5.sp,
                  fontWeight = FontWeight.Bold,
                  color = accentColor,
                )
              }
              if (nowBlock.targetMin > 0) {
                Text(
                  text = if (nowBlock.actualMin > 0) "已投入 ${nowBlock.actualMin}m / ${nowBlock.targetMin}m" else "${nowBlock.targetMin}m",
                  fontSize = 12.sp,
                  color = inkMuted,
                )
              }
            }
            Text(nowBlock.title, fontSize = 18.sp, fontWeight = FontWeight.Bold, color = inkPrimary, lineHeight = 24.sp)
            if (nowBlock.note.isNotBlank()) {
              Text(nowBlock.note, fontSize = 12.5.sp, color = inkMuted)
            }
            if (nowBlock.targetMin > 0) {
              val pct = (nowBlock.actualMin.toFloat() / nowBlock.targetMin.toFloat()).coerceIn(0f, 1f)
              Box(
                modifier = Modifier
                  .fillMaxWidth()
                  .height(5.dp)
                  .clip(RoundedCornerShape(999.dp))
                  .background(canvasColor),
              ) {
                Box(
                  modifier = Modifier
                    .fillMaxWidth(pct)
                    .height(5.dp)
                    .clip(RoundedCornerShape(999.dp))
                    .background(accentColor),
                )
              }
            }
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
              Button(
                onClick = { optimisticToggleBlock(nowBlock.id, "done") },
                shape = RoundedCornerShape(999.dp),
                contentPadding = PaddingValues(horizontal = 16.dp, vertical = 6.dp),
                colors = ButtonDefaults.buttonColors(containerColor = inkPrimary, contentColor = surfaceColor),
              ) {
                Text("完成", fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
              }
              OutlinedButton(
                onClick = { sayText = "挪一下「${nowBlock.title}」：" },
                shape = RoundedCornerShape(999.dp),
                contentPadding = PaddingValues(horizontal = 14.dp, vertical = 6.dp),
                border = BorderStroke(1.dp, hairlineColor),
              ) {
                Text("有变动", fontSize = 12.5.sp, color = inkMuted)
              }
            }
          }
        }
      } else if (firstProposal == null) {
        Surface(
          modifier = Modifier.fillMaxWidth(),
          shape = RoundedCornerShape(22.dp),
          color = surfaceColor,
          border = BorderStroke(1.dp, hairlineColor),
        ) {
          Column(modifier = Modifier.padding(18.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(
              text = if (actionable.isNotEmpty()) "今天 ${actionable.size} 格已全部完成" else "今天还没有排推进格",
              fontSize = 15.5.sp,
              fontWeight = FontWeight.Bold,
              color = inkPrimary,
            )
            Text(
              text = if (actionable.isNotEmpty()) "剩下的时间放心休息，23:30 见。" else "从当前阶段计划切出弹性推进格，确认后再开始。",
              fontSize = 13.sp,
              color = inkMuted,
            )
            if (actionable.isEmpty()) {
              Button(
                onClick = {
                  if (busy) return@Button
                  busy = true
                  scope.launch {
                    SyncClient.planDay(context, snap.date)
                      .onSuccess {
                        statusMsg = "已生成草案，请确认"
                        reload()
                      }
                      .onFailure { statusMsg = it.message }
                    busy = false
                  }
                },
                enabled = !busy,
                shape = RoundedCornerShape(999.dp),
                colors = ButtonDefaults.buttonColors(containerColor = accentColor, contentColor = Color.White),
              ) {
                Text(if (busy) "生成中…" else "帮我排今天", fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
              }
            }
          }
        }
      }

      // 5. Compact Remaining & Done Blocks
      if (restTodos.isNotEmpty() || doneBlocks.isNotEmpty()) {
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
          (restTodos + doneBlocks).forEach { blk ->
            val isDone = blk.status == "done"
            Surface(
              modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(16.dp))
                .clickable {
                  val next = if (isDone) "todo" else "done"
                  optimisticToggleBlock(blk.id, next)
                },
              shape = RoundedCornerShape(16.dp),
              color = surfaceColor,
              border = BorderStroke(1.dp, hairlineColor),
            ) {
              Row(
                modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(9.dp),
              ) {
                Surface(
                  modifier = Modifier.size(18.dp),
                  shape = RoundedCornerShape(5.dp),
                  color = if (isDone) accentColor else Color.Transparent,
                  border = BorderStroke(1.5.dp, if (isDone) accentColor else inkMuted.copy(alpha = 0.5f)),
                ) {
                  Box(contentAlignment = Alignment.Center) {
                    if (isDone) Text("✓", fontSize = 11.sp, fontWeight = FontWeight.Bold, color = Color.White)
                  }
                }
                Text(slotLabelCN(blk.slot), fontSize = 11.sp, fontWeight = FontWeight.SemiBold, color = inkMuted)
                Text(
                  blk.title,
                  modifier = Modifier.weight(1f),
                  fontSize = 13.5.sp,
                  color = if (isDone) inkMuted else inkPrimary,
                  textDecoration = if (isDone) TextDecoration.LineThrough else TextDecoration.None,
                  maxLines = 1,
                  overflow = TextOverflow.Ellipsis,
                )
                if (blk.targetMin > 0) {
                  Text("${blk.targetMin}m", fontSize = 11.5.sp, color = inkMuted)
                }
              }
            }
          }
        }
      }

      // 6. Unscheduled Todo Pool (for Muse to slot into free time)
      if (snap.unscheduledTodos.isNotEmpty()) {
        Surface(
          modifier = Modifier.fillMaxWidth(),
          shape = RoundedCornerShape(20.dp),
          color = surfaceColor,
          border = BorderStroke(1.dp, hairlineColor),
        ) {
          Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
              Text("待办池（${snap.unscheduledTodos.size}）", fontSize = 13.sp, fontWeight = FontWeight.Bold, color = inkPrimary)
              Text("Muse 会排进空闲时间", fontSize = 11.sp, color = inkMuted)
            }
            snap.unscheduledTodos.forEach { todo ->
              Row(
                modifier = Modifier
                  .fillMaxWidth()
                  .clip(RoundedCornerShape(10.dp))
                  .clickable { optimisticCompleteTodo(todo.id) }
                  .padding(vertical = 5.dp, horizontal = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(9.dp),
              ) {
                Box(
                  modifier = Modifier
                    .size(16.dp)
                    .clip(RoundedCornerShape(4.dp))
                    .background(Color.Transparent),
                ) {
                  Surface(
                    modifier = Modifier.size(16.dp),
                    shape = RoundedCornerShape(4.dp),
                    color = Color.Transparent,
                    border = BorderStroke(1.4.dp, inkMuted.copy(alpha = 0.55f)),
                  ) {}
                }
                Text(todo.title, fontSize = 13.5.sp, color = inkPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
              }
            }
          }
        }
      }

      // 7. 1-line Mirror Row -> Jumps to Review tab
      Surface(
        modifier = Modifier
          .fillMaxWidth()
          .clip(RoundedCornerShape(18.dp))
          .clickable { onOpenReview() },
        shape = RoundedCornerShape(18.dp),
        color = surfaceColor,
        border = BorderStroke(1.dp, hairlineColor),
      ) {
        Row(
          modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 15.dp, vertical = 12.dp),
          verticalAlignment = Alignment.CenterVertically,
          horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
          Text("今日概况", fontSize = 12.5.sp, color = inkMuted)
          Text(formatDurationCompact(activeDisplayMs), fontSize = 13.5.sp, fontWeight = FontWeight.Bold, color = inkPrimary)
          if (snap.wakeClock.isNotBlank()) {
            Text(
              text = if (snap.wakeExceeded && snap.wakeLateMin > 0) "起床 ${snap.wakeClock}（晚 ${snap.wakeLateMin}m）" else "起床 ${snap.wakeClock}",
              fontSize = 12.sp,
              color = if (snap.wakeExceeded) dangerColor else inkMuted,
            )
          }
          Spacer(Modifier.weight(1f))
          Text("›", fontSize = 18.sp, color = inkMuted)
        }
      }
    }

    // 8. Inline Mentor Reply (when user asked a question via Say bar)
    if (!replyText.isNullOrBlank()) {
      Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(18.dp),
        color = surfaceColor,
        border = BorderStroke(1.dp, accentColor.copy(alpha = 0.4f)),
      ) {
        Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
          Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            Text("导师回复" + if (replyModel.isNotBlank()) " · $replyModel" else "", fontSize = 11.5.sp, fontWeight = FontWeight.Bold, color = accentColor)
            Text("关闭", fontSize = 11.5.sp, color = inkMuted, modifier = Modifier.clickable { replyText = null })
          }
          Text(replyText!!, fontSize = 13.sp, lineHeight = 19.sp, color = inkPrimary)
        }
      }
    }

    // 9. Single Unified "说一句" Input Bar
    Surface(
      modifier = Modifier.fillMaxWidth(),
      shape = RoundedCornerShape(22.dp),
      color = surfaceColor,
      border = BorderStroke(1.dp, hairlineColor),
    ) {
      Column(modifier = Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        OutlinedTextField(
          value = sayText,
          onValueChange = {
            sayText = it
            if (it.isBlank()) manualIntentKey = null
          },
          modifier = Modifier.fillMaxWidth(),
          placeholder = {
            Text(
              if (activeIntentKey == "muse") "直达 Muse…（约 30 秒内唤醒亲自重排）" else "说一句…（或点下方 @Muse 呼叫主帅）",
              fontSize = 13.sp,
              color = inkMuted,
            )
          },
          singleLine = true,
          shape = RoundedCornerShape(14.dp),
          colors = OutlinedTextFieldDefaults.colors(
            focusedTextColor = inkPrimary,
            unfocusedTextColor = inkPrimary,
            focusedContainerColor = canvasColor,
            unfocusedContainerColor = canvasColor,
            focusedBorderColor = accentColor,
            unfocusedBorderColor = hairlineColor,
            cursorColor = accentColor,
          ),
        )
        Row(
          modifier = Modifier.fillMaxWidth(),
          verticalAlignment = Alignment.CenterVertically,
          horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
          val isMuseMode = activeIntentKey == "muse"
          Surface(
            modifier = Modifier
              .clip(RoundedCornerShape(999.dp))
              .clickable {
                manualIntentKey = if (manualIntentKey == "muse") null else "muse"
              },
            shape = RoundedCornerShape(999.dp),
            color = if (isMuseMode) accentColor else canvasColor,
            border = BorderStroke(1.dp, if (isMuseMode) accentColor else hairlineColor),
          ) {
            Text(
              text = if (isMuseMode) "✦ @Muse 直达" else "@Muse",
              modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
              fontSize = 11.sp,
              fontWeight = FontWeight.Bold,
              color = if (isMuseMode) Color.White else inkMuted,
            )
          }
          if (sayText.isNotBlank() && !isMuseMode) {
            Surface(
              modifier = Modifier
                .clip(RoundedCornerShape(999.dp))
                .clickable {
                  val idx = SAY_INTENT_OPTIONS.indexOfFirst { it.first == activeIntentKey }
                  val next = SAY_INTENT_OPTIONS[(idx + 1).mod(SAY_INTENT_OPTIONS.size)]
                  manualIntentKey = next.first
                },
              shape = RoundedCornerShape(999.dp),
              color = accentColor.copy(alpha = 0.14f),
              border = BorderStroke(1.dp, accentColor.copy(alpha = 0.28f)),
            ) {
              Text(
                if (manualIntentKey != null) "已选：$activeIntentLabel ↻" else "AI 自动（$activeIntentLabel）↻",
                modifier = Modifier.padding(horizontal = 9.dp, vertical = 4.dp),
                fontSize = 11.sp,
                fontWeight = FontWeight.SemiBold,
                color = accentColor,
              )
            }
          }
          if (!statusMsg.isNullOrBlank()) {
            Text(
              statusMsg!!,
              modifier = Modifier.weight(1f),
              fontSize = 11.5.sp,
              color = accentColor,
              maxLines = 1,
              overflow = TextOverflow.Ellipsis,
            )
          } else {
            Spacer(Modifier.weight(1f))
          }
          Button(
            onClick = {
              if (busy || sayText.isBlank()) return@Button
              busy = true
              val txt = sayText
              val intent = manualIntentKey ?: "auto"
              scope.launch {
                SyncClient.say(context, txt, intent, snap.date, scope = "today")
                  .onSuccess { res ->
                    sayText = ""
                    manualIntentKey = null
                    if (res.reply.isNotBlank()) {
                      replyText = res.reply
                      replyModel = res.model
                    }
                    if (res.message.isNotBlank()) {
                      statusMsg = res.message
                    }
                    reload()
                    if (intent == "muse" || intent == "change" || res.intent == "muse" || res.intent == "change") {
                      startMusePoll()
                    }
                  }
                  .onFailure { statusMsg = it.message }
                busy = false
              }
            },
            enabled = !busy && sayText.isNotBlank(),
            shape = RoundedCornerShape(999.dp),
            contentPadding = PaddingValues(horizontal = 16.dp, vertical = 6.dp),
            colors = ButtonDefaults.buttonColors(containerColor = inkPrimary, contentColor = surfaceColor),
          ) {
            Text(if (busy) "处理中…" else "发送", fontSize = 12.5.sp, fontWeight = FontWeight.SemiBold)
          }
        }
      }
    }
  }
}

@Composable
private fun MiniActionChip(
  label: String,
  borderColor: Color,
  bgColor: Color,
  textColor: Color,
  onClick: () -> Unit,
) {
  Surface(
    modifier = Modifier
      .clip(RoundedCornerShape(999.dp))
      .clickable { onClick() },
    shape = RoundedCornerShape(999.dp),
    color = bgColor,
    border = BorderStroke(1.dp, borderColor),
  ) {
    Text(
      label,
      modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
      fontSize = 11.5.sp,
      fontWeight = FontWeight.Medium,
      color = textColor,
    )
  }
}
