<script setup lang="ts">
import { computed, ref, onMounted, onUnmounted, nextTick, watch } from 'vue';
import {
  ShieldCheck,
  Network,
  Server,
  BookOpen,
  Plus,
  Pencil,
  Trash2,
  Play,
  Square,
  RefreshCw,
  Copy,
  KeyRound,
  X,
  Plug,
  ArrowRight,
  Activity,
  Check,
  TriangleAlert,
  LockKeyhole,
  ChevronRight,
} from 'lucide-vue-next';
import Rules from './Rules.vue';
import { api } from './api';
import {
  protocols,
  address,
  type Provider,
  type ProxyConfig,
  type State,
  type Rule,
} from './domain';

const pages = ['代理服务', '供应商', '全局词库'];
const page = ref(0),
  panel = ref(''),
  busy = ref(false),
  online = ref(false),
  problem = ref('');
const modal = ref<HTMLDialogElement>(),
  toast = ref(''),
  warning = ref(false);
let toastTimer: number,
  pollTimer: number,
  generation = 0;
const state = ref<State>({
  providers: [],
  proxies: [],
  rules: [],
  agents: {},
  status: {},
});
const globalRules = ref<Rule[]>([]),
  baseline = ref('[]'),
  dirty = computed(() => JSON.stringify(globalRules.value) !== baseline.value);
const provider = ref<Provider>(),
  proxy = ref<ProxyConfig>(),
  key = ref(''),
  agent = ref(''),
  message = ref('');
const clients: Record<string, string> = {
  codex: 'Codex',
  claude: 'Claude Code',
  dsh: 'DeepSeek Harness',
  copilot: 'Copilot CLI',
};
const source = (p: ProxyConfig) =>
  state.value.providers.find((s) => s.id === p.provider);
const status = (p: ProxyConfig) => state.value.status[p.id];
const active = (id: string) =>
  state.value.proxies.some((p) => p.provider === id && status(p)?.running);
const endpoint = (p: ProxyConfig) => address(p.port, source(p)?.protocol);
const linked = computed(() => proxy.value && source(proxy.value));
const compatible = computed(() =>
  Object.keys(clients).filter((id) =>
    id === 'codex'
      ? linked.value?.protocol === 'responses'
      : id === 'claude'
        ? linked.value?.protocol === 'messages'
        : !linked.value?.native,
  ),
);
const stats = computed(() => {
  const all = state.value.proxies.map(status).filter(Boolean);
  return [
    all.filter((s) => s.running).length,
    ...(['requests', 'hits', 'errors'] as const).map((k) =>
      all.reduce((n, s) => n + s[k], 0),
    ),
  ];
});
const editing = computed(() =>
  panel.value === 'provider'
    ? state.value.providers.some((p) => p.id === provider.value?.id)
    : state.value.proxies.some((p) => p.id === proxy.value?.id),
);
function notice(s: string, error = false) {
  toast.value = s;
  warning.value = error;
  clearTimeout(toastTimer);
  toastTimer = window.setTimeout(() => (toast.value = ''), 5000);
}
function resetRules() {
  globalRules.value = JSON.parse(baseline.value);
}
async function refresh(reset = false) {
  const seq = ++generation;
  try {
    const data = await api<State>('state');
    if (seq !== generation) return;
    data.providers ??= [];
    data.proxies ??= [];
    data.rules ??= [];
    data.status ??= {};
    data.agents ??= {};
    data.providers.forEach((s) => (s.models ??= []));
    data.proxies.forEach((p) => (p.rules ??= []));
    if (reset || !dirty.value) {
      const json = JSON.stringify(data.rules);
      if (reset || json !== baseline.value) {
        baseline.value = json;
        resetRules();
      }
    }
    state.value = data;
    online.value = true;
    problem.value = '';
  } catch (e) {
    if (seq === generation) {
      online.value = false;
      problem.value = String(e);
    }
  }
}
async function poll() {
  if (!busy.value) await refresh();
  pollTimer = window.setTimeout(poll, 3000);
}
onMounted(poll);
onUnmounted(() => {
  clearTimeout(pollTimer);
  clearTimeout(toastTimer);
});
async function run(fn: () => Promise<void>) {
  if (busy.value) return;
  busy.value = true;
  try {
    await fn();
  } catch (e) {
    notice(String(e), true);
  } finally {
    busy.value = false;
  }
}
function close() {
  modal.value?.close();
  panel.value = '';
  key.value = '';
  message.value = '';
  provider.value = undefined;
  proxy.value = undefined;
}
async function open(name: string) {
  panel.value = name;
  await nextTick();
  modal.value?.showModal();
}
function change(action: string, body: object, prompt = '') {
  if (prompt && !confirm(prompt)) return;
  run(async () => {
    await api(action, body);
    close();
    await refresh(action === 'rules');
    notice('操作成功');
  });
}
const uid = () => crypto.randomUUID().slice(0, 18);
function editProvider(s?: Provider) {
  provider.value = s
    ? JSON.parse(JSON.stringify(s))
    : {
        id: uid(),
        name: '',
        protocol: 'responses',
        url: '',
        native: false,
        models: [],
        hasKey: false,
        persist: false,
      };
  open('provider');
}
function preset() {
  const s = provider.value!;
  if (s.protocol === 'chat') s.native = false;
  if (s.native) {
    s.url =
      s.protocol === 'responses'
        ? 'https://api.openai.com/v1'
        : 'https://api.anthropic.com';
    key.value = '';
    s.persist = false;
  }
  s.models = [];
}
function payload() {
  return { provider: provider.value, key: key.value };
}
function models() {
  run(async () => {
    const data = await api<{ models: string[] }>('models', payload());
    provider.value!.models = data.models || [];
    notice(`获取到 ${provider.value!.models.length} 个模型`);
  });
}
function editProxy(p?: ProxyConfig, s = state.value.providers[0]) {
  if (!s) {
    page.value = 1;
    editProvider();
    return;
  }
  let port = 8787;
  while (state.value.proxies.some((p) => p.port === port)) port++;
  proxy.value = p
    ? JSON.parse(JSON.stringify(p))
    : {
        id: uid(),
        name: '',
        provider: s.id,
        port,
        model: s.models[0] || '',
        auto: false,
        strict: true,
        rules: [],
      };
  open('proxy');
}
function connect(p: ProxyConfig) {
  proxy.value = p;
  agent.value = compatible.value[0];
  open('client');
}
function clientAction(action: string) {
  if (
    action !== 'preview' &&
    !confirm(
      `${({ apply: '写入配置', restore: '恢复配置', launch: '启动客户端' } as Record<string, string>)[action]}：${clients[agent.value]}？`,
    )
  )
    return;
  run(async () => {
    message.value = '';
    message.value = (
      await api<{ message: string }>(action, {
        id: proxy.value!.id,
        agent: agent.value,
      })
    ).message;
  });
}
function copy(p: ProxyConfig, secret = false) {
  run(async () => {
    const text = secret
      ? (await api<{ token: string }>('token', { id: p.id })).token
      : endpoint(p);
    await navigator.clipboard.writeText(text);
    notice(secret ? '本地令牌已复制，请妥善保管' : '地址已复制');
  });
}
watch(page, () => window.scrollTo(0, 0));
</script>
<template>
  <aside>
    <div class="brand">
      <i><ShieldCheck /></i>Cover
    </div>
    <nav>
      <button
        v-for="(title, i) in pages"
        :class="{ selected: i === page }"
        @click="page = i"
      >
        <component :is="[Network, Server, BookOpen][i]" />{{ title
        }}<span
          >{{
            [state.proxies.length, state.providers.length, globalRules.length][
              i
            ]
          }}{{ i === 2 && dirty ? '*' : '' }}</span
        >
      </button>
    </nav>
    <div class="local"><LockKeyhole />仅本机访问</div>
  </aside>
  <main>
    <header class="row">
      <span class="grow">工作空间 <ChevronRight /> {{ pages[page] }}</span
      ><span class="badge" :class="{ ok: online }">{{
        online ? '已连接 · 3 秒刷新' : problem ? '连接中断' : '正在连接'
      }}</span
      ><button class="icon" title="刷新状态" @click="refresh()">
        <RefreshCw />
      </button>
    </header>
    <div v-if="problem" class="alert">
      <TriangleAlert /> {{ problem }} · 将自动重试
    </div>
    <section class="row wrap heading">
      <div class="grow">
        <h1>{{ pages[page] }}</h1>
        <small>{{
          [
            '管理本地端口、脱敏规则和客户端接入。',
            '配置上游服务的接口协议、认证方式和模型。',
            '所有代理共用，保存后即时生效，无需重启。',
          ][page]
        }}</small>
      </div>
      <button
        class="primary"
        :disabled="!online || busy"
        v-if="page !== 2"
        @click="page === 1 ? editProvider() : editProxy()"
      >
        <Plus />{{
          page === 1 || !state.providers.length ? '添加供应商' : '新建代理'
        }}
      </button>
    </section>
    <fieldset :disabled="busy || !online">
      <template v-if="page === 0">
        <section class="stats">
          <div
            v-for="(name, i) in ['运行中', '请求总数', '规则命中', '错误次数']"
          >
            <span>{{ name }}</span><strong :class="{ red: i === 3 && stats[i] }"
              >{{ stats[i].toLocaleString() }}
              <small v-if="!i">/ {{ state.proxies.length }}</small></strong
            >
          </div>
          <Activity />
        </section>
        <article class="empty" v-if="!state.proxies.length">
          <i><Network /></i>
          <h2>建立第一条代理</h2>
          <small>选择供应商和模型，设置本地端口，再将客户端接入代理。</small
          ><button class="primary" @click="editProxy()">
            {{ state.providers.length ? '创建代理' : '先添加供应商'
            }}<ArrowRight />
          </button>
        </article>
        <article class="stack" v-for="p in state.proxies" :key="p.id">
          <div class="row wrap">
            <h2>{{ p.name }}</h2>
            <span class="badge" :class="{ ok: status(p)?.running }">{{
              status(p)?.running ? '运行中' : '已停止'
            }}</span>
            <div class="grow" />
            <button
              class="soft"
              @click="
                change(status(p)?.running ? 'stop' : 'start', { id: p.id })
              "
            >
              <component :is="status(p)?.running ? Square : Play" />{{
                status(p)?.running ? '停止' : '启动'
              }}</button
            ><button
              class="icon"
              v-if="status(p)?.running"
              title="重启"
              @click="change('restart', { id: p.id })"
            >
              <RefreshCw />
            </button>
            <button
              class="icon"
              :disabled="status(p)?.running"
              title="停止后编辑"
              @click="editProxy(p)"
            >
              <Pencil /></button
            ><button
              class="icon danger"
              :disabled="status(p)?.running"
              title="停止后删除"
              @click="
                change(
                  'deleteProxy',
                  { id: p.id },
                  '如已写入客户端配置，请先恢复。确定删除代理 ' + p.name + '？',
                )
              "
            >
              <Trash2 />
            </button>
          </div>
          <div class="row wrap">
            <b>{{ source(p)?.name }}</b><ArrowRight />{{
              p.model || '客户端指定'
            }}<span class="tag">{{ p.strict ? '阻断媒体' : '允许媒体' }}</span
            ><span v-if="p.auto" class="tag">自动启动</span
            ><span class="tag"
              >{{ state.rules.length }} 全局 + {{ p.rules.length }} 专属</span
            >
          </div>
          <div class="address row wrap">
            <code class="grow">{{ endpoint(p) }}</code><button @click="copy(p)">
              <Copy />地址</button
            ><button v-if="!source(p)?.native" @click="copy(p, true)">
              <KeyRound />复制令牌</button
            ><button class="primary" @click="connect(p)">
              <Plug />接入客户端
            </button>
          </div>
          <small
            >请求 {{ status(p)?.requests || 0 }}　·　命中
            {{ status(p)?.hits || 0 }}　·　错误
            {{ status(p)?.errors || 0 }}</small
          >
          <div class="alert" v-if="status(p)?.error">
            {{ status(p)?.error }}
          </div>
        </article>
      </template>
      <template v-if="page === 1">
        <article class="empty" v-if="!state.providers.length">
          <i><Server /></i>
          <h2>还没有供应商</h2>
          <small>可选择官方透传，或为兼容 API 设置独立密钥。</small
          ><button class="primary" @click="editProvider()">
            添加供应商<ArrowRight />
          </button>
        </article>
        <article class="stack" v-for="s in state.providers" :key="s.id">
          <div class="row wrap">
            <h2>{{ s.name }}</h2>
            <span class="tag">{{ protocols[s.protocol] }}</span>
            <div class="grow" />
            <button
              class="icon"
              title="编辑"
              :disabled="active(s.id)"
              @click="editProvider(s)"
            >
              <Pencil /></button
            ><button
              class="icon danger"
              title="删除"
              :disabled="active(s.id)"
              @click="
                change(
                  'deleteProvider',
                  { id: s.id },
                  '确定删除供应商 ' + s.name + '？',
                )
              "
            >
              <Trash2 />
            </button>
          </div>
          <code>{{ s.url }}</code>
          <div class="row wrap">
            <small class="grow"
              >{{
                s.native
                  ? '官方认证透传'
                  : s.hasKey
                    ? s.persist
                      ? '系统凭据库'
                      : '会话密钥'
                    : '未设置密钥'
              }}
              · {{ s.models.length }} 个模型
              {{ active(s.id) ? ' · 停止关联代理后可编辑' : '' }}</small
            ><button class="soft" @click="editProxy(undefined, s)">
              <Plus />新建代理
            </button>
          </div>
        </article></template
      >
      <article v-if="page === 2" class="stack">
        <Rules v-model="globalRules" @notice="notice" />
        <footer class="row">
          <small class="grow">{{
            dirty ? '有未保存的更改' : '已同步'
          }}</small><button :disabled="!dirty" @click="resetRules">
            撤销更改</button
          ><button
            class="primary"
            :disabled="!dirty"
            @click="change('rules', { rules: globalRules })"
          >
            保存词库
          </button>
        </footer>
      </article>
    </fieldset>
  </main>
  <dialog ref="modal" @cancel.prevent="!busy && close()">
    <div class="row title">
      <h2 class="grow">
        {{
          panel === 'client'
            ? '接入客户端'
            : (editing ? '编辑' : '添加') + (provider ? '供应商' : '代理')
        }}
      </h2>
      <button class="icon" :disabled="busy" @click="close"><X /></button>
    </div>
    <fieldset :disabled="busy">
      <form
        v-if="provider"
        class="stack"
        @submit.prevent="change('provider', payload())"
      >
        <label
          >名称<input
            required
            v-model.trim="provider.name"
            placeholder="例如：开发环境"
        /></label>
        <label
          >接口协议<select v-model="provider.protocol" @change="preset">
            <option v-for="(title, k) in protocols" :value="k">
              {{ title }}
            </option>
          </select></label
        >
        <label v-if="provider.protocol !== 'chat'"
          ><input
            type="checkbox"
            v-model="provider.native"
            @change="preset"
          />官方认证透传 · 仅对应官方客户端</label
        >
        <label
          >API 基础地址<input
            type="url"
            required
            v-model.trim="provider.url"
            :readonly="provider.native"
            :placeholder="
              provider.protocol === 'messages'
                ? 'https://api.anthropic.com'
                : 'https://api.openai.com/v1'
            "
            @input="
              provider.models = [];
              key = '';
            "
        /></label>
        <template v-if="!provider.native"
          ><small
            >输入完整 API Base，OpenAI 通常包含 /v1，Anthropic 通常不含
            /v1。</small
          ><label
            >API Key<input
              type="password"
              autocomplete="new-password"
              v-model.trim="key"
              :placeholder="
                provider.hasKey ? '留空沿用同地址密钥' : '输入服务密钥'
              "
          /></label>
          <label
            ><input
              type="checkbox"
              v-model="provider.persist"
            />保存至系统凭据库（默认仅本次会话）</label
          >
          <div class="row">
            <button type="button" @click="models" :disabled="!provider.url">
              <RefreshCw />获取模型</button
            ><small
              >{{ provider.models.length }} 个模型 · 也可在代理中手填</small
            >
          </div>
          <div v-if="provider.models.length" class="entries">
            {{ provider.models.join('、') }}
          </div></template
        >
        <button class="primary">保存供应商</button>
      </form>
      <form
        v-if="proxy && panel === 'proxy'"
        class="stack"
        @submit.prevent="change('proxy', { proxy })"
      >
        <div class="row">
          <label class="grow"
            >代理名称<input
              v-model.trim="proxy.name"
              required
              placeholder="例如：代码助手" /></label
          ><label class="port"
            >本地端口<input
              v-model.number="proxy.port"
              type="number"
              min="1024"
              max="65535"
              required
          /></label>
        </div>
        <label
          >供应商<select
            v-model="proxy.provider"
            @change="proxy.model = linked?.models[0] || ''"
          >
            <option v-for="s in state.providers" :value="s.id">
              {{ s.name }} · {{ protocols[s.protocol] }}
            </option>
          </select></label
        >
        <label
          >模型<input
            v-model.trim="proxy.model"
            :required="!linked?.native"
            list="choices"
            :placeholder="
              linked?.native ? '留空由客户端指定' : '选择或手动输入模型 ID'
            " /><datalist id="choices">
            <option v-for="m in linked?.models" :value="m" /></datalist
        ></label>
        <div class="row wrap">
          <label
            ><input type="checkbox" v-model="proxy.auto" />随 Cover 启动</label
          ><label
            ><input type="checkbox" v-model="proxy.strict" />严格模式 ·
            阻断可识别的内联图片等媒体</label
          >
        </div>
        <details>
          <summary>专属词库 · {{ proxy.rules.length }} 条</summary>
          <Rules
            v-model="proxy.rules"
            :global-rules="state.rules"
            @notice="notice"
          />
        </details>
        <button class="primary">保存代理</button>
      </form>
      <div class="stack" v-if="proxy && panel === 'client'">
        <label
          >客户端<select v-model="agent" @change="message = ''">
            <option v-for="id in compatible" :value="id">
              {{ clients[id] }}
            </option>
          </select></label
        ><code>{{ endpoint(proxy) }}</code
        ><small>{{ state.agents[agent] }}</small>
        <small
          >仅显示协议兼容的客户端。删除代理前，请先恢复已写入的配置。</small
        >
        <div v-if="!status(proxy)?.running" class="alert">
          请先启动代理，再写入配置或启动客户端。
        </div>
        <div class="row wrap">
          <button @click="clientAction('preview')">预览配置</button
          ><button
            :disabled="!status(proxy)?.running"
            class="primary"
            @click="clientAction('apply')"
          >
            写入配置</button
          ><button @click="clientAction('restore')">恢复配置</button
          ><button
            :disabled="!status(proxy)?.running"
            @click="clientAction('launch')"
          >
            启动客户端
          </button>
        </div>
        <pre v-if="message">{{ message }}</pre>
      </div>
    </fieldset>
    <div v-if="toast" role="status" :class="warning ? 'alert' : 'tip'">
      {{ toast }}
    </div>
  </dialog>
  <div
    v-if="toast && !panel"
    role="status"
    class="toast row"
    @click="toast = ''"
  >
    <component :is="warning ? TriangleAlert : Check" />{{ toast }}
  </div>
</template>
