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
  <div class="stack">
    <div class="row wrap">
      <b class="grow">词条 · {{ rules.length }}</b>
      <input
        ref="picker"
        type="file"
        hidden
        accept=".json,.csv,.txt"
        @change="load"
      />
      <button type="button" @click="picker?.click()"><Upload />导入</button>
      <select v-model="format" aria-label="导出格式" class="compact">
        <option v-for="ext in ['json', 'txt', 'csv']" :value="ext">
          {{ ext.toUpperCase() }}
        </option>
      </select>
      <button type="button" @click="download" :disabled="!rules.length">
        <Download />导出
      </button>
    </div>
    <small
      >导入会合并去重。支持 JSON 数组、TXT
      每行一词、CSV（value,regex,ignoreCase）。</small
    >
    <div class="row">
      <textarea
        rows="2"
        v-model="input"
        placeholder="输入词条，每行一个；添加后可切换为正则"
      /><button
        type="button"
        class="soft"
        :disabled="!input.trim()"
        @click="
          add(parseRules(input, false));
          input = '';
        "
      >
        <Plus />添加
      </button>
    </div>
    <template v-if="rules.length">
      <label class="row search"
        ><Search /><input v-model="query" placeholder="搜索词条"
      /></label>
      <div class="entries">
        <div
          class="row rule"
          v-for="r in filtered.slice(0, limit)"
          :key="rules.indexOf(r)"
        >
          <textarea rows="1" aria-label="词条" v-model="r.value" required />
          <label><input type="checkbox" v-model="r.regex" />正则</label>
          <label
            ><input type="checkbox" v-model="r.ignoreCase" />忽略大小写</label
          >
          <button
            class="icon danger"
            type="button"
            title="删除词条"
            @click="rules.splice(rules.indexOf(r), 1)"
          >
            <Trash2 />
          </button>
        </div>
        <small v-if="!filtered.length">没有匹配词条</small>
        <button
          type="button"
          v-if="filtered.length > limit"
          @click="limit += 50"
        >
          显示更多（剩余 {{ filtered.length - limit }}）
        </button>
      </div>
    </template>
    <div class="row wrap">
      <b class="grow"
        >本地测试
        {{ globalRules ? `· 含 ${globalRules.length} 条全局规则` : '' }}</b
      ><button type="button" :disabled="testing || !text" @click="test">
        <FlaskConical />测试草稿
      </button>
    </div>
    <textarea
      v-model="text"
      rows="3"
      placeholder="输入待测试文本，不会发往供应商"
    />
    <pre v-if="result">{{ result }}</pre>
  </div>
</template>
