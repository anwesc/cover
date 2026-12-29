<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { api } from './api'

defineProps<{ compact?: boolean }>()
const stages = {
  unavailable: '当前版本未启用组件管理', checking: '正在检查', staging: '正在复用本地文件',
  downloading: '正在下载', verifying: '正在校验', activating: '正在切换组件',
  ready: '已就绪', outdated: '需要修复或更新', failed: '更新失败',
}
interface Status {
  stage: keyof typeof stages
  target: string
  current: string
  file: string
  verified: number
  missing: string[] | null
  size: number
  index: number
  received: number
  total: number
  speed: number
  problem: string
  busy: boolean
}
const state = ref<Status>()
const pending = ref(false)
const problem = ref('')
const busy = computed(() => pending.value || state.value?.busy)
const percent = computed(() => {
  const s = state.value
  return s && s.total > 0 ? Math.min(100, Math.floor(100 * s.received / s.total)) : undefined
})
const size = (n: number) => n < 1024 ? `${n} B` : n < 1048576 ? `${(n / 1024).toFixed(1)} KiB` : `${(n / 1048576).toFixed(1)} MiB`
let timer: number | undefined
let mounted = true
async function refresh(action = 'ocrStatus') {
  if (pending.value) return
  window.clearTimeout(timer)
  pending.value = true
  try {
    state.value = await api<Status>(action)
    problem.value = ''
  } catch (err) {
    problem.value = String(err)
  } finally {
    pending.value = false
    if (mounted && !problem.value && state.value?.busy) timer = window.setTimeout(() => refresh(), 450)
  }
}
onMounted(() => refresh())
onUnmounted(() => { mounted = false; window.clearTimeout(timer) })
</script>

<template>
  <section :class="['ocr-status', { compact }]" aria-label="OCR 图片脱敏组件">
    <div class="row">
      <strong>OCR 图片脱敏组件</strong>
      <span role="status" :class="{ ready: !problem && state?.stage === 'ready' }">
        {{ problem ? '状态读取失败' : state ? stages[state.stage] : '正在读取…' }}
      </span>
    </div>
    <div v-if="problem" class="row">
      <small>{{ problem }}</small><button type="button" :disabled="pending" @click="refresh()">重试</button>
    </div>
    <template v-else-if="state && state.stage !== 'unavailable'">
      <template v-if="!compact">
        <small>当前版本 {{ state.current || '未确认' }} · 目标版本 {{ state.target }} · 本地大小 {{ size(state.size) }}</small>
        <small>本地 SHA-256 校验 {{ state.verified }}/5 通过</small>
        <small v-if="!state.busy && state.missing?.length">待修复：{{ state.missing.join('、') }}</small>
        <small v-if="state.busy && state.file">{{ state.file }}<template v-if="state.stage === 'downloading'">（{{ state.index }}/{{ state.missing?.length }}）</template></small>
      </template>
      <template v-if="state.busy && state.total && state.index">
        <progress aria-label="OCR 组件下载进度" max="100" :value="percent" />
        <small>{{ percent }}% · {{ size(state.received) }} / {{ size(state.total) }}<template v-if="state.speed"> · 平均 {{ size(state.speed) }}/s</template></small>
      </template>
      <small v-if="state.problem" role="alert">{{ state.problem }} <template v-if="state.file">（{{ state.file }}）</template></small>
      <small v-if="compact && !state.busy && !state.current">请到桌面设置中检查或修复组件。</small>
      <div v-if="!compact" class="row">
        <small class="grow">目标版本随 Cover 更新。重新校验仅检查本地文件，修复只下载缺失或不匹配的文件。</small>
        <button type="button" class="soft" :disabled="busy" @click="refresh('ocrVerify')">重新校验</button>
        <button type="button" class="soft" :disabled="busy" @click="refresh('ocrRepair')">{{ state.stage === 'failed' ? '重试下载' : '检查更新并修复' }}</button>
      </div>
    </template>
  </section>
</template>

<style scoped>
.ocr-status { display: grid; gap: 9px; min-width: 0; padding: 16px 0 0; margin-top: 16px; border-top: 1px solid var(--border, #8884); }
.compact { padding: 0; margin: 0; border: none; font-size: 13px; }
.row { display: flex; align-items: center; flex-wrap: wrap; gap: 10px; }
.grow { flex: 1 1 200px; }
small { overflow-wrap: anywhere; line-height: 1.55; }
.ready { color: var(--accent, #087c72); }
[role="alert"] { color: var(--warning); }
progress { width: 100%; height: 9px; accent-color: var(--accent, #087c72); }
</style>
