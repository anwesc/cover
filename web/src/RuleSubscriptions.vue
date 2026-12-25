<script setup lang="ts">
import { ref } from 'vue';
import { Plus, RefreshCw, Trash2, Check, X, Undo2, Power } from 'lucide-vue-next';
import { api } from './api';
import type { Rule, RuleSubscription } from './domain';

const props = defineProps<{ subscriptions: RuleSubscription[] }>();
const emit = defineEmits<{ notice: [message: string, error: boolean]; changed: [] }>();
const name = ref(''), url = ref(''), intervalHours = ref(24), autoApply = ref(false), busy = ref('');
const key = (r: Rule) => JSON.stringify(r);
function added(s: RuleSubscription) {
  const old = new Set(s.rules.map(key));
  return (s.pending || []).filter((r) => !old.has(key(r))).slice(0, 30);
}
function removed(s: RuleSubscription) {
  const next = new Set((s.pending || []).map(key));
  return s.rules.filter((r) => !next.has(key(r))).slice(0, 30);
}
function stamp(seconds?: number) {
  return seconds ? new Date(seconds * 1000).toLocaleString() : '尚未同步';
}
async function add() {
  if (!name.value.trim() || !url.value.trim()) return;
  try {
    await api('subscription', { subscription: {
      id: 'sub-' + crypto.randomUUID().replaceAll('-', '').slice(0, 12),
      name: name.value.trim(), url: url.value.trim(), enabled: true,
      intervalHours: intervalHours.value, autoApply: autoApply.value, rules: [],
    } });
    name.value = ''; url.value = '';
    emit('notice', '订阅已添加，点击「立即同步」获取规则', false);
    emit('changed');
  } catch (e) { emit('notice', `添加订阅失败：${e}`, true); }
}
async function act(action: string, id: string, label: string) {
  busy.value = id;
  try {
    const data = await api<{ message?: string }>(action, { id });
    emit('notice', data?.message || label, false);
  } catch (e) { emit('notice', `${label}失败：${e}`, true); }
  finally { busy.value = ''; emit('changed'); }
}
async function toggle(s: RuleSubscription) {
  try {
    await api('subscription', { subscription: { ...s, enabled: !s.enabled } });
    emit('notice', s.enabled ? '订阅已停用' : '订阅已启用', false);
    emit('changed');
  } catch (e) { emit('notice', `切换订阅失败：${e}`, true); }
}
async function toggleAuto(s: RuleSubscription) {
  try {
    await api('subscription', { subscription: { ...s, autoApply: !s.autoApply } });
    emit('notice', s.autoApply ? '已改为确认后应用' : '已开启同步后自动应用', false);
    emit('changed');
  } catch (e) { emit('notice', `保存订阅选项失败：${e}`, true); }
}
async function remove(s: RuleSubscription) {
  if (!confirm(`删除订阅「${s.name}」？当前已应用的规则将不再生效。`)) return;
  await act('deleteSubscription', s.id, '已删除订阅');
}
</script>

<template>
  <section class="rules-subscriptions">
    <div class="block-head">
      <div class="block-title">
        <h2>词库订阅 <span class="count">{{ subscriptions.length }}</span></h2>
        <p class="hint">HTTPS 源定期同步，订阅规则只读；先检查差异，再应用到全局词库。</p>
      </div>
    </div>
    <div class="subscription-add">
      <label class="field grow"><span class="field-label">名称</span><input v-model.trim="name" placeholder="例如：团队屏蔽词" /></label>
      <label class="field grow"><span class="field-label">订阅地址</span><input v-model.trim="url" type="url" placeholder="https://…/rules.json" /></label>
      <label class="field"><span class="field-label">刷新间隔</span><select v-model.number="intervalHours"><option :value="0">仅手动</option><option :value="6">6 小时</option><option :value="24">24 小时</option><option :value="168">7 天</option></select></label>
      <label class="check-line"><input v-model="autoApply" type="checkbox" /><span>同步后自动应用</span></label>
      <button type="button" class="primary" @click="add"><Plus />添加订阅</button>
    </div>
    <small class="field-hint">支持 cover.rules/v1（{schema,revision,rules}）、JSON 规则数组或 TXT 每行一条。订阅地址需要是 HTTPS。</small>
    <div v-for="s in subscriptions" :key="s.id" class="subscription-card">
      <header class="subscription-head">
        <div class="grow"><strong>{{ s.name }}</strong><small><code>{{ s.url }}</code></small></div>
        <span class="tag" :class="{ ok: s.enabled }">{{ s.enabled ? '已启用' : '已停用' }}</span>
        <span class="tag">{{ s.rules.length }} 条生效</span>
        <span v-if="s.hasPending" class="tag warn">待确认 {{ s.pending?.length || 0 }} 条</span>
      </header>
      <small class="field-hint">最后成功：{{ stamp(s.lastSuccess) }} · 最近检查：{{ stamp(s.lastChecked) }}<template v-if="s.revision"> · 版本 {{ s.revision }}</template></small>
      <small v-if="s.lastError" class="field-hint subscription-error">{{ s.lastError }}</small>
      <details v-if="s.hasPending" class="subscription-diff">
        <summary>查看变更：新增 {{ added(s).length }} 条，移除 {{ removed(s).length }} 条</summary>
        <div class="subscription-diff-lists">
          <div v-if="added(s).length"><b>新增</b><code v-for="r in added(s)" :key="'a' + key(r)">{{ r.value }}</code></div>
          <div v-if="removed(s).length"><b>移除</b><code v-for="r in removed(s)" :key="'r' + key(r)">{{ r.value }}</code></div>
        </div>
      </details>
      <div class="subscription-actions">
        <button type="button" :disabled="busy === s.id" @click="act('syncSubscription', s.id, '订阅已同步')"><RefreshCw />立即同步</button>
        <button type="button" class="primary" v-if="s.hasPending" :disabled="busy === s.id" @click="act('applySubscription', s.id, '订阅更新已应用')"><Check />应用更新</button>
        <button type="button" v-if="s.hasPending" :disabled="busy === s.id" @click="act('discardSubscription', s.id, '已放弃待确认更新')"><X />放弃更新</button>
        <button type="button" v-if="s.previousRevision || s.previousRules?.length" :disabled="busy === s.id" @click="act('rollbackSubscription', s.id, '已回退上一版订阅')"><Undo2 />回退</button>
        <button type="button" @click="toggle(s)"><Power />{{ s.enabled ? '停用' : '启用' }}</button>
        <button type="button" @click="toggleAuto(s)">{{ s.autoApply ? '改为确认后应用' : '开启自动应用' }}</button>
        <button type="button" class="danger" @click="remove(s)"><Trash2 />删除</button>
      </div>
    </div>
    <small v-if="!subscriptions.length" class="field-hint">还没有词库订阅。</small>
  </section>
</template>
