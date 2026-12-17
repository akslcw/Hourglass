---
name: "沙漏 Hourglass"
description: "日式高密度细线模块化（Japanese High-Density Mosaic）全生活与阶段计划时间对账设计系统"
colors:
  utility-red: "#c80010"
  utility-red-deep: "#a1000d"
  ink-black: "#111111"
  ink-secondary: "#262626"
  ink-muted: "#525252"
  ink-faint: "#666666"
  canvas-gray: "#f2f2f2"
  module-white: "#ffffff"
  header-gray: "#f7f7f7"
  hover-gray: "#ebebeb"
  life-ivory: "#faf8f2"
  drift-blush: "#fff5f5"
  rule-gray: "#d6d6d6"
  rule-strong: "#9e9e9e"
  rule-subtle: "#e5e5e5"
  status-green: "#126b32"
  status-amber: "#8a3c09"
typography:
  headline:
    fontFamily: "\"Noto Sans CJK SC\", \"PingFang SC\", \"Hiragino Kaku Gothic ProN\", \"Hiragino Sans GB\", \"Microsoft YaHei\", system-ui, -apple-system, sans-serif"
    fontSize: "19px"
    fontWeight: 900
    lineHeight: 1.25
    letterSpacing: "-0.02em"
  module-title:
    fontFamily: "\"Noto Sans CJK SC\", \"PingFang SC\", \"Hiragino Kaku Gothic ProN\", \"Hiragino Sans GB\", \"Microsoft YaHei\", system-ui, -apple-system, sans-serif"
    fontSize: "14px"
    fontWeight: 800
    lineHeight: 1.35
    letterSpacing: "-0.01em"
  metric-value:
    fontFamily: "\"Noto Sans CJK SC\", \"PingFang SC\", \"Hiragino Kaku Gothic ProN\", \"Hiragino Sans GB\", \"Microsoft YaHei\", system-ui, -apple-system, sans-serif"
    fontSize: "20px"
    fontWeight: 800
    lineHeight: 1.2
    letterSpacing: "-0.02em"
    fontFeature: "\"tnum\" 1"
  body:
    fontFamily: "\"Noto Sans CJK SC\", \"PingFang SC\", \"Hiragino Kaku Gothic ProN\", \"Hiragino Sans GB\", \"Microsoft YaHei\", system-ui, -apple-system, sans-serif"
    fontSize: "13px"
    fontWeight: 400
    lineHeight: 1.5
  label:
    fontFamily: "\"Noto Sans CJK SC\", \"PingFang SC\", \"Hiragino Kaku Gothic ProN\", \"Hiragino Sans GB\", \"Microsoft YaHei\", system-ui, -apple-system, sans-serif"
    fontSize: "12px"
    fontWeight: 700
    lineHeight: 1.35
  code:
    fontFamily: "ui-monospace, \"SFMono-Regular\", Menlo, Consolas, monospace"
    fontSize: "12px"
    fontWeight: 700
    lineHeight: 1.4
rounded:
  xs: "1px"
  sm: "2px"
  md: "2px"
spacing:
  mosaic-gap: "6px"
  cell-pad: "10px"
  section-pad: "12px"
  touch-min: "44px"
components:
  button-primary:
    backgroundColor: "{colors.utility-red}"
    textColor: "{colors.module-white}"
    rounded: "{rounded.sm}"
    padding: "4px 10px"
    height: "28px"
  button-primary-hover:
    backgroundColor: "{colors.utility-red-deep}"
  button-secondary:
    backgroundColor: "{colors.module-white}"
    textColor: "{colors.ink-black}"
    rounded: "{rounded.sm}"
    padding: "4px 10px"
    height: "28px"
  module-panel:
    backgroundColor: "{colors.module-white}"
    textColor: "{colors.ink-black}"
    rounded: "{rounded.sm}"
  module-tag:
    backgroundColor: "{colors.utility-red}"
    textColor: "{colors.module-white}"
    rounded: "{rounded.xs}"
    padding: "1px 6px"
  input-field:
    backgroundColor: "{colors.module-white}"
    textColor: "{colors.ink-black}"
    rounded: "{rounded.sm}"
    padding: "5px 9px"
    height: "30px"
---

# Design System: 沙漏 Hourglass

## Overview
**Creative North Star: "日式高密度执行对账台 (The High-Density Precision Mosaic)"**

沙漏 Hourglass 汲取日本当代高密度信息门户的版式纪律：以紧凑的 1px 细线矩形模块（6px 间距）紧贴铺满冷灰画布，让生理日（04:00 起算）的时间真相、阶段计划子任务工时与犀利导师批注在同一视口内严丝合缝地对账。界面把每一像素都留给高信噪比的客观记录与就地一步闭环，而不是装饰性的空白。

本系统明确拒绝两类常见陈词滥调：一是松散膨胀、大圆角阴影卡片套卡片、首屏被空洞留白占据的通用效率 SaaS 模板；二是充满压抑审讯感的企业监控后台与幼稚游戏化打卡勋章。夜间模式下系统整体切换为低眩光纯黑炭灰网格（`#111111` 底配 `#181818` 模块面），服务于睡前 3 分钟的安静复盘。

**Key Characteristics:**
- **1px 细线矩形马赛克**：全站采用 2px 直角矩形模块（`.mod`）与 6px 紧凑格栅间距，内部以通栏 1px 分隔线组织行项，严禁卡片套卡片。
- **功能红页签导航锚点**：每个功能模块顶栏左侧以实心功能红角标（`.mod-tag`）与模块标题同行并置，一眼锁定区域职责，绝不使用堆叠在标题上方的眉标。
- **真实时长体量映射**：时间轴行高与比例进度条直接随片段真实时长分级伸缩，配合生理日 04:00–次日 04:00 坐标轴，消除跨零点失真。
- **全色阶 WCAG AA 硬核对比度**：从主墨色到最浅辅助说明字均保证 ≥ 4.5:1 对比度，分类标签一律采用「实心色块 + 高对比中性字」而非低对比浅底彩字。

## Colors
冷峻干净的矿物白与冷灰拼贴网格，由浓黑墨字建立秩序，仅在关键行动、模块角标与舒适圈偏航告警处点亮高对比功能红。

### Primary
- **功能信号红 Utility Red** (`#c80010`): 用于模块顶栏角标（`.mod-tag`）、主行动按钮（`.btn-primary`）、激活导航底线、此刻指针及舒适圈偏航警示；与纯白文字形成 5.87:1 对比度，同时兼容亮色与暗色主按钮。
- **深信号红 Deep Utility Red** (`#a1000d`): 主按钮悬停与按压加深态。

### Neutral
- **浓墨黑 Ink Black** (`#111111`): 核心标题、关键数值、激活筛选胶囊与编号前三排行块（暗色对应 `#f5f5f5`）。
- **次级墨色 Secondary Ink** (`#262626`): 时间区间、表头标签、规则正文与次级按钮文字（暗色对应 `#d9d9d9`）。
- **静音炭灰 Muted Gray** (`#525252`): 辅助元数据、图表坐标刻度、禁用按钮文字与状态副文本（暗色对应 `#a8a8a8`）。
- **底线中灰 Faint Gray** (`#666666`): 输入框占位符与最低层级提示文字，在白底与浅灰底上均保持 ≥ 5.0:1 对比度（暗色对应 `#969696`）。
- **拼贴底版灰 Canvas Gray** (`#f2f2f2`): 纯正无偏色的日式门户根背景，烘托紧贴排布的白色细线模块（暗色对应 `#111111`）。
- **模块纯白 Module White** (`#ffffff`): 所有主工作模块与输入控件背景（暗色对应 `#181818`）。
- **顶栏浅灰 Header Gray** (`#f7f7f7`): 模块标题栏、输入工具条与分类筛选底色（暗色对应 `#1d1d1d`）。
- **生活象牙底 Life Ivory** (`#faf8f2`): 手动或随手记生活记录行的温和底色区分（暗色对应 `#1c1b17`）。
- **偏航警示底 Drift Blush** (`#fff5f5`): 未绑定阶段计划且连续停留超阈值的娱乐/社交行底色（暗色对应 `#241517`）。
- **结构细线灰 Rule Gray / Strong / Subtle** (`#d6d6d6` / `#9e9e9e` / `#e5e5e5`): 分别承载模块外框、交互控件边框与模块内部行分隔线。
- **语义采集绿 Status Green** (`#126b32`) 与 **暂停琥珀棕 Status Amber** (`#8a3c09`): 仅用于采集状态圆点与连接诊断结果。

### Named Rules
**The Utility Red Discipline Rule.** 功能红（`#c80010`）只服务于三件事：模块身份角标、首要提交动作、以及偏离阶段戒律的警示信号；绝不用作大面积装饰背景或普通分类色。
**The Swatch-Plus-Ink Rule.** 12 类时间活动色彩仅以 8×8px 实心直角方标（`.swatch`）或图表柱块出现，紧邻的分类文字一律使用高对比中性墨色，彻底杜绝浅彩底配浅彩字的低对比陷阱。

## Typography
**Display / Body / Label-Mono Fonts:** `"Noto Sans CJK SC", "PingFang SC", "Hiragino Kaku Gothic ProN", "Hiragino Sans GB", "Microsoft YaHei", system-ui, -apple-system, sans-serif` 统领全部中文界面标题与正文，辅以 `ui-monospace, "SFMono-Regular", Menlo, Consolas, monospace` 呈现规则匹配表达式与原始窗口标题。紧凑无衬线哥特黑体在密集网格中保持极佳的字怀清晰度，所有时间、时长与进度列强制开启等宽数字（`font-variant-numeric: tabular-nums`）。

### Hierarchy
- **Headline / Page H1** (900, `19px`, line-height `1.25`, tracking `-0.02em`): 各视图顶部通栏主标题（`.page-h1`），与模块标题拉开 1.36× 明确层级。
- **Metric Value** (800, `20px` / `17px`, line-height `1.2`, tracking `-0.02em`, tabular-nums): 核心对账格与周期趋势 KPI 数值。
- **Module Title / H2** (800, `14px`, line-height `1.35`, tracking `-0.01em`): 模块顶栏标题（`.mod-title`），始终与功能红角标同行排列。
- **Body** (400–600, `13px` 桌面 / `14px` 移动, line-height `1.5`): 时间轴活动主名称、导师复盘正文与表单输入内容。
- **Label & Micro Data** (600–700, `12px` 严格下限, line-height `1.35`): 模块角标、时间戳列、分类筛选芯片、图表轴刻度与状态说明——全站严禁低于 `12px` 的正文字号。

## Layout
- **桌面三栏高密度马赛克**（`> 1140px`）：最大容器宽 `1480px`（左右内边距 `8px`，模块间距 `6px`），今日工作台划分为 `292px`（左：生理日 2×2 核心对账格 + 阶段计划子任务工时表）、`minmax(0, 1fr)`（中：04:00–04:00 生理节律条 + 置顶统一随手记栏 + 比例时间轴）与 `334px`（右：导师实时对账问答 + 高频耗时事项 Top 8 排行），三栏在 `1440×900` 首屏内均衡收束。
- **平板双栏折算**（`769px–1140px`）：左栏 `276px` 与中栏并列，右侧导师与排行面板自然落入下方通栏。
- **移动端单手拇指工作台**（`≤ 768px`）：顶栏保持 `48px` 单行紧凑结构（仅今日页附带单行日期切换条，趋势与设置页绝不残留空行），三栏通过 `44px` 高三段切换条以 `v-show` 无损切换（保留聊天记录与输入草稿），所有可点击目标尺寸强制 ≥ `44×44px`。

## Elevation & Depth
全站工作面采用 **零阴影平面线框分层（Flat Tonal & Hairline Layering）**：模块与背景之间完全依靠底色阶差（`#f2f2f2` 画布 → `#ffffff` 模块面 → `#f7f7f7` 模块顶栏）与 `1px` 实线/虚线边框建立清晰边界，卡片表面严禁使用弥散投影或发光光晕。

**Shadow Vocabulary:**
- `--shadow-menu` (`0 6px 18px rgba(17, 17, 17, 0.14)` 亮色 / `0 8px 24px rgba(0, 0, 0, 0.55)` 暗色): 仅限脱离文档流的浮动层使用（顶栏采集状态下拉菜单与右下角撤销通知条）。

**The Zero Nested-Box Rule.** 模块（`.mod`）是唯一允许拥有四周边框的容器层级；模块内部的子任务、时间轴片段、核心对账格与隐私规则一律采用通栏 `1px` 分隔线（`border-bottom` / 网格内线）切分，禁止在边框容器内再套带边框的子卡片。

## Shapes
- **微直角几何**（`1px–2px` 圆角）：模块外框、按钮与输入框统一使用 `2px` 圆角，角标、色标方点与排行序号框使用 `1px` 圆角，拒绝胶囊大圆角（`999px`）与 `12px+` 软卡片。
- **禁止单侧边条**：任何带圆角的容器严禁设置单侧粗边框（如 `border-left: 4px`）；状态与分类区分统一通过内嵌 8×8px 直角方标（`.swatch`）或整行底色微染表达。
- **离线虚线语义**：离线空白行采用 `1px dashed` 分隔线与 `45°` 细斜纹色带（SVG pattern），与实线屏幕活动形成直接材质区分。

## Components

### Ruled Module (`.mod` + `.mod-head`)
高密度界面的基本原子容器：白底（`#ffffff`）、`1px` 实线灰框（`#d6d6d6`）、`2px` 圆角。顶栏最小高度 `30px`，浅灰底（`#f7f7f7`）配 `1px` 底分隔线，左侧固定由实心功能红角标（`.mod-tag`）引导 `14px` 粗黑模块标题（`.mod-title`），右侧承载紧凑行内工具按钮。

### Buttons (`.btn`, `.btn-primary`, `.row-btn`)
硬朗利落的直角矩形操作件（`2px` 圆角，桌面最小高 `24px–28px`，移动端自动撑满 `44px` 触控高度）。
- **Primary (`.btn-primary`)**: 功能红实心底配纯白粗体字，悬停加深至 `#a1000d`；禁用态切换为中性灰面（`#ebebeb` 底、`#d6d6d6` 框、`#525252` 字），绝不降级为半透明粉红。
- **Secondary / Row Action (`.btn`, `.row-btn`)**: 纯白底配结构灰边框（`#9e9e9e` / `#d6d6d6`），悬停底色转为 `#ebebeb` 且边框收紧为浓墨黑（`#111111`），`:focus-visible` 呈现 `2px solid #c80010` 清晰焦点环。
- **Danger (`.btn-danger`)**: 默认白底红框红字，悬停反转为实心功能红底白字；凡涉及删除子任务、生活记录或隐私规则，必须配合行内二次确认或 6 秒「撤销」通知条。

### Inputs & Unified Quick Capture (`.input`, `.select`, `.capture-bar`)
`1px` 强灰边框（`#9e9e9e`）、纯白底、桌面最小高 `30px`（移动端 `44px`）。聚焦时切换为 `2px` 功能红内轮廓线，无模糊发光晕。时间轴顶部的统一快记栏整合了自然语言输入（支持 `#T1` 自动绑定子任务）、子任务下拉选择与按需展开的精确起止时间段。

### Physiological 24h Rhythm Bar (`RhythmBar`)
沙漏的标志性全局导视件：横跨 `[04:00, 次日 04:00)` 的 `28px` 高直角 SVG 色带，屏幕与生活片段按真实分类色填充，离线间隙填充 `45°` 斜纹，当前时刻以 `3px` 功能红竖针穿透标记。每个色块均可通过鼠标点击、手指点选或键盘 `Tab + Enter` 直接平滑滚动并高亮对应时间轴行；下方紧接可点击筛选的分类汇总条。

### Proportional Timeline Row (`ActivityCard`, `LifeCard`, `OfflineCard`)
四列对齐的通栏分隔行（固定等宽时间列 `96px` + 时长数值与比例横条列 `66px` + 主信息与任务绑定标签列 + 右侧就地操作列）。行上下内边距按真实持续时长分为四档（`≤12m` 紧凑档至 `≥90m` 深度档），支持在行内直接展开绑定阶段子任务、创建分类/隐私规则或一键确认离线建议。

### Actionable Undo Toast (`ToastContainer`)
右下角（移动端底部通栏）浓墨黑底白字通知条（`1px` 灰框 + 前置状态方点），所有快速补记、忽略离线空白与删除操作均附带纯白高对比「撤销」按钮（停留 6 秒），确保高频单次点击零心理负担。

## Do's and Don'ts

### Do:
- **Do** 始终以本地 `04:00` 作为生理日切分边界渲染节律条、时间轴与趋势作息纵轴，并在趋势均值中排除尚未结束的当日。
- **Do** 使用「`.mod-tag` 实心红角标 + 同行 `.mod-title`」标识模块，保持 `6px` 模块间距与通栏 `1px` 内部分隔线。
- **Do** 确保亮/暗模式下所有正文、占位符与图表刻度的对比度 ≥ `4.5:1`，且最小字号不低于 `12px`。
- **Do** 在移动端（`≤ 768px`）将所有按钮、选择器、规则操作与图表列保持 ≥ `44×44px` 可触控尺寸，并用 `v-show` 保留抽屉/页签状态。
- **Do** 为所有表单 `<input>` / `<select>` 显式绑定 `<label for>`，并为一键写入或删除提供行内确认或 6 秒撤销。

### Don't:
- **Don't** 在任何标题上方放置全大写小号眉标（kicker / eyebrow）。
- **Don't** 在 `.mod` 模块内部再嵌套四周边框卡片（nested cards），或给圆角盒添加单侧粗色条（`border-left: 4px`）。
- **Don't** 使用 Emoji 或 Unicode 装饰字符充当界面图标；一律使用 `1.5px–1.8px` 统一线宽的内联 SVG。
- **Don't** 在离线空白行同时堆砌超过 4 个并列快捷分类按钮，或重复渲染与智能建议同分类的按钮。
- **Don't** 在图表或节律条上编写仅依赖鼠标 `:hover` 的交互；必须同时绑定点击/触控选中与键盘焦点。
