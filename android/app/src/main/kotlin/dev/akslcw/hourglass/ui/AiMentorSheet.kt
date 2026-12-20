package dev.akslcw.hourglass.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.akslcw.hourglass.data.SyncClient
import kotlinx.coroutines.launch

@Composable
internal fun AiMentorSheetContent(
  surfaceColor: Color,
  hairlineColor: Color,
  inkPrimary: Color,
  inkMuted: Color,
  accentColor: Color,
  warnColor: Color,
) {
  val context = LocalContext.current
  val scope = rememberCoroutineScope()

  var reviewText by remember { mutableStateOf("") }
  var reviewModel by remember { mutableStateOf("") }
  var busy by remember { mutableStateOf(false) }
  var errMsg by remember { mutableStateOf<String?>(null) }
  var chatList by remember { mutableStateOf<List<Pair<String, String>>>(emptyList()) }
  var inputText by remember { mutableStateOf("") }

  LaunchedEffect(Unit) {
    SyncClient.getAiReview(context).onSuccess { pair ->
      if (pair != null) {
        reviewText = pair.first
        reviewModel = pair.second
      }
    }
  }

  fun sendQuestion() {
    val q = inputText.trim()
    if (q.isEmpty() || busy) return
    val nextHistory = chatList + ("user" to q)
    chatList = nextHistory
    inputText = ""
    busy = true
    errMsg = null
    scope.launch {
      val res = SyncClient.chatWithAi(context, nextHistory)
      busy = false
      res.onSuccess { reply ->
        if (reply.isNotBlank()) chatList = chatList + ("assistant" to reply)
      }.onFailure { err ->
        errMsg = err.message ?: "AI 响应失败"
      }
    }
  }

  Column(
    modifier = Modifier
      .fillMaxWidth()
      .navigationBarsPadding()
      .imePadding()
      .padding(horizontal = 20.dp)
      .padding(bottom = 24.dp),
    verticalArrangement = Arrangement.spacedBy(12.dp),
  ) {
    Row(
      modifier = Modifier.fillMaxWidth(),
      horizontalArrangement = Arrangement.SpaceBetween,
      verticalAlignment = Alignment.CenterVertically,
    ) {
      Text(
        text = "✦ AI 复盘与助手",
        fontSize = 18.sp,
        fontWeight = FontWeight.Bold,
        color = inkPrimary,
      )
      Button(
        onClick = {
          if (busy) return@Button
          busy = true
          errMsg = null
          scope.launch {
            val res = SyncClient.generateAiReview(context)
            busy = false
            res.onSuccess { (content, model) ->
              reviewText = content
              reviewModel = model
            }.onFailure { err ->
              errMsg = err.message ?: "生成复盘失败"
            }
          }
        },
        enabled = !busy,
        shape = RoundedCornerShape(999.dp),
        colors = ButtonDefaults.buttonColors(containerColor = accentColor, contentColor = Color.White),
      ) {
        Text(
          text = if (busy) "思考中…" else if (reviewText.isNotEmpty()) "重新生成" else "生成今日复盘",
          fontSize = 12.sp,
          fontWeight = FontWeight.Medium,
        )
      }
    }

    if (errMsg != null) {
      Text(text = errMsg!!, fontSize = 12.5.sp, color = warnColor)
    }

    Column(
      modifier = Modifier
        .fillMaxWidth()
        .heightIn(max = 380.dp)
        .verticalScroll(rememberScrollState()),
      verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
      Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(16.dp),
        color = surfaceColor,
        border = BorderStroke(1.dp, hairlineColor),
      ) {
        Column(
          modifier = Modifier.padding(14.dp),
          verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
          Text(
            text = if (reviewModel.isNotEmpty()) "今日跨设备复盘 · $reviewModel" else "今日跨设备复盘",
            fontSize = 11.5.sp,
            fontWeight = FontWeight.SemiBold,
            color = inkMuted,
          )
          Text(
            text = reviewText.ifEmpty {
              "今天还没有生成复盘。点右上角「生成今日复盘」，AI 会结合三端时长与省考/论文进度给出总结，并自动同步到电脑端。"
            },
            fontSize = 13.5.sp,
            lineHeight = 20.sp,
            color = if (reviewText.isNotEmpty()) inkPrimary else inkMuted,
          )
        }
      }

      chatList.forEach { (role, content) ->
        val isUser = role == "user"
        Surface(
          modifier = Modifier.fillMaxWidth(),
          shape = RoundedCornerShape(14.dp),
          color = if (isUser) accentColor else surfaceColor,
          border = if (isUser) null else BorderStroke(1.dp, hairlineColor),
        ) {
          Text(
            text = content,
            fontSize = 13.5.sp,
            lineHeight = 20.sp,
            color = if (isUser) Color.White else inkPrimary,
            modifier = Modifier.padding(horizontal = 13.dp, vertical = 10.dp),
          )
        }
      }
    }

    Row(
      modifier = Modifier.fillMaxWidth(),
      verticalAlignment = Alignment.CenterVertically,
      horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
      OutlinedTextField(
        value = inputText,
        onValueChange = { inputText = it },
        enabled = !busy,
        placeholder = { Text("问一句：今天省考进度够吗？", fontSize = 13.sp, color = inkMuted) },
        singleLine = true,
        colors = OutlinedTextFieldDefaults.colors(
          focusedBorderColor = accentColor,
          unfocusedBorderColor = hairlineColor,
          focusedTextColor = inkPrimary,
          unfocusedTextColor = inkPrimary,
          cursorColor = accentColor,
        ),
        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Send),
        keyboardActions = KeyboardActions(onSend = { sendQuestion() }),
        shape = RoundedCornerShape(14.dp),
        modifier = Modifier.weight(1f),
      )
      Button(
        onClick = { sendQuestion() },
        enabled = !busy && inputText.isNotBlank(),
        shape = RoundedCornerShape(14.dp),
        colors = ButtonDefaults.buttonColors(containerColor = accentColor, contentColor = Color.White),
      ) {
        Text("发送", fontSize = 13.sp)
      }
    }
  }
}
