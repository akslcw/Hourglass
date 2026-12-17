<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api, errorMessage } from '../api'
import type { MatchField, Rule, RuleType, SettingsUpdate } from '../api/types'
import { CATEGORIES, categoryColor, categoryName } from '../categories'
import { useAppState } from '../composables/useAppState'

const { markReachable, markUnreachable, refreshStatus, showToast } = useAppState()

const loading = ref(true)
const saving = ref(false)

// Settings form state
const baseUrl = ref('https://api.deepseek.com/v1')
const model = ref('deepseek-chat')
const hasKey = ref(false)
const apiKeyInput = ref('')
const clearKey = ref(false)
const sendRawTitles = ref(false)
const offlineGapMinutes = ref(25)
const deviceName = ref('')

// Rules state
const userRules = ref<Rule[]>([])
const builtinRules = ref<Rule[]>([])
const ruleBusy = ref(false)

const newRuleType = ref<RuleType>('category')
const newMatchField = ref<MatchField>('any')
const newPattern = ref('')
const newCategory = ref('work')
const newLabel = ref('')

const RULE_TYPE_LABELS: Record<RuleType, string> = {
  privacy_skip: '不记录',
  privacy_app_only: '只记应用名',
  category: '指定分类',
}

const MATCH_FIELD_LABELS: Record<MatchField, string> = {
  app: '应用名',
  title: '窗口标题',
  any: '应用名或标题',
}

async function loadAll() {
  loading.value = true
  try {
    const [s, r] = await Promise.all([api.settings(), api.rules()])
    baseUrl.value = s.ai.baseUrl
    model.value = s.ai.model
    hasKey.value = s.ai.hasKey
    sendRawTitles.value = s.ai.sendRawTitles
    offlineGapMinutes.value = s.offlineGapMinutes
    deviceName.value = s.deviceName
    apiKeyInput.value = ''
    clearKey.value = false

    userRules.value = r.rules
    builtinRules.value = r.builtin
    markReachable()
  } catch (e) {
    markUnreachable(e)
    showToast(errorMessage(e), 'error')
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  void loadAll()
})

async function saveSettings() {
  saving.value = true
  try {
    const payload: SettingsUpdate = {
      ai: {
        baseUrl: baseUrl.value.trim(),
        model: model.value.trim(),
        sendRawTitles: sendRawTitles.value,
      },
      offlineGapMinutes: Math.max(1, Math.round(Number(offlineGapMinutes.value) || 25)),
      deviceName: deviceName.value.trim(),
    }
    if (clearKey.value) {
      payload.ai.apiKey = ''
    } else if (apiKeyInput.value.trim()) {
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
    clearKey.value = false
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

async function removeRule(id: string) {
  ruleBusy.value = true
  try {
    await api.deleteRule(id)
    userRules.value = userRules.value.filter((r) => r.id !== id)
    markReachable()
    showToast('已删除规则', 'ok')
  } catch (e) {
    markUnreachable(e)
    showToast(errorMessage(e), 'error')
  } finally {
    ruleBusy.value = false
  }
}
</script>

<template>
  <div class="settings-page">
    <div class="page-head">
      <h1 class="page-title">设置与隐私规则</h1>
      <p class="page-sub muted">所有数据默认保存在本地，AI 功能按需配置</p>
    </div>

    <div v-if="loading" class="card empty-state">正在读取设置…</div>

    <template v-else>
      <form class="card settings-section" @submit.prevent="saveSettings">
        <div class="section-header">
          <h2 class="section-title">AI 助理</h2>
          <span v-if="hasKey" class="pill pill-ok">API Key 已配置</span>
          <span v-else class="pill">未配置（使用内置模板）</span>
        </div>

        <div class="form-grid">
          <label class="field">
            <span class="field-label">接口地址（OpenAI 兼容 Base URL）</span>
            <input v-model="baseUrl" type="url" class="input" placeholder="https://api.deepseek.com/v1" />
          </label>

          <label class="field">
            <span class="field-label">模型名称</span>
            <input v-model="model" type="text" class="input" placeholder="deepseek-chat" />
          </label>
        </div>

        <div class="field">
          <span class="field-label">API Key（仅写入，不会回显）</span>
          <div class="key-row">
            <input
              v-model="apiKeyInput"
              type="password"
              class="input"
              autocomplete="off"
              :disabled="clearKey"
              :placeholder="hasKey ? '已配置（留空则保持不变）' : '输入 sk-...'"
            />
            <label v-if="hasKey" class="clear-key-check">
              <input v-model="clearKey" type="checkbox" />
              <span>清除已保存的密钥</span>
            </label>
          </div>
        </div>

        <label class="toggle-card">
          <input v-model="sendRawTitles" type="checkbox" />
          <div>
            <div class="toggle-title">向 AI 发送原始窗口标题</div>
            <div class="toggle-desc muted">
              关闭时仅发送分类统计与聚合摘要；开启后会附带窗口标题（如文档名、网页标题）以提升复盘与对话的细节准确度。隐私规则隐藏的标题永远不会发送。
            </div>
          </div>
        </label>

        <div class="divider"></div>

        <h2 class="section-title">通用与采集</h2>

        <div class="form-grid">
          <label class="field">
            <span class="field-label">离线间隔阈值（分钟）</span>
            <input v-model.number="offlineGapMinutes" type="number" min="5" max="240" class="input tabular" />
            <span class="field-hint faint">离开屏幕达到该时长后，在时间轴中显示为可快速补记的离线卡片</span>
          </label>

          <label class="field">
            <span class="field-label">本机设备名称</span>
            <input v-model="deviceName" type="text" class="input" placeholder="omarchy-laptop" />
            <span class="field-hint faint">用于多设备同步时区分来源</span>
          </label>
        </div>

        <div class="form-footer">
          <button type="submit" class="btn btn-primary" :disabled="saving">
            {{ saving ? '保存中…' : '保存设置' }}
          </button>
        </div>
      </form>

      <!-- Rules section -->
      <section class="card settings-section">
        <div class="section-header">
          <div>
            <h2 class="section-title">隐私与分类规则</h2>
            <p class="section-desc muted">自定义规则优先于内置规则；隐私规则优先于分类规则执行。</p>
          </div>
        </div>

        <form class="add-rule-box" @submit.prevent="addRule">
          <div class="rule-form-grid">
            <label class="field">
              <span class="field-label">规则类型</span>
              <select v-model="newRuleType" class="select">
                <option value="privacy_skip">不记录（隐私跳过）</option>
                <option value="privacy_app_only">只记应用名（隐藏标题）</option>
                <option value="category">指定分类</option>
              </select>
            </label>

            <label class="field">
              <span class="field-label">匹配字段</span>
              <select v-model="newMatchField" class="select">
                <option value="app">应用名</option>
                <option value="title">窗口标题</option>
                <option value="any">应用名或标题</option>
              </select>
            </label>

            <label class="field">
              <span class="field-label">匹配关键词（不区分大小写）</span>
              <input v-model="newPattern" type="text" class="input" placeholder="如：银行、无痕、6.824" />
            </label>
          </div>

          <div v-if="newRuleType === 'category'" class="rule-form-grid rule-cat-row">
            <label class="field">
              <span class="field-label">目标分类</span>
              <select v-model="newCategory" class="select">
                <option v-for="c in CATEGORIES" :key="c.key" :value="c.key">{{ c.name }}</option>
              </select>
            </label>

            <label class="field">
              <span class="field-label">自定义显示名称（可选）</span>
              <input v-model="newLabel" type="text" class="input" placeholder="留空则沿用默认名称" />
            </label>
          </div>

          <div class="rule-form-actions">
            <button type="submit" class="btn btn-primary btn-sm" :disabled="ruleBusy || !newPattern.trim()">
              {{ ruleBusy ? '添加中…' : '添加规则' }}
            </button>
          </div>
        </form>

        <div class="rules-group">
          <h3 class="group-title">我的规则（{{ userRules.length }}）</h3>
          <div v-if="!userRules.length" class="muted empty-rules">还没有自定义规则。</div>
          <div v-else class="rule-list">
            <div v-for="r in userRules" :key="r.id" class="rule-row">
              <div class="rule-main">
                <span class="pill" :class="`type-${r.ruleType}`">{{ RULE_TYPE_LABELS[r.ruleType] }}</span>
                <span class="rule-match muted">{{ MATCH_FIELD_LABELS[r.matchField] }} 包含</span>
                <code class="rule-pattern">{{ r.pattern }}</code>
                <span v-if="r.ruleType === 'category' && r.category" class="rule-target">
                  →
                  <span class="dot" :style="{ background: categoryColor(r.category) }"></span>
                  {{ categoryName(r.category) }}
                  <span v-if="r.label" class="muted">（{{ r.label }}）</span>
                </span>
              </div>
              <button type="button" class="btn btn-ghost btn-sm" :disabled="ruleBusy" @click="removeRule(r.id)">
                删除
              </button>
            </div>
          </div>
        </div>

        <div class="rules-group">
          <h3 class="group-title">内置默认规则（{{ builtinRules.length }}）</h3>
          <div class="rule-list">
            <div v-for="r in builtinRules" :key="r.id" class="rule-row rule-builtin">
              <div class="rule-main">
                <span class="pill" :class="`type-${r.ruleType}`">{{ RULE_TYPE_LABELS[r.ruleType] }}</span>
                <span class="rule-match muted">{{ MATCH_FIELD_LABELS[r.matchField] }} 包含</span>
                <code class="rule-pattern">{{ r.pattern }}</code>
                <span v-if="r.category" class="rule-target">
                  →
                  <span class="dot" :style="{ background: categoryColor(r.category) }"></span>
                  {{ categoryName(r.category) }}
                  <span v-if="r.label" class="muted">（{{ r.label }}）</span>
                </span>
              </div>
              <span class="pill">内置 · 只读</span>
            </div>
          </div>
        </div>
      </section>
    </template>
  </div>
</template>

<style scoped>
.settings-page {
  max-width: 820px;
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.page-title {
  margin: 0;
  font-size: 20px;
  font-weight: 700;
}

.page-sub {
  margin: 3px 0 0;
  font-size: 13px;
}

.settings-section {
  padding: 20px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.section-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.section-title {
  margin: 0;
  font-size: 16px;
  font-weight: 650;
}

.section-desc {
  margin: 3px 0 0;
  font-size: 12.5px;
}

.pill-ok {
  background: var(--ok-soft);
  color: var(--ok);
}

.form-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.field-label {
  font-size: 12.5px;
  font-weight: 500;
  color: var(--ink-secondary);
}

.field-hint {
  font-size: 11.5px;
}

.key-row {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}

.key-row .input {
  flex: 1;
  min-width: 220px;
}

.clear-key-check {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  color: var(--ink-secondary);
  cursor: pointer;
  white-space: nowrap;
}

.toggle-card {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 12px;
  border-radius: var(--radius-md);
  background: var(--surface-subtle);
  border: 1px solid var(--border);
  cursor: pointer;
}

.toggle-card input {
  margin-top: 3px;
  accent-color: var(--accent);
}

.toggle-title {
  font-size: 13.5px;
  font-weight: 600;
}

.toggle-desc {
  margin-top: 3px;
  font-size: 12.5px;
  line-height: 1.5;
}

.divider {
  height: 1px;
  background: var(--border);
  margin: 4px 0;
}

.form-footer {
  display: flex;
  justify-content: flex-end;
  padding-top: 4px;
}

.add-rule-box {
  padding: 14px;
  border-radius: var(--radius-md);
  background: var(--surface-subtle);
  border: 1px solid var(--border);
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.rule-form-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
}

.rule-cat-row {
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

.rule-form-actions {
  display: flex;
  justify-content: flex-end;
}

.rules-group {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.group-title {
  margin: 4px 0 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--ink-secondary);
}

.empty-rules {
  font-size: 13px;
  padding: 6px 0;
}

.rule-list {
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.rule-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 9px 12px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--surface);
  flex-wrap: wrap;
}

.rule-builtin {
  background: var(--surface-subtle);
  opacity: 0.9;
}

.rule-main {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 13px;
}

.rule-pattern {
  font-family: var(--font-mono);
  font-size: 12.5px;
  padding: 1px 6px;
  border-radius: 5px;
  background: var(--surface-elevated);
  border: 1px solid var(--border);
}

.rule-target {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.type-privacy_skip {
  background: var(--danger-soft);
  color: var(--danger);
}

.type-privacy_app_only {
  background: var(--warn-soft);
  color: var(--warn);
}

.type-category {
  background: var(--accent-soft);
  color: var(--accent);
}

@media (max-width: 680px) {
  .form-grid,
  .rule-form-grid,
  .rule-cat-row {
    grid-template-columns: 1fr;
  }
}
</style>
