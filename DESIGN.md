---
name: "沙漏 Hourglass"
description: "暖砂纸韵 · 轻盈现代私人时间 App 设计系统（Warm Editorial Sand + Swiss Minimalist Dark Icon）"
colors:
  canvas-sand: "#f3efe7"
  surface-ivory: "#fdfbf7"
  surface-warm-tint: "#faf4e8"
  surface-pill: "#ede7dc"
  hairline-warm: "#e5ddd0"
  ink-espresso: "#1c1917"
  ink-stone: "#57534e"
  ink-sand: "#8c847a"
  sand-accent: "#c46d3b"
  obsidian-icon: "#111010"
  status-sage: "#437a5b"
  status-ochre: "#b77928"
  status-rust: "#b54738"
  mineral-work: "#4a6583"
  mineral-study: "#4e8072"
  mineral-leisure: "#c96a4b"
  mineral-social: "#8b6d8e"
  mineral-tools: "#8c857b"
  mineral-exercise: "#5b7c54"
  mineral-meal: "#c48b3b"
  mineral-commute: "#96735b"
  mineral-reading: "#4c7582"
  mineral-rest: "#6e947e"
  mineral-sleep: "#5a5c82"
typography:
  hero-metric:
    fontFamily: "\"PingFang SC\", \"Noto Sans CJK SC\", system-ui, -apple-system, sans-serif"
    fontSize: "44px"
    fontWeight: 600
    lineHeight: 1.1
    letterSpacing: "-0.03em"
    fontFeature: "\"tnum\" 1"
  page-title:
    fontFamily: "\"PingFang SC\", \"Noto Sans CJK SC\", system-ui, -apple-system, sans-serif"
    fontSize: "26px"
    fontWeight: 700
    lineHeight: 1.25
    letterSpacing: "-0.02em"
  body:
    fontFamily: "\"PingFang SC\", \"Noto Sans CJK SC\", system-ui, -apple-system, sans-serif"
    fontSize: "14.5px"
    fontWeight: 400
    lineHeight: 1.55
rounded:
  sm: "12px"
  md: "18px"
  lg: "24px"
  pill: "999px"
spacing:
  page-max: "780px"
  section-gap: "20px"
  card-pad: "22px"
components:
  button-primary:
    backgroundColor: "{colors.ink-espresso}"
    textColor: "{colors.surface-ivory}"
    rounded: "{rounded.pill}"
    height: "48px"
  hero-card:
    backgroundColor: "{colors.surface-ivory}"
    borderColor: "{colors.hairline-warm}"
    rounded: "{rounded.lg}"
    padding: "22px 24px"
---

# Design System: 沙漏 Hourglass

## Overview
**Creative North Star: 「暖砂纸韵 · Warm Editorial Sand」**

告别千篇一律的冷灰卡片、亮蓝按钮与极客后台表格，以「暖砂、微光、时间流逝」为品牌情绪锚点，建立跨 Android、Web PWA 与 Omarchy 顶部栏的统一轻盈消费级体验：

- **暖砂与象牙白层级**：底色 `#F3EFE7` 暖砂纸面，卡片 `#FDFBF7` 象牙白配 `#E5DDD0` 暖色细边，主按钮采用深焙炭黑 `#1C1917`，零刺眼霓虹蓝。
- **莫兰迪矿物色板**：分类色统一采用低饱和矿物色调（赤陶、雾梅、青苔、灰蓝、赭黄），多分类并列时保持静谧和谐。
- **表盘式数字排版**：主时长使用大小字重混排（大号半粗数字 + 轻细单位），全端启用等宽数字（`tnum`）。
- **瑞士极简暗黑品牌徽标**：哑光曜石底 `#111010` + 象牙铂金上碗 + 赤陶下碗 + 中心微光沙粒，统一应用于 Android 自适应图标、Android 13 主题单色图标与 Web PWA 图标。
- **克制交互原则**：主屏只保留最核心的「今日节奏 + 离屏随手记 + 干净时间流/排行」，所有次级操作（隐私屏蔽、计划关联、改分类）收入轻点抽屉或底部弹层，绝不在行面上堆满开关与按钮。
