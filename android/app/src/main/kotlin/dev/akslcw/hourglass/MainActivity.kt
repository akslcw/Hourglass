package dev.akslcw.hourglass

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.ui.graphics.Color
import dev.akslcw.hourglass.ui.HourglassApp

class MainActivity : ComponentActivity() {
  override fun onCreate(savedInstanceState: Bundle?) {
    super.onCreate(savedInstanceState)
    enableEdgeToEdge()
    setContent {
      val dark = isSystemInDarkTheme()
      val scheme = if (dark) {
        darkColorScheme(
          primary = Color(0xFF3B82F6),
          background = Color(0xFF0D0F12),
          surface = Color(0xFF14171C),
          surfaceVariant = Color(0xFF1C2027),
          onBackground = Color(0xFFF3F5F8),
          onSurface = Color(0xFFF3F5F8),
          error = Color(0xFFE5484D),
        )
      } else {
        lightColorScheme(
          primary = Color(0xFF2563EB),
          background = Color(0xFFFFFFFF),
          surface = Color(0xFFFCFCFD),
          surfaceVariant = Color(0xFFF5F6F8),
          onBackground = Color(0xFF141619),
          onSurface = Color(0xFF141619),
          error = Color(0xFFE5484D),
        )
      }
      MaterialTheme(colorScheme = scheme) {
        HourglassApp()
      }
    }
  }
}
