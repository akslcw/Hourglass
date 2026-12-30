import java.io.FileInputStream
import java.util.Properties

plugins {
  alias(libs.plugins.android.application)
  alias(libs.plugins.kotlin.android)
  alias(libs.plugins.compose.compiler)
}

val signingPropsFile = listOf(
  file("${System.getProperty("user.home")}/.config/hourglass/android-signing.properties"),
  rootProject.file("signing.properties"),
).firstOrNull { it.exists() }

val signingProps = Properties().apply {
  if (signingPropsFile != null) {
    FileInputStream(signingPropsFile).use { load(it) }
  }
}

android {
  namespace = "dev.akslcw.hourglass"
  compileSdk = 35

  defaultConfig {
    applicationId = "dev.akslcw.hourglass"
    minSdk = 26
    targetSdk = 35
    versionCode = 15
    versionName = "0.8.1"
  }

  signingConfigs {
    if (signingPropsFile != null && signingProps.getProperty("storeFile") != null) {
      create("release") {
        storeFile = file(signingProps.getProperty("storeFile"))
        storePassword = signingProps.getProperty("storePassword")
        keyAlias = signingProps.getProperty("keyAlias")
        keyPassword = signingProps.getProperty("keyPassword")
      }
    }
  }

  buildTypes {
    release {
      isMinifyEnabled = false
      if (signingConfigs.findByName("release") != null) {
        signingConfig = signingConfigs.getByName("release")
      }
      proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
    }
  }

  compileOptions {
    sourceCompatibility = JavaVersion.VERSION_17
    targetCompatibility = JavaVersion.VERSION_17
  }

  kotlinOptions {
    jvmTarget = "17"
  }

  buildFeatures {
    compose = true
    aidl = false
    buildConfig = true
    shaders = false
  }

  packaging {
    resources {
      excludes += "/META-INF/{AL2.0,LGPL2.1}"
    }
  }
}

dependencies {
  val composeBom = platform(libs.androidx.compose.bom)
  implementation(composeBom)

  implementation(libs.androidx.core.ktx)
  implementation(libs.androidx.lifecycle.runtime.ktx)
  implementation(libs.androidx.lifecycle.runtime.compose)
  implementation(libs.androidx.activity.compose)
  implementation(libs.androidx.compose.ui)
  implementation(libs.androidx.compose.ui.tooling.preview)
  implementation(libs.androidx.compose.material3)
  implementation(libs.androidx.work.runtime.ktx)
  implementation(libs.zxing.android.embedded)
  implementation(libs.kotlinx.coroutines.android)
  implementation(libs.okhttp)

  debugImplementation(libs.androidx.compose.ui.tooling)
  testImplementation(libs.junit)
}
