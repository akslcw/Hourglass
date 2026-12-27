# Hourglass External AI Agent & MCP Integration (`v0.6`)

Hourglass exposes a single, safe, Bearer-authenticated integration surface on your cloud server (`hourglass serve`) so external AI assistants (such as Muse, Claude Code, Codex, or scheduled automation agents) can:

1. Read your **real cross-device activity, wake/sleep rhythm, daily blocks, anchors & exam scores, and natural-language Change Board notes**.
2. Submit **pending schedule/rebalance proposals** (never silently overwriting live blocks — changes only apply after the user taps **Confirm**).
3. Write **daily reconciliation reviews** (e.g. 23:30 check-in) and **anchor exam scores** that sync automatically to Omarchy, Windows 11, and Android.

---

## Authentication

All `/agent/v1/*` endpoints require an independent Agent API Key (configured via `HOURGLASS_AGENT_KEY` or `POST /api/agent/config`):

```http
Authorization: Bearer <HOURGLASS_AGENT_KEY>
```

---

## Option A: Native MCP (Recommended for MCP-capable Assistants)

### 1. Remote Streamable HTTP MCP
Point your MCP client directly at:
- **URL**: `http://<YOUR_SERVER>:7468/agent/v1/mcp`
- **Header**: `Authorization: Bearer <HOURGLASS_AGENT_KEY>`

### 2. Local Stdio MCP Bridge
If your client only supports local stdio MCP commands:
```bash
HOURGLASS_AGENT_URL="http://<YOUR_SERVER>:7468" \
HOURGLASS_AGENT_KEY="<HOURGLASS_AGENT_KEY>" \
hourglass mcp
```

### Exposed MCP Tools
| Tool | Purpose |
| :--- | :--- |
| `hourglass_get_context` | Read 1–30 days of merged multi-device time, wake/last-active clock, daily blocks, anchors & scores, stage plan, and open Change Board notes. |
| `hourglass_list_change_notes` | Lightweight poll for open/unprocessed natural-language notes from the Change Board. |
| `hourglass_submit_proposal` | Submit a `pending` schedule/rebalance draft (`summary` + `ops`). Awaits user confirmation. |
| `hourglass_write_reconcile` | Write the 23:30 daily reconciliation Markdown review back into Hourglass (syncs to all devices). |
| `hourglass_record_anchor_score` | Record a mock-exam or milestone score onto an event anchor (e.g. Sunday mock exam). |

---

## Option B: Standard HTTP REST API (Best for Cron / Scripts / Universal Agents)

### 1. Read Full Context
```bash
curl -s -H "Authorization: Bearer $HOURGLASS_AGENT_KEY" \
  "http://<YOUR_SERVER>:7468/agent/v1/context?date=2026-12-27&days=7"
```
The response includes:
- `days`: merged multi-device active time, actual wake/last-active clock, top apps, offline gaps;
- `anchors`: immovable events (with `daysUntil` / `passedToday` / `scores`) & rhythm targets;
- `dailyBlocks`: already-scheduled elastic blocks (`date-1` to `date+7`);
- `unscheduledTodos`: loose todos (`slot: "todo", date: ""`) dropped by the user — **as the user's schedule assistant, slot these into appropriate free time windows** using `move_block` in `POST /agent/v1/proposals`;
- `openChangeNotes`: natural-language changes and `[目标]` goal statements awaiting scheduling proposals.

### 2. Poll Open Change-Board Notes (Cheap Heartbeat)
```bash
curl -s -H "Authorization: Bearer $HOURGLASS_AGENT_KEY" \
  "http://<YOUR_SERVER>:7468/agent/v1/change-notes?status=open"
```

### 3. Submit a Schedule / Rebalance Proposal (Draft Only)
```bash
curl -s -X POST \
  -H "Authorization: Bearer $HOURGLASS_AGENT_KEY" \
  -H "Content-Type: application/json" \
  "http://<YOUR_SERVER>:7468/agent/v1/proposals" \
  -d '{
    "noteId": "<optional-change-note-id>",
    "author": "muse",
    "summary": "已将12.31与1.1标记为跨年报备日，提前匀出一格资料分析到12.28上午，周日09:00粉笔模考锚点不动。",
    "ops": [
      {"op": "mark_day_reported", "date": "2026-12-31", "title": "跨年报备"},
      {"op": "mark_day_reported", "date": "2027-01-01", "title": "跨年休整"},
      {"op": "upsert_block", "date": "2026-12-28", "slot": "morning", "title": "资料分析 · 4篇限时32分钟", "targetMin": 75}
    ]
  }'
```

**Supported `ops`**:
- `upsert_block`: create/update an elastic daily block (`date`, `slot`: `morning|afternoon|evening|flex|habit`, `title`, `targetMin`, optional `taskId`, `status`, `note`)
- `move_block`: move an existing `blockId` to a new `date` / `slot` / `status`
- `mark_day_reported`: mark `date` as a reported change/off day (`reported_off`) so evening reconciliation does not penalize it as a slip
- `upsert_anchor`: create/update an event or rhythm anchor (`kind`: `event|rhythm`, `title`, `timeOfDay`, `date` or `weekday` `0–6`, `pinned`)
- `upsert_blueprint`: replace the active stage blueprint (`blueprint`: `{ title, guardrail, tasks: [{ code, groupName, deadline, title, targetDailyMin, matchPattern, checklist }] }`). Always populate `deadline` (`YYYY-MM-DD` when known), `matchPattern` (comma-separated app/site/window keywords for automatic time attribution), and `checklist`. If the blueprint mentions any event anchor missing from `context.anchors`, include an `upsert_anchor` op in the same proposal.
- `delete_block`: soft-delete an existing `blockId`

> **Hard Safety Rule**: Never delete or reschedule a `pinned: true` event anchor unless the user explicitly asks. All proposals stay `pending` until the user clicks **Apply** in Hourglass.

### 4. Write 23:30 Daily Reconciliation
```bash
curl -s -X POST \
  -H "Authorization: Bearer $HOURGLASS_AGENT_KEY" \
  -H "Content-Type: application/json" \
  "http://<YOUR_SERVER>:7468/agent/v1/reconcile" \
  -d '{
    "date": "2026-12-27",
    "author": "muse",
    "content": "## 今日对账（23:30）\n- 起床时间：实际 08:14（锚点 08:00，基本达标）\n- 今日推进：已完成 3/4 格..."
  }'
```

### 5. Record Mock-Exam / Milestone Score
```bash
curl -s -X POST \
  -H "Authorization: Bearer $HOURGLASS_AGENT_KEY" \
  -H "Content-Type: application/json" \
  "http://<YOUR_SERVER>:7468/agent/v1/anchors/score" \
  -d '{
    "anchorTitle": "粉笔模考",
    "date": "2027-01-03",
    "score": "71.5",
    "detail": "资料 80% (29m) · 判断 75% (33m) · 言语 72%"
  }'
```

---

## Optional Event Webhook (Instant Change-Board Wakeup)

Set `webhookUrl` via `POST /api/agent/config` to receive an immediate HTTP `POST` whenever the user submits a new Change Board note:
```json
{
  "event": "change_note.created",
  "timestamp": 1798365000000,
  "data": {
    "id": "...",
    "content": "31号去跨年，1号大概率缓不过来",
    "affectedDates": ["2026-12-31", "2027-01-01"],
    "status": "open"
  }
}
```
The webhook request includes header `X-Hourglass-Agent-Key: <HOURGLASS_AGENT_KEY>` for verification.
