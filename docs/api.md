# Hourglass Local API Contract (v1)

The Go engine (`core/`) serves this API and the embedded PWA (`web/`) on
`http://127.0.0.1:7468` by default (`--addr` flag). All bodies are JSON,
UTF-8. All timestamps are **UTC epoch milliseconds** (`number`).

Local `/api/*` endpoints need no auth (bound to loopback). `/sync/*` endpoints
require `Authorization: Bearer <device token>`.

Errors: HTTP 4xx/5xx with `{"error": "human readable message"}`.

## Physiological Day (`04:00` Rollover)

Dates are `YYYY-MM-DD` in the engine's local timezone using a **04:00 local rollover** (`DayRolloverHour = 4`):
- Any local timestamp with `hour < 4` (e.g. `00:15` late-night activity) belongs to the **previous** calendar date's physiological day.
- A physiological day `date = YYYY-MM-DD` spans `[date 04:00:00 local, date+1 04:00:00 local)` (`dayStartAt` to `dayEndAt` in epoch ms).
- Endpoints accepting an optional `date` parameter (`/api/timeline`, `/api/plan`, `/api/assistant/review`) default to the current physiological date.

## Categories

One shared set used by activity spans, life entries and rules:

| key | 中文 | used for |
| --- | --- | --- |
| `work` | 工作 | coding, docs, office |
| `study` | 学习 | reading docs, courses, papers |
| `leisure` | 娱乐 | video, games, music, short video |
| `social` | 社交 | chat apps, social feeds |
| `tools` | 工具 | file manager, settings, terminal w/o project |
| `sleep` | 睡眠 | life |
| `meal` | 吃饭 | life |
| `exercise` | 运动 | life |
| `commute` | 通勤/外出 | life |
| `reading` | 阅读 | life (offline reading) |
| `rest` | 休息 | life, idle |
| `other` | 其他 | fallback |

## Endpoints

### `GET /api/status`
```json
{
  "version": "0.1.0",
  "device": {"id": "…", "name": "omarchy-laptop", "platform": "linux_hyprland"},
  "collector": {"name": "hyprland", "state": "running", "detail": ""},
  "presence": "active",
  "pausedUntil": null,
  "current": {"app": "firefox", "title": "…", "label": "抖音", "category": "leisure", "startedAt": 0},
  "ai": {"configured": false, "model": ""}
}
```
- `collector.state`: `running` | `unavailable` | `paused`
- `presence`: `active` | `idle`
- `pausedUntil`: ms, `-1` = paused until manual resume, `null` = not paused
- `current`: `null` when idle/paused/no window. When privacy rule hides the title, `title` is `""`.

### `GET /api/timeline?date=YYYY-MM-DD`
```json
{
  "date": "2026-12-17",
  "dayStartAt": 0,
  "dayEndAt": 0,
  "segments": [
    {
      "id": "…",
      "kind": "activity",
      "startedAt": 0, "endedAt": 0, "durationMs": 0,
      "category": "work",
      "label": "WorkLens · 开发",
      "app": "code", "title": "main.go — WorkLens — Visual Studio Code",
      "project": "WorkLens", "site": "",
      "devicePlatform": "linux_hyprland",
      "fragments": 3,
      "taskId": "…", "taskCode": "T1", "taskTitle": "重构沙漏核心引擎",
      "suggestion": null
    }
  ],
  "totals": [{"category": "work", "durationMs": 0}],
  "topItems": [{"label": "WorkLens · 开发", "category": "work", "durationMs": 0}],
  "firstActiveAt": 0, "lastActiveAt": 0,
  "activeMs": 0, "lifeMs": 0, "offlineMs": 0
}
```
- `dayStartAt` / `dayEndAt`: physiological window `[date 04:00:00, date+1 04:00:00)` in epoch ms. For the current physiological day, open spans and trailing offline gaps are capped at `now`.
- `kind`: `activity` (screen use, consecutive same-label & same-task spans merged with gaps < 2 min; `fragments` = merged count), `life` (life entry; `id` is the life entry id, editable), `offline` (gap ≥ `offlineGapMinutes` with no activity and no life entry; `id` is `offline-<startedAt>`).
- Task resolution on `activity` and `life` segments (`taskId`, `taskCode`, `taskTitle`, or `""` when unbound):
  1. Explicit `task_id` stored on the span or life entry (if pointing to a non-deleted `plan_task`).
  2. Otherwise, first active `plan_task` (`sort_order` asc) with a non-empty `match_pattern` matching `app`, `title`, `project`, `site`, or `label` (case-insensitive substring).
  3. Consecutive activity spans resolving to different `taskId`s are never merged.
- `offline` segments may carry `suggestion`:
  - Gap overlapping `23:00–08:00` and `>= 3h` → `{"category": "sleep", "label": "睡眠", "reason": "夜间长时间离开屏幕"}`
  - Gap overlapping `11:30–13:45` or `17:30–20:00` and `>= 35m` → `{"category": "meal", "label": "吃饭", "reason": "用餐时段离开屏幕"}`
  - Otherwise `null`.
- `firstActiveAt` / `lastActiveAt`: computed from **non-sleep** `activity` and **non-sleep** `life` segments within the physiological day (`null` when none).
- `totals`: sorted desc, includes both `activity` and non-offline `life` segment durations by category. `topItems` max 8.
- `activeMs`: total `activity` duration; `lifeMs`: total `life` duration; `offlineMs`: total `offline` duration.

### `POST /api/timeline/bind`
Binds (or unbinds when `taskId` is `""`) a timeline segment to a plan subtask:
- Body: `{"kind": "activity"|"life", "id": "…", "startedAt": 0, "endedAt": 0, "app": "", "taskId": "…"}`
- For `life`: updates `life_entries.task_id` for `id`.
- For `activity`: updates `activity_spans.task_id` for all non-deleted spans overlapping `[startedAt, endedAt]` (matching `app` case-insensitively if non-empty), logging sync changes.
- Response: `{"ok": true, "updated": n}`

### Stage Plan & Subtasks
- `GET /api/plan?date=YYYY-MM-DD` (defaults to current physiological date):
  ```json
  {
    "date": "2026-12-17",
    "plan": {"id": "…", "title": "Q4 核心冲刺", "guardrail": "23:30 停止刷短视频"} ,
    "tasks": [
      {
        "id": "…", "planId": "…", "code": "T1", "title": "完成时间引擎升级",
        "targetDailyMin": 180, "matchPattern": "hourglass",
        "status": "active", "sortOrder": 1,
        "todayMs": 0, "weekMs": 0, "segmentsToday": 0
      }
    ],
    "todayPlannedMs": 10800000,
    "todayInvestedMs": 0,
    "todayDriftMs": 0
  }
  ```
  - `plan` is `null` if no active stage plan exists yet.
  - `todayPlannedMs`: sum of `targetDailyMin * 60000` across `active` tasks.
  - `todayInvestedMs`: sum of non-offline segments on `date` bound to any plan task.
  - `todayDriftMs`: sum of `leisure` + `social` segments on `date` NOT bound to any plan task.
  - `weekMs`: bound duration across the 7 physiological days ending at `date`.
- `PUT /api/plan` body `{"title": "…", "guardrail": "…"}` → creates or updates the active `stage_plan`, returns `GET /api/plan` payload.
- `POST /api/plan/tasks` body `{"title": "…", "code": "T1"?, "targetDailyMin": 60, "matchPattern": ""}` → auto-creates an active `stage_plan` if none exists, auto-assigns `code` (`T1`, `T2`, …) if empty, returns created task (`PlanTaskView`).
- `PATCH /api/plan/tasks/{id}` partial body `{"title"?, "code"?, "targetDailyMin"?, "matchPattern"?, "status"?, "sortOrder"?}` (`status`: `"active"` | `"done"`) → updates and returns task.
- `DELETE /api/plan/tasks/{id}` → tombstones task (`deleted=1`), returns `{"ok": true}`.

### Life entries (manual / backfill)
- `POST /api/life-entries` body `{"startedAt", "endedAt", "category", "title", "note", "taskId"?}` → entry
- `PATCH /api/life-entries/{id}` partial body `{"startedAt"?, "endedAt"?, "category"?, "title"?, "note"?, "taskId"?}` → entry
- `DELETE /api/life-entries/{id}` → `{"ok": true}`

Entry: `{"id", "startedAt", "endedAt", "category", "title", "note", "source": "manual"|"assistant"|"inferred", "taskId": ""}`

### Rules
- `GET /api/rules` → `{"rules": [Rule], "builtin": [Rule]}` (builtin are read-only defaults)
- `POST /api/rules` body `{"ruleType", "matchField", "pattern", "category", "label"}` → Rule
- `DELETE /api/rules/{id}` → `{"ok": true}`

Rule: `{"id", "ruleType": "privacy_skip"|"privacy_app_only"|"category", "matchField": "app"|"title"|"any", "pattern": "case-insensitive substring", "category": "", "label": ""}`
- `privacy_skip`: span not stored at all. `privacy_app_only`: stored with empty title. `category`: forces category (and optional label).
- User rules beat builtin rules; privacy is evaluated before categorisation.

### Pause
- `POST /api/pause` body `{"minutes": 30}` (`0` = until resume) → status
- `POST /api/resume` → status

### Settings
- `GET /api/settings` → `{"ai": {"baseUrl": "https://api.deepseek.com/v1", "model": "deepseek-chat", "hasKey": false, "sendRawTitles": false}, "offlineGapMinutes": 25, "deviceName": "…"}`
- `PUT /api/settings` same shape; `ai.apiKey` optional (write-only, `""` clears, omitted keeps). Returns GET shape.

### Assistant (精准人生生活导师)
- `GET /api/assistant/review?date=` → `{"content": "markdown", "model": "template"|"<model>", "createdAt": 0}` or `404` when none yet.
- `POST /api/assistant/review` body `{"date"?}` → generates mentor-grade daily review (LLM if configured, otherwise deterministic Chinese mentor template) incorporating active Stage Plan, subtask `todayMs` vs `targetDailyMin` & `weekMs`, `todayDriftMs` (unbound leisure/social drift), and post-23:30 late-night activity vs `guardrail`, then stores and returns same shape.
- `POST /api/assistant/chat` body `{"messages": [{"role": "user"|"assistant", "content"}]}` → `{"reply", "model"}`. Engine injects mentor system prompt with active Stage Plan, subtask progress, comfort-zone drift, and 7-day physiological stats (+ raw titles only if `sendRawTitles`). Without AI → deterministic mentor summary + setup hint (`model: "template"`).
- `POST /api/assistant/note` body `{"text", "at": 0?, "taskId": ""?}` → `{"entry": LifeEntry, "parsed": bool}`. If `taskId` is omitted/empty, automatically detects `#T1` / `T1` task code or exact task title substring in `text` and binds `entry.taskId`. With AI: parses category/time range. Without AI: keyword heuristic (吃/饭→meal, 跑/健身/运动→exercise, 睡→sleep, 读/书→reading, 地铁/通勤/出门→commute, else other), 30-min block ending at `at` (default now).
- `POST /api/assistant/test` optional body `{"baseUrl"?, "model"?, "apiKey"?}` → tests AI connectivity using unsaved form overrides (falling back to stored settings when `apiKey`/`baseUrl`/`model` are omitted or empty) via a minimal `"Reply with OK"` completion request (15s timeout). Returns `{"ok": true, "model": "…", "latencyMs": 123, "reply": "OK"}` or HTTP 400/502 `{"error": "具体失败原因"}`.

### Trends
- `GET /api/trends?days=7` → `{"days": [{"date", "dayStartAt": 0, "isToday": false, "totals": [{"category", "durationMs"}], "firstActiveAt", "lastActiveAt", "activeMs"}]}` oldest first, covering physiological days `[04:00, next 04:00)`.

## Sync protocol (server side, Phase 1)

- `hourglass device add <name>` prints a token once (stored hashed).
- `POST /sync/v1/push` body `{"changes": [{"table": "activity_spans"|"life_entries"|"rules"|"assistant_notes"|"stage_plans"|"plan_tasks", "row": {…all columns…}}]}` → `{"accepted": n}`. Last-writer-wins on `updated_at`; `deleted=1` is a tombstone. `activity_spans` and `life_entries` include `task_id`.
- `GET /sync/v1/pull?since=<cursor>&limit=500` → `{"changes": […], "cursor": n, "more": bool}`. Excludes changes pushed by the calling device.
