<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import { api, errorMessage } from '../api'
import type { AssistantTestResult, MatchField, Rule, RuleType, Segment, SettingsUpdate } from '../api/types'
import { CATEGORIES, categoryColor, categoryName } from '../categories'
import { useAppState } from '../composables/useAppState'
import { todayKey } from '../lib/date'

const { markReachable, markUnreachable, refreshStatus, showToast } = useAppState()

const loading = ref(true)
const loadError = ref<string | null>(null)
const saving = ref(false)

// Settings form state + clean baseline snapshot for dirty check
const baseUrl = ref('https://api.deepseek.com/v1')
const model = ref('deepseek-chat')
const hasKey = ref(false)
const apiKeyInput = ref('')
const confirmClearKey = ref(false)
const sendRawTitles = ref(false)
const offlineGapMinutes = ref(25)
const deviceName = ref('')
const savedSnapshot = ref('')

// AI Provider Presets & Test State
const AI_PRESETS = [
  { name: 'DeepSeek', baseUrl: 'https://api.deepseek.com/v1', model: 'deepseek-chat' },
  { name: '通义千问 Qwen', baseUrl: 'https://dashscope.aliyuncs.com/compatible-mode/v1', model: 'qwen-plus' },
  { name: 'Google Gemini', baseUrl: 'https://generativelanguage.googleapis.com/v1beta/openai', model: 'gemini-2.5-flash' },
  { name: '本地 Ollama', baseUrl: 'http://127.0.0.1:11434/v1', model: 'qwen2.5:7b' },
]
const testingAi = ref(false)
const testResult = ref<AssistantTestResult | null>(null)
const testError = ref<string | null>(null)

// Rules & live hit preview state
const userRules = ref<Rule[]>([])
const builtinRules = ref<Rule[]>([])
const showBuiltins = ref(false)
const todaySegments = ref<Segment[]>([])
const ruleBusy = ref(false)
const confirmDeleteRuleId = ref<string | null>(null)

const newRuleType = ref<RuleType>('category')
const newMatchField = ref<MatchField>('any')
const newPattern = ref('')
const newCategory = ref('work')
const newLabel = ref('')

const RULE_TYPE_LABELS: Record<RuleType, string> = {
  privacy_skip: '不记录',
  privacy_app_only: '仅记应用名',
  category: '指定分类',
}

const MATCH_FIELD_LABELS: Record<MatchField, string> = {
  app: '应用名',
  title: '窗口标题',
  any: '应用或标题',
}

function currentSnapshot(): string {
  return JSON.stringify({
    baseUrl: baseUrl.value.trim(),
    model: model.value.trim(),
    sendRawTitles: sendRawTitles.value,
    offlineGapMinutes: Number(offlineGapMinutes.value),
    deviceName: deviceName.value.trim(),
    apiKeyInput: apiKeyInput.value.trim(),
  })
}

const isDirty = computed(() => !loading.value && !loadError.value && currentSnapshot() !== savedSnapshot.value)

const gapValidationErr = computed(() => {
  const n = Number(offlineGapMinutes.value)
  if (!Number.isFinite(n) || n < 5 || n > 240) {
    return '离线间隔阈值需在 5–240 分钟之间'
  }
  return null
})

/** Live preview: count how many of today's activity segments match the draft pattern */
const draftHitSegments = computed(() => {
  const pat = newPattern.value.trim().toLowerCase()
  if (!pat) return []
  return todaySegments.value.filter((s) => {
    if (s.kind !== 'activity') return false
    const app = (s.app || '').toLowerCase()
    const title = `${s.title || ''} ${s.label || ''} ${s.site || ''} ${s.project || ''}`.toLowerCase()
    if (newMatchField.value === 'app') return app.includes(pat)
    if (newMatchField.value === 'title') return title.includes(pat)
    return app.includes(pat) || title.includes(pat)
  })
})

async function loadAll() {
  loading.value = true
  loadError.value = null
  try {
    const [s, r, tl] = await Promise.all([
      api.settings(),
      api.rules(),
      api.timeline(todayKey()).catch(() => null),
    ])
    baseUrl.value = s.ai.baseUrl
    model.value = s.ai.model
    hasKey.value = s.ai.hasKey
    sendRawTitles.value = s.ai.sendRawTitles
    offlineGapMinutes.value = s.offlineGapMinutes
    deviceName.value = s.deviceName
    apiKeyInput.value = ''
    confirmClearKey.value = false
    savedSnapshot.value = currentSnapshot()

    userRules.value = r.rules
    builtinRules.value = r.builtin
    todaySegments.value = tl?.segments ?? []
    markReachable()
  } catch (e) {
    markUnreachable(e)
    loadError.value = errorMessage(e)
  } finally {
    loading.value = false
  }
}

function onBeforeUnload(e: BeforeUnloadEvent) {
  if (isDirty.value) {
    e.preventDefault()
    e.returnValue = ''
  }
}

onMounted(() => {
  window.addEventListener('beforeunload', onBeforeUnload)
  void loadAll()
})

onBeforeUnmount(() => {
  window.removeEventListener('beforeunload', onBeforeUnload)
})

onBeforeRouteLeave(() => {
  if (isDirty.value) {
    return window.confirm('设置尚未保存，确定离开此页面吗？')
  }
  return true
})

function applyPreset(p: (typeof AI_PRESETS)[number]) {
  baseUrl.value = p.baseUrl
  model.value = p.model
  testResult.value = null
  testError.value = null
}

async function runConnectionTest() {
  testingAi.value = true
  testResult.value = null
  testError.value = null
  try {
    const res = await api.testAssistant({
      baseUrl: baseUrl.value.trim(),
      model: model.value.trim(),
      apiKey: apiKeyInput.value.trim() || undefined,
    })
    markReachable()
    testResult.value = res
  } catch (e) {
    markUnreachable(e)
    testError.value = errorMessage(e)
  } finally {
    testingAi.value = false
  }
}

async function clearSavedApiKey() {
  saving.value = true
  try {
    const updated = await api.saveSettings({
      ai: {
        baseUrl: baseUrl.value.trim(),
        model: model.value.trim(),
        sendRawTitles: sendRawTitles.value,
        apiKey: '',
      },
      offlineGapMinutes: Math.min(240, Math.max(5, Math.round(Number(offlineGapMinutes.value) || 25))),
      deviceName: deviceName.value.trim(),
    })
    hasKey.value = updated.ai.hasKey
    apiKeyInput.value = ''
    confirmClearKey.value = false
    savedSnapshot.value = currentSnapshot()
    testResult.value = null
    showToast('已清除保存的 API Key', 'info')
    void refreshStatus()
  } catch (e) {
    markUnreachable(e)
    showToast(errorMessage(e), 'error')
  } finally {
    saving.value = false
  }
}

async function saveSettings() {
  if (gapValidationErr.value) {
    showToast(gapValidationErr.value, 'error')
    return
  }
  saving.value = true
  try {
    const payload: SettingsUpdate = {
      ai: {
        baseUrl: baseUrl.value.trim(),
        model: model.value.trim(),
        sendRawTitles: sendRawTitles.value,
      },
      offlineGapMinutes: Math.min(240, Math.max(5, Math.round(Number(offlineGapMinutes.value) || 25))),
      deviceName: deviceName.value.trim(),
    }
    if (apiKeyInput.value.trim()) {
      payload.ai.apiKey = apiKeyInput.value.trim()
    }

    const updated = await api.saveSettings(payload)
    baseUrl.value = updated.ai.baseUrl
    model.value = updated.ai.model
    hasKey.value = updated.ai.hasKey
    sendRawTitles.value = updated.ai.sendRawTitles
    offlineGapMinutes.value = updated.offlineGapMinutes
    deviceName.value = updated.deviceName
    apiKeyInput.value = ''
    savedSnapshot.value = currentSnapshot()
    markReachable()
    showToast('设置已保存', 'ok')
    void refreshStatus()
  } catch (e) {
    markUnreachable(e)
    showToast(errorMessage(e), 'error')
  } finally {
    saving.value = false
  }
}

async function addRule() {
  const pattern = newPattern.value.trim()
  if (!pattern) {
    showToast('请输入匹配关键词', 'error')
    return
  }
  ruleBusy.value = true
  try {
    const created = await api.createRule({
      ruleType: newRuleType.value,
      matchField: newMatchField.value,
      pattern,
      category: newRuleType.value === 'category' ? newCategory.value : '',
      label: newRuleType.value === 'category' ? newLabel.value.trim() : '',
    })
    userRules.value = [...userRules.value, created]
    newPattern.value = ''
    newLabel.value = ''
    markReachable()
    showToast('已添加规则', 'ok')
  } catch (e) {
    markUnreachable(e)
    showToast(errorMessage(e), 'error')
  } finally {
    ruleBusy.value = false
  }
}

async function removeRule(rule: Rule) {
  ruleBusy.value = true
  try {
    await api.deleteRule(rule.id)
    userRules.value = userRules.value.filter((r) => r.id !== rule.id)
    confirmDeleteRuleId.value = null
    markReachable()
    showToast(`已删除规则「${rule.pattern}」`, 'info', 6000, {
      label: '撤销',
      action: async () => {
        const restored = await api.createRule({
          ruleType: rule.ruleType,
          matchField: rule.matchField,
          pattern: rule.pattern,
          category: rule.category,
          label: rule.label,
        })
        userRules.value = [...userRules.value, restored]
      },
    })
  } catch (e) {
    markUnreachable(e)
    showToast(errorMessage(e), 'error')
  } finally {
    ruleBusy.value = false
  }
}
</script>

<template>
  <div class="settings-grid">
    <div class="page-headline-bar">
      <h1 class="page-h1">设置与隐私规则</h1>
      <span class="page-h1-sub">本地优先存储 · OpenAI 兼容模型接入 · 隐私过滤与自动分类</span>
    </div>

    <!-- Loading / Error protection (never renders overwritable blank defaults on fetch failure) -->
    <div v-if="loading" class="mod empty-state">正在读取引擎配置与规则…</div>

    <div v-else-if="loadError" class="mod empty-state">
      <strong class="text-accent">读取配置失败，已锁定表单防止误覆盖</strong>
      <p>{{ loadError }}</p>
      <button type="button" class="btn btn-sm" @click="loadAll">重新读取</button>
    </div>

    <template v-else>
      <!-- Module 1: AI Mentor & Collector Settings -->
      <form class="mod" @submit.prevent="saveSettings">
        <div class="mod-head">
          <div class="mod-head-left">
            <span class="mod-tag">配置</span>
            <h2 class="mod-title">导师模型与本地采集设置</h2>
          </div>

          <div class="head-badges">
            <span v-if="isDirty" class="dirty-tag">未保存更改</span>
            <span class="tag-chip">{{ hasKey ? '密钥已就绪' : '离线规则模板模式' }}</span>
          </div>
        </div>

        <div class="section-block">
          <div class="preset-bar">
            <span class="preset-lbl">服务商快捷预设：</span>
            <button
              v-for="p in AI_PRESETS"
              :key="p.name"
              type="button"
              class="btn btn-sm"
              @click="applyPreset(p)"
            >
              {{ p.name }}
            </button>
          </div>

          <div class="two-col">
            <label class="field" for="ai-base-url-input">
              <span class="field-label">接口地址（兼容 OpenAI /v1 协议）</span>
              <input
                id="ai-base-url-input"
                v-model="baseUrl"
                type="url"
                class="input"
                placeholder="https://api.deepseek.com/v1"
              />
            </label>

            <label class="field" for="ai-model-input">
              <span class="field-label">模型标识</span>
              <input id="ai-model-input" v-model="model" type="text" class="input" placeholder="deepseek-chat" />
            </label>
          </div>

          <div class="field">
            <label class="field-label" for="ai-api-key-input">API Key（仅单向写入本地库，绝不回显）</label>
            <div class="key-row">
              <input
                id="ai-api-key-input"
                v-model="apiKeyInput"
                type="password"
                class="input"
                autocomplete="off"
                :placeholder="hasKey ? '已保存密钥（留空保持不变）' : '输入 sk-...（本地 Ollama 填任意值）'"
              />

              <button type="button" class="btn" :disabled="testingAi" @click="runConnectionTest">
                {{ testingAi ? '测试中…' : '测试连接' }}
              </button>

              <template v-if="hasKey">
                <button
                  v-if="!confirmClearKey"
                  type="button"
                  class="btn btn-danger"
                  :disabled="saving"
                  @click="confirmClearKey = true"
                >
                  清除密钥
                </button>
                <template v-else>
                  <button type="button" class="btn btn-primary" :disabled="saving" @click="clearSavedApiKey">
                    确认清除
                  </button>
                  <button type="button" class="btn btn-ghost" @click="confirmClearKey = false">取消</button>
                </template>
              </template>
            </div>

            <div v-if="testResult" class="diag-ok tabular">
              连接成功 · 模型 <strong>{{ testResult.model }}</strong> · 耗时 <strong>{{ testResult.latencyMs }}ms</strong>
            </div>
            <div v-if="testError" class="diag-err">
              连接失败：{{ testError }}
            </div>
          </div>

          <label class="check-strip" for="send-raw-titles-input">
            <input id="send-raw-titles-input" v-model="sendRawTitles" type="checkbox" />
            <div>
              <strong>允许向模型发送窗口与网页标题</strong>
              <p class="muted">
                默认关闭（仅发送阶段子任务进度与分类汇总时长）。开启后导师可看清具体文档名与视频标题，点评更一针见血；命中「不记录」或「仅记应用名」隐私规则的窗口永远不会外发标题。
              </p>
            </div>
          </label>
        </div>

        <div class="section-block">
          <div class="two-col">
            <label class="field" for="offline-gap-input">
              <span class="field-label">离线留白识别阈值（5–240 分钟）</span>
              <input
                id="offline-gap-input"
                v-model.number="offlineGapMinutes"
                type="number"
                min="5"
                max="240"
                class="input tabular"
              />
              <span v-if="gapValidationErr" class="inline-err">{{ gapValidationErr }}</span>
              <span v-else class="field-hint muted">所有设备均无活动超过该时长时，生成可补记的离线空白行。</span>
            </label>

            <label class="field" for="device-name-input">
              <span class="field-label">本机设备标识</span>
              <input id="device-name-input" v-model="deviceName" type="text" class="input" placeholder="omarchy-laptop" />
              <span class="field-hint muted">用于双系统与手机/平板增量同步时区分数据来源。</span>
            </label>
          </div>
        </div>

        <div class="form-bar">
          <span class="muted" style="font-size: 12px">数据存储于本机 SQLite（WAL 模式）</span>
          <button type="submit" class="btn btn-primary" :disabled="saving || Boolean(gapValidationErr)">
            {{ saving ? '保存中…' : '保存全部设置' }}
          </button>
        </div>
      </form>

      <!-- Module 2: Privacy Shield & Category Rules (Ruled Divider Table, Zero Nested Cards) -->
      <section class="mod" aria-label="隐私盾与分类规则">
        <div class="mod-head">
          <div class="mod-head-left">
            <span class="mod-tag">隐私盾</span>
            <h2 class="mod-title">隐私过滤与自动分类规则</h2>
          </div>
          <span class="muted" style="font-size: 12px">自定义优先于内置 · 隐私优先于分类</span>
        </div>

        <form class="rule-composer" @submit.prevent="addRule">
          <div class="rule-inputs">
            <label class="field" for="rule-type-select">
              <span class="field-label">动作类型</span>
              <select id="rule-type-select" v-model="newRuleType" class="select">
                <option value="privacy_skip">不记录（完全跳过）</option>
                <option value="privacy_app_only">仅记应用名（抹除标题）</option>
                <option value="category">指定分类</option>
              </select>
            </label>

            <label class="field" for="rule-field-select">
              <span class="field-label">检查范围</span>
              <select id="rule-field-select" v-model="newMatchField" class="select">
                <option value="app">应用进程名</option>
                <option value="title">窗口 / 网页标题</option>
                <option value="any">应用名或标题</option>
              </select>
            </label>

            <label class="field" for="rule-pattern-input">
              <span class="field-label">包含关键词（忽略大小写）</span>
              <input
                id="rule-pattern-input"
                v-model="newPattern"
                type="text"
                class="input"
                placeholder="例：银行、6.824"
              />
            </label>

            <template v-if="newRuleType === 'category'">
              <label class="field" for="rule-cat-select">
                <span class="field-label">归入分类</span>
                <select id="rule-cat-select" v-model="newCategory" class="select">
                  <option v-for="c in CATEGORIES" :key="c.key" :value="c.key">{{ c.name }}</option>
                </select>
              </label>

              <label class="field" for="rule-label-input">
                <span class="field-label">显示名（可选）</span>
                <input id="rule-label-input" v-model="newLabel" type="text" class="input" placeholder="如：分布式课" />
              </label>
            </template>
          </div>

          <div class="composer-foot">
            <span v-if="newPattern.trim()" class="preview-hit tabular">
              今日时间轴试算：命中 <strong>{{ draftHitSegments.length }}</strong> 段记录
              <template v-if="draftHitSegments.length">
                （例：{{ draftHitSegments[0].label || draftHitSegments[0].app }}）
              </template>
            </span>
            <span v-else class="muted" style="font-size: 12px">
              提示：也可在「今日」时间轴任意行右侧点击「规则」一键创建。
            </span>

            <button type="submit" class="btn btn-primary btn-sm" :disabled="ruleBusy || !newPattern.trim()">
              {{ ruleBusy ? '添加中…' : '+ 添加规则' }}
            </button>
          </div>
        </form>

        <!-- User Rules Divided Rows (zero nested bordered boxes) -->
        <div class="sub-bar">
          <strong>我的自定义规则（{{ userRules.length }}）</strong>
        </div>

        <div v-if="!userRules.length" class="empty-row muted">暂无自定义规则。</div>
        <div v-else class="divide-list">
          <div v-for="r in userRules" :key="r.id" class="divide-row">
            <div class="rule-desc">
              <span class="rule-badge" :class="`rb-${r.ruleType}`">{{ RULE_TYPE_LABELS[r.ruleType] }}</span>
              <span class="muted">{{ MATCH_FIELD_LABELS[r.matchField] }} 含</span>
              <code class="rule-pat">{{ r.pattern }}</code>
              <span v-if="r.ruleType === 'category' && r.category" class="rule-dest">
                →
                <span class="swatch" :style="{ background: categoryColor(r.category) }"></span>
                <strong>{{ categoryName(r.category) }}</strong>
                <span v-if="r.label" class="muted">（{{ r.label }}）</span>
              </span>
            </div>

            <div class="rule-actions">
              <button
                v-if="confirmDeleteRuleId !== r.id"
                type="button"
                class="btn btn-sm"
                :disabled="ruleBusy"
                @click="confirmDeleteRuleId = r.id"
              >
                删除
              </button>
              <template v-else>
                <button type="button" class="btn btn-danger btn-sm" :disabled="ruleBusy" @click="removeRule(r)">
                  确认删除
                </button>
                <button type="button" class="btn btn-ghost btn-sm" @click="confirmDeleteRuleId = null">取消</button>
              </template>
            </div>
          </div>
        </div>

        <!-- Collapsible Builtin Rules (collapsed by default to keep signal-to-noise sharp) -->
        <button
          type="button"
          class="sub-bar sub-bar-btn"
          :aria-expanded="showBuiltins"
          @click="showBuiltins = !showBuiltins"
        >
          <span>内置默认保护与分类规则（{{ builtinRules.length }} 条，只读）</span>
          <span>{{ showBuiltins ? '收起' : '展开查看' }}</span>
        </button>

        <div v-if="showBuiltins" class="divide-list builtin-list">
          <div v-for="r in builtinRules" :key="r.id" class="divide-row">
            <div class="rule-desc">
              <span class="rule-badge" :class="`rb-${r.ruleType}`">{{ RULE_TYPE_LABELS[r.ruleType] }}</span>
              <span class="muted">{{ MATCH_FIELD_LABELS[r.matchField] }} 含</span>
              <code class="rule-pat">{{ r.pattern }}</code>
              <span v-if="r.category" class="rule-dest">
                →
                <span class="swatch" :style="{ background: categoryColor(r.category) }"></span>
                <span>{{ categoryName(r.category) }}</span>
                <span v-if="r.label" class="muted">（{{ r.label }}）</span>
              </span>
            </div>
            <span class="muted" style="font-size: 12px">内置</span>
          </div>
        </div>
      </section>
    </template>
  </div>
</template>

<style scoped>
.settings-grid {
  max-width: 960px;
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.head-badges {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.dirty-tag {
  padding: 1px 6px;
  background: var(--accent);
  color: #ffffff;
  font-size: 12px;
  font-weight: 700;
}

.section-block {
  padding: 12px;
  border-bottom: 1px solid var(--border-subtle);
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.preset-bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}

.preset-lbl {
  font-size: 12px;
  font-weight: 700;
  color: var(--ink-secondary);
}

.two-col {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.field-label {
  font-size: 12px;
  font-weight: 700;
  color: var(--ink);
}

.field-hint {
  font-size: 12px;
}

.inline-err {
  font-size: 12px;
  font-weight: 700;
  color: var(--danger-text);
}

.key-row {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.key-row .input {
  flex: 1;
  min-width: 220px;
}

.diag-ok {
  font-size: 12px;
  color: var(--ok-text);
  font-weight: 600;
}

.diag-err {
  font-size: 12px;
  color: var(--danger-text);
  font-weight: 600;
}

.check-strip {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding-top: 6px;
  border-top: 1px dashed var(--border);
  cursor: pointer;
}

.check-strip input {
  margin-top: 3px;
  accent-color: var(--accent);
}

.check-strip p {
  margin: 3px 0 0;
  font-size: 12px;
  line-height: 1.5;
}

.form-bar {
  padding: 9px 12px;
  background: var(--surface-subtle);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

/* Rule Composer & Divided List (zero nested cards!) */
.rule-composer {
  padding: 12px;
  border-bottom: 1px solid var(--border);
  background: var(--surface);
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.rule-inputs {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(210px, 1fr));
  gap: 8px;
}

.composer-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.preview-hit {
  font-size: 12px;
  color: var(--ink);
}

.sub-bar {
  width: 100%;
  padding: 6px 12px;
  background: var(--surface-subtle);
  border-bottom: 1px solid var(--border-subtle);
  font-size: 12px;
  font-weight: 700;
  color: var(--ink);
}

.sub-bar-btn {
  border-top: 1px solid var(--border);
  border-left: 0;
  border-right: 0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  text-align: left;
}

.sub-bar-btn:hover {
  background: var(--surface-hover);
}

.empty-row {
  padding: 12px;
  font-size: 12.5px;
}

.divide-list {
  display: flex;
  flex-direction: column;
}

.divide-row {
  padding: 8px 12px;
  border-bottom: 1px solid var(--border-subtle);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.divide-row:last-child {
  border-bottom: 0;
}

.builtin-list .divide-row {
  background: var(--surface-subtle);
}

.rule-desc {
  flex: 1;
  min-width: 0;
  display: inline-flex;
  align-items: center;
  gap: 7px;
  flex-wrap: wrap;
  font-size: 12.5px;
}

.rule-badge {
  padding: 1px 6px;
  border: 1px solid var(--border-strong);
  font-size: 12px;
  font-weight: 700;
  color: var(--ink);
  background: var(--surface);
}

.rb-privacy_skip {
  border-color: var(--danger-text);
  color: var(--danger-text);
}

.rb-privacy_app_only {
  border-color: var(--warn-text);
  color: var(--warn-text);
}

.rule-pat {
  font-family: var(--font-mono);
  font-size: 12px;
  font-weight: 700;
  padding: 1px 5px;
  background: var(--surface-subtle);
  border: 1px solid var(--border);
}

.rule-dest {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.rule-actions {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  flex-shrink: 0;
}

@media (max-width: 768px) {
  .two-col,
  .rule-inputs {
    grid-template-columns: 1fr;
  }

  .sub-bar-btn {
    min-height: 44px;
  }
}
</style>
