/** Types mirroring docs/api.md (v1). All timestamps are UTC epoch ms. */

export type CollectorState = 'running' | 'unavailable' | 'paused'
export type Presence = 'active' | 'idle'

export interface Status {
  version: string
  device: { id: string; name: string; platform: string }
  collector: { name: string; state: CollectorState; detail: string }
  presence: Presence
  /** ms; -1 = until manual resume; null = not paused */
  pausedUntil: number | null
  current: {
    app: string
    title: string
    label: string
    category: string
    startedAt: number
  } | null
  ai: { configured: boolean; model: string }
}

export interface Suggestion {
  category: string
  label: string
  reason: string
}

export type SegmentKind = 'activity' | 'life' | 'offline'

export interface Segment {
  id: string
  kind: SegmentKind
  startedAt: number
  endedAt: number
  durationMs: number
  category: string
  label: string
  app: string
  title: string
  project: string
  site: string
  deviceId?: string
  deviceName?: string
  devicePlatform: string
  fragments: number
  taskId?: string
  taskCode?: string
  taskTitle?: string
  suggestion: Suggestion | null
  note?: string
}

export interface CategoryTotal {
  category: string
  durationMs: number
}

export interface TopItem {
  label: string
  category: string
  durationMs: number
}

export interface DeviceTotal {
  deviceId: string
  deviceName: string
  platform: string
  durationMs: number
}

export interface AppSummary {
  key: string
  label: string
  category: string
  primaryApp: string
  totalMs: number
  sessionCount: number
  devices: DeviceTotal[]
  segments: Segment[]
}

export interface Timeline {
  date: string
  dayStartAt?: number
  dayEndAt?: number
  segments: Segment[]
  totals: CategoryTotal[]
  topItems: TopItem[]
  deviceTotals?: DeviceTotal[]
  appSummaries?: AppSummary[]
  firstActiveAt: number | null
  lastActiveAt: number | null
  activeMs: number
  lifeMs?: number
  offlineMs: number
}

export type LifeSource = 'manual' | 'assistant' | 'inferred'

export interface LifeEntry {
  id: string
  startedAt: number
  endedAt: number
  category: string
  title: string
  note: string
  source: LifeSource
  taskId?: string
}

export interface LifeEntryInput {
  startedAt: number
  endedAt: number
  category: string
  title: string
  note: string
  taskId?: string
}

export interface StagePlan {
  id: string
  title: string
  guardrail: string
}

export type PlanTaskStatus = 'active' | 'done'

export interface ChecklistItem {
  id: string
  text: string
  done: boolean
}

export interface PlanTaskView {
  id: string
  planId: string
  code: string
  groupName?: string
  deadline?: string
  title: string
  targetDailyMin: number
  matchPattern: string
  status: PlanTaskStatus
  sortOrder: number
  checklist?: ChecklistItem[]
  todayMs: number
  weekMs: number
  segmentsToday: number
}

export interface PlanResponse {
  date: string
  plan: StagePlan | null
  tasks: PlanTaskView[]
  todayPlannedMs: number
  todayInvestedMs: number
  todayDriftMs: number
}

export interface PlanTaskInput {
  title: string
  code?: string
  groupName?: string
  deadline?: string
  targetDailyMin?: number
  matchPattern?: string
  checklist?: ChecklistItem[]
}

export interface PlanTaskPatch {
  title?: string
  code?: string
  groupName?: string
  deadline?: string
  targetDailyMin?: number
  matchPattern?: string
  status?: PlanTaskStatus
  sortOrder?: number
  checklist?: ChecklistItem[]
}

export interface BindTimelineInput {
  kind: 'activity' | 'life'
  id?: string
  startedAt?: number
  endedAt?: number
  app?: string
  taskId: string
}

export type RuleType = 'privacy_skip' | 'privacy_app_only' | 'category'
export type MatchField = 'app' | 'title' | 'any'

export interface Rule {
  id: string
  ruleType: RuleType
  matchField: MatchField
  pattern: string
  category: string
  label: string
}

export type RuleInput = Omit<Rule, 'id'>

export interface RulesResponse {
  rules: Rule[]
  builtin: Rule[]
}

export interface RemoteSyncStatus {
  url: string
  hasToken: boolean
  lastSyncAt: number
  lastError: string
}

export interface Settings {
  ai: { baseUrl: string; model: string; hasKey: boolean; sendRawTitles: boolean }
  offlineGapMinutes: number
  deviceName: string
  lanSyncEnabled?: boolean
  cloudMode?: boolean
  remoteSync?: RemoteSyncStatus
}

export interface SettingsUpdate {
  ai?: { baseUrl: string; model: string; sendRawTitles: boolean; apiKey?: string }
  offlineGapMinutes?: number
  deviceName?: string
  lanSyncEnabled?: boolean
  remoteSync?: { url?: string; token?: string }
}

export interface DeviceInfo {
  id: string
  name: string
  platform: string
  isSelf: boolean
  createdAt: number
  lastSeenAt: number | null
}

export interface DevicesResponse {
  lanSyncEnabled: boolean
  cloudMode?: boolean
  lanUrls: string[]
  devices: DeviceInfo[]
}

export interface CreateDeviceResponse {
  device: { id: string; name: string; platform: string }
  token: string
  lanUrls: string[]
  pairingPayload: string
}

export interface Review {
  content: string
  model: string
  createdAt: number
}

export interface ChatMessage {
  role: 'user' | 'assistant'
  content: string
}

export interface ChatReply {
  reply: string
  model: string
}

export interface NoteResult {
  entry: LifeEntry
  parsed: boolean
}

export interface AssistantTestInput {
  baseUrl?: string
  model?: string
  apiKey?: string
}

export interface AssistantTestResult {
  ok: boolean
  model: string
  latencyMs: number
  reply: string
}

export interface TrendDay {
  date: string
  dayStartAt?: number
  isToday?: boolean
  totals: CategoryTotal[]
  firstActiveAt: number | null
  lastActiveAt: number | null
  activeMs: number
}

export interface Trends {
  days: TrendDay[]
}

export interface AnchorScore {
  date: string
  score: string
  detail?: string
  createdAt: number
}

export interface AnchorView {
  id: string
  kind: 'event' | 'rhythm'
  title: string
  timeOfDay: string
  date?: string
  weekday: number
  pinned: boolean
  scores: AnchorScore[]
  updatedAt: number
  daysUntil?: number
  nextDate?: string
  actualClock?: string
  passedToday?: boolean
  hasTodayScore?: boolean
}

export interface DailyBlockView {
  id: string
  date: string
  slot: 'morning' | 'afternoon' | 'evening' | 'flex' | 'habit' | 'todo'
  title: string
  targetMin: number
  taskId?: string
  status: 'todo' | 'done' | 'carried' | 'reported_off'
  source: string
  note?: string
  sortOrder: number
  completedAt?: number
  updatedAt: number
  actualMin: number
}

export interface WeekDayDot {
  date: string
  weekday: number
  doneCount: number
  totalCount: number
  reportedOff: boolean
  hasAnchor: boolean
  anchorTitle?: string
}

export interface ChangeNote {
  id: string
  content: string
  affectedDates: string[]
  status: 'open' | 'proposed' | 'applied' | 'dismissed'
  createdAt: number
  updatedAt: number
}

export interface ProposalOp {
  op: string
  blockId?: string
  anchorId?: string
  date?: string
  slot?: string
  title?: string
  targetMin?: number
  taskId?: string
  status?: string
  note?: string
  kind?: string
  timeOfDay?: string
  weekday?: number
  pinned?: boolean
  blueprint?: {
    title: string
    guardrail?: string
    tasks?: {
      code?: string
      groupName?: string
      deadline?: string
      title: string
      targetDailyMin?: number
      matchPattern?: string
      checklist?: string[]
    }[]
  }
}

export type OrbitScope = 'today' | 'blueprint'

export interface PlanProposal {
  id: string
  noteId?: string
  scope?: OrbitScope
  author: string
  summary: string
  ops: ProposalOp[]
  status: 'pending' | 'applied' | 'rejected'
  createdAt: number
  appliedAt?: number
  updatedAt: number
}

export interface OfflineGapLite {
  id: string
  startedAt: number
  endedAt: number
  durationMs: number
  sugCat?: string
  sugLabel?: string
}

export interface OrbitGuardrails {
  driftMin: number
  driftLimitMin: number
  driftExceeded: boolean
  wakeTargetClock?: string
  wakeLateMin?: number
  wakeExceeded?: boolean
  bedtime: string
  proposalOwner: 'muse_first' | 'builtin' | 'muse_only'
}

export interface OrbitReviewLite {
  date: string
  content: string
  model: string
  createdAt: number
}

export interface MuseNoteLite {
  content: string
  author: string
  updatedAt: number
}

export interface OrbitSnapshot {
  date: string
  museBrief?: MuseNoteLite | null
  todayMuseReply?: MuseNoteLite | null
  blueprintMuseReply?: MuseNoteLite | null
  wakeClock?: string
  lastActiveClock?: string
  activeMs?: number
  anchors: AnchorView[]
  dailyBlocks: DailyBlockView[]
  unscheduledTodos?: DailyBlockView[]
  weekRhythm: WeekDayDot[]
  changeNotes: ChangeNote[]
  pendingProposals: PlanProposal[]
  todayProposals?: PlanProposal[]
  blueprintProposals?: PlanProposal[]
  offlineGaps?: OfflineGapLite[]
  guardrails?: OrbitGuardrails
  todayReview?: OrbitReviewLite | null
  yesterdayReview?: OrbitReviewLite | null
}

export type SayIntent = 'auto' | 'muse' | 'note' | 'change' | 'block' | 'todo' | 'ask'

export interface SayResponse {
  intent: 'muse' | 'note' | 'change' | 'block' | 'todo' | 'ask' | 'mixed'
  routedBy?: string
  message?: string
  entry?: LifeEntry
  block?: DailyBlockView
  note?: ChangeNote
  proposal?: PlanProposal
  reply?: string
  model?: string
}

export interface Api {
  status(): Promise<Status>
  timeline(date: string): Promise<Timeline>
  bindTimeline(input: BindTimelineInput): Promise<{ ok: boolean; updated: number }>
  plan(date: string): Promise<PlanResponse>
  savePlan(input: { title: string; guardrail: string }, date?: string): Promise<PlanResponse>
  importPlan(input: { text: string; mode?: 'replace' | 'append' }): Promise<PlanResponse>
  createPlanTask(input: PlanTaskInput): Promise<PlanTaskView>
  updatePlanTask(id: string, patch: PlanTaskPatch): Promise<PlanTaskView>
  deletePlanTask(id: string): Promise<void>
  createLifeEntry(input: LifeEntryInput): Promise<LifeEntry>
  updateLifeEntry(id: string, patch: Partial<LifeEntryInput>): Promise<LifeEntry>
  deleteLifeEntry(id: string): Promise<void>
  rules(): Promise<RulesResponse>
  createRule(input: RuleInput): Promise<Rule>
  deleteRule(id: string): Promise<void>
  pause(minutes: number): Promise<Status>
  resume(): Promise<Status>
  settings(): Promise<Settings>
  saveSettings(s: SettingsUpdate): Promise<Settings>
  syncNow(full?: boolean): Promise<{ ok: boolean; pushed: number; pulled: number }>
  syncLogin(url: string, password: string): Promise<{ ok: boolean; pushed: number; pulled: number; host?: string }>
  login(password: string): Promise<{ ok: boolean }>
  devices(): Promise<DevicesResponse>
  createDevice(input: { name: string; platform: string }): Promise<CreateDeviceResponse>
  deleteDevice(id: string): Promise<void>
  /** resolves null when no review exists yet (HTTP 404) */
  review(date: string): Promise<Review | null>
  generateReview(date: string): Promise<Review>
  chat(messages: ChatMessage[]): Promise<ChatReply>
  note(text: string, at?: number, taskId?: string): Promise<NoteResult>
  testAssistant(input?: AssistantTestInput): Promise<AssistantTestResult>
  trends(days: number): Promise<Trends>
  orbit(date: string, sync?: boolean): Promise<OrbitSnapshot>
  planDay(date?: string): Promise<PlanProposal>
  upsertDailyBlock(input: { id?: string; date: string; slot: string; title: string; targetMin?: number; status?: string; note?: string }): Promise<DailyBlockView>
  patchDailyBlock(id: string, patch: { status?: string; title?: string; slot?: string; targetMin?: number; date?: string }): Promise<DailyBlockView>
  deleteDailyBlock(id: string): Promise<void>
  createChangeNote(input: { content: string; affectedDates?: string[]; autoPropose?: boolean; date?: string }): Promise<{ note: ChangeNote; proposal?: PlanProposal }>
  applyProposal(id: string): Promise<PlanProposal>
  rejectProposal(id: string): Promise<PlanProposal>
  say(input: { text: string; intent?: SayIntent; scope?: OrbitScope; date?: string }): Promise<SayResponse>
  dismissMuseReply(scope: OrbitScope): Promise<{ ok: boolean }>
  saveGuardrails(input: { driftLimitMin?: number; bedtime?: string; proposalOwner?: string }): Promise<{ ok: boolean; driftLimitMin: number; bedtime: string; proposalOwner: string }>
  upsertAnchor(input: { id?: string; kind: 'event' | 'rhythm'; title: string; timeOfDay: string; date?: string; weekday?: number; pinned?: boolean }): Promise<AnchorView>
  deleteAnchor(id: string): Promise<void>
  addAnchorScore(id: string, input: { date?: string; score: string; detail?: string }): Promise<AnchorView>
  generateGoalBlueprint(input: { text: string; immediate: boolean; date?: string }): Promise<{ message?: string; proposal?: PlanProposal; note?: ChangeNote }>
  clearGoals(input?: { includeEventAnchors?: boolean; includeTodos?: boolean }): Promise<{ ok: boolean; cleared: Record<string, number> }>
  classifyAI(): Promise<{ classified: { app: string; label: string; category: string; updatedSpans: number }[]; totalUpdatedSpans: number; usedAi: boolean }>
}
