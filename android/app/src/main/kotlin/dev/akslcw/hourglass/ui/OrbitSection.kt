package dev.akslcw.hourglass.ui

import androidx.compose.foundation.BorderStroke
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.akslcw.hourglass.data.SyncClient
import kotlinx.coroutines.launch

private fun slotLabelCN(slot: String): String = when (slot) {
  "morning" -> "上午"
  "afternoon" -> "下午"
  "evening" -> "晚间"
  "flex" -> "换脑"
  "habit" -> "小格"
  else -> slot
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
) {
  val context = LocalContext.current
  val scope = rememberCoroutineScope()

  var snapshot by remember { mutableStateOf<SyncClient.OrbitSnapshot?>(null) }
  var changeText by remember { mutableStateOf("") }
  var busy by remember { mutableStateOf(false) }
  var statusMsg by remember { mutableStateOf<String?>(null) }

  fun reload() {
    scope.launch {
      SyncClient.fetchOrbit(context).onSuccess { snap ->
        snapshot = snap
      }
    }
  }

  LaunchedEffect(refreshKey) {
    reload()
  }

  val snap = snapshot ?: return

  Column(
    modifier = Modifier.fillMaxWidth(),
    verticalArrangement = Arrangement.spacedBy(10.dp),
  ) {
    // 1. Immovable Anchor Strip
    if (snap.anchors.isNotEmpty()) {
      Row(
        modifier = Modifier
          .fillMaxWidth()
          .horizontalScroll(rememberScrollState()),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
      ) {
        snap.anchors.forEach { a ->
          val isEvent = a.kind == "event"
          val icon = when {
            isEvent -> "🎯"
            a.title.contains("起") -> "☀️"
            else -> "🌙"
          }
          Surface(
            shape = RoundedCornerShape(999.dp),
            color = if (isEvent) accentColor.copy(alpha = 0.14f) else surfaceColor,
            border = BorderStroke(1.dp, if (isEvent) accentColor.copy(alpha = 0.45f) else hairlineColor),
          ) {
            Row(
              modifier = Modifier.padding(horizontal = 11.dp, vertical = 6.dp),
              verticalAlignment = Alignment.CenterVertically,
              horizontalArrangement = Arrangement.spacedBy(5.dp),
            ) {
              Text(icon, fontSize = 12.sp)
              Text(a.title, fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = inkPrimary)
              if (a.timeOfDay.isNotBlank()) {
                Text(a.timeOfDay, fontSize = 11.5.sp, color = inkMuted)
              }
              if (a.badge.isNotBlank()) {
                Text(
                  a.badge,
                  fontSize = 11.5.sp,
                  fontWeight = if (isEvent) FontWeight.Bold else FontWeight.Normal,
                  color = if (isEvent) accentColor else inkMuted,
                )
              }
            }
          }
        }
      }
    }

    // 2. Pending AI / Muse Proposals (approval-gated)
    snap.pendingProposals.forEach { prop ->
      Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(20.dp),
        color = accentColor.copy(alpha = 0.12f),
        border = BorderStroke(1.dp, accentColor.copy(alpha = 0.45f)),
      ) {
        Column(
          modifier = Modifier.padding(14.dp),
          verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
          Text(
            text = "✨ ${prop.author} 重排草案（${prop.opCount} 项改动）",
            fontSize = 12.5.sp,
            fontWeight = FontWeight.Bold,
            color = accentColor,
          )
          Text(
            text = prop.summary,
            fontSize = 13.5.sp,
            lineHeight = 20.sp,
            color = inkPrimary,
          )
          Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Button(
              onClick = {
                if (busy) return@Button
                busy = true
                scope.launch {
                  SyncClient.applyProposal(context, prop.id)
                    .onSuccess {
                      statusMsg = "草案已应用到轨道"
                      reload()
                    }
                    .onFailure { statusMsg = it.message }
                  busy = false
                }
              },
              enabled = !busy,
              shape = RoundedCornerShape(999.dp),
              contentPadding = PaddingValues(horizontal = 14.dp, vertical = 6.dp),
              colors = ButtonDefaults.buttonColors(containerColor = accentColor, contentColor = Color.White),
            ) {
              Text("✓ 确认应用", fontSize = 12.5.sp, fontWeight = FontWeight.SemiBold)
            }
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
              contentPadding = PaddingValues(horizontal = 14.dp, vertical = 6.dp),
              border = BorderStroke(1.dp, hairlineColor),
            ) {
              Text("暂不", fontSize = 12.5.sp, color = inkMuted)
            }
          }
        }
      }
    }

    // 3. Elastic Daily Blocks + One-Line Change Board
    Surface(
      modifier = Modifier.fillMaxWidth(),
      shape = RoundedCornerShape(20.dp),
      color = surfaceColor,
      border = BorderStroke(1.dp, hairlineColor),
    ) {
      Column(
        modifier = Modifier.padding(15.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
      ) {
        Row(
          modifier = Modifier.fillMaxWidth(),
          horizontalArrangement = Arrangement.SpaceBetween,
          verticalAlignment = Alignment.CenterVertically,
        ) {
          Text("今日推进格 · 弹性轨道", fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = inkPrimary)
          val doneCount = snap.dailyBlocks.count { it.status == "done" }
          val totalCount = snap.dailyBlocks.count { it.status != "reported_off" }
          Text(
            text = if (totalCount > 0) "已挪 $doneCount / $totalCount 格" else "等待排格",
            fontSize = 11.5.sp,
            color = inkMuted,
          )
        }

        if (snap.dailyBlocks.isEmpty()) {
          Text(
            text = "今天还没有排推进格——在下方写一句人话，留给 Muse 或让内置 AI 出草案。",
            fontSize = 12.5.sp,
            color = inkMuted,
            lineHeight = 18.sp,
          )
        } else {
          Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            snap.dailyBlocks.forEach { blk ->
              val isDone = blk.status == "done"
              val isReported = blk.status == "reported_off"
              Row(
                modifier = Modifier
                  .fillMaxWidth()
                  .clip(RoundedCornerShape(12.dp))
                  .background(canvasColor)
                  .clickable(enabled = !isReported) {
                    val next = if (isDone) "todo" else "done"
                    scope.launch {
                      SyncClient.toggleDailyBlock(context, blk.id, next).onSuccess { reload() }
                    }
                  }
                  .padding(horizontal = 11.dp, vertical = 9.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(9.dp),
              ) {
                Surface(
                  modifier = Modifier.size(19.dp),
                  shape = RoundedCornerShape(6.dp),
                  color = if (isDone) accentColor else Color.Transparent,
                  border = BorderStroke(1.5.dp, if (isDone) accentColor else inkMuted.copy(alpha = 0.55f)),
                ) {
                  Box(contentAlignment = Alignment.Center) {
                    Text(
                      text = if (isDone) "✓" else if (isReported) "休" else "",
                      fontSize = 11.sp,
                      fontWeight = FontWeight.Bold,
                      color = if (isDone) Color.White else inkMuted,
                    )
                  }
                }
                Text(
                  text = slotLabelCN(blk.slot),
                  fontSize = 11.sp,
                  fontWeight = FontWeight.SemiBold,
                  color = accentColor,
                )
                Text(
                  text = blk.title,
                  modifier = Modifier.weight(1f),
                  fontSize = 13.5.sp,
                  fontWeight = FontWeight.Medium,
                  color = if (isDone) inkMuted else inkPrimary,
                  textDecoration = if (isDone) TextDecoration.LineThrough else TextDecoration.None,
                  maxLines = 2,
                  overflow = TextOverflow.Ellipsis,
                )
                if (blk.targetMin > 0) {
                  Text(
                    text = if (blk.actualMin > 0) "${blk.actualMin}/${blk.targetMin}m" else "${blk.targetMin}m",
                    fontSize = 11.5.sp,
                    color = inkMuted,
                  )
                }
              }
            }
          }
        }

        HorizontalDivider(color = hairlineColor)

        OutlinedTextField(
          value = changeText,
          onValueChange = { changeText = it },
          modifier = Modifier.fillMaxWidth(),
          placeholder = {
            Text("一句话变动板：如“31号跨年，1号缓不过来”…", fontSize = 12.5.sp, color = inkMuted)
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
          horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End),
          verticalAlignment = Alignment.CenterVertically,
        ) {
          if (!statusMsg.isNullOrBlank()) {
            Text(
              text = statusMsg!!,
              modifier = Modifier.weight(1f),
              fontSize = 11.5.sp,
              color = accentColor,
              maxLines = 1,
              overflow = TextOverflow.Ellipsis,
            )
          } else {
            Spacer(modifier = Modifier.weight(1f))
          }
          OutlinedButton(
            onClick = {
              if (busy || changeText.isBlank()) return@OutlinedButton
              busy = true
              val txt = changeText
              scope.launch {
                SyncClient.submitChangeNote(context, txt, false)
                  .onSuccess {
                    changeText = ""
                    statusMsg = "已留给 Muse"
                    reload()
                  }
                  .onFailure { statusMsg = it.message }
                busy = false
              }
            },
            enabled = !busy && changeText.isNotBlank(),
            shape = RoundedCornerShape(999.dp),
            contentPadding = PaddingValues(horizontal = 12.dp, vertical = 6.dp),
            border = BorderStroke(1.dp, hairlineColor),
          ) {
            Text("留给 Muse", fontSize = 12.sp, color = inkPrimary)
          }
          Button(
            onClick = {
              if (busy || changeText.isBlank()) return@Button
              busy = true
              val txt = changeText
              scope.launch {
                SyncClient.submitChangeNote(context, txt, true)
                  .onSuccess {
                    changeText = ""
                    statusMsg = "已生成草案，请确认"
                    reload()
                  }
                  .onFailure { statusMsg = it.message }
                busy = false
              }
            },
            enabled = !busy && changeText.isNotBlank(),
            shape = RoundedCornerShape(999.dp),
            contentPadding = PaddingValues(horizontal = 13.dp, vertical = 6.dp),
            colors = ButtonDefaults.buttonColors(containerColor = accentColor, contentColor = Color.White),
          ) {
            Text(if (busy) "梳理中…" else "✨ AI 出草案", fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
          }
        }
      }
    }
  }
}
