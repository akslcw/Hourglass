package dev.akslcw.hourglass.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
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
  dangerColor: Color = Color(0xFFB84A39),
  onChanged: () -> Unit = {},
) {
  val context = LocalContext.current
  val scope = rememberCoroutineScope()

  var snapshot by remember { mutableStateOf<SyncClient.OrbitSnapshot?>(null) }
  var goalText by remember { mutableStateOf("") }
  var driftLimitText by remember { mutableStateOf("60") }
  var bedtimeText by remember { mutableStateOf("00:00") }
  var proposalOwner by remember { mutableStateOf("muse_first") }
  var busy by remember { mutableStateOf(false) }
  var msg by remember { mutableStateOf<String?>(null) }
  var showClearConfirm by remember { mutableStateOf(false) }

  fun reload() {
    scope.launch {
      SyncClient.fetchOrbit(context).onSuccess { snap ->
        snapshot = snap
        if (snap != null) {
          driftLimitText = snap.driftLimitMin.toString()
          bedtimeText = snap.bedtime
          proposalOwner = snap.proposalOwner
        }
      }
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

  Column(
    modifier = Modifier.fillMaxWidth(),
    verticalArrangement = Arrangement.spacedBy(12.dp),
  ) {
    // 1. One-sentence Goal Generator
    Surface(
      modifier = Modifier.fillMaxWidth(),
      shape = RoundedCornerShape(20.dp),
      color = surfaceColor,
      border = BorderStroke(1.dp, hairlineColor),
    ) {
      Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Text("一句话定目标", fontSize = 15.sp, fontWeight = FontWeight.Bold, color = inkPrimary)
        Text("说清方向，自动生成阶段蓝图、锚点与推进格草案。", fontSize = 12.sp, color = inkMuted)
        OutlinedTextField(
          value = goalText,
          onValueChange = { goalText = it },
          modifier = Modifier.fillMaxWidth(),
          minLines = 2,
          placeholder = {
            Text("例如：3个月通过职业资格考试，同时完成毕业设计…", fontSize = 12.5.sp, color = inkMuted)
          },
          shape = RoundedCornerShape(14.dp),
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
            contentPadding = PaddingValues(horizontal = 8.dp, vertical = 4.dp),
          ) {
            Text("清空目标", fontSize = 12.sp, color = dangerColor)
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
                    msg = m
                    onChanged()
                  }
                  .onFailure { msg = it.message }
                busy = false
              }
            },
            enabled = !busy && goalText.isNotBlank(),
            shape = RoundedCornerShape(999.dp),
            contentPadding = PaddingValues(horizontal = 13.dp, vertical = 6.dp),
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
                    msg = m
                    onChanged()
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

    // 2. Guardrails & Proposal Strategy
    Surface(
      modifier = Modifier.fillMaxWidth(),
      shape = RoundedCornerShape(20.dp),
      color = surfaceColor,
      border = BorderStroke(1.dp, hairlineColor),
    ) {
      Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Row(
          modifier = Modifier.fillMaxWidth(),
          horizontalArrangement = Arrangement.SpaceBetween,
          verticalAlignment = Alignment.CenterVertically,
        ) {
          Text("红线与草案策略", fontSize = 14.sp, fontWeight = FontWeight.Bold, color = inkPrimary)
          Button(
            onClick = {
              if (busy) return@Button
              busy = true
              val limit = driftLimitText.toIntOrNull() ?: 60
              scope.launch {
                SyncClient.saveGuardrails(context, limit, bedtimeText, proposalOwner)
                  .onSuccess {
                    msg = "红线与草案策略已保存"
                    reload()
                    onChanged()
                  }
                  .onFailure { msg = it.message }
                busy = false
              }
            },
            enabled = !busy,
            shape = RoundedCornerShape(999.dp),
            contentPadding = PaddingValues(horizontal = 14.dp, vertical = 4.dp),
            colors = ButtonDefaults.buttonColors(containerColor = inkPrimary, contentColor = surfaceColor),
          ) {
            Text("保存", fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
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
            colors = fieldColors,
          )
          OutlinedTextField(
            value = bedtimeText,
            onValueChange = { bedtimeText = it },
            modifier = Modifier.weight(1f),
            label = { Text("放手机时间", fontSize = 11.5.sp) },
            singleLine = true,
            shape = RoundedCornerShape(12.dp),
            colors = fieldColors,
          )
        }

        Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
          listOf(
            "muse_first" to "Muse 优先",
            "builtin" to "内置立即出",
            "muse_only" to "只交 Muse",
          ).forEach { (key, lbl) ->
            val active = proposalOwner == key
            Surface(
              modifier = Modifier
                .clip(RoundedCornerShape(999.dp))
                .clickable { proposalOwner = key },
              shape = RoundedCornerShape(999.dp),
              color = if (active) accentColor.copy(alpha = 0.16f) else canvasColor,
              border = BorderStroke(1.dp, if (active) accentColor else hairlineColor),
            ) {
              Text(
                lbl,
                modifier = Modifier.padding(horizontal = 11.dp, vertical = 5.dp),
                fontSize = 11.5.sp,
                fontWeight = if (active) FontWeight.SemiBold else FontWeight.Normal,
                color = if (active) accentColor else inkMuted,
              )
            }
          }
        }
      }
    }

    // 3. Immovable Anchors summary
    val anchors = snapshot?.anchors.orEmpty()
    if (anchors.isNotEmpty()) {
      Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(20.dp),
        color = surfaceColor,
        border = BorderStroke(1.dp, hairlineColor),
      ) {
        Column(modifier = Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
          Text("不可挪动锚点（${anchors.size}）", fontSize = 14.sp, fontWeight = FontWeight.Bold, color = inkPrimary)
          anchors.forEach { a ->
            Row(
              modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(12.dp))
                .background(canvasColor)
                .padding(horizontal = 12.dp, vertical = 8.dp),
              verticalAlignment = Alignment.CenterVertically,
            ) {
              Text(a.title, fontSize = 13.5.sp, fontWeight = FontWeight.SemiBold, color = inkPrimary)
              if (a.timeOfDay.isNotBlank()) {
                Text("  ${a.timeOfDay}", fontSize = 12.sp, color = inkMuted)
              }
              Spacer(Modifier.weight(1f))
              if (a.badge.isNotBlank()) {
                Text(
                  a.badge,
                  fontSize = 11.5.sp,
                  fontWeight = FontWeight.Medium,
                  color = if (a.kind == "event") accentColor else inkMuted,
                )
              }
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
      title = { Text("清空旧目标", color = inkPrimary) },
      text = {
        Text(
          "将清空当前目标、任务、推进格、草案与事件锚点；作息节点与历史时间记录会保留。",
          fontSize = 13.sp,
          color = inkMuted,
        )
      },
      confirmButton = {
        TextButton(
          onClick = {
            showClearConfirm = false
            if (busy) return@TextButton
            busy = true
            scope.launch {
              SyncClient.clearGoals(context)
                .onSuccess { m ->
                  msg = m
                  reload()
                  onChanged()
                }
                .onFailure { msg = it.message }
              busy = false
            }
          },
        ) { Text("确认清空", color = dangerColor, fontWeight = FontWeight.SemiBold) }
      },
      dismissButton = {
        TextButton(onClick = { showClearConfirm = false }) {
          Text("取消", color = inkMuted)
        }
      },
    )
  }
}
