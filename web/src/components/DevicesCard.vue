<script setup lang="ts">
import { onMounted, ref } from 'vue'
import QRCode from 'qrcode'
import { api, errorMessage } from '../api'
import type { CreateDeviceResponse, DeviceInfo } from '../api/types'
import { useAppState } from '../composables/useAppState'
import { copyText } from '../lib/clipboard'

const { showToast } = useAppState()

const loading = ref(true)
const lanSyncEnabled = ref(false)
const cloudMode = ref(false)
const lanUrls = ref<string[]>([])
const devices = ref<DeviceInfo[]>([])
const toggleBusy = ref(false)

// Remote cloud relay sync (for desktop pushing/pulling with personal VPS)
const remoteUrl = ref('')
const remoteTokenInput = ref('')
const remoteHasToken = ref(false)
const remoteLastSyncAt = ref(0)
const remoteLastError = ref('')
const remoteBusy = ref(false)

const showAddForm = ref(false)
const newDeviceName = ref('')
const newDevicePlatform = ref<'android' | 'android_tablet' | 'linux_hyprland'>('android')
const adding = ref(false)

const pairing = ref<CreateDeviceResponse | null>(null)
const qrDataUrl = ref('')

const PLATFORM_LABELS: Record<string, string> = {
  linux_hyprland: 'Linux 电脑',
  linux_server: '云端服务器',
  windows: 'Windows 电脑',
  android: 'Android 手机',
  android_tablet: 'Android 平板',
}

function platformLabel(p: string): string {
  return PLATFORM_LABELS[p] ?? p
}

function formatLastSeen(ts: number | null): string {
  if (!ts) return '尚未同步'
  const diffMin = Math.floor((Date.now() - ts) / 60_000)
  if (diffMin < 1) return '刚刚同步'
  if (diffMin < 60) return `${diffMin} 分钟前同步`
  const diffH = Math.floor(diffMin / 60)
  if (diffH < 24) return `${diffH} 小时前同步`
  return `${Math.floor(diffH / 24)} 天前同步`
}

async function loadDevices() {
  loading.value = true
  try {
    const [res, st] = await Promise.all([api.devices(), api.settings()])
    lanSyncEnabled.value = res.lanSyncEnabled
    cloudMode.value = !!res.cloudMode
    lanUrls.value = res.lanUrls ?? []
    devices.value = res.devices ?? []
    if (st.remoteSync) {
      remoteUrl.value = st.remoteSync.url
      remoteHasToken.value = st.remoteSync.hasToken
      remoteLastSyncAt.value = st.remoteSync.lastSyncAt
      remoteLastError.value = st.remoteSync.lastError
    }
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    loading.value = false
  }
}

async function saveRemoteSync() {
  remoteBusy.value = true
  try {
    const u = remoteUrl.value.trim()
    const secret = remoteTokenInput.value.trim()
    if (secret && !secret.startsWith('hg_')) {
      const res = await api.syncLogin(u, secret)
      remoteTokenInput.value = ''
      showToast(`已登录云端账号：上传 ${res.pushed} 条，拉取 ${res.pulled} 条`, 'ok')
      await loadDevices()
      return
    }
    const payload: { url?: string; token?: string } = { url: u }
    if (secret) {
      payload.token = secret
    }
    const updated = await api.saveSettings({ remoteSync: payload })
    remoteTokenInput.value = ''
    if (updated.remoteSync) {
      remoteUrl.value = updated.remoteSync.url
      remoteHasToken.value = updated.remoteSync.hasToken
    }
    showToast('云端同步配置已保存', 'ok')
    if (remoteUrl.value && remoteHasToken.value) {
      await triggerRemoteSync()
    }
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    remoteBusy.value = false
  }
}

async function triggerRemoteSync(full = false) {
  remoteBusy.value = true
  try {
    const res = await api.syncNow(full)
    showToast(`${full ? '全量' : '双向'}同步完成：上传 ${res.pushed} 条，拉取 ${res.pulled} 条`, 'ok')
    await loadDevices()
  } catch (e) {
    showToast(errorMessage(e), 'error')
    await loadDevices()
  } finally {
    remoteBusy.value = false
  }
}

async function copyTokenOnly() {
  if (!pairing.value) return
  if (await copyText(pairing.value.token)) {
    showToast('已复制设备 Token（hg_...）', 'ok')
  } else {
    showToast('自动复制受限，请直接选中下方 Token 手动复制', 'error')
  }
}

async function onToggleLanSync(e: Event) {
  const checked = (e.target as HTMLInputElement).checked
  toggleBusy.value = true
  try {
    await api.saveSettings({ lanSyncEnabled: checked })
    lanSyncEnabled.value = checked
    showToast(checked ? '已开启局域网同步（仅开放加密同步接口）' : '已关闭局域网同步', 'ok')
  } catch (err) {
    showToast(errorMessage(err), 'error')
  } finally {
    toggleBusy.value = false
  }
}

async function addDevice() {
  const name = newDeviceName.value.trim()
  if (!name || adding.value) return
  adding.value = true
  try {
    const res = await api.createDevice({ name, platform: newDevicePlatform.value })
    pairing.value = res
    qrDataUrl.value = await QRCode.toDataURL(res.pairingPayload, {
      width: 200,
      margin: 1,
      color: { dark: '#111827', light: '#ffffff' },
    })
    newDeviceName.value = ''
    showAddForm.value = false
    lanSyncEnabled.value = true
    showToast(`已生成「${name}」的配对二维码`, 'ok')
    await loadDevices()
  } catch (err) {
    showToast(errorMessage(err), 'error')
  } finally {
    adding.value = false
  }
}

async function removeDevice(dev: DeviceInfo) {
  try {
    await api.deleteDevice(dev.id)
    devices.value = devices.value.filter((d) => d.id !== dev.id)
    if (pairing.value?.device.id === dev.id) {
      pairing.value = null
      qrDataUrl.value = ''
    }
    showToast(`已移除设备「${dev.name}」`, 'info')
  } catch (err) {
    showToast(errorMessage(err), 'error')
  }
}

async function copyPairingCode() {
  if (!pairing.value) return
  if (await copyText(pairing.value.pairingPayload)) {
    showToast('已复制配对码', 'ok')
  } else {
    showToast('自动复制受限，请手动选中复制', 'error')
  }
}

onMounted(() => {
  void loadDevices()
})
</script>

<template>
  <section class="app-card sec-card" aria-label="多设备同步">
    <div class="sec-top">
      <h2>{{ cloudMode ? '云端同步中心 · 已配对设备' : '多设备同步（局域网 / 云端）' }}</h2>
      <span class="status-chip">{{ cloudMode ? '云端中转模式' : lanSyncEnabled ? '局域网已开启' : '仅本机' }}</span>
    </div>

    <label v-if="!cloudMode" class="switch-row" for="lan-sync-toggle">
      <input
        id="lan-sync-toggle"
        type="checkbox"
        :checked="lanSyncEnabled"
        :disabled="toggleBusy"
        @change="onToggleLanSync"
      />
      <div>
        <strong>允许局域网 Android 设备同步</strong>
        <p class="muted">
          开启后，同一 Wi-Fi / Tailscale 下的已配对手机和平板可推送使用记录；页面与隐私设置依然仅限本机访问。
        </p>
      </div>
    </label>

    <div v-if="lanSyncEnabled && lanUrls.length" class="lan-addr-row">
      <span class="muted">局域网地址</span>
      <code v-for="u in lanUrls" :key="u" class="addr-pill">{{ u }}</code>
    </div>

    <!-- One-time Pairing QR Code Card -->
    <div v-if="pairing && qrDataUrl" class="pairing-box">
      <img :src="qrDataUrl" alt="Android 配对二维码" class="qr-img" width="176" height="176" />
      <div class="pairing-info">
        <strong>用 Android 沙漏伴侣扫码配对「{{ pairing.device.name }}」</strong>
        <p class="muted">
          密钥仅在此处显示一次，扫码后即自动完成配置。如果手机与电脑处于同一 Wi-Fi，打开 App 即可自动补传离机期间的记录。
        </p>
        <code class="token-preview">{{ pairing.token }}</code>
        <div class="pairing-actions">
          <button type="button" class="btn btn-soft btn-sm" @click="copyPairingCode">复制配对码</button>
          <button type="button" class="btn btn-soft btn-sm" @click="copyTokenOnly">复制 Token</button>
          <button type="button" class="btn btn-ghost btn-sm" @click="pairing = null; qrDataUrl = ''">我已保存</button>
        </div>
      </div>
    </div>

    <!-- Device list -->
    <div v-if="!loading" class="device-list">
      <div v-for="d in devices" :key="d.id" class="device-item">
        <div class="device-meta">
          <strong>{{ d.name }}</strong>
          <span class="device-badge">{{ platformLabel(d.platform) }}</span>
          <span v-if="d.isSelf" class="muted" style="font-size: 12px">本机</span>
          <span v-else class="muted" style="font-size: 12px">{{ formatLastSeen(d.lastSeenAt) }}</span>
        </div>
        <button
          v-if="!d.isSelf"
          type="button"
          class="btn btn-ghost btn-sm text-danger"
          @click="removeDevice(d)"
        >
          移除
        </button>
      </div>
    </div>

    <!-- Add Android device -->
    <form v-if="showAddForm" class="add-dev-form" @submit.prevent="addDevice">
      <input
        v-model="newDeviceName"
        type="text"
        class="input"
        placeholder="设备名称，如：小米手机、平板"
        aria-label="设备名称"
      />
      <select v-model="newDevicePlatform" class="select" aria-label="设备类型">
        <option value="android">Android 手机</option>
        <option value="android_tablet">Android 平板</option>
        <option value="linux_hyprland">Linux 电脑</option>
      </select>
      <button type="submit" class="btn btn-primary btn-sm" :disabled="adding || !newDeviceName.trim()">
        {{ adding ? '生成中…' : '生成二维码' }}
      </button>
      <button type="button" class="btn btn-ghost btn-sm" @click="showAddForm = false">取消</button>
    </form>

    <div v-else>
      <button type="button" class="btn btn-soft btn-sm" @click="showAddForm = true">
        + 添加设备（手机 / 平板 / 电脑）
      </button>
    </div>

    <!-- Desktop -> Personal Cloud Server Bidirectional Sync -->
    <template v-if="!cloudMode">
      <div class="cloud-divider"></div>
      <div class="sec-top">
        <h3 class="sub-h3">连接我的私人云服务器</h3>
        <span class="muted" style="font-size: 12px">
          {{ remoteLastSyncAt ? formatLastSeen(remoteLastSyncAt) : remoteHasToken ? '已配置，等待同步' : '未配置' }}
        </span>
      </div>
      <p class="muted" style="margin: 0; font-size: 12.5px; line-height: 1.55">
        填写你的私人云服务器地址与同步口令，即可同账号自动双向同步 Linux / Win11 / 手机 / 平板全部记录与计划。
      </p>
      <form class="cloud-form" @submit.prevent="saveRemoteSync">
        <input
          v-model="remoteUrl"
          type="url"
          class="input"
          placeholder="服务器地址，如 https://hg.example.com 或 http://IP:7468"
          aria-label="云服务器地址"
        />
        <input
          v-model="remoteTokenInput"
          type="password"
          class="input"
          :placeholder="remoteHasToken ? '已登录账号（重输口令可刷新凭证）' : '输入你的同步口令'"
          aria-label="同步口令"
        />
        <div class="pairing-actions">
          <button type="submit" class="btn btn-primary btn-sm" :disabled="remoteBusy">
            {{ remoteBusy ? '处理中…' : '登录并同步' }}
          </button>
          <button
            v-if="remoteUrl && remoteHasToken"
            type="button"
            class="btn btn-soft btn-sm"
            :disabled="remoteBusy"
            @click="triggerRemoteSync(false)"
          >
            立即双向同步
          </button>
          <button
            v-if="remoteUrl && remoteHasToken"
            type="button"
            class="btn btn-ghost btn-sm"
            :disabled="remoteBusy"
            @click="triggerRemoteSync(true)"
          >
            全量重同步
          </button>
        </div>
        <p v-if="remoteLastError" class="text-danger" style="margin: 0; font-size: 12.5px">
          上次同步出错：{{ remoteLastError }}
        </p>
      </form>
    </template>
  </section>
</template>

<style scoped>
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

.switch-row {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  cursor: pointer;
}

.switch-row input {
  margin-top: 3px;
  width: 16px;
  height: 16px;
  accent-color: var(--accent);
}

.switch-row strong {
  display: block;
  font-size: 14px;
}

.switch-row p {
  margin: 4px 0 0;
  font-size: 12.5px;
  line-height: 1.5;
}

.lan-addr-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  font-size: 12.5px;
}

.addr-pill {
  padding: 3px 9px;
  border-radius: var(--radius-sm);
  background: var(--surface-subtle);
  color: var(--ink);
  font-size: 12px;
}

.pairing-box {
  display: flex;
  align-items: center;
  gap: 18px;
  padding: 16px;
  border-radius: var(--radius-md);
  background: var(--surface-subtle);
  border: 1px solid var(--border);
  flex-wrap: wrap;
}

.qr-img {
  border-radius: 10px;
  background: #ffffff;
  padding: 6px;
  border: 1px solid var(--border);
  flex-shrink: 0;
}

.pairing-info {
  flex: 1;
  min-width: 200px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.pairing-info strong {
  font-size: 14.5px;
}

.pairing-info p {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.55;
}

.pairing-actions {
  display: flex;
  gap: 8px;
  margin-top: 4px;
  flex-wrap: wrap;
}

.token-preview {
  display: block;
  padding: 6px 10px;
  border-radius: var(--radius-xs);
  background: var(--surface);
  border: 1px solid var(--border);
  font-size: 11.5px;
  word-break: break-all;
  user-select: all;
}

.device-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.device-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  background: var(--surface-subtle);
}

.device-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 13.5px;
}

.device-badge {
  font-size: 11.5px;
  font-weight: 600;
  padding: 2px 8px;
  border-radius: var(--radius-pill);
  background: var(--surface);
  color: var(--ink-secondary);
}

.add-dev-form {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.add-dev-form .input {
  flex: 1;
  min-width: 160px;
}

.cloud-divider {
  height: 1px;
  background: var(--border-subtle);
  margin: 4px 0;
}

.sub-h3 {
  margin: 0;
  font-size: 14.5px;
  font-weight: 700;
}

.cloud-form {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
</style>
