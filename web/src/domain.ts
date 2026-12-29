export const protocols = {
  responses: 'OpenAI Responses',
  chat: 'Chat Completions',
  messages: 'Anthropic Messages',
}
export type Protocol = keyof typeof protocols
export type Rule = { value: string; regex: boolean; ignoreCase: boolean }
export type ProviderEndpoint = {
  protocol: Protocol
  url: string
  models: string[]
  native: boolean
}

export type Provider = {
  id: string
  name: string
  url: string
  protocol: Protocol
  native: boolean
  models: string[]
  protocols: ProviderEndpoint[]
  sharedUrl?: boolean
  sharedModels?: boolean
  hasKey: boolean
  persist: boolean
}

export function newProvider(id: string): Provider {
  return {
    id,
    name: '',
    protocol: 'responses',
    url: '',
    native: false,
    models: [],
    hasKey: false,
    // Saving to the OS credential store is opt-out, not opt-in.
    persist: true,
    protocols: [{ protocol: 'responses', url: '', models: [], native: false }],
    sharedUrl: false,
    sharedModels: false,
  }
}

export type ProxyConfig = {
  id: string
  name: string
  provider: string
  protocol: Protocol
  dropVerbosity?: boolean
  model: string
  port: number
  rules: Rule[]
  auto: boolean
  strict: boolean
  redactImages?: boolean
}
export type RuleSubscription = {
  id: string
  name: string
  url: string
  enabled: boolean
  intervalHours: number
  autoApply: boolean
  etag?: string
  lastChecked?: number
  lastSuccess?: number
  lastError?: string
  revision?: string
  rules: Rule[]
  previousRules?: Rule[]
  previousRevision?: string
  hasPending?: boolean
  pending?: Rule[]
  pendingRevision?: string
}

export type Status = {
  running: boolean
  requests: number
  hits: number
  errors: number
  error: string
}
export type State = {
  providers: Provider[]
  proxies: ProxyConfig[]
  rules: Rule[]
  subscriptions: RuleSubscription[]
  status: Record<string, Status>
  agents: Record<string, string>
  clients: Record<string, string[]>
  dshProfile: string
  dshProfiles: string[]
  dshBoundProfile: string
}

export function address(port: number, protocol?: Protocol) {
  return `http://127.0.0.1:${port}${protocol === 'messages' ? '' : '/v1'}`
}

export function parseRules(content: string, json: boolean): Rule[] {
  const text = content.replace(/^\uFEFF/, '')
  const entries: unknown = json
    ? JSON.parse(text)
    : text
        .split(/\r?\n/)
        .map((s) => s.trim())
        .filter(Boolean)
  if (!Array.isArray(entries))
    throw new Error('请选择 JSON 数组或每行一个词的 TXT 文件')
  return entries.map((v, i) => {
    if (typeof v === 'string') v = { value: v }
    if (
      !v ||
      typeof v.value !== 'string' ||
      !v.value.trim() ||
      (v.regex !== undefined && typeof v.regex !== 'boolean') ||
      (v.ignoreCase !== undefined && typeof v.ignoreCase !== 'boolean')
    ) {
      throw new Error(`第 ${i + 1} 条规则格式错误，未导入`)
    }
    return { value: v.value, regex: !!v.regex, ignoreCase: !!v.ignoreCase }
  })
}

export function mergeRules(...lists: Rule[][]) {
  const unique = new Map<string, Rule>()
  for (const list of lists)
    for (const rule of list) {
      unique.set(
        JSON.stringify([rule.value, rule.regex, rule.ignoreCase]),
        rule,
      )
    }
  return [...unique.values()]
}
