# Hourglass Local API Contract (v1)

The Go engine (`core/`) serves this API and the embedded PWA (`web/`) on
`http://127.0.0.1:7468` by default (`--addr` flag). All bodies are JSON,
UTF-8. All timestamps are **UTC epoch milliseconds** (`number`). Dates are
`YYYY-MM-DD` in the engine's local timezone.

Local `/api/*` endpoints need no auth (bound to loopback). `/sync/*` endpoints
require `Authorization: Bearer <device token>`.

Errors: HTTP 4xx/5xx with `{"error": "human readable message"}`.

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
      "suggestion": null
    }
  ],
  "totals": [{"category": "work", "durationMs": 0}],
  "topItems": [{"label": "WorkLens · 开发", "category": "work", "durationMs": 0}],
  "firstActiveAt": 0, "lastActiveAt": 0,
  "activeMs": 0, "offlineMs": 0
}
```
- `kind`: `activity` (screen use, consecutive same-label spans merged with gaps < 2 min; `fragments` = merged count), `life` (life entry; `id` is the life entry id, editable), `offline` (gap ≥ `offlineGapMinutes` with no activity and no life entry; `id` is `offline-<startedAt>`).
- `offline` segments may carry `suggestion: {"category": "sleep", "label": "睡眠", "reason": "夜间长时间离开屏幕"}`; otherwise `null`.
- Segments sorted by `startedAt`. For today, the open span is included with `endedAt = now`.
- `totals` sorted desc, excludes offline. `topItems` max 8.

### Life entries (manual / backfill)
- `POST /api/life-entries` body `{"startedAt", "endedAt", "category", "title", "note"}` → entry
- `PATCH /api/life-entries/{id}` partial body → entry
- `DELETE /api/life-entries/{id}` → `{"ok": true}`

Entry: `{"id", "startedAt", "endedAt", "category", "title", "note", "source": "manual"|"assistant"|"inferred"}`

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

### Assistant
- `GET /api/assistant/review?date=` → `{"content": "markdown", "model": "template"|"<model>", "createdAt": 0}` or `404` when none yet.
- `POST /api/assistant/review` body `{"date"}` → generates (AI if configured, otherwise deterministic Chinese template) and stores. Same shape.
- `POST /api/assistant/chat` body `{"messages": [{"role": "user"|"assistant", "content"}]}` → `{"reply", "model"}`. Engine injects a system prompt containing aggregated stats for the last 7 days (+ raw titles only if `sendRawTitles`). Without AI → `{"reply": "<friendly hint to configure a model + today's quick stats>", "model": "template"}`.
- `POST /api/assistant/note` body `{"text", "at": 0?}` → `{"entry": LifeEntry, "parsed": bool}`. With AI: parse into category/time range. Without AI: keyword heuristic (吃/饭→meal, 跑/健身/运动→exercise, 睡→sleep, 读/书→reading, 地铁/通勤/出门→commute, else other), 30-min block ending at `at` (default now).

### Trends
- `GET /api/trends?days=7` → `{"days": [{"date", "totals": [{"category", "durationMs"}], "firstActiveAt", "lastActiveAt", "activeMs"}]}` oldest first.

## Sync protocol (server side, Phase 1)

- `hourglass device add <name>` prints a token once (stored hashed).
- `POST /sync/v1/push` body `{"changes": [{"table": "activity_spans"|"life_entries"|"rules"|"assistant_notes", "row": {…all columns…}}]}` → `{"accepted": n}`. Last-writer-wins on `updated_at`; `deleted=1` is a tombstone.
- `GET /sync/v1/pull?since=<cursor>&limit=500` → `{"changes": […], "cursor": n, "more": bool}`. Excludes changes pushed by the calling device.
