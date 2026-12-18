package dev.akslcw.hourglass

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.ui.graphics.Color
import dev.akslcw.hourglass.ui.HourglassApp

class MainActivity : ComponentActivity() {
  override fun onCreate(savedInstanceState: Bundle?) {
    super.onCreate(savedInstanceState)
    enableEdgeToEdge()
    setContent {
      MaterialTheme(
        colorScheme = lightColorScheme(
          primary = Color(0xFF3B63F6),
          background = Color(0xFFF6F7FB),
          surface = Color(0xFFFFFFFF),
        ),
      ) {
        HourglassApp()
      }
    }
  }
}
