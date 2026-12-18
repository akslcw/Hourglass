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
          primary = Color(0xFF1C1917),
          background = Color(0xFFF3EFE7),
          surface = Color(0xFFFDFBF7),
        ),
      ) {
        HourglassApp()
      }
    }
  }
}
