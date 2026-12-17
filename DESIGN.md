---
name: "沙漏 Hourglass"
description: "轻盈现代消费级日常 App 设计系统（Opal / 极简版 Apple 屏幕使用时间气质）"
colors:
  accent-blue: "#3b63f6"
  accent-blue-deep: "#2950e0"
  ink-primary: "#12161f"
  ink-secondary: "#3b4252"
  ink-muted: "#626b7c"
  canvas-light: "#f5f6f8"
  surface-white: "#ffffff"
  surface-subtle: "#f0f2f6"
  status-green: "#16a34a"
  status-amber: "#d97706"
  status-red: "#dc2626"
typography:
  hero-metric:
    fontFamily: "\"PingFang SC\", \"Noto Sans CJK SC\", system-ui, -apple-system, sans-serif"
    fontSize: "32px"
    fontWeight: 800
    lineHeight: 1.15
    letterSpacing: "-0.03em"
    fontFeature: "\"tnum\" 1"
  page-title:
    fontFamily: "\"PingFang SC\", \"Noto Sans CJK SC\", system-ui, -apple-system, sans-serif"
    fontSize: "22px"
    fontWeight: 800
    lineHeight: 1.25
    letterSpacing: "-0.02em"
  body:
    fontFamily: "\"PingFang SC\", \"Noto Sans CJK SC\", system-ui, -apple-system, sans-serif"
    fontSize: "14.5px"
    fontWeight: 400
    lineHeight: 1.55
rounded:
  sm: "12px"
  md: "16px"
  lg: "22px"
  pill: "999px"
spacing:
  page-max: "780px"
  section-gap: "18px"
  card-pad: "20px"
components:
  button-primary:
    backgroundColor: "{colors.accent-blue}"
    textColor: "{colors.surface-white}"
    rounded: "{rounded.pill}"
    padding: "0 16px"
    height: "38px"
  hero-card:
    backgroundColor: "{colors.surface-white}"
    textColor: "{colors.ink-primary}"
    rounded: "{rounded.lg}"
    padding: "22px 24px"
---

# Design System: 沙漏 Hourglass

## Overview
**Creative North Star: "轻盈现代私人时间 App (Airy Modern Personal App)"**

彻底告别极客后台与三栏密密麻麻的表格面板，转向像 Opal 与 Apple 屏幕使用时间一样的消费级日常 App 体验：居中单列（`780px`）、大留白与呼吸感、柔和圆角与淡渐变主卡片、一屏只聚焦一件事。

- **主屏只留最核心的体验**：日期切换 + 今日重点大数字与圆润 24h 节律条 + 随手记一笔 + 干净时间流。所有次级操作（关联计划、改分类、隐藏标题）藏进点击展开的轻抽屉，行面上绝不堆满按钮。
- **右下角悬浮「导师」入口**：需要复盘或对话时一键呼出浮层抽屉，平时安静退场，不侵占主屏空间。
- **功能按页分离**：`今天`、`计划`、`趋势`、`设置` 四个独立页面各司其职，为后续演进为原生手机/桌面 App 打下一致的交互骨架。
