# Hourglass（沙漏）

> 本地优先、事件驱动、极省电的私人全生活数字助理。

原 WorkLens v1（企业监管版）已完整归档在 `legacy/v1` 分支及 `v1-enterprise-archive` 标签。`main` 分支是全新重构的 **Hourglass**（v2）：单文件运行、零 Docker/Java/PostgreSQL 依赖、常驻内存约 16 MiB、闲置近乎 0% CPU。

## 核心特性（Phase 1 已就绪）

- **纯事件驱动采集（Omarchy / Hyprland）**：直接监听 Hyprland `.socket2.sock` 窗口切换与标题变化，并通过纯 Go Wayland `ext-idle-notify-v1` 客户端感知闲置——无需轮询、不改系统配置。
- **单文件本地优先引擎**：Go + 纯 Go SQLite（WAL 模式）+ 内嵌 Vue 3 PWA，编译为单一 ~12 MB 可执行文件，数据全部存在本机 `$XDG_DATA_HOME/hourglass`（默认 `~/.local/share/hourglass`）。
- **智能隐私盾**：自动跳过无痕窗口与密码管理器（KeePassXC / Bitwarden / 1Password），聊天类应用默认仅记应用名不记标题，支持自定义规则与一键暂停。
- **时间轴 + 生活助理双核界面**：
  - 顶部 24 小时色彩节奏条 + 今日汇总；
  - 连续同类活动自动合并、离线空白自动识别并支持一键补录（含夜间睡眠 / 餐点智能建议）；
  - 生活助理支持每日复盘、自然语言随手记与近 7 天记忆问答；
  - 支持任意 OpenAI 兼容模型（DeepSeek / 通义 / Gemini / 本地 Ollama），默认只发送汇总指标不发原始标题，**不配置 API Key 时全部功能仍可离线完整使用**（内置中文模板复盘）。
- **多端同步协议底座**：内置设备配对令牌（SHA-256 哈希存储）与 `/sync/v1/push`、`/sync/v1/pull`（最后写入胜出 + 墓碑删除），为后续 Phase 2（Windows 11）与 Phase 3（OPPO Android 手机/平板）打好基础。

## 项目结构

```text
.
├── core/                 # Go 单文件引擎（SQLite + 隐私盾 + 分类 + Hyprland/Wayland 采集 + 同步 + 内嵌 PWA）
│   ├── cmd/hourglass/    # CLI 入口
│   ├── internal/         # 核心模块
│   └── packaging/        # systemd user unit 示例
├── web/                  # Vue 3 + TypeScript 响应式 PWA（无重型 UI/图表库）
├── docs/api.md           # 本地 API 与同步协议契约
├── Makefile              # 构建、测试、运行脚本
└── mise.toml             # Go 工具链版本固定
```

## 快速开始

### 1. 构建单文件

```bash
cd web && npm install && cd ..
make build
```

产物位于 `bin/hourglass`（约 12 MB，已内嵌完整 Web/PWA 界面）。

### 2. 启动

```bash
./bin/hourglass run
```

默认监听 `http://127.0.0.1:7468`，用浏览器打开即可查看今日时间轴与生活助理，也可安装为桌面/手机 PWA。

### 3. 常用 CLI 命令

```bash
./bin/hourglass status              # 查看采集状态与当前活动
./bin/hourglass pause 30            # 暂停采集 30 分钟（不填分钟则暂停直到手动恢复）
./bin/hourglass resume              # 恢复采集
./bin/hourglass device add my-phone # 生成用于多端同步的设备配对令牌（仅显示一次）
./bin/hourglass version             # 查看版本
```

### 4. 配置开机自启（可选，Omarchy / systemd user）

```bash
install -Dm755 bin/hourglass ~/.local/bin/hourglass
install -Dm644 core/packaging/hourglass.service ~/.config/systemd/user/hourglass.service
systemctl --user daemon-reload
systemctl --user enable --now hourglass.service
```

> 若桌面会话未自动把 Wayland/Hyprland 环境变量导入 systemd user，可在 Hyprland 启动项中执行一次：
> `systemctl --user import-environment HYPRLAND_INSTANCE_SIGNATURE WAYLAND_DISPLAY`

## 开发与测试

```bash
# 运行全部后端（go vet + go test -race）与前端（Vitest）测试
make test

# 仅调试前端界面（内置中文模拟数据，无需启动引擎）
cd web && npm run dev:mock

# 交叉编译 Windows 端框架（Phase 2 将补齐 Win11 事件钩子采集器）
make build-windows
```

## 路线图

- [x] **Phase 1**：Go 本地引擎 + Omarchy (Hyprland + Wayland 闲置) 零轮询采集 + 隐私盾 + 双核 PWA + 同步服务端
- [ ] **Phase 2**：Windows 11 原生事件钩子采集器 + 托盘 + 双系统同步客户端与自托管同步中心
- [ ] **Phase 3**：OPPO 手机 / 平板 Android 原生端（`UsageStatsManager` 零保活批量读取 + Health Connect）
- [ ] **Phase 4**：可选浏览器扩展（精确域名与无痕识别）、Omarchy 状态栏微组件、节律提醒
