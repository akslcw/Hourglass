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
          primary = Color(0xFFE08A52),
          background = Color(0xFF121110),
          surface = Color(0xFF1B1917),
          onBackground = Color(0xFFF4EFE6),
          onSurface = Color(0xFFF4EFE6),
        )
      } else {
        lightColorScheme(
          primary = Color(0xFF1C1917),
          background = Color(0xFFF3EFE7),
          surface = Color(0xFFFDFBF7),
          onBackground = Color(0xFF1C1917),
          onSurface = Color(0xFF1C1917),
        )
      }
      MaterialTheme(colorScheme = scheme) {
        HourglassApp()
      }
    }
  }
}
