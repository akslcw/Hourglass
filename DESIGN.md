---
name: "沙漏 Hourglass"
description: "表盘极简 · Things 3 / Apple Watch / Cron 跨端精密个人时间账本设计系统（Dark & Light 一等公民）"
colors:
  dark-canvas: "#0d0f12"
  dark-rail: "#111317"
  dark-surface: "#14171c"
  dark-elevated: "#1c2027"
  dark-ink: "#f3f5f8"
  dark-ink-secondary: "#d5dbe5"
  dark-ink-muted: "#848c9b"
  light-canvas: "#ffffff"
  light-rail: "#f5f6f8"
  light-surface: "#fcfcfd"
  light-inspector: "#f9fafb"
  light-ink: "#141619"
  light-ink-secondary: "#374151"
  light-ink-muted: "#6b7280"
  accent-blue-dark: "#3b82f6"
  accent-blue-light: "#2563eb"
  status-emerald-dark: "#34d399"
  status-emerald-light: "#10b981"
  status-amber-dark: "#f59e0b"
  status-amber-light: "#d97706"
  status-coral: "#e5484d"
typography:
  page-title:
    fontFamily: "\"PingFang SC\", \"Noto Sans CJK SC\", \"Microsoft YaHei\", system-ui, -apple-system, sans-serif"
    fontSize: "28px"
    fontWeight: 700
    lineHeight: 1.2
    letterSpacing: "-0.02em"
  metric-dial:
    fontFamily: "\"PingFang SC\", \"Noto Sans CJK SC\", system-ui, -apple-system, sans-serif"
    fontSize: "15px"
    fontWeight: 600
    lineHeight: 1.3
    fontFeature: "\"tnum\" 1"
  body:
    fontFamily: "\"PingFang SC\", \"Noto Sans CJK SC\", system-ui, -apple-system, sans-serif"
    fontSize: "14.5px"
    fontWeight: 400
    lineHeight: 1.55
rounded:
  xs: "6px"
  sm: "10px"
  md: "14px"
  lg: "18px"
  pill: "999px"
spacing:
  desktop-rail: "228px"
  tablet-rail: "84px"
  inspector-width: "356px"
  section-gap: "20px"
  card-pad: "20px"
components:
  horological-strip:
    description: "Apple Watch 同心三环（偏航/推进/专注）+ 等宽指标 + Cron 04:00–04:00 生理日节律条与珊瑚红实时指针"
  task-row:
    description: "Things 3 风格轻呼吸感任务行，当前焦点行以柔蓝背景与清晰圆环高亮，已完成行以祖母绿对勾退隐"
  adaptive-shell:
    description: "桌面端左侧 228px 导航轨 + 中央工作区 + 右侧检视栏；平板端 84dp Navigation Rail + 双栏分屏；手机端底部 4 项导航栏 + 右下角悬浮随手记"
---

# Design System: 沙漏 Hourglass

## Overview
**Creative North Star: 「表盘极简 · Horological Minimalism」**

融合 **Things 3 的克制呼吸感**、**Apple Watch 表盘数据美学** 与 **Cron (Notion Calendar) 的精密时间轴刻度**，建立覆盖 **Web 桌面端、OPPO Pad 平板端、OPPO Android 手机端** 的统一现代个人时间账本设计系统：

- **暗色与亮色双一等公民**：
  - 暗色模式：深邃曜石炭黑 `#0D0F12` 底面 + `#111317` 侧轨/检视栏 + `#14171C` 微阶卡片 + `1px` 极细冷白微边（`rgba(255,255,255,0.075)`），长时间常开桌面不刺眼。
  - 亮色模式：纯白主画布 `#FFFFFF` + `#F5F6F8` 雾灰侧轨 + `#F9FAFB` 检视栏 + `#E6E8EC` 细线，高对比清晰通透。
- **手术刀级四色语义纪律**：
  - **宝石蓝**（`#3B82F6` / `#2563EB`）：当前专注焦点与活跃导航态；
  - **祖母绿**（`#34D399` / `#10B981`）：已落袋推进格、实时采集正常状态；
  - **琥珀黄**（`#F59E0B` / `#D97706`）：待确认离屏空白与待审草案；
  - **珊瑚红**（`#E5484D`）：严格限定于偏航超限护栏与 04:00–04:00 实时时间指针。
- **跨端自适应拓扑**：
  - **Desktop (≥ 1100px)**：左侧 228px 导航轨 + 中央主工作区 + 右侧 356px 导师对账与实时时间流检视栏；
  - **Pad / Tablet (768px–1099px & Android ≥ 600dp)**：左侧 84dp 图标导航轨（Navigation Rail）+ 双栏分屏；
  - **Phone (< 768px & Android < 600dp)**：紧凑单栏表盘卡 + 单行导师偏航警报条 + 底部 4 项导航栏（NavigationBar）与悬浮随手记入口。

## Navigation & Motion Discipline
- **同平面切换原则**：一级导航（今天 / 账本 / 蓝图 / 设置）属于同一空间平面，切换必须原地使用 **160–180ms 克制交叉淡入淡出（配合轻微水平方向位移）**，底部胶囊导航栏 / 左侧导航轨常驻可见，并保留各 Tab 独立的列表滚动位置。
- **模态层级边界**：`ModalBottomSheet` 仅用于局部、临时性的上下文操作（如补全离屏时段、快速记一笔生活记录），严禁用来承载「设置」等一级导航页面。
- **去重入口**：一级导航中已常驻的「设置」不再在各页顶栏重复放置 `⚙` 按钮，保持顶栏聚焦于页面标题与同步状态。
