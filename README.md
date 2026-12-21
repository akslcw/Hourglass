# 沙漏 Hourglass

> 极简、跨设备、私人云同步的个人时间节奏与阶段计划助手。

支持 **Omarchy (Arch/Hyprland) 原生桌面端**、**Windows 11**、**Android 手机与平板**，通过你自己的无头私人云服务器实现**同账号口令登录、三端数据自动合并、阶段计划与 Keep 风格子清单实时互通**。

---

## 核心特性

- **四端原生覆盖，数据自动合并去重**
  - **Omarchy / Linux**：后台 Go 引擎（Hyprland IPC + Wayland `ext-idle-notify-v1`）+ **原生 Qt6 Quick 桌面应用**（`desktop/`，随系统主题与圆角）+ **顶部栏插件**（`omarchy-plugin/akslcw.hourglass`）。
  - **Windows 11**：原生 Win32 前台窗口与键鼠闲置采集 + **双击一键图形化安装包**（`Hourglass-Setup.exe`，自动释放程序与图标、创建桌面与开始菜单快捷方式、配置开机自启并注册系统「已安装的应用」卸载入口）。
  - **Android 手机 / 平板**：Kotlin + Jetpack Compose（`暖砂纸韵` / `曜石暗夜` 双色主题），`UsageStatsManager` 采集 + 5G/Wi-Fi 后台同步 + **应用内一键 OTA 更新**。
  - **私人云同步中心**：`hourglass serve` 纯无头部署，同账号口令登录，无需暴露网页与手动复制 Token。
- **统一「今天 + 计划」体验**
  - **今天**：三端去重总时长、设备拆分、按时长排序的跨端合并应用排行（点击查看 24h 时间轴与会话明细）、精准日间离屏识别与多端一键补全（纸质自习 / 吃饭 / 午休 / 运动 / 外出）。
  - **计划**：支持目标分组与倒计时、Keep 风格子清单、从 Gemini / Google Keep Markdown 一键导入，任一端勾选三端秒同步。
- **冷静的私人时间搭子（AI）**
  - 结合三端合并数据、阶段目标与子清单进度、以及个人防偏航红线生成每日复盘与对话；尊重离线纸质学习，不瞎说教；API Key 只需在云端配置一次，全端共享。

---

## 快速安装

### Windows 11
1. 从 [Releases](https://github.com/akslcw/Hourglass/releases/latest) 下载 **`Hourglass-Setup-0.4.4.exe`** 并直接双击运行。
2. 点「是」即可自动完成安装：释放程序到 `%LOCALAPPDATA%\Hourglass\`、创建**桌面与开始菜单「Hourglass」图标快捷方式**、开启**开机后台自启**、注册 Windows 设置「已安装的应用」卸载入口，并直接启动独立窗口。
3. 在窗口右上角设置中填入你的云服务器地址与同步口令 → 点「登录并同步」即可。

### Android 手机 / 平板
1. 从 [Releases](https://github.com/akslcw/Hourglass/releases/latest) 下载并安装 `hourglass-android.apk`。
2. 授予「使用情况访问权限」→ 右上角 `⚙` 填入服务器地址与同步口令登录。
3. 后续新版本自动在 App 内提示一键 OTA 升级，无需再手动传包。

### Omarchy / Linux
```bash
# 安装后台采集引擎与顶部栏插件
make install-service
make install-plugin

# 编译并安装原生 Qt6 Quick 桌面应用到启动器 (Super + Space)
cd desktop && ./bin/build && cmake --install build --prefix ~/.local
```

### 私人云服务器（无头同步中心）
```bash
# 上传 bin/hourglass (x86_64) 或 bin/hourglass-linux-arm64 到 /usr/local/bin/hourglass
HOURGLASS_PASSWORD="你的同步口令" /usr/local/bin/hourglass serve --addr :7468 --data /var/lib/hourglass
```

---

## 项目结构

```text
.
├── core/            # Go 单文件引擎 + Windows 图形化安装包（SQLite + 隐私盾 + Linux/Win11 采集 + 双向同步 + AI + 云端 OTA）
├── desktop/         # Omarchy 原生 Qt6 Quick / C++ 桌面应用
├── android/         # Android 手机 / 平板原生应用（Kotlin + Jetpack Compose）
├── omarchy-plugin/  # Omarchy 顶部栏 QML 插件
├── web/             # 内嵌 Vue 3 轻量 UI（供 Win11 独立应用窗口与本机使用）
└── scripts/         # 安装脚本（含 Win11 一键安装 install-windows.ps1）
```

> 原 WorkLens v1（企业版）已完整归档在 `legacy/v1` 分支及 `v1-enterprise-archive` 标签。
