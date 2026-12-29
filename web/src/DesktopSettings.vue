<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import {
  Monitor,
  Sun,
  Moon,
  Power,
  Bell,
  PanelBottomClose,
  EyeOff,
  Check,
} from 'lucide-vue-next'
import { api } from './api'
import UpdateMeter from './UpdateMeter.vue'
import OcrStatus from './OcrStatus.vue'
import { installing, downloadUpdate } from './updateProgress'
import { availablePreferences, type Preferences, type Theme, type UpdateInfo } from './desktop'

const theme = defineModel<Theme>({ required: true })
const emit = defineEmits<{ notice: [message: string, error: boolean] }>()
const themes = [
  ['system', '跟随系统', Monitor],
  ['light', '浅色', Sun],
  ['dark', '深色', Moon],
] as const
const options = [
  ['autostart', '登录时启动 Cover', '登录系统后自动运行 Cover。', Power],
  ['hidden', '静默启动', '登录自启时仅显示托盘图标，不打开主窗口。', EyeOff],
  [
    'hideOnClose',
    '关闭时隐藏到托盘',
    '关闭窗口后代理继续运行。要退出，请使用托盘菜单。',
    PanelBottomClose,
  ],
  ['notifications', '代理异常通知', '代理出现异常时发送系统通知。', Bell],
] as const
const prefs = ref<Preferences>()
const problem = ref('')
const saving = ref(false)
const update = ref<UpdateInfo>()
const updateProblem = ref('')
const checking = ref(false)
const sourcesDraft = ref('')
const savingSources = ref(false)
const updateStatus = computed(() => {
  if (updateProblem.value) return updateProblem.value
  if (!update.value) return '尚未检查'
  if (update.value.current === 'dev') return '开发版本不检查自动更新'
  if (update.value.available) return `发现新版本 ${update.value.latest}`
  return update.value.latest ? '已是最新版本' : '尚未检查'
})

function selectTheme(value: Theme) {
  theme.value = value
  try {
    localStorage.setItem('cover-theme', value)
  } catch {
    emit('notice', '无法保存外观偏好，主题仅本次生效。', true)
  }
}
async function load() {
  problem.value = ''
  try {
    prefs.value = availablePreferences(await api<Preferences>('preferences'))
  } catch (e) {
    problem.value = String(e)
  }
}
onMounted(async () => {
  await load()
  if (!problem.value) void checkUpdate()
})

async function toggle(key: Exclude<keyof Preferences, 'tray'>) {
  const previous = prefs.value
  if (!previous || saving.value) return
  saving.value = true
  prefs.value = { ...previous, [key]: !previous[key] }
  try {
    await api('savePreferences', { preferences: prefs.value })
  } catch (e) {
    prefs.value = previous
    emit('notice', `设置未保存：${e}`, true)
  } finally {
    saving.value = false
  }
}
async function checkUpdate() {
  if (checking.value) return
  checking.value = true
  updateProblem.value = ''
  try {
    update.value = await api<UpdateInfo>('updateCheck')
  } catch (e) {
    updateProblem.value = String(e)
  } finally {
    checking.value = false
  }
}

async function changeChannel() {
  if (!prefs.value || saving.value) return
  const previous = prefs.value
  saving.value = true
  try {
    await api('savePreferences', { preferences: prefs.value })
    await checkUpdate()
  } catch (e) {
    prefs.value = previous
    emit('notice', `设置未保存：${e}`, true)
  } finally {
    saving.value = false
  }
}

async function saveSources() {
  if (!prefs.value || savingSources.value) return
  const sources = sourcesDraft.value.split(/\r?\n/).map((s) => s.trim()).filter(Boolean)
  savingSources.value = true
  try {
    const saved = await api<Preferences>('savePreferences', {
      preferences: { ...prefs.value, updateSources: sources },
    })
    prefs.value = availablePreferences(saved)
    sourcesDraft.value = (saved.updateSources || []).join('\n')
    emit('notice', '更新源已保存', false)
    await checkUpdate()
  } catch (e) {
    emit('notice', `更新源未保存：${e}`, true)
  } finally {
    savingSources.value = false
  }
}

async function installUpdate() {
  const info = update.value
  if (!info?.available || installing.value) return
  if (!confirm(`下载并安装 Cover ${info.latest}？安装完成后 Cover 会自动重启。`)) return
  try {
    await downloadUpdate()
    emit('notice', '更新已下载并校验，Cover 即将重启', false)
  } catch (e) {
    emit('notice', `更新失败：${e}`, true)
  }
}
</script>

<template>
  <div class="desktop-settings">
    <article class="settings-card">
      <div class="settings-head">
        <div class="settings-title">
          <i class="settings-icon" aria-hidden="true"><Monitor /></i>
          <div>
            <h2>外观</h2>
            <p>选择桌面窗口的主题</p>
          </div>
        </div>
        <div class="themes" role="group" aria-label="外观">
          <button
            v-for="[value, title, icon] in themes"
            :key="value"
            :aria-pressed="theme === value"
            @click="selectTheme(value)"
          >
            <component :is="icon" />{{ title }}
          </button>
        </div>
      </div>
    </article>
    <article v-if="prefs" class="settings-card">
      <div class="settings-head">
        <div class="settings-title">
          <i class="settings-icon" aria-hidden="true"><Power /></i>
          <div>
            <h2>启动与后台</h2>
            <p>管理登录自启、托盘与异常通知</p>
          </div>
        </div>
        <span class="badge" :class="{ ok: prefs.tray }">{{
          prefs.tray ? '托盘可用' : '托盘不可用'
        }}</span>
      </div>
      <div v-if="!prefs.tray" class="alert tray-alert">
        当前无法使用系统托盘，静默启动和关闭时隐藏已停用。
      </div>
      <div class="setting-list">
        <div
          v-for="[key, title, hint, icon] in options"
          :key="key"
          class="setting"
        >
          <i class="setting-icon" aria-hidden="true">
            <component :is="icon" />
          </i>
          <div class="setting-copy grow">
            <strong :id="key">{{ title }}</strong>
            <small :id="key + `-hint`">{{ hint }}</small>
          </div>
          <button
            class="switch"
            role="switch"
            :aria-checked="prefs[key]"
            :aria-labelledby="key"
            :aria-describedby="key + `-hint`"
            :disabled="
              saving ||
              (!prefs.tray && (key === 'hidden' || key === 'hideOnClose'))
            "
            @click="toggle(key)"
          >
            <span><Check v-if="prefs[key]" /></span>
          </button>
        </div>
      </div>
    </article>
    <article v-if="prefs" class="settings-card update-card">
      <div class="settings-head">
        <div class="settings-title">
          <i class="settings-icon" aria-hidden="true"><RefreshCw /></i>
          <div>
            <h2>版本与更新</h2>
            <p>显式检查更新、选择更新通道与来源链</p>
          </div>
        </div>
      </div>
      <div class="setting-list">
        <div class="setting">
          <div class="setting-copy grow">
            <strong>当前版本</strong>
            <small>
              {{ update?.current || '尚未检查' }}
              <template v-if="update?.commit"> · {{ update.commit }}</template>
              <template v-if="update?.date"> · {{ update.date }}</template>
            </small>
            <small v-if="update?.source">来源：{{ update.source }}</small>
            <small v-if="updateProblem" class="update-problem">{{ updateProblem }}</small>
            <small v-else>{{ updateStatus }}</small>
          </div>
          <button class="soft" :disabled="checking || installing" @click="checkUpdate">
            {{ checking ? '检查中…' : '检查更新' }}
          </button>
        </div>
        <div v-if="update?.available || installing" class="setting">
          <div class="setting-copy grow">
            <strong v-if="update?.available">发现新版本 {{ update.latest }}</strong>
            <UpdateMeter v-if="installing" />
            <small v-else>下载并校验后会替换当前程序并自动重启。</small>
          </div>
          <button class="primary" :disabled="installing" @click="installUpdate">
            {{ installing ? '正在更新…' : '下载并安装' }}
          </button>
        </div>
      </div>
      <div class="update-settings">
        <label class="field">
          <span class="field-label">更新通道</span>
          <select v-model="prefs.updateChannel" :disabled="saving" @change="changeChannel">
            <option value="stable">稳定版</option>
            <option value="prerelease">预发布版（GitHub 源）</option>
          </select>
        </label>
        <label class="field">
          <span class="field-label">更新源（按顺序回退，每行一个）</span>
          <textarea
            v-model="sourcesDraft"
            rows="3"
            placeholder="owner/repo 或 https://github.com/owner/repo/releases"
          />
        </label>
        <div class="update-source-actions">
          <small class="field-hint">留空则使用内置官方源；自定义 HTTPS 源仅在可信时使用，校验和不能代替发布者签名。</small>
          <button class="soft" :disabled="savingSources" @click="saveSources">
            {{ savingSources ? '保存中…' : '保存更新源' }}
          </button>
        </div>
      </div>
      <OcrStatus />
    </article>
    <div v-else-if="problem"
 class="alert row tray-alert" role="alert">
      <span class="grow">读取桌面设置失败：{{ problem }}</span>
      <button @click="load">重试</button>
    </div>
    <small v-else role="status">正在读取桌面设置…</small>
  </div>
</template>

<style scoped>
.desktop-settings {
  display: grid;
  gap: 16px;
  max-width: 960px;
}
.settings-card {
  padding: 22px 24px;
}
.settings-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 14px 20px;
}
.settings-title {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}
.settings-icon {
  display: grid;
  place-items: center;
  width: 36px;
  height: 36px;
  flex: none;
  color: var(--accent);
  background: var(--accent-soft);
  border-radius: 10px;
}
.settings-icon svg {
  width: 18px;
  height: 18px;
}
.settings-title h2 {
  font-size: 15.5px;
  font-weight: 650;
}
.settings-title p {
  margin-top: 3px;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.5;
}
.themes {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 3px;
  background: var(--surface-3);
  border: 1px solid var(--line);
  border-radius: 10px;
}
.themes button {
  padding: 6px 11px;
  color: var(--muted);
  font-size: 12.5px;
  font-weight: 500;
  background: transparent;
  border: 1px solid transparent;
  border-radius: 8px;
  box-shadow: none;
}
.themes button svg {
  width: 15px;
  height: 15px;
}
.themes button:enabled:hover {
  color: var(--text);
  background: transparent;
  border-color: transparent;
}
.themes button[aria-pressed='true'] {
  color: var(--accent);
  font-weight: 600;
  background: var(--surface);
  border-color: var(--line);
  box-shadow: var(--shadow-xs);
}
.setting-list {
  margin-top: 18px;
  border-top: 1px solid var(--line);
}
.setting {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 16px 0;
  border-bottom: 1px solid var(--line);
}
.setting:last-child {
  padding-bottom: 0;
  border-bottom: 0;
}
.setting-icon {
  display: grid;
  place-items: center;
  width: 30px;
  height: 30px;
  flex: none;
  color: var(--muted);
  background: var(--surface-3);
  border-radius: 8px;
}
.setting-icon svg {
  width: 17px;
  height: 17px;
}
.setting-copy {
  line-height: 1.4;
}
.setting-copy strong {
  display: block;
  color: var(--ink);
  font-size: 13px;
  font-weight: 600;
}
.setting-copy small {
  display: block;
  margin-top: 3px;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.5;
}
.switch {
  width: 42px;
  height: 24px;
  flex: none;
  justify-content: flex-start;
  padding: 3px;
  background: var(--border-strong);
  border: 0;
  border-radius: 999px;
  box-shadow: none;
}
.switch[aria-checked='true'] {
  background: var(--accent);
}
.switch:enabled:hover {
  background: var(--border-strong);
  border-color: transparent;
}
.switch[aria-checked='true']:enabled:hover {
  background: var(--accent-hover);
}
.switch span {
  display: grid;
  place-items: center;
  width: 18px;
  height: 18px;
  color: #0a766b;
  background: #ffffff;
  border-radius: 50%;
  box-shadow: 0 1px 3px rgba(5, 25, 35, 0.25);
}
.switch span svg {
  width: 12px;
  height: 12px;
  stroke-width: 2.4;
}
.switch[aria-checked='true'] span {
  transform: translateX(18px);
}
.tray-alert {
  margin-top: 16px;
}
@media (prefers-reduced-motion: no-preference) {
  .switch span,
  .themes button {
    transition: transform 0.16s ease, background-color 0.16s ease,
      color 0.16s ease;
  }
}
@media (max-width: 620px) {
  .settings-card {
    padding: 16px 14px;
    border-radius: 14px;
  }
  .settings-head {
    align-items: flex-start;
  }
  .themes {
    width: 100%;
  }
  .themes button {
    flex: 1 1 0;
    padding: 7px 6px;
  }
  .setting {
    align-items: flex-start;
    gap: 10px;
  }
  .setting-icon {
    display: none;
  }
  .setting-copy {
    padding-top: 2px;
  }
}
.update-settings {
  display: grid;
  gap: 13px;
  margin-top: 18px;
  padding-top: 18px;
  border-top: 1px solid var(--line);
}
.update-settings textarea {
  min-height: 74px;
  resize: vertical;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
}
.update-source-actions {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}
.update-source-actions small {
  flex: 1;
}
.update-problem {
  color: var(--warning);
}
</style>
