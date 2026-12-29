<script setup lang="ts">
import UpdateMeter from './UpdateMeter.vue';
import OcrStatus from './OcrStatus.vue';
import { installing as updateBusy, downloadUpdate } from './updateProgress';
import { computed, reactive, ref, onMounted, onUnmounted, nextTick, watch } from 'vue';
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
import RuleSubscriptions from './RuleSubscriptions.vue';
import { api } from './api';
import {
  protocols as protocolLabels,
  address,
  newProvider,
  type Provider,
  type ProviderEndpoint,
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
  updateInfo = ref<UpdateInfo>();
let toastTimer: number,
  pollTimer: number,
  updateTimer = 0,
  subscriptionTimer = 0,
  generation = 0;
const state = ref<State>({
  providers: [],
  proxies: [],
  rules: [],
  subscriptions: [],
  agents: {},
  status: {},
  clients: {},
  dshProfile: 'web',
  dshProfiles: [],
  dshBoundProfile: '',
});
const effectiveRules = computed<Rule[]>(() => {
  const seen = new Set<string>();
  const out: Rule[] = [];
  for (const rule of [
    ...state.value.rules,
    ...state.value.subscriptions.filter((s) => s.enabled).flatMap((s) => s.rules || []),
  ]) {
    const key = JSON.stringify(rule);
    if (!seen.has(key)) {
      seen.add(key);
      out.push(rule);
    }
  }
  return out;
});
const globalRules = ref<Rule[]>([]),
  baseline = ref('[]'),
  dirty = computed(() => JSON.stringify(globalRules.value) !== baseline.value);
const provider = ref<Provider>(),
  proxy = ref<ProxyConfig>(),
  key = ref(''),
  activeProtocol = ref(0);
const sessionOnly = computed({
  get: () => !provider.value?.persist,
  set: (value: boolean) => {
    if (provider.value) provider.value.persist = !value
  },
})
const clients = reactive<Record<string, string>>({
  codex: 'Codex',
  claude: 'Claude Code',
  copilot: 'Copilot CLI',
  'vscode-copilot': 'VS Code Copilot Chat',
});
function dshProfileLabel(profile: string) {
  return profile === 'desktop' ? 'DSH Desktop' : profile === 'web' ? 'DSH Web' : `DSH · ${profile}`;
}
function syncAgentClients(profiles: string[], legacyDSH: boolean) {
  for (const id of Object.keys(clients)) {
    if (id.startsWith('dsh-') || id === 'dsh') delete clients[id];
  }
  for (const profile of profiles) clients['dsh-' + profile] = dshProfileLabel(profile);
  if (legacyDSH) clients.dsh = 'DeepSeek Harness（旧绑定）';
}
const source = (p: ProxyConfig) =>
  state.value.providers.find((s) => s.id === p.provider);
const providerEndpoints = (s?: Provider): ProviderEndpoint[] => {
  if (!s) return [];
  return s.protocols?.length
    ? s.protocols
    : [{ protocol: s.protocol, url: s.url, models: s.models || [], native: s.native }];
};
const providerNative = (s: Provider) => providerEndpoints(s).some((e) => e.native);
const providerModelCount = (s: Provider) => providerEndpoints(s).reduce((n, e) => n + e.models.length, 0);
const proxyEndpoint = (p: ProxyConfig) => {
  const endpoints = providerEndpoints(source(p));
  return endpoints.find((e) => e.protocol === p.protocol) || endpoints[0];
};
const status = (p: ProxyConfig) => state.value.status[p.id];
const active = (id: string) =>
  state.value.proxies.some((p) => p.provider === id && status(p)?.running);
const endpoint = (p: ProxyConfig) => address(p.port, proxyEndpoint(p)?.protocol);
const originalProxy = computed(() => state.value.proxies.find(p => p.id === proxy.value?.id));
const modelLocked = computed(() => !!originalProxy.value && !!status(originalProxy.value)?.running);
const routeLocked = computed(() => !!originalProxy.value && boundAgents(originalProxy.value).length > 0);
const linked = computed(() => proxy.value && source(proxy.value));
const linkedEndpoint = computed(() => proxy.value && proxyEndpoint(proxy.value));
const singleSlot = (agent: string) => agent === 'codex' || agent === 'claude';
const boundProxies = (agent: string) => {
  const ids = state.value.clients[agent] || [];
  return state.value.proxies.filter((p) => ids.includes(p.id));
};
const isBound = (p: ProxyConfig, agent: string) => (state.value.clients[agent] || []).includes(p.id);
const boundAgents = (p: ProxyConfig) => Object.keys(clients).filter((id) => isBound(p, id));
const clientChoices = ref<Record<string, string>>({});
const clientMessages = ref<Record<string, string>>({});
const agentView = ref('all');
const AGENT_VISIBILITY_KEY = 'cover-agent-visibility';
function readHiddenAgents(): string[] {
  try {
    const saved: unknown = JSON.parse(localStorage.getItem(AGENT_VISIBILITY_KEY) || '[]');
    return Array.isArray(saved) ? saved.filter((id): id is string => typeof id === 'string') : [];
  } catch {
    return [];
  }
}
const hiddenAgents = ref<string[]>(readHiddenAgents());
function agentOrder(id: string) {
  if (id === 'codex') return 1;
  if (id === 'claude') return 2;
  if (id.startsWith('dsh-')) return 3;
  if (id === 'dsh') return 4;
  if (id === 'copilot') return 5;
  if (id === 'vscode-copilot') return 6;
  return 9;
}
const visibleClients = computed(() =>
  Object.fromEntries(
    Object.entries(clients)
      .filter(([id]) => !hiddenAgents.value.includes(id))
      .sort(([a], [b]) => agentOrder(a) - agentOrder(b)),
  ) as Record<string, string>,
);
const agentVisibilityRef = ref<HTMLDetailsElement>();
function closeAgentVisibilityOnOutside(event: PointerEvent) {
  const menu = agentVisibilityRef.value;
  if (menu?.open && !menu.contains(event.target as Node)) menu.open = false;
}
function closeAgentVisibilityOnEscape(event: KeyboardEvent) {
  if (event.key === 'Escape' && agentVisibilityRef.value?.open) agentVisibilityRef.value.open = false;
}
function saveHiddenAgents() {
  try {
    localStorage.setItem(AGENT_VISIBILITY_KEY, JSON.stringify(hiddenAgents.value));
  } catch {
    // Local storage may be unavailable in a restricted webview; the toggle still works for this session.
  }
}
function toggleAgentVisibility(id: string) {
  hiddenAgents.value = hiddenAgents.value.includes(id)
    ? hiddenAgents.value.filter((x) => x !== id)
    : [...hiddenAgents.value, id];
  if (hiddenAgents.value.includes(id) && agentView.value === id) agentView.value = 'all';
  saveHiddenAgents();
}
function showAllAgents() {
  hiddenAgents.value = [];
  saveHiddenAgents();
}
function compatibleProxies(agent: string) {
  return state.value.proxies.filter((p) => compatibleFor(p).includes(agent));
}
function availableFor(agent: string) {
  return compatibleProxies(agent).filter((p) => !isBound(p, agent));
}
const agentDescriptions: Record<string, string> = {
  codex: '使用 OpenAI Responses API。单槽：同一时间只指向一个代理，接入另一个会切换。',
  claude: '使用 Anthropic Messages API。单槽：同一时间只指向一个代理，接入另一个会切换。',
  copilot: '可同时接入多个 Cover 代理，在客户端侧按模型切换；同一代理也可共享给其他客户端。',
  'vscode-copilot': '写入 VS Code 的 chatLanguageModels.json，可同时接入多个代理；在 Copilot Chat 模型选择器中选择 Cover 模型，必要时重新加载窗口。',
};
function surgicalAgent(agent: string) {
  return agent.startsWith('dsh-') || agent === 'copilot' || agent === 'vscode-copilot';
}
function agentDescription(agent: string) {
  if (agent.startsWith('dsh-')) return `DeepSeek Harness 的 ${agent.slice(4)} profile：可同时使用多个 Cover 节点；各 profile 独立绑定。解除接入只移除 Cover 自己写入的条目，其它插件配置保留。`;
  if (agent === 'dsh') return '旧版共享 profile 的 DeepSeek Harness 接入。解除后可按 Desktop / Web 分别接入。';
  return agentDescriptions[agent] || '';
}
function agentEvidence(agent: string) {
  return agent.startsWith('dsh-') || agent === 'dsh' ? state.value.agents.dsh || '' : state.value.agents[agent] || '';
}
function agentDetected(agent: string) {
  return !!agentEvidence(agent);
}
function agentDetectText(agent: string) {
  return agentDetected(agent) ? '已检测到客户端' : '未检测到客户端';
}
function canLaunch(agent: string) {
  return agent !== 'vscode-copilot' && !agent.startsWith('dsh-');
}
function compatibleFor(p: ProxyConfig) {
  const ep = proxyEndpoint(p);
  return Object.keys(clients).filter((id) =>
    id === 'codex'
      ? ep?.protocol === 'responses'
      : id === 'claude'
        ? ep?.protocol === 'messages'
        : !ep?.native,
  );
}
function selectedAgent(p: ProxyConfig) {
  const options = compatibleFor(p);
  const selected = clientChoices.value[p.id];
  if (options.includes(selected)) return selected;
  const bound = options.find((id) => isBound(p, id));
  return bound || options[0] || '';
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
  providerNative(s)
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
    data.clients ??= {};
    data.dshProfiles ??= [];
    data.dshProfile ||= 'web';
    data.dshBoundProfile ||= '';
    data.subscriptions ??= [];
    data.subscriptions.forEach((s) => {
      s.rules ??= [];
      s.pending ??= [];
    });
    data.providers.forEach((s) => {
      s.models ??= [];
      s.sharedUrl ??= false;
      if (!s.protocols?.length) {
        s.protocols = [
          { protocol: s.protocol, url: s.url, models: s.models, native: s.native },
        ];
      }
      s.protocols.forEach((e) => (e.models ??= []));
      if (s.sharedModels === undefined) {
        s.sharedModels = !!s.sharedUrl && s.protocols.length > 1 && s.protocols.every((e) => sameModels(e.models, s.protocols[0].models));
      }
    });
    data.proxies.forEach((p) => {
      p.rules ??= [];
      p.dropVerbosity ??= false;
      if (!p.protocol) {
        p.protocol = providerEndpoints(data.providers.find((s) => s.id === p.provider))[0]?.protocol || 'responses';
      }
    });
    if (reset || !dirty.value) {
      const json = JSON.stringify(data.rules);
      if (reset || json !== baseline.value) {
        baseline.value = json;
        resetRules();
      }
    }
    if (!data.proxies.length) agentView.value = 'all';
    state.value = data;
    syncAgentClients(data.dshProfiles, (data.clients.dsh || []).length > 0);
    if (agentView.value !== 'all' && !(agentView.value in clients)) agentView.value = 'all';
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
  window.addEventListener('pointerdown', closeProtocolMenuOnOutside);
  window.addEventListener('pointerdown', closeAgentVisibilityOnOutside);
  window.addEventListener('keydown', closeAgentVisibilityOnEscape);
  void poll();
  void syncSubscriptions();
  subscriptionTimer = window.setInterval(() => void syncSubscriptions(), 60 * 60 * 1000);
  if (desktop) {
    void promptAutostart();
    void refreshUpdate();
    updateTimer = window.setInterval(() => void refreshUpdate(), 6 * 60 * 60 * 1000);
  }
});
onUnmounted(() => {
  window.removeEventListener('pointerdown', closeProtocolMenuOnOutside);
  window.removeEventListener('pointerdown', closeAgentVisibilityOnOutside);
  window.removeEventListener('keydown', closeAgentVisibilityOnEscape);
  clearTimeout(pollTimer);
  clearTimeout(toastTimer);
  clearInterval(updateTimer);
  clearInterval(subscriptionTimer);
});
async function syncSubscriptions() {
  try {
    await api('syncSubscriptions');
  } catch {
    // Automatic subscription refresh is best-effort; the page shows sync errors.
  }
}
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
  try {
    await downloadUpdate();
    notice('更新已下载并校验，Cover 即将重启');
  } catch (e) {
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
function deleteProxy(p: ProxyConfig) {
  const agents = boundAgents(p).map((id) => clients[id]);
  const prompt = agents.length
    ? `「${p.name}」已接入 ${agents.join('、')}。删除前会先解除接入并恢复这些客户端的原始配置，然后删除代理。继续？`
    : `确定删除代理「${p.name}」？`;
  if (!confirm(prompt)) return;
  run(async () => {
    const body = { id: p.id };
    try {
      await api('deleteProxy', body);
    } catch (e) {
      if (!isConflict(e)) throw e;
      if (!confirm(`解除接入时发现客户端配置被外部修改过。继续前会把当前配置另存到 agent-backups/conflicts，再恢复原始备份并删除代理。确定继续？`)) return;
      await api('deleteProxy', { ...body, force: true });
    }
    await refresh();
    notice('代理已删除');
  });
}
const uid = () => crypto.randomUUID().slice(0, 18);
const currentEndpoint = computed<ProviderEndpoint | undefined>(
  () => provider.value?.protocols?.[activeProtocol.value],
);
const modelDraft = ref('');
const protocolMenuRef = ref<HTMLDetailsElement>();
const missingProtocols = computed<ProviderEndpoint['protocol'][]>(() => {
  const used = new Set((provider.value?.protocols ?? []).map((e) => e.protocol));
  return (Object.keys(protocolLabels) as ProviderEndpoint['protocol'][]).filter((p) => !used.has(p));
});
function closeProtocolMenuOnOutside(event: PointerEvent) {
  const menu = protocolMenuRef.value;
  if (menu?.open && !menu.contains(event.target as Node)) menu.open = false;
}
function editProvider(s?: Provider) {
  if (s) {
    const copy: Provider = JSON.parse(JSON.stringify(s));
    if (!copy.protocols?.length) {
      copy.protocols = [{ protocol: copy.protocol, url: copy.url, models: copy.models || [], native: copy.native }];
    }
    provider.value = copy;
  } else {
    provider.value = newProvider(uid());
  }
  activeProtocol.value = 0;
  key.value = '';
  modelDraft.value = '';
  open('provider');
}
function officialURL(protocol: ProviderEndpoint['protocol']) {
  return protocol === 'responses' ? 'https://chatgpt.com/backend-api/codex' : 'https://api.anthropic.com';
}
function protocolChanged(ep: ProviderEndpoint) {
  if (ep.protocol === 'chat') ep.native = false;
  if (ep.native) {
    ep.url = officialURL(ep.protocol);
    ep.models = [];
    key.value = '';
    provider.value!.persist = false;
  } else {
    ep.models = [];
  }
}
function nativeChanged(ep: ProviderEndpoint) {
  if (ep.native) {
    ep.url = officialURL(ep.protocol);
    ep.models = [];
    key.value = '';
    provider.value!.persist = false;
  }
}
function addProtocol(next: ProviderEndpoint['protocol']) {
  const s = provider.value!;
  if (s.protocols.some((e) => e.protocol === next)) return;
  const sharedURL = s.sharedUrl ? s.protocols[0]?.url || '' : '';
  const sharedModels = s.sharedModels ? [...(currentEndpoint.value?.models || [])] : [];
  s.protocols.push({ protocol: next, url: sharedURL, models: sharedModels, native: false });
  activeProtocol.value = s.protocols.length - 1;
  if (protocolMenuRef.value) protocolMenuRef.value.open = false;
}
function removeProtocol() {
  if (provider.value!.protocols.length <= 1) return;
  provider.value!.protocols.splice(activeProtocol.value, 1);
  activeProtocol.value = Math.min(activeProtocol.value, provider.value!.protocols.length - 1);
  if (provider.value!.protocols.length <= 1) {
    provider.value!.sharedUrl = false;
    provider.value!.sharedModels = false;
  }
}
function toggleSharedURL(event: Event) {
  const input = event.target as HTMLInputElement;
  const s = provider.value!;
  if (!input.checked) {
    s.sharedUrl = false;
    s.sharedModels = false;
    return;
  }
  const current = currentEndpoint.value;
  const source = current?.url || s.protocols.find((e) => e.url)?.url || '';
  const sourceModels = [...(current?.models || [])];
  const urlsDiffer = s.protocols.some((e) => e.url && e.url !== source);
  const modelsDiffer = s.protocols.some((e) => !sameModels(e.models, sourceModels));
  if ((urlsDiffer || modelsDiffer) && !confirm(`当前各协议的 API 地址或模型列表不同。勾选后将统一使用当前协议设置，并默认勾选「所有协议共用模型列表」，覆盖其它协议的地址和模型列表。继续？`)) {
    input.checked = false;
    return;
  }
  s.sharedUrl = true;
  s.sharedModels = true;
  for (const e of s.protocols) {
    e.url = source;
    e.models = [...sourceModels];
  }
}
function sameModels(a: string[], b: string[]) {
  return a.length === b.length && a.every((m, i) => m === b[i]);
}
function syncSharedModels() {
  const s = provider.value;
  const ep = currentEndpoint.value;
  if (!s || !ep || !s.sharedModels || !s.sharedUrl) return;
  for (const e of s.protocols) {
    if (e !== ep) e.models = [...ep.models];
  }
}
function toggleSharedModels(event: Event) {
  const input = event.target as HTMLInputElement;
  const s = provider.value!;
  if (!input.checked) {
    s.sharedModels = false;
    return;
  }
  if (!s.sharedUrl) {
    input.checked = false;
    return;
  }
  const source = currentEndpoint.value?.models || [];
  const differs = s.protocols.some((e) => !sameModels(e.models, source));
  if (differs && !confirm('当前各协议的模型列表不同。勾选后将统一使用当前协议的模型列表，覆盖其它协议的模型，继续？')) {
    input.checked = false;
    return;
  }
  s.sharedModels = true;
  for (const e of s.protocols) e.models = [...source];
}
function setSharedURL(event: Event) {
  if (!provider.value) return;
  const value = (event.target as HTMLInputElement).value.trim();
  for (const e of provider.value.protocols) {
    e.url = value;
    e.models = [];
  }
  key.value = '';
}
watch(
  () => provider.value?.protocols?.some((e) => e.native),
  (hasNative, previous) => {
    if (provider.value && previous === true && !hasNative) provider.value.persist = true;
  },
);
watch(activeProtocol, () => {
  modelDraft.value = '';
});
function payload() {
  return { provider: provider.value, key: key.value };
}
function models() {
  run(async () => {
    const ep = currentEndpoint.value;
    if (!ep) return;
    const data = await api<{ models: string[] }>('models', { ...payload(), protocol: ep.protocol });
    const known = new Set(ep.models);
    let added = 0;
    for (const m of data.models || []) {
      if (!known.has(m)) {
        known.add(m);
        ep.models.push(m);
        added++;
      }
    }
    syncSharedModels();
    notice(`获取到 ${data.models?.length || 0} 个模型，新增 ${added} 个`);
  });
}
function addModels() {
  const ep = currentEndpoint.value;
  if (!ep) return;
  const parts = modelDraft.value.split(/[\n,，]+/).map((m) => m.trim()).filter(Boolean);
  if (!parts.length) return;
  let added = 0;
  for (const m of parts) {
    if (m.length > 512 || /[\x00-\x1f\x7f]/.test(m)) {
      notice('模型 ID 过长或包含控制字符', true);
      return;
    }
    if (!ep.models.includes(m)) {
      ep.models.push(m);
      added++;
    }
  }
  modelDraft.value = '';
  syncSharedModels();
  notice(added ? `已添加 ${added} 个模型` : '这些模型已经在列表中', false);
}
function removeModel(name: string) {
  const ep = currentEndpoint.value;
  if (ep) {
    ep.models = ep.models.filter((m) => m !== name);
    syncSharedModels();
  }
}
function editProxy(p?: ProxyConfig, s = state.value.providers[0]) {
  if (!s) {
    page.value = 1;
    editProvider();
    return;
  }
  let port = 8787;
  while (state.value.proxies.some((p) => p.port === port)) port++;
  if (p) {
    const copy: ProxyConfig = JSON.parse(JSON.stringify(p));
    const ps = state.value.providers.find((item) => item.id === copy.provider) || s;
    const endpoints = providerEndpoints(ps);
    if (!endpoints.some((e) => e.protocol === copy.protocol)) {
      copy.protocol = endpoints[0]?.protocol || 'responses';
    }
    proxy.value = copy;
  } else {
    const first = providerEndpoints(s)[0];
    proxy.value = {
      id: uid(),
      name: '',
      provider: s.id,
      protocol: first?.protocol || 'responses',
      port,
      model: first?.models[0] || '',
      auto: true,
      strict: true,
      dropVerbosity: false,
      rules: [],
    };
  }
  open('proxy');
}
function proxyProviderChanged() {
  const q = proxy.value!;
  if (!providerEndpoints(source(q)).some((e) => e.protocol === q.protocol)) {
    q.protocol = providerEndpoints(source(q))[0]?.protocol || 'responses';
  }
  if (!modelLocked.value) q.model = proxyEndpoint(q)?.models[0] || '';
}
function proxyProtocolChanged() {
  const q = proxy.value!;
  if (!modelLocked.value) q.model = proxyEndpoint(q)?.models[0] || '';
}
function clientAction(p: ProxyConfig, action: string, agent?: string) {
  const client = agent || selectedAgent(p);
  if (!client) return;
  if (agent) clientChoices.value = { ...clientChoices.value, [p.id]: agent };
  if (action !== 'preview') {
    let prompt = `${({ apply: '接入配置', restore: '恢复原始配置', launch: '启动客户端' } as Record<string, string>)[action]}：${clients[client]}？`;
    if (action === 'apply') {
      const previous = boundProxies(client).find((q) => q.id !== p.id);
      if (singleSlot(client) && previous) {
        prompt = `将把 ${clients[client]} 从「${previous.name}」切换到「${p.name}」。${previous.name} 仍可给其他客户端使用。继续？`;
      } else if (!isBound(p, client)) {
        prompt = `将 ${clients[client]} 接入「${p.name}」？`;
      } else {
        prompt = `${clients[client]} 已接入「${p.name}」。`;
      }
    }
    if (!confirm(prompt)) return;
  }
  run(async () => {
    clearClientMessage(p);
    const body = { id: p.id, agent: client };
    let result: string;
    try {
      result = (await api<{ message: string }>(action, body)).message;
    } catch (e) {
      if (action === 'preview' || !isConflict(e) || !confirm(forcePrompt(action, client))) throw e;
      result = (await api<{ message: string }>(action, { ...body, force: true })).message;
    }
    clientMessages.value = { ...clientMessages.value, [p.id]: result };
    if (action !== 'preview') await refresh();
  });
}
function isConflict(e: unknown) {
  return String(e).includes('配置与备份不匹配');
}
function forcePrompt(action: string, client: string) {
  const what = ({ apply: '重新接入', restore: '恢复原始配置', unbind: '解除接入' } as Record<string, string>)[action] || action;
  return `${clients[client] || client} 的配置在接入后被外部修改过。\n\n继续${what}前会先把当前配置另存到 agent-backups/conflicts，再从原始备份重新生成。外部改动不会丢失。确定继续？`;
}
async function unbindClient(agent: string, p: ProxyConfig) {
  if (!confirm(`解除 ${clients[agent]} 与「${p.name}」的接入？`)) return;
  run(async () => {
    clearClientMessage(p);
    const body = { id: p.id, agent };
    let result: string;
    try {
      result = (await api<{ message: string }>('unbind', body)).message;
    } catch (e) {
      if (!isConflict(e) || !confirm(forcePrompt('unbind', agent))) throw e;
      result = (await api<{ message: string }>('unbind', { ...body, force: true })).message;
    }
    clientMessages.value = { ...clientMessages.value, [p.id]: result };
    await refresh();
  });
}
async function setDropVerbosity(p: ProxyConfig, event: Event) {
  const dropVerbosity = (event.target as HTMLInputElement).checked;
  run(async () => {
    await api('dropVerbosity', { id: p.id, dropVerbosity });
    await refresh();
    notice(dropVerbosity ? '已移除 Responses 的 text.verbosity，立即生效' : '已保留 Responses 的 text.verbosity', false);
  });
}
function restoreAgent(agent: string) {
  const first = boundProxies(agent)[0];
  if (first) clientAction(first, 'restore', agent);
}
watch(agentView, () => {
  clientMessages.value = {};
});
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
        >（当前 {{ updateInfo.current }}）<template v-if="updateInfo.source"> · {{ updateInfo.source }}</template></span
      >
      <UpdateMeter v-if="updateBusy" />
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
        <div v-if="state.proxies.length" class="agent-tabs-row">
          <div class="agent-tabs" role="tablist" aria-label="按客户端查看">
            <button type="button" role="tab" :aria-selected="agentView === 'all'" :class="{ active: agentView === 'all' }" @click="agentView = 'all'">全部代理 <small>{{ state.proxies.length }}</small></button>
            <button v-for="(label, id) in visibleClients" :key="id" type="button" role="tab" :aria-selected="agentView === id" :class="{ active: agentView === id }" @click="agentView = id">{{ label }} <small>{{ boundProxies(id).length }}</small></button>
          </div>
          <details ref="agentVisibilityRef" class="agent-visibility">
            <summary title="自定义显示的 Agent 分组"><Settings2 />显示</summary>
            <div class="agent-visibility-menu">
              <strong>显示 Agent 分组</strong>
              <label v-for="(label, id) in clients" :key="id">
                <input type="checkbox" :checked="!hiddenAgents.includes(id)" @change="toggleAgentVisibility(id)" />
                <span>{{ label }}</span>
              </label>
              <button v-if="hiddenAgents.length" type="button" class="agent-visibility-all" @click="showAllAgents">全部显示</button>
            </div>
          </details>
        </div>
        <template v-if="agentView === 'all'">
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
                        p.strict ? '阻断媒体' : p.redactImages ? '本地图片脱敏' : '允许媒体'
                      }}</span>
                      <span v-if="p.auto" class="tag">自动启动</span>
                      <span v-if="p.dropVerbosity" class="tag">移除 verbosity</span>
                      <span v-for="id in boundAgents(p)" :key="id" class="tag accent">{{ clients[id] }}</span>
                      <span class="tag"
                         >{{ effectiveRules.length }} 全局 + {{ p.rules.length }}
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
                      title="编辑代理"
                      aria-label="编辑代理"
                      @click="editProxy(p)"
                    >
                      <Pencil />
                    </button>
                    <button
                      class="icon danger"
                      :disabled="status(p)?.running"
                      :title="status(p)?.running ? '停止后删除' : boundAgents(p).length ? '删除前会解除客户端接入' : '删除代理'"
                      aria-label="删除代理"
                      @click="deleteProxy(p)"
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
                    v-if="!proxyEndpoint(p)?.native"
                    class="ghost"
                    title="复制本地令牌"
                    @click="copy(p, true)"
                  >
                    <KeyRound />复制令牌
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

        <template v-else>
          <section v-if="clients[agentView]" class="agent-view">
            <header class="agent-head">
              <div class="heading-copy">
                <div class="title-line">
                  <h2>{{ clients[agentView] }}</h2>
                  <span class="tag">{{ singleSlot(agentView) ? '单槽' : '多槽' }}</span>
                </div>
                <p class="entity-note">{{ agentDescription(agentView) }}</p>
              </div>
              <span class="badge" :class="{ ok: agentDetected(agentView) }" :title="agentDetected(agentView) ? '检测到：' + agentEvidence(agentView) : '未在 PATH 或常见配置目录找到客户端'">{{ agentDetectText(agentView) }}</span>
            </header>
            <div class="agent-section-head">
              <h3>当前接入</h3>
              <small>{{ boundProxies(agentView).length }} 个</small>
            </div>
            <div v-if="boundProxies(agentView).length" class="agent-bindings">
              <article v-for="p in boundProxies(agentView)" :key="p.id" class="agent-binding">
                <div class="agent-binding-head">
                  <div>
                    <div class="title-line">
                      <strong>{{ p.name }}</strong>
                      <span class="badge" :class="{ ok: status(p)?.running }">{{ status(p)?.running ? '运行中' : '已停止' }}</span>
                      <span class="tag">{{ protocolLabels[p.protocol] }}</span>
                    </div>
                    <small>{{ source(p)?.name }} · {{ p.model || '客户端指定' }}</small>
                    <code>{{ endpoint(p) }}</code>
                    <label v-if="agentView === 'codex'" class="check-line agent-compat" title="作用于该代理的所有 Responses 请求">
                      <input type="checkbox" :checked="p.dropVerbosity" @change="setDropVerbosity(p, $event)" />
                      <span>移除 Responses 的 <code>text.verbosity</code> · 上游不支持时勾选</span>
                    </label>
                  </div>
                  <div class="client-actions">
                    <button type="button" @click="clientAction(p, 'preview', agentView)"><Eye />预览配置</button>
                    <button v-if="canLaunch(agentView)" type="button" :disabled="!status(p)?.running" @click="clientAction(p, 'launch', agentView)"><Play />启动客户端</button>
                    <button type="button" @click="unbindClient(agentView, p)"><X />解除接入</button>
                  </div>
                </div>
                <div v-if="clientMessages[p.id]" class="client-result">
                  <pre>{{ clientMessages[p.id] }}</pre>
                  <button class="icon" type="button" aria-label="关闭接入结果" @click="clearClientMessage(p)"><X /></button>
                </div>
              </article>
            </div>
            <article v-else class="empty agent-empty">
              <h2>还没有接入 {{ clients[agentView] }}</h2>
              <p>从下面选择一个兼容的代理，启动它后点击接入。</p>
            </article>
            <div class="agent-section-head">
              <h3>可接入代理</h3>
              <small>{{ availableFor(agentView).length }} 个</small>
            </div>
            <div v-if="availableFor(agentView).length" class="agent-choices">
              <article v-for="p in availableFor(agentView)" :key="p.id" class="agent-choice">
                <div>
                  <div class="title-line">
                    <strong>{{ p.name }}</strong>
                    <span class="badge" :class="{ ok: status(p)?.running }">{{ status(p)?.running ? '运行中' : '已停止' }}</span>
                  </div>
                  <small>{{ source(p)?.name }} · {{ protocolLabels[p.protocol] }} · {{ p.model || '客户端指定' }}</small>
                  <code>{{ endpoint(p) }}</code>
                  <label v-if="agentView === 'codex'" class="check-line agent-compat" title="作用于该代理的所有 Responses 请求">
                    <input type="checkbox" :checked="p.dropVerbosity" @change="setDropVerbosity(p, $event)" />
                    <span>移除 Responses 的 <code>text.verbosity</code> · 上游不支持时勾选</span>
                  </label>
                </div>
                <div class="client-actions">
                  <button type="button" @click="clientAction(p, 'preview', agentView)"><Eye />预览配置</button>
                  <button type="button" class="primary" :disabled="!status(p)?.running" :title="!status(p)?.running ? '请先启动代理' : undefined" @click="clientAction(p, 'apply', agentView)"><Check />{{ singleSlot(agentView) && boundProxies(agentView).length ? '切换到此代理' : '接入' }}</button>
                </div>
                <div v-if="clientMessages[p.id]" class="client-result">
                  <pre>{{ clientMessages[p.id] }}</pre>
                  <button class="icon" type="button" aria-label="关闭接入结果" @click="clearClientMessage(p)"><X /></button>
                </div>
              </article>
            </div>
            <small v-else class="field-hint">没有剩余可接入的兼容代理。协议不匹配的代理不会出现在这里，可在「全部代理」里查看。</small>
            <footer class="agent-foot">
              <small>{{ surgicalAgent(agentView) ? '恢复只移除 Cover 写入的条目，其它配置保留。' : '恢复会把这个客户端的配置还原为最初备份。' }}</small>
              <button type="button" class="soft" :disabled="!boundProxies(agentView).length" @click="restoreAgent(agentView)"><RotateCcw />{{ surgicalAgent(agentView) ? '移除 Cover 的接入配置' : '恢复该客户端原始配置' }}</button>
            </footer>
          </section>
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
                  :class="{ native: providerNative(s) }"
                  aria-hidden="true"
                >
                  <component :is="providerNative(s) ? ShieldCheck : Server" />
                </i>
                <div class="card-title">
                  <div class="title-line">
                    <h2>{{ s.name }}</h2>
                    <span v-for="ep in providerEndpoints(s)" :key="ep.protocol" class="tag">{{
                      protocolLabels[ep.protocol]
                    }}</span>
                    <span v-if="providerNative(s)" class="tag accent"
                      ><ShieldCheck />账号登录透传</span
                    >
                  </div>
                  <p class="entity-note" v-if="providerNative(s)">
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
            <div v-if="s.sharedUrl && providerEndpoints(s).length > 1" class="provider-url">
              <span class="eyebrow-label">所有协议共用 · API 地址</span>
              <code>{{ providerEndpoints(s)[0]?.url }}</code>
            </div>
            <template v-else>
              <div
                class="provider-url"
                v-for="ep in providerEndpoints(s)"
                :key="ep.protocol"
              >
                <span class="eyebrow-label">{{ protocolLabels[ep.protocol] }} · API 地址</span>
                <code>{{ ep.url }}</code>
              </div>
            </template>
            <footer class="provider-foot">
              <div class="chip-line">
                <span class="tag"><KeyRound />{{ authLabel(s) }}</span>
                <span class="tag" v-if="!providerNative(s)">{{ providerModelCount(s) }} 个模型</span>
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
          <RuleSubscriptions
            :subscriptions="state.subscriptions"
            @notice="notice"
            @changed="refresh()"
          />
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
        <label class="field grow">
          <span class="field-label">名称</span>
          <input required v-model.trim="provider.name" placeholder="例如：开发环境" />
        </label>
        <div class="protocol-bar">
          <div class="protocol-tab-block">
            <span class="field-label">协议</span>
            <div class="protocol-tabs" role="tablist" aria-label="供应商协议">
              <button
                v-for="(ep, i) in provider.protocols"
                :key="ep.protocol"
                type="button"
                role="tab"
                :aria-selected="i === activeProtocol"
                :class="{ active: i === activeProtocol }"
                @click="activeProtocol = i"
              >
                <Check v-if="i === activeProtocol" />
                {{ protocolLabels[ep.protocol] }}
              </button>
            </div>
          </div>
          <details v-if="missingProtocols.length" ref="protocolMenuRef" class="protocol-add-details">
            <summary class="soft protocol-add"><Plus />添加协议</summary>
            <div class="protocol-add-menu" role="menu" aria-label="选择要添加的协议">
              <span class="protocol-add-menu-title">选择要添加的协议</span>
              <button v-for="p in missingProtocols" :key="p" type="button" role="menuitem" @click="addProtocol(p)">{{ protocolLabels[p] }}</button>
            </div>
          </details>
          <button v-else type="button" class="soft protocol-add" disabled>已添加全部协议</button>
        </div>
        <small class="field-hint">每个协议分别配置，并各自生成默认代理；每个代理仍只使用其中一种协议。</small>
        <template v-if="currentEndpoint">
          <label v-if="provider.protocols.length === 1 && currentEndpoint.protocol !== 'chat'" class="native-option">
            <input type="checkbox" v-model="currentEndpoint.native" @change="nativeChanged(currentEndpoint)" />
            <span class="native-option-copy"><strong>账号登录透传</strong><small>沿用客户端已有登录，无需 Cover API Key。</small></span>
          </label>
          <div class="form-section">
            <div class="form-section-head">
              <h3>{{ protocolLabels[currentEndpoint.protocol] }} · 接口与认证</h3>
              <button v-if="provider.protocols.length > 1" type="button" class="ghost protocol-remove" @click="removeProtocol"><Trash2 />移除此协议</button>
            </div>
            <label v-if="provider.protocols.length > 1" class="check-line protocol-shared">
              <input type="checkbox" :checked="provider.sharedUrl" @change="toggleSharedURL" />
              <span>所有协议使用同一 API 地址</span>
            </label>
            <label v-if="provider.sharedUrl && provider.protocols.length > 1" class="field">
              <span class="field-label">API 地址（共用）</span>
              <input
                type="url"
                required
                :value="provider.protocols[0]?.url || ''"
                :placeholder="currentEndpoint.protocol === 'messages' ? 'https://api.anthropic.com' : 'https://api.openai.com/v1'"
                @input="setSharedURL"
              />
            </label>
            <small v-if="provider.sharedUrl && provider.protocols.length > 1" class="field-hint">
              API 地址已同步到 {{ provider.protocols.length }} 个协议。
            </small>
            <template v-else>
<label class="field">
              <span class="field-label">API 地址</span>
              <input
                type="url"
                required
                v-model.trim="currentEndpoint.url"
                :readonly="currentEndpoint.native"
                :placeholder="currentEndpoint.protocol === 'messages' ? 'https://api.anthropic.com' : currentEndpoint.protocol === 'chat' ? 'https://api.openai.com/v1' : 'https://api.openai.com/v1'"
                @input="currentEndpoint.models = []; key = ''"
              />
            </label>
            <small v-if="!currentEndpoint.native" class="field-hint">
              输入完整的 API 地址，OpenAI 通常包含 /v1，Anthropic 通常不含 /v1。
            </small>
            </template>

<template v-if="!currentEndpoint.native">
              <label class="field">
                <span class="field-label">API Key（该供应商共用）</span>
                <input type="password" autocomplete="new-password" v-model.trim="key" :placeholder="provider.hasKey ? '留空沿用同地址密钥' : '输入服务密钥'" />
              </label>
              <label class="check-line">
                <input type="checkbox" v-model="sessionOnly" />
                <span>仅本次会话生效（不保存至系统凭据库）</span>
              </label>
              <small class="field-hint">默认保存到系统凭据库，重启后仍可使用；勾选后密钥只在本次运行期间保留。</small>
              <div class="models-row">
                <button type="button" @click="models" :disabled="!currentEndpoint.url"><RefreshCw />获取模型</button>
                <small>{{ currentEndpoint.models.length }} 个模型（可删减）{{ provider.sharedModels ? ' · 全协议共用' : '' }}</small>
              </div>
              <label v-if="provider.sharedUrl && provider.protocols.length > 1" class="check-line model-shared">
                <input type="checkbox" :checked="provider.sharedModels" @change="toggleSharedModels" />
                <span>所有协议共用模型列表</span>
              </label>
              <small v-if="provider.sharedUrl && provider.protocols.length > 1" class="field-hint">
                {{ provider.sharedModels ? '获取、添加或删除模型会同步到所有协议。' : '各协议模型列表独立；勾选后可统一管理。' }}
              </small>
              <div v-if="currentEndpoint.models.length" class="model-chips">
                <span v-for="m in currentEndpoint.models" :key="m" class="model-chip">
                  <span>{{ m }}</span>
                  <button type="button" :aria-label="`删除模型 ${m}`" :title="`删除模型 ${m}`" @click="removeModel(m)"><X /></button>
                </span>
              </div>
              <div class="model-add-row">
                <input v-model="modelDraft" placeholder="手动输入模型 ID，可一次输入多个（逗号或换行分隔）" @keydown.enter.prevent="addModels" />
                <button type="button" class="soft" :disabled="!modelDraft.trim()" @click="addModels"><Plus />添加模型</button>
              </div>
              <small class="field-hint">模型可手动添加或点「获取模型」；获取结果会合并去重，不清掉已有模型，不需要的模型点 × 删除。</small>
              <small class="field-hint">保存供应商后会为每个有模型（或账号透传）的协议各创建一个默认随 Cover 启动的代理；同协议已有代理时不重复，升级时会一次性补齐旧多协议供应商缺失的协议代理。</small>
            </template>
            <div v-else class="native-note">
              <ShieldCheck />
              <p>
                由客户端携带已有登录访问本机代理，Cover 只转发请求，不代管登录。仅支持
                <b>Codex</b>（OpenAI Responses）与 <b>Claude Code</b>（Anthropic Messages）；账号登录透传不能与其他协议组合。
              </p>
            </div>
          </div>
        </template>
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
              v-model.number="proxy.port" :disabled="routeLocked"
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
            <select v-model="proxy.provider" :disabled="routeLocked" @change="proxyProviderChanged">
              <option v-for="s in state.providers" :key="s.id" :value="s.id">
                {{ s.name }} · {{ providerEndpoints(s).map((ep) => protocolLabels[ep.protocol]).join(' / ') }}
              </option>
            </select>
          </label>
          <label class="field grow">
            <span class="field-label">协议</span>
            <select v-model="proxy.protocol" :disabled="routeLocked" @change="proxyProtocolChanged">
              <option v-for="ep in providerEndpoints(linked)" :key="ep.protocol" :value="ep.protocol">
                {{ protocolLabels[ep.protocol] }}
              </option>
            </select>
          </label>
          <label class="field grow">
            <span class="field-label">模型</span>
            <input
              v-model.trim="proxy.model"
              :disabled="modelLocked"
              :required="!linkedEndpoint?.native"
              list="choices"
              :placeholder="linkedEndpoint?.native ? '留空由客户端指定' : '选择或手动输入模型 ID'"
            />
            <datalist id="choices">
              <option v-for="m in linkedEndpoint?.models || []" :key="m" :value="m" />
            </datalist>
          </label>
        </div>
        <small v-if="routeLocked" class="field-hint">已接入客户端。改端口、协议或供应商前请先解除全部接入，保存后重新接入兼容的客户端。修改名称、模型或图片能力后，客户端可能需要重新接入以同步。</small>
        <small v-else-if="originalProxy" class="field-hint">保存后请同步手动配置的客户端。更换供应商会刷新本地令牌，切换协议需检查客户端兼容性。</small>
        <small v-if="modelLocked" class="field-hint">代理运行中，停止后才能修改模型。其他改动保存后对新请求生效。换端口会自动切换监听，旧请求超过 3 秒可能中断。</small>
        <div class="check-group">
          <label class="check-line">
            <input type="checkbox" v-model="proxy.auto" /><span>随 Cover 启动</span>
          </label>
          <label>图片与媒体策略
            <select :value="proxy.strict ? 'block' : proxy.redactImages ? 'redact' : 'allow'"
              @change="proxy.strict = ($event.target as HTMLSelectElement).value === 'block'; proxy.redactImages = ($event.target as HTMLSelectElement).value === 'redact'">
              <option value="block">阻断图片及其他可识别媒体</option>
              <option value="redact">本地图片脱敏（实验性）</option>
              <option value="allow">原图发送（不检查媒体）</option>
            </select>
          </label>
          <small v-if="!proxy.strict && proxy.redactImages" class="field-hint">Go 原生 OCR · 仅支持内联正向静态 PNG、无 EXIF 的 JPEG，最多 420 万像素，单边不超过 4096。识别失败、无文字或组件缺失时阻断。可能漏检，不保护人脸、二维码；未命中仍发送重编码图片。</small>
          <OcrStatus v-if="desktop && !proxy.strict && proxy.redactImages" compact />
          <small v-if="!proxy.strict" class="field-hint">DSH 重新接入后会声明支持图片输入。</small>
        </div>
        <details class="rules-details">
          <summary>专属词库 · {{ proxy.rules.length }} 条</summary>
          <Rules
            v-model="proxy.rules"
            :global-rules="effectiveRules"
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
