<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import { api, errorMessage } from '../api'
import type { AssistantTestResult, MatchField, Rule, RuleType, SettingsUpdate } from '../api/types'
import { CATEGORIES, categoryColor, categoryName } from '../categories'
import DevicesCard from '../components/DevicesCard.vue'
import { useAppState } from '../composables/useAppState'
import { todayKey } from '../lib/date'

const { markReachable, markUnreachable, refreshStatus, showToast } = useAppState()

const loading = ref(true)
const loadError = ref<string | null>(null)
const saving = ref(false)

const baseUrl = ref('https://api.deepseek.com/v1')
const model = ref('deepseek-chat')
const hasKey = ref(false)
const apiKeyInput = ref('')
const confirmClearKey = ref(false)
const sendRawTitles = ref(false)
const offlineGapMinutes = ref(25)
const deviceName = ref('')
const savedSnapshot = ref('')

// Guardrails & Proposal Strategy (moved from GoalsView to SettingsView)
const driftLimitMin = ref(60)
const bedtime = ref('00:00')
const proposalOwner = ref<'muse_first' | 'builtin' | 'muse_only'>('muse_first')
const savingGuard = ref(false)

async function saveGuardrails() {
  savingGuard.value = true
  try {
    await api.saveGuardrails({
      driftLimitMin: Number(driftLimitMin.value) || 60,
      bedtime: bedtime.value,
      proposalOwner: proposalOwner.value,
    })
    showToast('红线与草案策略已保存', 'ok')
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    savingGuard.value = false
  }
}

const AI_PRESETS = [
  { name: 'DeepSeek', baseUrl: 'https://api.deepseek.com/v1', model: 'deepseek-chat' },
  { name: '通义千问', baseUrl: 'https://dashscope.aliyuncs.com/compatible-mode/v1', model: 'qwen-plus' },
  { name: 'Gemini', baseUrl: 'https://generativelanguage.googleapis.com/v1beta/openai', model: 'gemini-2.5-flash' },
  { name: '本地 Ollama', baseUrl: 'http://127.0.0.1:11434/v1', model: 'qwen2.5:7b' },
]

const testingAi = ref(false)
const testResult = ref<AssistantTestResult | null>(null)
const testError = ref<string | null>(null)

const userRules = ref<Rule[]>([])
const builtinRules = ref<Rule[]>([])
const showBuiltins = ref(false)
const ruleBusy = ref(false)
const newRuleType = ref<RuleType>('category')
const newMatchField = ref<MatchField>('any')
const newPattern = ref('')
const newCategory = ref('work')
const newLabel = ref('')

const RULE_TYPE_LABELS: Record<RuleType, string> = {
  privacy_skip: '隐私屏蔽',
  privacy_app_only: '隐藏标题',
  category: '指定分类',
}

const MATCH_FIELD_LABELS: Record<MatchField, string> = {
  any: '任意',
  app: '应用',
  title: '标题',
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

async function loadAll() {
  loading.value = true
  loadError.value = null
  try {
    const [s, r, orb] = await Promise.all([api.settings(), api.rules(), api.orbit(todayKey()).catch(() => null)])
    baseUrl.value = s.ai.baseUrl
    model.value = s.ai.model
    hasKey.value = s.ai.hasKey
    sendRawTitles.value = s.ai.sendRawTitles
    offlineGapMinutes.value = s.offlineGapMinutes
    deviceName.value = s.deviceName
    if (orb?.guardrails) {
      driftLimitMin.value = orb.guardrails.driftLimitMin
      bedtime.value = orb.guardrails.bedtime
      proposalOwner.value = orb.guardrails.proposalOwner
    }
    apiKeyInput.value = ''
    confirmClearKey.value = false
    savedSnapshot.value = currentSnapshot()
    userRules.value = r.rules
    builtinRules.value = r.builtin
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
onBeforeUnmount(() => window.removeEventListener('beforeunload', onBeforeUnload))
onBeforeRouteLeave(() => (!isDirty.value ? true : window.confirm('设置尚未保存，确定离开吗？')))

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
    testResult.value = await api.testAssistant({
      baseUrl: baseUrl.value.trim(),
      model: model.value.trim(),
      apiKey: apiKeyInput.value.trim() || undefined,
    })
    markReachable()
  } catch (e) {
    markUnreachable(e)
    testError.value = errorMessage(e)
  } finally {
    testingAi.value = false
  }
}

async function clearSavedKey() {
  saving.value = true
  try {
    const updated = await api.saveSettings({
      ai: { baseUrl: baseUrl.value.trim(), model: model.value.trim(), sendRawTitles: sendRawTitles.value, apiKey: '' },
      offlineGapMinutes: Math.min(240, Math.max(5, Math.round(Number(offlineGapMinutes.value) || 25))),
      deviceName: deviceName.value.trim(),
    })
    hasKey.value = updated.ai.hasKey
    apiKeyInput.value = ''
    confirmClearKey.value = false
    savedSnapshot.value = currentSnapshot()
    showToast('已清除密钥', 'info')
    void refreshStatus()
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    saving.value = false
  }
}

async function saveSettings() {
  saving.value = true
  try {
    const aiPayload: NonNullable<SettingsUpdate['ai']> = {
      baseUrl: baseUrl.value.trim(),
      model: model.value.trim(),
      sendRawTitles: sendRawTitles.value,
    }
    if (apiKeyInput.value.trim()) aiPayload.apiKey = apiKeyInput.value.trim()
    const payload: SettingsUpdate = {
      ai: aiPayload,
      offlineGapMinutes: Math.min(240, Math.max(5, Math.round(Number(offlineGapMinutes.value) || 25))),
      deviceName: deviceName.value.trim(),
    }
    const updated = await api.saveSettings(payload)
    hasKey.value = updated.ai.hasKey
    apiKeyInput.value = ''
    savedSnapshot.value = currentSnapshot()
    showToast('设置已保存', 'ok')
    void refreshStatus()
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    saving.value = false
  }
}

async function addRule() {
  const pattern = newPattern.value.trim()
  if (!pattern) return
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
    showToast('已添加规则', 'ok')
  } catch (e) {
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
    showToast(errorMessage(e), 'error')
  } finally {
    ruleBusy.value = false
  }
}
</script>

<template>
  <div class="settings-page">
    <h1 class="page-title">设置</h1>

    <div v-if="loading" class="empty-state">正在加载…</div>
    <div v-else-if="loadError" class="app-card empty-state">
      <p class="text-danger">{{ loadError }}</p>
      <button type="button" class="btn btn-soft btn-sm" @click="loadAll">重试</button>
    </div>

    <template v-else>
      <form class="app-card sec-card" @submit.prevent="saveSettings">
        <div class="sec-top">
          <h2>AI 导师</h2>
          <span class="status-chip">{{ hasKey ? '已连接密钥' : '离线模板模式' }}</span>
        </div>

        <div class="presets">
          <button v-for="p in AI_PRESETS" :key="p.name" type="button" class="btn btn-soft btn-sm" @click="applyPreset(p)">
            {{ p.name }}
          </button>
        </div>

        <div class="two-col">
          <label class="field" for="ai-base-url-input">
            <span>接口地址</span>
            <input id="ai-base-url-input" v-model="baseUrl" type="url" class="input" placeholder="https://api.deepseek.com/v1" />
          </label>
          <label class="field" for="ai-model-input">
            <span>模型名称</span>
            <input id="ai-model-input" v-model="model" type="text" class="input" placeholder="deepseek-chat" />
          </label>
        </div>

        <div class="field">
          <label for="ai-api-key-input">API Key（仅保存在本机）</label>
          <div class="key-row">
            <input
              id="ai-api-key-input"
              v-model="apiKeyInput"
              type="password"
              class="input"
              autocomplete="off"
              :placeholder="hasKey ? '已保存，留空不变' : '输入密钥'"
            />
            <button type="button" class="btn btn-soft" :disabled="testingAi" @click="runConnectionTest">
              {{ testingAi ? '测试中…' : '测试连接' }}
            </button>
            <template v-if="hasKey">
              <button v-if="!confirmClearKey" type="button" class="btn btn-danger" @click="confirmClearKey = true">
                清除
              </button>
              <button v-else type="button" class="btn btn-primary" @click="clearSavedKey">确认清除</button>
            </template>
          </div>
          <div v-if="testResult" class="text-ok" style="font-size: 13px">
            连接正常 · {{ testResult.model }}（{{ testResult.latencyMs }}ms）
          </div>
          <div v-if="testError" class="text-danger" style="font-size: 13px">{{ testError }}</div>
        </div>

        <label class="switch-row" for="send-raw-titles-input">
          <input id="send-raw-titles-input" v-model="sendRawTitles" type="checkbox" />
          <div>
            <strong>向导师发送窗口标题</strong>
            <p class="muted">默认关闭，只发分类汇总与计划进度。开启后导师能看到具体文档与视频标题；隐私隐藏项永不发送。</p>
          </div>
        </label>

        <div class="divider"></div>

        <h2>通用</h2>
        <div class="two-col">
          <label class="field" for="offline-gap-input">
            <span>离开屏幕提示阈值（分钟）</span>
            <input id="offline-gap-input" v-model.number="offlineGapMinutes" type="number" min="5" max="240" class="input tabular" />
          </label>
          <label class="field" for="device-name-input">
            <span>本机名称</span>
            <input id="device-name-input" v-model="deviceName" type="text" class="input" placeholder="omarchy-laptop" />
          </label>
        </div>

        <div class="card-foot">
          <span v-if="isDirty" class="text-accent" style="font-size: 13px">有未保存的更改</span>
          <span v-else class="muted" style="font-size: 13px">所有数据默认仅保存在本地</span>
          <button type="submit" class="btn btn-primary" :disabled="saving">{{ saving ? '保存中…' : '保存设置' }}</button>
        </div>
      </form>

      <!-- Guardrails & Proposal Strategy -->
      <section class="app-card panel">
        <div class="panel-head">
          <div>
            <h2>红线与草案策略</h2>
            <p class="muted">控制每日刷屏红线、睡前放手机时间与 Muse 草案响应策略</p>
          </div>
          <button type="button" class="btn btn-primary btn-sm" :disabled="savingGuard" @click="saveGuardrails">
            {{ savingGuard ? '保存中…' : '保存红线' }}
          </button>
        </div>
        <div class="form-grid">
          <label class="field">
            <span>每日刷屏上限（分钟）</span>
            <input v-model.number="driftLimitMin" type="number" min="10" max="480" class="input tabular" />
          </label>
          <label class="field">
            <span>最晚放手机时间</span>
            <input v-model="bedtime" type="time" class="input tabular" />
          </label>
          <label class="field" style="grid-column: 1 / -1">
            <span>变动板草案默认由谁出</span>
            <select v-model="proposalOwner" class="select">
              <option value="muse_first">Muse 优先（10 分钟未回由内置助手补一版）</option>
              <option value="builtin">内置助手立即出草案</option>
              <option value="muse_only">只交给 Muse</option>
            </select>
          </label>
        </div>
      </section>

      <DevicesCard />

      <section class="app-card sec-card" aria-label="数据备份与导出">
        <div class="sec-top">
          <h2>数据备份与导出</h2>
          <span class="muted" style="font-size: 12.5px">所有数据均保存在本机 SQLite</span>
        </div>
        <p class="muted" style="margin: 0; font-size: 13px; line-height: 1.55">
          换机或重装系统前，可一键导出完整账本（含全部设备记录、阶段计划与隐私规则）。
        </p>
        <div class="test-row">
          <a href="/api/export/json" download class="btn btn-soft btn-sm">导出 JSON 账本</a>
          <a href="/api/export/sqlite" download class="btn btn-soft btn-sm">下载 SQLite 完整库</a>
        </div>
      </section>

      <section class="app-card sec-card">
        <div class="sec-top">
          <h2>隐私屏蔽与分类规则</h2>
          <span class="muted" style="font-size: 12.5px">也可在「账本」点击任意应用或记录直接屏蔽；屏蔽后立即隐藏并同步三端</span>
        </div>

        <form class="rule-form" @submit.prevent="addRule">
          <div class="rule-grid">
            <select v-model="newRuleType" class="select" aria-label="规则动作">
              <option value="privacy_skip">隐私屏蔽（不记录）</option>
              <option value="privacy_app_only">隐藏窗口标题</option>
              <option value="category">指定分类</option>
            </select>
            <select v-model="newMatchField" class="select" aria-label="匹配范围">
              <option value="any">任意匹配</option>
              <option value="app">应用名</option>
              <option value="title">窗口标题</option>
            </select>
            <input v-model="newPattern" type="text" class="input" placeholder="应用名或关键词，如：银行、Alipay" aria-label="匹配关键词" />
            <select v-if="newRuleType === 'category'" v-model="newCategory" class="select" aria-label="归入分类">
              <option v-for="c in CATEGORIES" :key="c.key" :value="c.key">{{ c.name }}</option>
            </select>
            <button type="submit" class="btn btn-primary" :disabled="ruleBusy || !newPattern.trim()">添加</button>
          </div>
        </form>

        <div v-if="userRules.length" class="rule-list">
          <div v-for="r in userRules" :key="r.id" class="rule-item">
            <div class="rule-info">
              <span class="rule-tag">{{ RULE_TYPE_LABELS[r.ruleType] }}</span>
              <span class="rule-tag">{{ MATCH_FIELD_LABELS[r.matchField] || '任意' }}</span>
              <strong>{{ r.pattern }}</strong>
              <span v-if="r.category" class="rule-cat">
                <span class="dot" :style="{ background: categoryColor(r.category) }"></span>
                {{ categoryName(r.category) }}
              </span>
            </div>
            <button type="button" class="btn btn-ghost btn-sm text-danger" @click="removeRule(r)">恢复 / 删除</button>
          </div>
        </div>
        <div v-else class="muted" style="font-size: 13px">暂无自定义规则。</div>

        <button type="button" class="builtin-toggle" @click="showBuiltins = !showBuiltins">
          <span>内置隐私保护与默认规则（{{ builtinRules.length }} 条）</span>
          <span>{{ showBuiltins ? '收起' : '查看' }}</span>
        </button>

        <div v-if="showBuiltins" class="rule-list">
          <div v-for="r in builtinRules" :key="r.id" class="rule-item">
            <div class="rule-info">
              <span class="rule-tag">{{ RULE_TYPE_LABELS[r.ruleType] }}</span>
              <span>{{ r.pattern }}</span>
              <span v-if="r.category" class="muted">→ {{ categoryName(r.category) }}</span>
            </div>
            <span class="muted" style="font-size: 12px">内置</span>
          </div>
        </div>
      </section>
    </template>
  </div>
</template>

<style scoped>
.settings-page {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.page-title {
  margin: 0;
  font-size: 22px;
  font-weight: 800;
  letter-spacing: -0.02em;
}

.sec-card {
  padding: 22px 24px;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.sec-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.sec-card h2 {
  margin: 0;
  font-size: 16px;
  font-weight: 700;
}

.status-chip {
  font-size: 12px;
  font-weight: 600;
  padding: 4px 10px;
  border-radius: var(--radius-pill);
  background: var(--surface-subtle);
  color: var(--ink-secondary);
}

.presets {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.two-col {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  font-size: 13px;
  font-weight: 600;
  color: var(--ink-secondary);
}

.key-row {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.key-row .input {
  flex: 1;
  min-width: 180px;
}

.switch-row {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 12px 14px;
  border-radius: var(--radius-sm);
  background: var(--surface-subtle);
  cursor: pointer;
}

.switch-row input {
  margin-top: 3px;
  accent-color: var(--accent);
}

.switch-row p {
  margin: 3px 0 0;
  font-size: 12.5px;
}

.divider {
  height: 1px;
  background: var(--border);
}

.card-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.rule-grid {
  display: grid;
  grid-template-columns: 150px 104px 1fr auto auto;
  gap: 8px;
}

.rule-list {
  display: flex;
  flex-direction: column;
}

.rule-item {
  padding: 10px 0;
  border-bottom: 1px solid var(--border-subtle);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.rule-item:last-child {
  border-bottom: 0;
}

.rule-info {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 13.5px;
}

.rule-tag {
  padding: 2px 9px;
  border-radius: var(--radius-pill);
  background: var(--surface-subtle);
  font-size: 12px;
  font-weight: 600;
  color: var(--ink-secondary);
}

.rule-cat {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--ink-secondary);
}

.builtin-toggle {
  width: 100%;
  padding: 10px 0 0;
  border: 0;
  border-top: 1px solid var(--border-subtle);
  background: transparent;
  display: flex;
  justify-content: space-between;
  font-size: 13px;
  font-weight: 600;
  color: var(--ink-muted);
}

.builtin-toggle:hover {
  color: var(--ink);
}

@media (max-width: 640px) {
  .sec-card {
    padding: 18px 16px;
  }

  .two-col,
  .rule-grid {
    grid-template-columns: 1fr;
  }
}
</style>
