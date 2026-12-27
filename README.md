# 沙漏 Hourglass

> 极简、跨设备、私人云同步的个人时间节奏与阶段计划助手。

支持 **Omarchy (Arch/Hyprland) 原生桌面端**、**Windows 11**、**Android 手机与平板**，通过你自己的无头私人云服务器实现**同账号口令登录、三端数据自动合并、阶段计划与 Keep 风格子清单实时互通**。

---

## 核心特性

- **四端原生覆盖，数据自动合并去重**
  - **Omarchy / Linux**：后台 Go 引擎（Hyprland IPC + Wayland `ext-idle-notify-v1`）+ **原生 Qt6 Quick 桌面应用**（`desktop/`，随系统主题与圆角）+ **顶部栏插件**（`omarchy-plugin/akslcw.hourglass`）。
  - **Windows 11**：原生 Win32 前台窗口与键鼠闲置采集 + **右下角系统托盘静默小工具**（单击托盘沙漏图标即在任务栏上方弹出圆润自适应小窗，右键可同步/暂停/退出）+ **图形化安装向导**（`Hourglass-Setup.exe`）。
  - **Android 手机 / 平板**：Kotlin + Jetpack Compose（`暖砂纸韵` / `曜石暗夜` 双色主题），`UsageStatsManager` 采集 + 5G/Wi-Fi 后台同步 + **应用内一键 OTA 更新**。
  - **私人云同步中心**：`hourglass serve` 纯无头部署，同账号口令登录，无需暴露网页与手动复制 Token。
- **统一「今天 / 回看 / 目标」体验（v0.7.0）**
  - **今天**：三时刻自动切换（晨间开工 / 白天聚焦「现在」一格 / 夜间对账清账）+ 待办池（供外部 AI 助理排入空闲时间）+ 顶部常驻刷屏红线与起床对账 + 底部唯一自然语言入口 **「说一句」**（自动识别待办 / 变动 / 补记 / 加格 / 提问）。
  - **回看**：三端去重总时长、设备拆分、按时长排序的跨端合并应用排行（点击查看 24h 时间轴与会话明细）、**AI 一键归类「其他」应用**、精准离屏识别与多端补全。
  - **目标**：**一句话定目标**（自动生成阶段蓝图、锚点与推进格草案）、红线与草案策略配置、不可挪动锚点与模考成绩档案、阶段蓝图与 Keep 风格子清单。
- **外置轨道与一句话变动板（v0.6 Orbit）**
  - **锚点骨架 + 弹性推进格**：顶部钉死不可挪动的硬锚点（如每周日 09:00 模考倒计时与成绩档案、08:00 起床与 23:30 晚间对账），中间按 `上午 / 下午 / 晚间 / 换脑 / 小格` 展示带实测进度条的弹性推进格，彻底告别传统死排日历“一晚起就全盘崩坏”。
  - **一句话变动板 + 草案确认制**：有意外变动只需写一句人话（如“31号跨年，1号缓不过来”），由内置 AI 或外部 Agent 自动重排并推送**待确认草案**，**你点击「确认应用」才生效**。
  - **外部 AI 监督接口（REST + MCP）**：私人云服务器内置独立令牌鉴权的 `/agent/v1/*` REST API 与 `/agent/v1/mcp` Streamable HTTP（外加本地 `hourglass mcp` stdio 桥接），让任意外部 AI（如 Muse）能直接读取三端真实作息与时长、写回草案与 23:30 真实对账复盘，详见 [docs/agent-api.md](docs/agent-api.md)。

---

## 快速安装

### Windows 11
1. 从 [Releases](https://github.com/akslcw/Hourglass/releases/latest) 下载 **`Hourglass-Setup-0.7.0.exe`** 并双击运行。
2. 在图形化安装向导中勾选所需选项（默认勾选开机静默驻留右下角托盘与开始菜单快捷方式），点击「立即安装」。
3. 安装完成后沙漏会自动静默常驻在任务栏右下角托盘：**单击沙漏图标**即可在右下角弹出自适应小窗，在「设置」中填入云服务器地址与同步口令即可三端互通；**右键托盘图标**可随时同步、暂停或退出。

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
