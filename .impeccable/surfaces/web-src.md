---
version: 1
slug: "web-src"
primary_target: "web/src"
related_targets: []
---

# Surface Brief: Hourglass Web Workbench (`web/src`)

- **Scope:** `web/src` (`/`, `/trends`, `/settings`)
- **Mode:** `operate`
- **Audience & Job:** 多设备自我驱动型用户在日间 10–30 秒校准当下与绑定阶段子任务、睡前 3 分钟按生理日（04:00–次日 04:00）复盘全天真实投入与舒适圈偏航。
- **Constraints:** 嵌入式零外部 UI/图表库依赖；亮/暗模式全站对比度 ≥ 4.5:1；禁用眉标（kicker）、圆角单侧色条（side-tab）、卡套卡（nested-cards）与 Emoji 充当图标；移动端触控热区 ≥ 44×44px。

## Direction contract

- **THESIS:** 以日本当代高密度门户的 1px 细线拼贴格栅承载「生理日时间真相 × 阶段子任务工时对账」，彻底拒绝松散留白与通用圆角 SaaS 监控卡片。
- **OWN-WORLD:** `#F2F2F2` 冷灰底版上紧贴铺排 `#FFFFFF` 直角（2px）1px 细线模块，配 `#111111` 浓黑哥特黑体、等宽数字（tabular-nums）与高对比功能红 `#C80010` 实心页签/主行动按钮；夜间自动切换低眩光深炭网格。
- **STORY:** 打开即看清生理日 04:00 起算的真实时间体量、各阶段子任务今日实投进度与未绑定偏航时长，随手一句话记入离线生活或就地绑定子任务/设隐私规则，睡前由犀利导师按真实证据复盘纠偏。
- **FIRST VIEWPORT:** 44px 单行紧凑顶栏之下，桌面端铺开 6px 间距三栏细线马赛克（左栏：生理日 4 格核心对账 + 阶段计划与子任务工时进度表；中栏：04:00–04:00 可点选生理节律条 + 置顶统一随手记/任务绑定输入栏 + 最新在前且行高随真实时长分级的时间流；右栏：导师对账复盘与持久化对话页签）。
- **FORM:** Challenger #2 `japanese-high-density-web` (chosen by user over assigned index 4), `seed:e4c85eccbc8dcb34`.
- **FINISH:** "unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance"
