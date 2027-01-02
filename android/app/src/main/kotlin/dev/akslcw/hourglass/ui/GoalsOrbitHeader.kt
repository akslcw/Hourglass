package dev.akslcw.hourglass.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.akslcw.hourglass.data.SyncClient
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

@Composable
fun GoalsOrbitHeader(
  refreshKey: Any?,
  canvasColor: Color,
  surfaceColor: Color,
  hairlineColor: Color,
  inkPrimary: Color,
  inkMuted: Color,
  accentColor: Color,
  dangerColor: Color = Color(0xFFE5484D),
  onChanged: () -> Unit = {},
) {
  val context = LocalContext.current
  val scope = rememberCoroutineScope()

  var snapshot by remember { mutableStateOf<SyncClient.OrbitSnapshot?>(null) }
  var composerOpen by remember { mutableStateOf(false) }
  var goalText by remember { mutableStateOf("") }
  var busy by remember { mutableStateOf(false) }
  var msg by remember { mutableStateOf<String?>(null) }
  var showClearConfirm by remember { mutableStateOf(false) }
  var waitingMuse by remember { mutableStateOf(false) }
  var pollJob by remember { mutableStateOf<Job?>(null) }

  fun reload() {
    scope.launch {
      SyncClient.fetchOrbit(context).onSuccess { snap ->
        snapshot = snap
      }
    }
  }

  fun startMusePoll() {
    pollJob?.cancel()
    val basePropIds = snapshot?.blueprintProposals?.map { it.id }?.toSet() ?: emptySet()
    val baseReply = snapshot?.blueprintMuseReply
    waitingMuse = true
    pollJob = scope.launch {
      for (tick in 0 until 24) {
        delay(if (tick < 12) 5000L else 10000L)
        val latest = SyncClient.fetchOrbit(context).getOrNull()
        if (latest != null) {
          snapshot = latest
          val gotProp = latest.blueprintProposals.any { it.id !in basePropIds }
          val gotReply = !latest.blueprintMuseReply.isNullOrBlank() && latest.blueprintMuseReply != baseReply
          if (gotProp || gotReply) {
            waitingMuse = false
            return@launch
          }
        }
      }
      waitingMuse = false
    }
  }

  LaunchedEffect(refreshKey) {
    reload()
  }

  val fieldColors = OutlinedTextFieldDefaults.colors(
    focusedTextColor = inkPrimary,
    unfocusedTextColor = inkPrimary,
    focusedContainerColor = canvasColor,
    unfocusedContainerColor = canvasColor,
    focusedBorderColor = accentColor,
    unfocusedBorderColor = hairlineColor,
    cursorColor = accentColor,
  )

  val snap = snapshot
  val blueprintProposals = snap?.blueprintProposals ?: emptyList()
  val blueprintReply = snap?.blueprintMuseReply
  val eventAnchors = snap?.anchors?.filter { it.kind == "event" } ?: emptyList()

  Column(
    modifier = Modifier.fillMaxWidth(),
    verticalArrangement = Arrangement.spacedBy(12.dp),
  ) {
    // 1. Compact Collapsible "定/改目标（交给 Muse）" Trigger Bar
    Surface(
      modifier = Modifier.fillMaxWidth(),
      shape = RoundedCornerShape(18.dp),
      color = surfaceColor,
      border = BorderStroke(1.dp, hairlineColor),
    ) {
      Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Row(
          modifier = Modifier
            .fillMaxWidth()
            .clickable { composerOpen = !composerOpen },
          horizontalArrangement = Arrangement.SpaceBetween,
          verticalAlignment = Alignment.CenterVertically,
        ) {
          Column {
            Text("定 / 改目标（交给 Muse）", fontSize = 14.5.sp, fontWeight = FontWeight.Bold, color = inkPrimary)
            Text("就地生成并确认新蓝图，无需跳回「今天」", fontSize = 11.5.sp, color = inkMuted)
          }
          Text(
            text = if (composerOpen) "收起" else "展开",
            fontSize = 12.5.sp,
            fontWeight = FontWeight.SemiBold,
            color = accentColor,
          )
        }

        if (composerOpen) {
          OutlinedTextField(
            value = goalText,
            onValueChange = { goalText = it },
            modifier = Modifier.fillMaxWidth(),
            minLines = 2,
            placeholder = {
              Text("例如：3个月冲刺省考 + 后端项目，每周日模考…", fontSize = 12.5.sp, color = inkMuted)
            },
            shape = RoundedCornerShape(12.dp),
            colors = fieldColors,
          )
          if (!msg.isNullOrBlank()) {
            Text(msg!!, fontSize = 12.sp, color = accentColor)
          }
          Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalAlignment = Alignment.CenterVertically,
          ) {
            TextButton(
              onClick = { showClearConfirm = true },
              enabled = !busy,
              contentPadding = PaddingValues(horizontal = 6.dp, vertical = 4.dp),
            ) {
              Text("清空旧目标", fontSize = 12.sp, color = dangerColor)
            }
            Spacer(Modifier.weight(1f))
            OutlinedButton(
              onClick = {
                if (busy || goalText.isBlank()) return@OutlinedButton
                busy = true
                val t = goalText
                scope.launch {
                  SyncClient.generateGoalBlueprint(context, t, immediate = true)
                    .onSuccess { m ->
                      goalText = ""
                      composerOpen = false
                      msg = m
                      reload()
                      onChanged()
                    }
                    .onFailure { msg = it.message }
                  busy = false
                }
              },
              enabled = !busy && goalText.isNotBlank(),
              shape = RoundedCornerShape(999.dp),
              contentPadding = PaddingValues(horizontal = 12.dp, vertical = 6.dp),
              border = BorderStroke(1.dp, hairlineColor),
            ) {
              Text("立即出蓝图", fontSize = 12.sp, color = inkPrimary)
            }
            Button(
              onClick = {
                if (busy || goalText.isBlank()) return@Button
                busy = true
                val t = goalText
                scope.launch {
                  SyncClient.generateGoalBlueprint(context, t, immediate = false)
                    .onSuccess { m ->
                      goalText = ""
                      composerOpen = false
                      msg = m
                      reload()
                      startMusePoll()
                    }
                    .onFailure { msg = it.message }
                  busy = false
                }
              },
              enabled = !busy && goalText.isNotBlank(),
              shape = RoundedCornerShape(999.dp),
              contentPadding = PaddingValues(horizontal = 14.dp, vertical = 6.dp),
              colors = ButtonDefaults.buttonColors(containerColor = accentColor, contentColor = Color.White),
            ) {
              Text(if (busy) "发送中…" else "交给 Muse", fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
            }
          }
        }
      }
    }

    // 2. Waiting for Muse 60s Auto-Poll Indicator
    if (waitingMuse) {
      Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(14.dp),
        color = accentColor.copy(alpha = 0.10f),
        border = BorderStroke(1.dp, accentColor.copy(alpha = 0.30f)),
      ) {
        Row(
          modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
          horizontalArrangement = Arrangement.SpaceBetween,
          verticalAlignment = Alignment.CenterVertically,
        ) {
          Text(
            "已交给 Muse，正在等待蓝图响应（约 30 秒）…",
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

    // 3. In-Place Blueprint Muse Reply / Follow-up Card
    if (!blueprintReply.isNullOrBlank()) {
      Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(18.dp),
        color = accentColor.copy(alpha = 0.10f),
        border = BorderStroke(1.dp, accentColor.copy(alpha = 0.35f)),
      ) {
        Column(modifier = Modifier.padding(15.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
          Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
          ) {
            Text(
              "${snap?.blueprintMuseReplyAuthor ?: "Muse"} 蓝图追问 / 回信",
              fontSize = 12.5.sp,
              fontWeight = FontWeight.Bold,
              color = accentColor,
            )
            Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
              Text(
                "就地回复",
                fontSize = 12.sp,
                fontWeight = FontWeight.SemiBold,
                color = accentColor,
                modifier = Modifier.clickable { composerOpen = true },
              )
              Text(
                "知道了",
                fontSize = 12.sp,
                color = inkMuted,
                modifier = Modifier.clickable {
                  scope.launch {
                    SyncClient.dismissMuseReply(context, "blueprint").onSuccess {
                      snapshot = snapshot?.copy(blueprintMuseReply = null)
                    }
                  }
                },
              )
            }
          }
          Text(blueprintReply, fontSize = 13.5.sp, lineHeight = 20.sp, color = inkPrimary)
        }
      }
    }

    // 4. In-Place Blueprint Proposals (Preview + Apply / Reject right here!)
    blueprintProposals.forEach { prop ->
      Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(18.dp),
        color = surfaceColor,
        border = BorderStroke(1.dp, accentColor.copy(alpha = 0.45f)),
      ) {
        Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
          Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
          ) {
            Text("待确认新阶段蓝图", fontSize = 14.5.sp, fontWeight = FontWeight.Bold, color = inkPrimary)
            Text("来自 ${prop.author}", fontSize = 11.5.sp, color = inkMuted)
          }
          if (prop.summary.isNotBlank()) {
            Text(prop.summary, fontSize = 12.5.sp, color = inkMuted)
          }
          if (!prop.blueprintTitle.isNullOrBlank()) {
            Column(
              modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(12.dp))
                .background(canvasColor)
                .padding(12.dp),
              verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
              Text(prop.blueprintTitle, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = inkPrimary)
              if (!prop.blueprintGuardrail.isNullOrBlank()) {
                Text(prop.blueprintGuardrail, fontSize = 12.sp, color = inkMuted)
              }
              prop.blueprintTasks.forEachIndexed { idx, t ->
                Row(
                  modifier = Modifier.fillMaxWidth(),
                  horizontalArrangement = Arrangement.spacedBy(8.dp),
                  verticalAlignment = Alignment.CenterVertically,
                ) {
                  Text(
                    t.code.ifBlank { "T${idx + 1}" },
                    fontSize = 11.5.sp,
                    fontWeight = FontWeight.Bold,
                    color = accentColor,
                  )
                  Text(
                    t.title,
                    fontSize = 12.5.sp,
                    color = inkPrimary,
                    modifier = Modifier.weight(1f),
                  )
                  if (t.targetDailyMin > 0) {
                    Text("${t.targetDailyMin}m/天", fontSize = 11.5.sp, color = inkMuted)
                  }
                }
              }
            }
          }
          Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.End,
            verticalAlignment = Alignment.CenterVertically,
          ) {
            OutlinedButton(
              onClick = {
                if (busy) return@OutlinedButton
                busy = true
                scope.launch {
                  SyncClient.rejectProposal(context, prop.id).onSuccess { reload() }
                  busy = false
                }
              },
              enabled = !busy,
              shape = RoundedCornerShape(999.dp),
              border = BorderStroke(1.dp, hairlineColor),
              contentPadding = PaddingValues(horizontal = 14.dp, vertical = 6.dp),
            ) {
              Text("暂不", fontSize = 12.sp, color = inkMuted)
            }
            Spacer(Modifier.padding(horizontal = 4.dp))
            Button(
              onClick = {
                if (busy) return@Button
                busy = true
                scope.launch {
                  SyncClient.applyProposal(context, prop.id).onSuccess {
                    reload()
                    onChanged()
                  }
                  busy = false
                }
              },
              enabled = !busy,
              shape = RoundedCornerShape(999.dp),
              colors = ButtonDefaults.buttonColors(containerColor = accentColor, contentColor = Color.White),
              contentPadding = PaddingValues(horizontal = 16.dp, vertical = 6.dp),
            ) {
              Text("确认应用新蓝图", fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
            }
          }
        }
      }
    }

    // 5. Hard Event Anchors Strip (Countdown & Quick Visibility)
    if (eventAnchors.isNotEmpty()) {
      Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(18.dp),
        color = surfaceColor,
        border = BorderStroke(1.dp, hairlineColor),
      ) {
        Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
          Text("硬锚点倒计时", fontSize = 13.5.sp, fontWeight = FontWeight.Bold, color = inkPrimary)
          eventAnchors.forEach { a ->
            Row(
              modifier = Modifier.fillMaxWidth(),
              horizontalArrangement = Arrangement.SpaceBetween,
              verticalAlignment = Alignment.CenterVertically,
            ) {
              Text(a.title, fontSize = 13.5.sp, fontWeight = FontWeight.Medium, color = inkPrimary)
              val cd = when (val d = a.daysUntil) {
                null -> a.timeOfDay
                0 -> "今天 ${a.timeOfDay}"
                else -> "${d} 天后 · ${a.timeOfDay}"
              }
              Text(cd, fontSize = 12.5.sp, fontWeight = FontWeight.SemiBold, color = accentColor)
            }
          }
        }
      }
    }
  }

  if (showClearConfirm) {
    AlertDialog(
      onDismissRequest = { showClearConfirm = false },
      containerColor = surfaceColor,
      title = { Text("清空当前目标？", color = inkPrimary, fontWeight = FontWeight.Bold) },
      text = {
        Text(
          "将清空当前阶段蓝图、推进格、草案与硬事件锚点；作息节点与历史时间记录会保留。",
          fontSize = 13.sp,
          color = inkMuted,
        )
      },
      confirmButton = {
        Button(
          onClick = {
            showClearConfirm = false
            busy = true
            scope.launch {
              SyncClient.clearGoals(context, includeEventAnchors = true, includeTodos = false)
                .onSuccess {
                  msg = "已清空旧目标"
                  reload()
                  onChanged()
                }
                .onFailure { msg = it.message }
              busy = false
            }
          },
          colors = ButtonDefaults.buttonColors(containerColor = dangerColor, contentColor = Color.White),
        ) {
          Text("确认清空")
        }
      },
      dismissButton = {
        TextButton(onClick = { showClearConfirm = false }) {
          Text("取消", color = inkMuted)
        }
      },
    )
  }
}
