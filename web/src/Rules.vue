<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import {
  Download,
  Upload,
  Trash2,
  Plus,
  Search,
  FlaskConical,
} from 'lucide-vue-next';
import { mergeRules, parseRules, type Rule } from './domain';
import { parseCSV, exportCSV } from './csv';
import { api } from './api';

const rules = defineModel<Rule[]>({ required: true });
const props = defineProps<{ globalRules?: Rule[] }>();
const emit = defineEmits<{ notice: [message: string, error?: boolean] }>();
const input = ref(''),
  query = ref(''),
  text = ref(''),
  result = ref('');
const format = ref('json'),
  testing = ref(false),
  limit = ref(30);
const picker = ref<HTMLInputElement>();
const filtered = computed(() =>
  rules.value.filter((r) =>
    r.value.toLowerCase().includes(query.value.trim().toLowerCase()),
  ),
);
const combined = computed(() => [...(props.globalRules || []), ...rules.value]);
watch(query, () => (limit.value = 30));
watch([text, combined], () => (result.value = ''), { deep: true });

function add(entries: Rule[]) {
  const count = rules.value.length;
  rules.value = mergeRules(rules.value, entries);
  query.value = '';
  emit('notice', `草稿新增 ${rules.value.length - count} 条，保存后生效`);
}
async function load() {
  const file = picker.value?.files?.[0];
  if (!file) return;
  picker.value!.value = '';
  try {
    const raw = await file.text();
    add(
      /\.csv$/i.test(file.name)
        ? parseCSV(raw)
        : parseRules(raw, /\.json$/i.test(file.name)),
    );
  } catch (error) {
    emit(
      'notice',
      error instanceof SyntaxError ? 'JSON 格式错误，未导入' : String(error),
      true,
    );
  }
}
function download() {
  const ext = format.value;
  if (
    ext !== 'json' &&
    !confirm(
      ext === 'txt'
        ? 'TXT 每行一个词，不保存正则或忽略大小写选项。继续？'
        : 'CSV 为防止表格公式执行，部分词条将添加前导单引号。无损备份请选 JSON。继续？',
    )
  )
    return;
  const body =
    ext === 'json'
      ? JSON.stringify(rules.value, null, 2)
      : ext === 'csv'
        ? '\ufeff' + exportCSV(rules.value)
        : rules.value.map((r) => r.value).join('\n');
  const a = document.createElement('a');
  a.href = URL.createObjectURL(
    new Blob([body], { type: 'application/octet-stream' }),
  );
  a.download = `cover-rules.${ext}`;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 1000);
}
async function test() {
  const payload = () => ({ rules: combined.value, text: text.value });
  const snapshot = JSON.stringify(payload());
  testing.value = true;
  try {
    const data = await api<{ text: string }>('test', payload());
    if (snapshot === JSON.stringify(payload()))
      result.value = data.text || '（空文本）';
  } catch (err) {
    emit('notice', String(err), true);
  } finally {
    testing.value = false;
  }
}
</script>
<template>
  <div class="rules">
    <section class="rules-block">
      <div class="block-head">
        <div class="block-title">
          <h2>词条 <span class="count">{{ rules.length }}</span></h2>
          <p class="hint">
            导入会合并去重。支持 JSON 数组、TXT 每行一词、CSV（value,regex,ignoreCase）。
          </p>
        </div>
        <div class="rule-actions">
          <input
            ref="picker"
            type="file"
            hidden
            accept=".json,.csv,.txt"
            @change="load"
          />
          <button type="button" @click="picker?.click()"><Upload />导入</button>
          <select v-model="format" aria-label="导出格式" class="compact">
            <option v-for="ext in ['json', 'txt', 'csv']" :key="ext" :value="ext">
              {{ ext.toUpperCase() }}
            </option>
          </select>
          <button type="button" @click="download" :disabled="!rules.length">
            <Download />导出
          </button>
        </div>
      </div>
      <div class="rule-add">
        <textarea
          rows="2"
          v-model="input"
          aria-label="添加词条"
          placeholder="输入词条，每行一个；添加后可切换为正则"
        />
        <button
          type="button"
          class="soft"
          :disabled="!input.trim()"
          @click="add(parseRules(input, false)); input = ''"
        >
          <Plus />添加
        </button>
      </div>
    </section>
    <section class="rules-block" v-if="rules.length">
      <div class="block-head">
        <label class="search">
          <Search /><input v-model="query" aria-label="搜索词条" placeholder="搜索词条" />
        </label>
      </div>
      <div class="entries">
        <div
          class="rule"
          v-for="r in filtered.slice(0, limit)"
          :key="rules.indexOf(r)"
        >
          <textarea rows="1" aria-label="词条" v-model="r.value" required />
          <label class="rule-flag">
            <input type="checkbox" v-model="r.regex" /><span>正则</span>
          </label>
          <label class="rule-flag">
            <input type="checkbox" v-model="r.ignoreCase" /><span>忽略大小写</span>
          </label>
          <button
            class="icon danger"
            type="button"
            title="删除词条"
            aria-label="删除词条"
            @click="rules.splice(rules.indexOf(r), 1)"
          >
            <Trash2 />
          </button>
        </div>
        <small class="no-match" v-if="!filtered.length">没有匹配词条</small>
        <button
          class="more"
          type="button"
          v-if="filtered.length > limit"
          @click="limit += 50"
        >
          显示更多（剩余 {{ filtered.length - limit }}）
        </button>
      </div>
    </section>
    <section class="rules-block rules-test">
      <div class="block-head">
        <div class="block-title">
          <h2>
            本地测试
            <span class="sub-count" v-if="globalRules"
              >· 含 {{ globalRules.length }} 条全局规则</span
            >
          </h2>
        </div>
        <button type="button" :disabled="testing || !text" @click="test">
          <FlaskConical />测试草稿
        </button>
      </div>
      <textarea
        v-model="text"
        rows="3"
        aria-label="测试文本"
        placeholder="输入待测试文本，不会发往供应商"
      />
      <pre v-if="result">{{ result }}</pre>
    </section>
  </div>
</template>

<style scoped>
.rules {
  display: grid;
  gap: 14px;
}
.rules-block {
  display: grid;
  gap: 12px;
  padding: 18px 20px;
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: 16px;
  box-shadow: var(--shadow-sm);
}
.block-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px 14px;
}
.block-title {
  min-width: 0;
}
.block-title h2 {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 6px;
  font-size: 15px;
  font-weight: 650;
  color: var(--ink);
}
.count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 24px;
  padding: 1px 8px;
  color: var(--muted);
  font-size: 11.5px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  line-height: 1.5;
  background: var(--surface-3);
  border-radius: 999px;
}
.sub-count {
  color: var(--muted);
  font-size: 12px;
  font-weight: 500;
}
.hint {
  margin-top: 4px;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.55;
}
.rule-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}
.rule-actions button {
  padding: 7px 10px;
  font-size: 12.5px;
}
.rule-actions .compact {
  width: auto;
  padding: 7px 8px;
  font-size: 12.5px;
}
.rule-add {
  display: flex;
  align-items: stretch;
  gap: 8px;
}
.rule-add textarea {
  flex: 1;
  min-width: 0;
}
.rule-add button {
  flex: none;
  min-height: 40px;
}
.search {
  position: relative;
  display: flex;
  align-items: center;
  flex: 1 1 220px;
  max-width: 340px;
  margin: 0;
}
.search svg {
  position: absolute;
  left: 11px;
  width: 16px;
  height: 16px;
  color: var(--muted);
  pointer-events: none;
}
.search input {
  padding-left: 35px;
  margin: 0;
}
.entries {
  display: block;
  max-height: 420px;
  padding: 4px 6px;
  overflow: auto;
  background: var(--surface-2);
  border: 1px solid var(--line);
  border-radius: 12px;
}
.rule {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px 8px;
  padding: 6px 4px;
}
.rule + .rule {
  border-top: 1px solid var(--line);
}
.rule textarea {
  flex: 1 1 180px;
  min-width: 0;
  min-height: 34px;
  padding: 5px 8px;
  font-size: 12.5px;
  resize: vertical;
}
.rule-flag {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 4px 8px;
  color: var(--muted);
  font-size: 12px;
  font-weight: 500;
  line-height: 1.4;
  white-space: nowrap;
  cursor: pointer;
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: 7px;
}
.rule-flag:has(input:checked) {
  color: var(--accent);
  font-weight: 600;
  background: var(--accent-soft);
  border-color: transparent;
}
.rule-flag input[type='checkbox'] {
  width: 14px;
  height: 14px;
}
.rule .icon {
  margin-left: auto;
}
.no-match {
  display: block;
  padding: 18px 8px;
  text-align: center;
}
.more {
  display: flex;
  margin: 8px auto 4px;
}
.rules-test {
  gap: 10px;
}
.rules-test .block-head {
  align-items: center;
}
.rules-test textarea {
  min-height: 84px;
}
.rules-test pre {
  margin-top: 2px;
}
@media (max-width: 620px) {
  .rules-block {
    padding: 14px;
    border-radius: 14px;
  }
  .rule-actions {
    width: 100%;
  }
  .rule-actions button {
    flex: 1 1 0;
  }
  .rule-actions .compact {
    flex: 0 0 auto;
  }
  .rule-add {
    flex-direction: column;
    align-items: stretch;
  }
  .rule-add button {
    min-height: 36px;
  }
  .search {
    flex-basis: 100%;
    max-width: none;
  }
  .rule textarea {
    flex-basis: 100%;
  }
}
</style>
