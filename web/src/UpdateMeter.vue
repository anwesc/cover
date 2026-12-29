<script setup lang="ts">
import { computed } from 'vue'
import { progress } from './updateProgress'

const labels = { checking: '正在准备下载…', downloading: '正在下载', verifying: '正在校验并解压…', installing: '正在准备安装…', restarting: '即将重启…' }
const percent = computed(() => progress.value.total > 0
  ? Math.min(100, Math.floor(progress.value.received * 100 / progress.value.total))
  : undefined)
const size = (n: number) => n < 1024 ? `${n} B` : n < 1048576 ? `${(n / 1024).toFixed(1)} KiB` : `${(n / 1048576).toFixed(1)} MiB`
</script>

<template>
  <div class="update-meter">
    <span>{{ labels[progress.stage] }}</span>
    <template v-if="progress.stage === 'downloading'">
      <span v-if="percent !== undefined"> {{ percent }}% · </span>
      {{ size(progress.received) }}<template v-if="percent !== undefined"> / {{ size(progress.total) }}</template>
    </template>
    <progress :aria-label="labels[progress.stage]" max="100" :value="progress.stage === 'downloading' ? percent : undefined" />
  </div>
</template>

<style scoped>
.update-meter { min-width: 0; font-size: 13px; font-variant-numeric: tabular-nums; }
progress { display: block; margin-top: 4px; width: 100%; height: 8px; accent-color: var(--accent, #087c72); }
</style>
