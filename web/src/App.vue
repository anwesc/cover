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
  Gauge,
  Eye,
  RotateCcw,
  Check,
  TriangleAlert,
  LockKeyhole,
  ChevronRight,
  Settings2,
  Power,
} from 'lucide-vue-next';
import DesktopSettings from './DesktopSettings.vue';
import {
  bindDesktopEvents,
  readTheme,
  type Preferences,
  type Theme,
  type UpdateInfo,
} from './desktop';
import Rules from './Rules.vue';
import { api } from './api';
import {
  protocols,
  address,
  newProvider,
  type Provider,
  type ProxyConfig,
  type State,
  type Rule,
} from './domain';

const desktop = new URLSearchParams(location.search).get('desktop') === '1';
const pages = ['代理服务', '供应商', '全局词库'];
if (desktop) pages.push('桌面设置');
const page = ref(0),
  panel = ref(''),
  busy = ref(false),
  online = ref(false),
  problem = ref('');
const modal = ref<HTMLDialogElement>(),
  autostartDialog = ref<HTMLDialogElement>(),
  toast = ref(''),
  warning = ref(false);
const autostartPrefs = ref<Preferences>(),
  autostartChoice = ref(true),
  updateInfo = ref<UpdateInfo>(),
  updateBusy = ref(false);
let toastTimer: number,
  pollTimer: number,
  updateTimer = 0,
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
  key = ref('');
const sessionOnly = computed({
  get: () => !provider.value?.persist,
  set: (value: boolean) => {
    if (provider.value) provider.value.persist = !value
  },
})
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
const clientChoices = ref<Record<string, string>>({});
const clientMessages = ref<Record<string, string>>({});
function compatibleFor(p: ProxyConfig) {
  const s = source(p);
  return Object.keys(clients).filter((id) =>
    id === 'codex'
      ? s?.protocol === 'responses'
      : id === 'claude'
        ? s?.protocol === 'messages'
        : !s?.native,
  );
}
function selectedAgent(p: ProxyConfig) {
  const options = compatibleFor(p);
  const selected = clientChoices.value[p.id];
  return options.includes(selected) ? selected : options[0] || '';
}
function clearClientMessage(p: ProxyConfig) {
  const next = { ...clientMessages.value };
  delete next[p.id];
  clientMessages.value = next;
}
function chooseClient(p: ProxyConfig, event: Event) {
  clientChoices.value = {
    ...clientChoices.value,
    [p.id]: (event.target as HTMLSelectElement).value,
  };
  clearClientMessage(p);
}
const stats = computed(() => {
  const all = state.value.proxies.map(status).filter(Boolean);
  return [
    all.filter((s) => s.running).length,
    ...(['requests', 'hits', 'errors'] as const).map((k) =>
      all.reduce((n, s) => n + s[k], 0),
    ),
  ];
});
const navGroups = computed(() => {
  const items = pages.map((title, index) => ({
    index,
    title,
    count:
      index < 3
        ? [
            state.value.proxies.length,
            state.value.providers.length,
            globalRules.value.length,
          ][index]
        : null,
    dirty: index === 2 && dirty.value,
  }));
  const groups = [
    { label: '运行', items: [items[0]] },
    { label: '配置', items: items.slice(1, 3) },
  ];
  if (desktop) groups.push({ label: '应用', items: [items[3]] });
  return groups;
});
const authLabel = (s: Provider) =>
  s.native
    ? '无需 API Key'
    : s.hasKey
      ? s.persist
        ? '系统凭据库'
        : '会话密钥'
      : '未设置密钥';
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
const theme = ref<Theme>(desktop ? readTheme() : 'system');
if (desktop) {
  const system = window.matchMedia('(prefers-color-scheme: dark)');
  function applyTheme() {
    document.documentElement.dataset.theme =
      theme.value === 'system'
        ? system.matches
          ? 'dark'
          : 'light'
        : theme.value;
  }
  watch(theme, applyTheme, { immediate: true });
  system.addEventListener('change', applyTheme);
  const unbind = bindDesktopEvents(
    window,
    (i) => (page.value = i),
    (s) => notice(s, true),
    () => { void refresh(); },
  );
  onUnmounted(() => {
    unbind();
    system.removeEventListener('change', applyTheme);
  });
}
onMounted(() => {
  void poll();
  if (desktop) {
    void promptAutostart();
    void refreshUpdate();
    updateTimer = window.setInterval(() => void refreshUpdate(), 6 * 60 * 60 * 1000);
  }
});
onUnmounted(() => {
  clearTimeout(pollTimer);
  clearTimeout(toastTimer);
  clearInterval(updateTimer);
});
async function refreshUpdate() {
  try {
    updateInfo.value = await api<UpdateInfo>('updateCheck');
  } catch {
    // Update checks are opportunistic; retry on the next launch or interval.
  }
}
async function installUpdate() {
  const info = updateInfo.value;
  if (!info?.available || updateBusy.value) return;
  if (!confirm(`下载并安装 Cover ${info.latest}？安装完成后 Cover 会自动重启。`)) return;
  updateBusy.value = true;
  try {
    await api('installUpdate');
    notice('更新已下载并校验，Cover 即将重启');
  } catch (e) {
    updateBusy.value = false;
    notice(`更新失败：${e}`, true);
  }
}
async function promptAutostart() {
  try {
    const prefs = await api<Preferences>('preferences');
    if (prefs.autostartPrompted) return;
    autostartPrefs.value = prefs;
    autostartChoice.value = true;
    await nextTick();
    if (!autostartDialog.value?.open) autostartDialog.value?.showModal();
  } catch {
    // The desktop settings page reports preference failures when opened.
  }
}
async function confirmAutostart(enable: boolean) {
  const prefs = autostartPrefs.value;
  if (!prefs || busy.value) return;
  busy.value = true;
  try {
    await api('savePreferences', {
      preferences: { ...prefs, autostart: enable, autostartPrompted: true },
    });
    autostartDialog.value?.close();
    autostartPrefs.value = undefined;
    notice(enable ? '已开启登录时启动 Cover' : '已选择不自动启动');
  } catch (e) {
    notice(String(e), true);
  } finally {
    busy.value = false;
  }
}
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
    const before = state.value.proxies.length;
    const wasEditing = editing.value;
    await api(action, body);
    close();
    await refresh(action === 'rules');
    notice(
      action === 'provider' && !wasEditing && state.value.proxies.length > before
        ? '供应商已保存，并自动创建对应代理'
        : '操作成功',
    );
  });
}
const uid = () => crypto.randomUUID().slice(0, 18);
function editProvider(s?: Provider) {
  provider.value = s ? JSON.parse(JSON.stringify(s)) : newProvider(uid());
  open('provider');
}
function preset() {
  const s = provider.value!;
  if (s.protocol === 'chat') s.native = false;
  if (s.native) {
    s.url =
      s.protocol === 'responses'
        ? 'https://chatgpt.com/backend-api/codex'
        : 'https://api.anthropic.com';
    key.value = '';
    s.persist = false;
  }
  s.models = [];
}
watch(
  () => provider.value?.native,
  (native, previous) => {
    if (provider.value && previous === true && !native) provider.value.persist = true
  },
)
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
function clientAction(p: ProxyConfig, action: string) {
  const client = selectedAgent(p);
  if (!client) return;
  if (
    action !== 'preview' &&
    !confirm(
      `${({ apply: '写入配置', restore: '恢复配置', launch: '启动客户端' } as Record<string, string>)[action]}：${clients[client]}？`,
    )
  )
    return;
  run(async () => {
    clearClientMessage(p);
    const result = (
      await api<{ message: string }>(action, {
        id: p.id,
        agent: client,
      })
    ).message;
    clientMessages.value = { ...clientMessages.value, [p.id]: result };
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
  <aside class="sidebar">
    <div class="brand">
      <i class="brand-mark"><ShieldCheck /></i>
      <span class="brand-text">
        <strong>Cover</strong>
        <small>本地代理控制台</small>
      </span>
    </div>
    <nav aria-label="主导航">
      <template v-for="group in navGroups" :key="group.label">
        <span class="nav-label">{{ group.label }}</span>
        <button
          v-for="item in group.items"
          :key="item.title"
          :aria-current="page === item.index ? 'page' : undefined"
          :class="{ selected: page === item.index }"
          @click="page = item.index"
        >
          <component
            :is="[Network, Server, BookOpen, Settings2][item.index]"
            class="nav-icon"
          />
          <span class="nav-title">{{ item.title }}</span>
          <span
            v-if="item.count !== null"
            class="nav-count"
            :class="{ dirty: item.dirty }"
          >{{ item.count }}{{ item.dirty ? '*' : '' }}</span>
        </button>
      </template>
    </nav>
    <div class="sidebar-foot">
      <div class="local"><LockKeyhole /><span>仅本机访问</span></div>
    </div>
  </aside>
  <main>
    <header class="topbar">
      <div class="crumb">
        <span>工作空间</span>
        <ChevronRight aria-hidden="true" />
        <strong>{{ pages[page] }}</strong>
      </div>
      <div class="topbar-actions">
        <span class="badge connection" :class="{ ok: online }" role="status">
          {{
            online
              ? '已连接 · 3 秒刷新'
              : problem
                ? '连接中断'
                : '正在连接'
          }}
        </span>
        <button
          class="icon"
          title="刷新状态"
          aria-label="刷新状态"
          @click="refresh()"
        >
          <RefreshCw :class="{ spinning: busy }" />
        </button>
      </div>
    </header>
    <div v-if="problem" class="alert global-alert" role="alert">
      <TriangleAlert /><span>{{ problem }} · 将自动重试</span>
    </div>
    <div v-if="desktop && updateInfo?.available" class="alert update-alert" role="status">
      <RefreshCw :class="{ spinning: updateBusy }" />
      <span class="grow"
        >发现新版本 <strong>{{ updateInfo.latest }}</strong
        >（当前 {{ updateInfo.current }}）</span
      >
      <button class="soft" :disabled="updateBusy" @click="installUpdate">
        {{ updateBusy ? '正在更新…' : '下载并安装' }}
      </button>
    </div>
    <section class="page-head">
      <div class="heading-copy">
        <h1>{{ pages[page] }}</h1>
        <p>{{
          [
            '管理本地端口、脱敏规则和客户端接入。',
            '配置上游服务的接口协议、认证方式和模型。',
            '所有代理共用，保存后即时生效，无需重启。',
            '调整外观、启动方式和通知。更改会自动保存。',
          ][page]
        }}</p>
      </div>
      <button
        class="primary btn-lg"
        :disabled="!online || busy"
        v-if="page < 2"
        @click="page === 1 ? editProvider() : editProxy()"
      >
        <Plus />{{
          page === 1 || !state.providers.length ? '添加供应商' : '新建代理'
        }}
      </button>
    </section>
    <KeepAlive>
      <DesktopSettings
        v-if="desktop && page === 3"
        v-model="theme"
        @notice="notice"
      />
    </KeepAlive>
    <fieldset :disabled="busy || !online">
      <template v-if="page === 0">
        <div class="section-head">
          <h2>运行概览</h2>
          <small>当前运行实例累计 · 重启清零</small>
        </div>
        <section class="stats" aria-label="运行统计">
          <div
            class="stat"
            v-for="(name, i) in ['运行中', '请求总数', '规则命中', '错误次数']"
            :key="name"
            :class="{
              active: i === 0 && stats[i] > 0,
              danger: i === 3 && stats[i] > 0,
            }"
          >
            <div class="stat-head">
              <span>{{ name }}</span>
              <i class="stat-icon" aria-hidden="true">
                <component
                  :is="[Gauge, Activity, ShieldCheck, TriangleAlert][i]"
                />
              </i>
            </div>
            <strong
              >{{ stats[i].toLocaleString() }}<small v-if="!i">
                / {{ state.proxies.length }}</small
              ></strong
            >
          </div>
        </section>
        <article class="empty" v-if="!state.proxies.length">
          <i class="empty-icon"><Network /></i>
          <h2>建立第一条代理</h2>
          <p>选择供应商和模型，设置本地端口，再将客户端接入代理。</p>
          <button class="primary" @click="editProxy()">
            {{ state.providers.length ? '创建代理' : '先添加供应商'
            }}<ArrowRight />
          </button>
        </article>
        <template v-else>
          <div class="section-head list-head">
            <h2>代理列表</h2>
            <small>共 {{ state.proxies.length }} 个</small>
          </div>
          <div class="card-list">
            <article
              class="proxy-card"
              :class="{
                running: status(p)?.running,
                failed: !!status(p)?.error,
              }"
              v-for="p in state.proxies"
              :key="p.id"
            >
              <header class="card-head">
                <div class="card-ident">
                  <span
                    class="status-dot"
                    :class="{ on: status(p)?.running }"
                    aria-hidden="true"
                  ></span>
                  <div class="card-title">
                    <div class="title-line">
                      <h2>{{ p.name }}</h2>
                      <span class="badge" :class="{ ok: status(p)?.running }">{{
                        status(p)?.running ? '运行中' : '已停止'
                      }}</span>
                    </div>
                    <div class="meta-line">
                      <span class="meta-source">{{
                        source(p)?.name || '未知供应商'
                      }}</span>
                      <ChevronRight class="meta-arrow" aria-hidden="true" />
                      <span class="meta-model">{{
                        p.model || '客户端指定'
                      }}</span>
                    </div>
                    <div class="chip-line">
                      <span class="tag">{{
                        p.strict ? '阻断媒体' : '允许媒体'
                      }}</span>
                      <span v-if="p.auto" class="tag">自动启动</span>
                      <span class="tag"
                        >{{ state.rules.length }} 全局 + {{ p.rules.length }}
                        专属</span
                      >
                    </div>
                  </div>
                </div>
                <div class="card-aside">
                  <div class="card-actions">
                    <button
                      :class="status(p)?.running ? 'stop-btn' : 'primary'"
                      @click="
                        change(status(p)?.running ? 'stop' : 'start', {
                          id: p.id,
                        })
                      "
                    >
                      <component :is="status(p)?.running ? Square : Play" />{{
                        status(p)?.running ? '停止' : '启动'
                      }}
                    </button>
                    <button
                      class="icon"
                      v-if="status(p)?.running"
                      title="重启"
                      aria-label="重启代理"
                      @click="change('restart', { id: p.id })"
                    >
                      <RefreshCw />
                    </button>
                    <button
                      class="icon"
                      :disabled="status(p)?.running"
                      title="停止后编辑"
                      aria-label="编辑代理"
                      @click="editProxy(p)"
                    >
                      <Pencil />
                    </button>
                    <button
                      class="icon danger"
                      :disabled="status(p)?.running"
                      title="停止后删除"
                      aria-label="删除代理"
                      @click="
                        change(
                          'deleteProxy',
                          { id: p.id },
                          '如已写入客户端配置，请先恢复。确定删除代理 ' +
                            p.name +
                            '？',
                        )
                      "
                    >
                      <Trash2 />
                    </button>
                  </div>
                  <dl class="metrics">
                    <div>
                      <dt>请求</dt>
                      <dd>{{ status(p)?.requests || 0 }}</dd>
                    </div>
                    <div>
                      <dt>命中</dt>
                      <dd>{{ status(p)?.hits || 0 }}</dd>
                    </div>
                    <div :class="{ warn: status(p)?.errors }">
                      <dt>错误</dt>
                      <dd>{{ status(p)?.errors || 0 }}</dd>
                    </div>
                  </dl>
                  </div>
              </header>
              <div class="endpoint-panel">
                <div class="endpoint-copy">
                  <span class="eyebrow-label">本地接口</span>
                  <code class="endpoint-url">{{ endpoint(p) }}</code>
                </div>
                <div class="endpoint-actions">
                  <button class="ghost" title="复制地址" @click="copy(p)">
                    <Copy />复制地址
                  </button>
                  <button
                    v-if="!source(p)?.native"
                    class="ghost"
                    title="复制本地令牌"
                    @click="copy(p, true)"
                  >
                    <KeyRound />复制令牌
                  </button>
                </div>
              </div>
              <div class="client-access">
                <div class="client-access-head">
                  <label class="client-picker">
                    <span class="eyebrow-label"><Plug />接入客户端</span>
                    <select
                      :value="selectedAgent(p)"
                      :title="state.agents[selectedAgent(p)] || '未在该设备的 PATH 中检测到客户端命令行'"
                      :aria-label="`选择 ${p.name} 的接入客户端`"
                      @change="chooseClient(p, $event)"
                    >
                      <option v-for="id in compatibleFor(p)" :key="id" :value="id">
                        {{ clients[id] }}
                      </option>
                    </select>
                  </label>
                </div>
                <div class="client-actions">
                  <button type="button" @click="clientAction(p, 'preview')">
                    <Eye />预览配置
                  </button>
                  <button
                    type="button"
                    class="primary"
                    :disabled="!status(p)?.running"
                    :title="!status(p)?.running ? '请先启动代理' : undefined"
                    @click="clientAction(p, 'apply')"
                  >
                    <Check />写入配置
                  </button>
                  <button type="button" @click="clientAction(p, 'restore')">
                    <RotateCcw />恢复配置
                  </button>
                  <button
                    type="button"
                    :disabled="!status(p)?.running"
                    :title="!status(p)?.running ? '请先启动代理' : undefined"
                    @click="clientAction(p, 'launch')"
                  >
                    <Play />启动客户端
                  </button>
                </div>
                <div v-if="clientMessages[p.id]" class="client-result">
                  <pre>{{ clientMessages[p.id] }}</pre>
                  <button
                    class="icon"
                    type="button"
                    aria-label="关闭接入结果"
                    @click="clearClientMessage(p)"
                  >
                    <X />
                  </button>
                </div>
              </div>
              <div class="alert" v-if="status(p)?.error">
                <TriangleAlert /><span>{{ status(p)?.error }}</span>
              </div>
            </article>
          </div>
        </template>
      </template>
      <template v-if="page === 1">
        <article class="empty" v-if="!state.providers.length">
          <i class="empty-icon"><Server /></i>
          <h2>还没有供应商</h2>
          <p>可选择账号登录透传，或为兼容 API 设置独立密钥。</p>
          <button class="primary" @click="editProvider()">
            添加供应商<ArrowRight />
          </button>
        </article>
        <div class="card-list" v-else>
          <article class="provider-card" v-for="s in state.providers" :key="s.id">
            <header class="card-head">
              <div class="card-ident">
                <i
                  class="entity-mark"
                  :class="{ native: s.native }"
                  aria-hidden="true"
                >
                  <component :is="s.native ? ShieldCheck : Server" />
                </i>
                <div class="card-title">
                  <div class="title-line">
                    <h2>{{ s.name }}</h2>
                    <span class="tag">{{ protocols[s.protocol] }}</span>
                    <span v-if="s.native" class="tag accent"
                      ><ShieldCheck />账号登录透传</span
                    >
                  </div>
                  <p class="entity-note" v-if="s.native">
                    沿用客户端已有登录；无需 Cover API Key；只发往对应官方接口。
                  </p>
                  <p class="entity-note" v-else>
                    通过兼容 API 转发，由 Cover 管理并注入上游密钥。
                  </p>
                </div>
              </div>
              <div class="card-actions">
                <button
                  class="icon"
                  title="编辑"
                  aria-label="编辑供应商"
                  :disabled="active(s.id)"
                  @click="editProvider(s)"
                >
                  <Pencil />
                </button>
                <button
                  class="icon danger"
                  title="删除"
                  aria-label="删除供应商"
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
            </header>
            <div class="provider-url">
              <span class="eyebrow-label">API 基础地址</span>
              <code>{{ s.url }}</code>
            </div>
            <footer class="provider-foot">
              <div class="chip-line">
                <span class="tag"><KeyRound />{{ authLabel(s) }}</span>
                <span class="tag" v-if="!s.native">{{ s.models.length }} 个模型</span>
                <span class="tag" v-else>模型可留空</span>
                <span class="tag warn" v-if="active(s.id)"
                  >停止关联代理后可编辑</span
                >
              </div>
              <button class="soft" @click="editProxy(undefined, s)">
                <Plus />新建代理
              </button>
            </footer>
          </article>
        </div>
      </template>
      <template v-if="page === 2">
        <div class="rules-page">
          <Rules v-model="globalRules" @notice="notice" />
          <footer class="savebar">
            <div class="save-state" :class="{ dirty }" aria-live="polite">
              <span class="save-dot" :class="{ dirty }" aria-hidden="true"></span>
              <small>{{ dirty ? '有未保存的更改' : '已同步' }}</small>
            </div>
            <button :disabled="!dirty" @click="resetRules">撤销更改</button>
            <button
              class="primary"
              :disabled="!dirty"
              @click="change('rules', { rules: globalRules })"
            >
              保存词库
            </button>
          </footer>
        </div>
      </template>
    </fieldset>
  </main>
  <dialog
    ref="autostartDialog"
    class="autostart-dialog"
    @cancel.prevent
  >
    <div class="dialog-head">
      <i class="dialog-icon" aria-hidden="true"><Power /></i>
      <div class="grow">
        <h2>登录时自动启动 Cover？</h2>
        <small class="dialog-sub">首次启动确认 · 之后可在桌面设置中更改</small>
      </div>
    </div>
    <p class="autostart-copy">
      开启后，登录系统时会自动运行 Cover 并继续提供本地代理。
    </p>
    <label class="check-line">
      <input type="checkbox" v-model="autostartChoice" :disabled="busy" />
      <span>登录时启动 Cover（已为你默认勾选）</span>
    </label>
    <div class="dialog-actions">
      <button type="button" :disabled="busy" @click="confirmAutostart(false)">暂不开启</button>
      <button class="primary" :disabled="busy" @click="confirmAutostart(autostartChoice)">确认</button>
    </div>
  </dialog>
  <dialog ref="modal" @cancel.prevent="!busy && close()">
    <div class="dialog-head">
      <i class="dialog-icon" aria-hidden="true">
        <component :is="provider ? Server : Network" />
      </i>
      <div class="grow">
        <h2>
          {{ (editing ? '编辑' : '添加') + (provider ? '供应商' : '代理') }}
        </h2>
        <small class="dialog-sub">{{
          provider
            ? '配置接口协议与认证方式。'
            : '设置本地端口、模型与专属词库。'
        }}</small>
      </div>
      <button class="icon" :disabled="busy" aria-label="关闭" @click="close">
        <X />
      </button>
    </div>
    <fieldset :disabled="busy">
      <form
        v-if="provider"
        class="stack form"
        @submit.prevent="change('provider', payload())"
      >
        <div class="form-row">
          <label class="field grow">
            <span class="field-label">名称</span>
            <input
              required
              v-model.trim="provider.name"
              placeholder="例如：开发环境"
            />
          </label>
          <label class="field protocol-field">
            <span class="field-label">接口协议</span>
            <select v-model="provider.protocol" @change="preset">
              <option v-for="(title, k) in protocols" :key="k" :value="k">
                {{ title }}
              </option>
            </select>
          </label>
        </div>
        <label v-if="provider.protocol !== 'chat'" class="native-option">
          <input type="checkbox" v-model="provider.native" @change="preset" />
          <span class="native-option-copy">
            <strong>账号登录透传</strong>
            <small>
              仅对应官方客户端 · 沿用客户端已有登录；无需 Cover API Key；只发往对应官方接口。
            </small>
          </span>
        </label>
        <div class="form-section">
          <div class="form-section-head">
            <h3>接口与认证</h3>
            <small v-if="provider.native">已固定为官方接口地址，无需填写密钥。</small>
          </div>
          <label class="field">
            <span class="field-label">API 基础地址</span>
            <input
              type="url"
              required
              v-model.trim="provider.url"
              :readonly="provider.native"
              :placeholder="
                provider.protocol === 'messages'
                  ? 'https://api.anthropic.com'
                  : 'https://chatgpt.com/backend-api/codex'
              "
              @input="
                provider.models = [];
                key = '';
              "
            />
          </label>
          <small v-if="!provider.native" class="field-hint">
            输入完整 API Base，OpenAI 通常包含 /v1，Anthropic 通常不含 /v1。
          </small>
          <template v-if="!provider.native">
            <label class="field">
              <span class="field-label">API Key</span>
              <input
                type="password"
                autocomplete="new-password"
                v-model.trim="key"
                :placeholder="
                  provider.hasKey ? '留空沿用同地址密钥' : '输入服务密钥'
                "
              />
            </label>
            <label class="check-line">
              <input type="checkbox" v-model="sessionOnly" />
              <span>仅本次会话生效（不保存至系统凭据库）</span>
            </label>
            <small class="field-hint">
              默认保存到系统凭据库，重启后仍可使用；勾选后密钥只在本次运行期间保留。
            </small>
            <div class="models-row">
              <button type="button" @click="models" :disabled="!provider.url">
                <RefreshCw />获取模型
              </button>
              <small>
                {{ provider.models.length }} 个模型 · 也可在代理中手填
              </small>
            </div>
            <div v-if="provider.models.length" class="model-list">
              {{ provider.models.join('、') }}
            </div>
            <small class="field-hint">保存新供应商后会创建一个同源代理；自定义供应商需先填写至少一个模型。</small>
          </template>
          <div v-else class="native-note">
            <ShieldCheck />
            <p>
              由客户端携带已有登录访问本机代理，Cover 只转发请求，不代管登录。仅支持
              <b>Codex</b>（OpenAI Responses）与 <b>Claude Code</b>（Anthropic Messages）；只发往对应官方接口，只处理未压缩 JSON / SSE，不转换协议。
            </p>
          </div>
        </div>
        <div class="dialog-actions">
          <button type="button" :disabled="busy" @click="close">取消</button>
          <button class="primary">保存供应商</button>
        </div>
      </form>
      <form
        v-if="proxy && panel === 'proxy'"
        class="stack form"
        @submit.prevent="change('proxy', { proxy })"
      >
        <div class="form-row">
          <label class="field grow">
            <span class="field-label">代理名称</span>
            <input
              v-model.trim="proxy.name"
              required
              placeholder="例如：代码助手"
            />
          </label>
          <label class="field port-field">
            <span class="field-label">本地端口</span>
            <input
              v-model.number="proxy.port"
              type="number"
              min="1024"
              max="65535"
              required
            />
          </label>
        </div>
        <div class="form-row">
          <label class="field grow">
            <span class="field-label">供应商</span>
            <select
              v-model="proxy.provider"
              @change="proxy.model = linked?.models[0] || ''"
            >
              <option v-for="s in state.providers" :key="s.id" :value="s.id">
                {{ s.name }} · {{ protocols[s.protocol] }}
              </option>
            </select>
          </label>
          <label class="field grow">
            <span class="field-label">模型</span>
            <input
              v-model.trim="proxy.model"
              :required="!linked?.native"
              list="choices"
              :placeholder="
                linked?.native
                  ? '留空由客户端指定'
                  : '选择或手动输入模型 ID'
              "
            />
            <datalist id="choices">
              <option v-for="m in linked?.models" :key="m" :value="m" />
            </datalist>
          </label>
        </div>
        <div class="check-group">
          <label class="check-line">
            <input type="checkbox" v-model="proxy.auto" /><span>随 Cover 启动</span>
          </label>
          <label class="check-line">
            <input type="checkbox" v-model="proxy.strict" /><span>
              严格模式 · 阻断可识别的内联图片等媒体
            </span>
          </label>
        </div>
        <details class="rules-details">
          <summary>专属词库 · {{ proxy.rules.length }} 条</summary>
          <Rules
            v-model="proxy.rules"
            :global-rules="state.rules"
            @notice="notice"
          />
        </details>
        <div class="dialog-actions">
          <button type="button" :disabled="busy" @click="close">取消</button>
          <button class="primary">保存代理</button>
        </div>
      </form>
    </fieldset>
    <div
      v-if="toast"
      role="status"
      class="dialog-toast"
      :class="warning ? 'alert' : 'tip'"
    >
      <component :is="warning ? TriangleAlert : Check" /><span>{{ toast }}</span>
    </div>
  </dialog>
  <div
    v-if="toast && !panel"
    role="status"
    class="toast"
    :class="{ error: warning }"
    @click="toast = ''"
  >
    <component :is="warning ? TriangleAlert : Check" />{{ toast }}
  </div>
</template>