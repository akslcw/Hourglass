# Hourglass Project Agent Guidelines

Before modifying any code in this repository, read:
1. Local machine global rules (`~/.agents/AGENTS.md`, if present)
2. Project design system (`DESIGN.md`)

## Engineering & Product Invariants

### 1. Navigation & Spatial Motion Discipline
- Top-level peer destinations (**Today / Review / Blueprint / Settings**) live on the same spatial plane across Web, Desktop (Qt6), and Android (Phone & Pad).
- Peer tab switches must happen **in-plane** with a crisp, non-bouncy **160–180ms** crossfade/subtle directional slide while keeping the primary navigation bar/rail visible and preserving per-tab scroll state.
- **Never** use a `ModalBottomSheet`, popup window, or overlay dialog to host a primary navigation tab. Reserve modal sheets strictly for transient, scoped actions (e.g., filling an offline gap, logging a quick life entry).
- **Never** duplicate a primary navigation destination as an extra top-bar icon (e.g., redundant `⚙` gear icons when Settings is already in the bottom dock or left rail).

### 2. Drift & Classification Single Source of Truth
- **Drift definition**: within a physiological day (`04:00–04:00`), `drift` is the total duration of `leisure` + `social` segments **not bound** to any active `PlanTask` (`TaskID == ""`).
- All endpoints (`/api/orbit`, `/api/plan`, `/api/bar`, `/sync/v1/orbit`) must compute `driftMin` with this exact unbound-task rule so top-bar widgets, trays, and main screens always agree.
- Multi-keyword `PlanTask.MatchPattern` must split uniformly on `,`, `，`, `;`, `；`, `|` across timeline task resolution, daily block verification, and AI classification.
- Built-in fallback classification tables on Android (`UsageCollector.kt`) and Go (`classify.go`, `classifier.go`) must stay aligned; newly encountered `other` apps/sites accumulating `>= 3 min` are classified asynchronously via task-aware AI with cooldown and deduplication, persisting rules into `rules`.

### 3. Security & Public Repository Hygiene
- Never commit private server IP addresses, SSH keys, API keys, `.jks` keystores, `signing.properties`, or temporary packaged `.exe` binaries into this repository.
- Always run tests (`make test`) and verify builds before claiming completion.
