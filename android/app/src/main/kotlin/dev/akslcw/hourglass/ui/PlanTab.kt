package dev.akslcw.hourglass.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Checkbox
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.akslcw.hourglass.data.MergedPlan
import dev.akslcw.hourglass.data.MergedPlanTask
import dev.akslcw.hourglass.data.PairingConfig
import dev.akslcw.hourglass.data.PlanChecklistItem
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.UUID
import java.util.concurrent.TimeUnit

private fun computeDaysLeftText(deadline: String): String {
  val trimmed = deadline.trim()
  if (trimmed.isEmpty()) return ""
  return runCatching {
    val sdf = SimpleDateFormat("yyyy-MM-dd", Locale.US).apply { isLenient = false }
    val target = sdf.parse(trimmed) ?: return ""
    val today = sdf.parse(sdf.format(Date())) ?: return ""
    val days = TimeUnit.MILLISECONDS.toDays(target.time - today.time)
    when {
      days > 0 -> "距目标 ${days} 天"
      days == 0L -> "就在今天"
      else -> "已过 ${-days} 天"
    }
  }.getOrDefault("")
}

@Composable
internal fun TodayFocusStrip(
  plan: MergedPlan?,
  onToggleTask: (MergedPlanTask) -> Unit,
  onOpenPlanTab: () -> Unit,
  surfaceColor: Color,
  hairlineColor: Color,
  inkPrimary: Color,
  inkMuted: Color,
  accentColor: Color,
) {
  val tasks = plan?.tasks ?: return
  if (tasks.isEmpty()) return
  val activeTasks = tasks.filter { it.status != "done" }.take(2)
  val doneCount = tasks.count { it.status == "done" }

  Surface(
    modifier = Modifier.fillMaxWidth(),
    shape = RoundedCornerShape(20.dp),
    color = surfaceColor,
    border = BorderStroke(1.dp, hairlineColor),
  ) {
    Column(
      modifier = Modifier.padding(horizontal = 16.dp, vertical = 14.dp),
      verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
      Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
      ) {
        Row(
          verticalAlignment = Alignment.CenterVertically,
          horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
          Text(
            text = "今日焦点",
            fontSize = 13.sp,
            fontWeight = FontWeight.SemiBold,
            color = inkPrimary,
          )
          Text(
            text = "已完成 $doneCount / ${tasks.size}",
            fontSize = 11.sp,
            color = inkMuted,
          )
        }
        Text(
          text = "全部计划 ›",
          fontSize = 12.sp,
          fontWeight = FontWeight.Medium,
          color = accentColor,
          modifier = Modifier.clickable { onOpenPlanTab() },
        )
      }

      if (activeTasks.isEmpty()) {
        Text(
          text = "今日阶段任务已全部完成",
          fontSize = 13.sp,
          color = inkMuted,
        )
      } else {
        activeTasks.forEach { task ->
          Row(
            modifier = Modifier
              .fillMaxWidth()
              .clip(RoundedCornerShape(10.dp))
              .clickable { onToggleTask(task) }
              .padding(vertical = 3.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
          ) {
            Box(
              modifier = Modifier
                .size(18.dp)
                .clip(RoundedCornerShape(5.dp))
                .border(1.5.dp, inkMuted, RoundedCornerShape(5.dp)),
            )
            if (task.groupName.isNotEmpty() && task.groupName != "阶段任务") {
              Text(
                text = task.groupName,
                fontSize = 11.sp,
                fontWeight = FontWeight.Medium,
                color = accentColor,
              )
            }
            Text(
              text = task.title,
              fontSize = 13.sp,
              color = inkPrimary,
              maxLines = 1,
              overflow = TextOverflow.Ellipsis,
              modifier = Modifier.weight(1f),
            )
            val dl = computeDaysLeftText(task.deadline)
            if (dl.isNotEmpty()) {
              Text(text = dl, fontSize = 11.sp, color = inkMuted)
            }
          }
        }
      }
    }
  }
}

@Composable
internal fun PlanTab(
  pairing: PairingConfig?,
  plan: MergedPlan?,
  syncing: Boolean,
  bannerMsg: String?,
  bannerIsError: Boolean,
  onOpenSettings: () -> Unit,
  onSyncNow: () -> Unit,
  onToggleTask: (MergedPlanTask) -> Unit,
  onUpdateChecklist: (MergedPlanTask, List<PlanChecklistItem>) -> Unit,
  onCreateTask: (title: String, groupName: String, deadline: String, targetMin: Int) -> Unit,
  onDeleteTask: (MergedPlanTask) -> Unit,
  onImportMarkdown: (text: String, replace: Boolean) -> Unit,
  surfaceColor: Color,
  surfaceWarmColor: Color,
  hairlineColor: Color,
  inkPrimary: Color,
  inkSecondary: Color,
  inkMuted: Color,
  accentColor: Color,
  warnColor: Color,
) {
  var showAddDialog by remember { mutableStateOf(false) }
  var showImportDialog by remember { mutableStateOf(false) }

  // Header
  Row(
    modifier = Modifier.fillMaxWidth(),
    horizontalArrangement = Arrangement.SpaceBetween,
    verticalAlignment = Alignment.CenterVertically,
  ) {
    Column(verticalArrangement = Arrangement.spacedBy(2.dp), modifier = Modifier.weight(1f)) {
      Text(
        text = plan?.title?.ifEmpty { "阶段计划" } ?: "阶段计划",
        fontSize = 26.sp,
        fontWeight = FontWeight.Bold,
        letterSpacing = (-0.5).sp,
        color = inkPrimary,
      )
      if (!plan?.guardrail.isNullOrBlank()) {
        Text(
          text = plan!!.guardrail,
          fontSize = 12.sp,
          color = inkMuted,
          maxLines = 2,
          overflow = TextOverflow.Ellipsis,
        )
      }
    }

    Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
      Surface(
        modifier = Modifier
          .clip(RoundedCornerShape(999.dp))
          .clickable { onSyncNow() },
        shape = RoundedCornerShape(999.dp),
        color = surfaceColor,
        border = BorderStroke(1.dp, hairlineColor),
      ) {
        Text(
          text = if (syncing) "同步中…" else "刷新",
          fontSize = 12.sp,
          color = inkSecondary,
          modifier = Modifier.padding(horizontal = 12.dp, vertical = 7.dp),
        )
      }
      Surface(
        modifier = Modifier
          .clip(CircleShape)
          .clickable { onOpenSettings() },
        shape = CircleShape,
        color = surfaceColor,
        border = BorderStroke(1.dp, hairlineColor),
      ) {
        Text(
          text = "⚙",
          fontSize = 15.sp,
          color = inkSecondary,
          modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
        )
      }
    }
  }

  if (bannerMsg != null) {
    Surface(
      modifier = Modifier.fillMaxWidth(),
      shape = RoundedCornerShape(14.dp),
      color = if (bannerIsError) warnColor.copy(alpha = 0.12f) else accentColor.copy(alpha = 0.10f),
    ) {
      Text(
        text = bannerMsg,
        modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
        fontSize = 13.sp,
        color = if (bannerIsError) warnColor else accentColor,
      )
    }
  }

  if (pairing == null) {
    Surface(
      modifier = Modifier.fillMaxWidth(),
      shape = RoundedCornerShape(20.dp),
      color = surfaceColor,
      border = BorderStroke(1.dp, hairlineColor),
    ) {
      Column(
        modifier = Modifier.padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
      ) {
        Text("尚未连接私人云服务器", fontSize = 16.sp, fontWeight = FontWeight.SemiBold, color = inkPrimary)
        Text(
          "在右上角设置中扫码配对后，你的省考与毕业论文计划及清单会自动与电脑端双向同步。",
          fontSize = 13.sp,
          color = inkMuted,
        )
        Button(
          onClick = onOpenSettings,
          colors = ButtonDefaults.buttonColors(containerColor = accentColor),
          shape = RoundedCornerShape(12.dp),
        ) {
          Text("前往配对", color = Color.White)
        }
      }
    }
    return
  }

  // Action bar: + 新建任务 / 导入 Keep & Gemini
  Row(
    modifier = Modifier.fillMaxWidth(),
    horizontalArrangement = Arrangement.spacedBy(10.dp),
  ) {
    Button(
      onClick = { showAddDialog = true },
      colors = ButtonDefaults.buttonColors(containerColor = accentColor),
      shape = RoundedCornerShape(12.dp),
      modifier = Modifier.weight(1f),
    ) {
      Text("+ 新建任务", fontSize = 13.sp, color = Color.White)
    }
    OutlinedButton(
      onClick = { showImportDialog = true },
      shape = RoundedCornerShape(12.dp),
      border = BorderStroke(1.dp, hairlineColor),
      modifier = Modifier.weight(1f),
    ) {
      Text("导入 Keep / Gemini", fontSize = 13.sp, color = inkPrimary)
    }
  }

  val tasks = plan?.tasks.orEmpty()
  if (tasks.isEmpty()) {
    Surface(
      modifier = Modifier.fillMaxWidth(),
      shape = RoundedCornerShape(20.dp),
      color = surfaceColor,
      border = BorderStroke(1.dp, hairlineColor),
    ) {
      Text(
        text = "还没有阶段任务。点上方「导入 Keep / Gemini」或「+ 新建任务」开始规划。",
        fontSize = 13.sp,
        color = inkMuted,
        modifier = Modifier.padding(20.dp),
      )
    }
  } else {
    val grouped = tasks.groupBy { it.groupName.ifEmpty { "阶段任务" } }
    grouped.forEach { (groupName, groupTasks) ->
      val doneCount = groupTasks.count { it.status == "done" }
      val deadline = groupTasks.firstNotNullOfOrNull { it.deadline.takeIf { d -> d.isNotEmpty() } }.orEmpty()
      val dlText = computeDaysLeftText(deadline)

      Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(20.dp),
        color = surfaceColor,
        border = BorderStroke(1.dp, hairlineColor),
      ) {
        Column(
          modifier = Modifier.padding(16.dp),
          verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
          Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
          ) {
            Text(
              text = groupName,
              fontSize = 15.sp,
              fontWeight = FontWeight.Bold,
              color = inkPrimary,
            )
            if (dlText.isNotEmpty()) {
              Surface(
                shape = RoundedCornerShape(999.dp),
                color = accentColor.copy(alpha = 0.14f),
              ) {
                Text(
                  text = dlText,
                  fontSize = 11.sp,
                  fontWeight = FontWeight.Medium,
                  color = accentColor,
                  modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp),
                )
              }
            }
            Spacer(Modifier.weight(1f))
            Text(
              text = "$doneCount / ${groupTasks.size}",
              fontSize = 12.sp,
              color = inkMuted,
            )
          }

          groupTasks.forEachIndexed { idx, task ->
            if (idx > 0) HorizontalDivider(color = hairlineColor.copy(alpha = 0.6f))
            PlanTaskCardRow(
              task = task,
              onToggleTask = { onToggleTask(task) },
              onUpdateChecklist = { onUpdateChecklist(task, it) },
              onDeleteTask = { onDeleteTask(task) },
              surfaceWarmColor = surfaceWarmColor,
              inkPrimary = inkPrimary,
              inkMuted = inkMuted,
              accentColor = accentColor,
            )
          }
        }
      }
    }
  }

  if (showAddDialog) {
    var title by remember { mutableStateOf("") }
    var group by remember { mutableStateOf("") }
    var deadline by remember { mutableStateOf("") }
    var mins by remember { mutableStateOf("60") }

    AlertDialog(
      onDismissRequest = { showAddDialog = false },
      containerColor = surfaceColor,
      title = { Text("新建计划任务", color = inkPrimary) },
      text = {
        Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
          OutlinedTextField(
            value = title,
            onValueChange = { title = it },
            label = { Text("任务标题") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
          )
          OutlinedTextField(
            value = group,
            onValueChange = { group = it },
            label = { Text("目标分组（如：3月省考 / 本科毕业论文）") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
          )
          Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedTextField(
              value = deadline,
              onValueChange = { deadline = it },
              label = { Text("截止日 yyyy-MM-dd") },
              singleLine = true,
              modifier = Modifier.weight(1.4f),
            )
            OutlinedTextField(
              value = mins,
              onValueChange = { mins = it.filter { ch -> ch.isDigit() } },
              label = { Text("每日分钟") },
              singleLine = true,
              modifier = Modifier.weight(1f),
            )
          }
        }
      },
      confirmButton = {
        TextButton(
          onClick = {
            if (title.isNotBlank()) {
              onCreateTask(title, group, deadline, mins.toIntOrNull() ?: 60)
              showAddDialog = false
            }
          },
        ) { Text("保存", color = accentColor) }
      },
      dismissButton = {
        TextButton(onClick = { showAddDialog = false }) { Text("取消", color = inkMuted) }
      },
    )
  }

  if (showImportDialog) {
    var rawText by remember { mutableStateOf("") }
    var replaceMode by remember { mutableStateOf(false) }

    AlertDialog(
      onDismissRequest = { showImportDialog = false },
      containerColor = surfaceColor,
      title = { Text("从 Keep / Gemini 导入", color = inkPrimary) },
      text = {
        Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
          OutlinedTextField(
            value = rawText,
            onValueChange = { rawText = it },
            placeholder = { Text("粘贴 Gemini 整理的计划文本或 Keep 清单…") },
            minLines = 5,
            maxLines = 10,
            modifier = Modifier.fillMaxWidth(),
          )
          Row(verticalAlignment = Alignment.CenterVertically) {
            Checkbox(checked = replaceMode, onCheckedChange = { replaceMode = it })
            Text("覆盖现有任务", fontSize = 13.sp, color = inkPrimary)
          }
        }
      },
      confirmButton = {
        TextButton(
          onClick = {
            if (rawText.isNotBlank()) {
              onImportMarkdown(rawText, replaceMode)
              showImportDialog = false
            }
          },
        ) { Text("导入", color = accentColor) }
      },
      dismissButton = {
        TextButton(onClick = { showImportDialog = false }) { Text("取消", color = inkMuted) }
      },
    )
  }
}

@Composable
private fun PlanTaskCardRow(
  task: MergedPlanTask,
  onToggleTask: () -> Unit,
  onUpdateChecklist: (List<PlanChecklistItem>) -> Unit,
  onDeleteTask: () -> Unit,
  surfaceWarmColor: Color,
  inkPrimary: Color,
  inkMuted: Color,
  accentColor: Color,
) {
  val done = task.status == "done"
  var showSubInput by remember(task.id) { mutableStateOf(false) }
  var newSubText by remember(task.id) { mutableStateOf("") }

  Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
    Row(
      modifier = Modifier.fillMaxWidth(),
      verticalAlignment = Alignment.Top,
      horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
      Box(
        modifier = Modifier
          .padding(top = 2.dp)
          .size(20.dp)
          .clip(RoundedCornerShape(6.dp))
          .background(if (done) accentColor else Color.Transparent)
          .border(1.5.dp, if (done) accentColor else inkMuted, RoundedCornerShape(6.dp))
          .clickable { onToggleTask() },
        contentAlignment = Alignment.Center,
      ) {
        if (done) Text("✓", fontSize = 12.sp, color = Color.White, fontWeight = FontWeight.Bold)
      }

      Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
        Text(
          text = task.title,
          fontSize = 14.sp,
          fontWeight = FontWeight.Medium,
          textDecoration = if (done) TextDecoration.LineThrough else TextDecoration.None,
          color = if (done) inkMuted else inkPrimary,
        )
        Text(
          text = "${task.targetDailyMin} 分/天" + if (task.checklist.isNotEmpty()) " · 子项 ${task.checklist.count { it.done }}/${task.checklist.size}" else "",
          fontSize = 11.sp,
          color = inkMuted,
        )
      }

      Text(
        text = "+",
        fontSize = 16.sp,
        color = accentColor,
        modifier = Modifier
          .clip(CircleShape)
          .clickable { showSubInput = !showSubInput }
          .padding(horizontal = 6.dp, vertical = 2.dp),
      )

      Text(
        text = "×",
        fontSize = 16.sp,
        color = inkMuted,
        modifier = Modifier
          .clip(CircleShape)
          .clickable { onDeleteTask() }
          .padding(horizontal = 6.dp, vertical = 2.dp),
      )
    }

    // Keep-style checklist
    if (task.checklist.isNotEmpty()) {
      Column(
        modifier = Modifier.padding(start = 30.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp),
      ) {
        task.checklist.forEach { item ->
          Row(
            modifier = Modifier
              .fillMaxWidth()
              .clip(RoundedCornerShape(8.dp))
              .clickable {
                val updated = task.checklist.map {
                  if (it.id == item.id) it.copy(done = !it.done) else it
                }
                onUpdateChecklist(updated)
              }
              .padding(vertical = 2.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
          ) {
            Box(
              modifier = Modifier
                .size(16.dp)
                .clip(RoundedCornerShape(4.dp))
                .background(if (item.done) accentColor else Color.Transparent)
                .border(1.2.dp, if (item.done) accentColor else inkMuted, RoundedCornerShape(4.dp)),
              contentAlignment = Alignment.Center,
            ) {
              if (item.done) Text("✓", fontSize = 10.sp, color = Color.White)
            }
            Text(
              text = item.text,
              fontSize = 13.sp,
              textDecoration = if (item.done) TextDecoration.LineThrough else TextDecoration.None,
              color = if (item.done) inkMuted else inkPrimary,
              modifier = Modifier.weight(1f),
            )
          }
        }
      }
    }

    // Expandable inline add checklist item (only shown when user taps +)
    if (showSubInput) {
      Row(
        modifier = Modifier
          .fillMaxWidth()
          .padding(start = 30.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp),
      ) {
        OutlinedTextField(
          value = newSubText,
          onValueChange = { newSubText = it },
          placeholder = { Text("输入具体小待办…", fontSize = 12.sp, color = inkMuted) },
          singleLine = true,
          keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
          keyboardActions = KeyboardActions(
            onDone = {
              if (newSubText.isNotBlank()) {
                val next = task.checklist + PlanChecklistItem(
                  id = UUID.randomUUID().toString().take(8),
                  text = newSubText.trim(),
                  done = false,
                )
                onUpdateChecklist(next)
                newSubText = ""
                showSubInput = false
              }
            },
          ),
          shape = RoundedCornerShape(10.dp),
          modifier = Modifier
            .weight(1f)
            .height(48.dp),
        )
        Surface(
          modifier = Modifier
            .clip(RoundedCornerShape(10.dp))
            .clickable {
              if (newSubText.isNotBlank()) {
                val next = task.checklist + PlanChecklistItem(
                  id = UUID.randomUUID().toString().take(8),
                  text = newSubText.trim(),
                  done = false,
                )
                onUpdateChecklist(next)
                newSubText = ""
                showSubInput = false
              }
            },
          shape = RoundedCornerShape(10.dp),
          color = surfaceWarmColor,
        ) {
          Text(
            text = "添加",
            fontSize = 12.sp,
            color = accentColor,
            fontWeight = FontWeight.Medium,
            modifier = Modifier.padding(horizontal = 10.dp, vertical = 8.dp),
          )
        }
      }
    }
  }
}
