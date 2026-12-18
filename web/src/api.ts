// 与 bothside 后台通信的接口。接口说明见 docs/design.md 第 16.7 节和 docs/ui-redesign.md 第 8 节。
import { tr } from './i18n'
import { common } from './i18n/common'

export type RemoteAccess = {
  // disabled：没设密码，未开启；waiting：等待 Tailscale 连接；listening：已开启；error：开启失败
  state: 'disabled' | 'waiting' | 'listening' | 'error'
  url?: string
  error?: string
}

export type SessionInfo = {
  version: string
  remote: boolean
  authenticated: boolean
  passwordSet: boolean
  setupDone: boolean
  remoteAccess?: RemoteAccess
  hostname?: string
}

export type Side = 'windows' | 'mac' | 'linux' | 'docker' | 'ssh'
export type Device = {
  id: string
  name: string
  os: Side
  method: 'local' | 'ssh' | 'tailscale' | 'docker'
  host: string
  alias: string
  user: string
  port: number
  online: boolean
  reverse?: 'ok' | 'failed' | 'unknown'
  reverseAlias?: string
  unchecked?: boolean
  tailOnline?: boolean
  error?: string
  fingerprint?: string
  home?: string
  checkedAt?: string
  external?: boolean
}
export type ConnectionInput = Omit<Device, 'id' | 'online' | 'reverse' | 'checkedAt'> & {
  id?: string
  authorize?: boolean
  password?: string
}
export type Mode = 'two-way-safe' | 'two-way-resolved' | 'one-way-safe' | 'one-way-replica'
export type Location = { deviceId: string; path: string }
export type HostCatalog = { ssh: Device[]; tailscale: Device[]; docker: Device[] }

export type Shell = 'cmd' | 'powershell'

export type Staging = {
  receivedFiles: number
  expectedFiles: number
  path?: string
  receivedSize: number
  expectedSize: number
}

export type SessionSide = Location & {
  external?: boolean
  os: Side
  label: string
  path: string
  host?: string
  user?: string
  port?: number
  connected: boolean
  scanned: boolean
  files: number
  directories: number
  totalSize: number
  staging?: Staging
}

export type SessionState =
  'issues' | 'synced' | 'syncing' | 'connecting' | 'disconnected' | 'halted' | 'paused' | 'missing' | 'unknown'

export type Conflict = { path: string; changes: { side: string; path: string; text: string }[] }
export type Problem = { side: string; stage: string; path: string; error: string }

export type SessionView = {
  id: string
  name: string
  managed: boolean
  createdAt: string
  mode: string
  modeText: string
  paused: boolean
  state: SessionState
  stateText: string
  stateHint?: string
  rawStatus: string
  lastError?: string
  alpha: SessionSide
  beta: SessionSide
  conflicts: Conflict[]
  excludedConflicts: number
  problems: Problem[]
  excludedProblems: number
  ignores: string[]
  ignoreVcs: boolean
  ignoreVcsText: string
  missing: boolean
  adoptable: boolean
  adoptBlock?: string
}

export type CreateShareRequest = {
  name: string
  alpha: Location
  beta: Location
  mode: Mode
  ignoreVcs: boolean
  ignores: string[]
}

export type ShareCheck = { errors: string[]; warnings: string[] }

export type Folder = { name: string; path: string; hidden: boolean }
export type Listing = { path: string; parent?: string; folders: Folder[] }

export type HealthState = 'skipped' | 'ok' | 'warning' | 'error' | 'unconfigured'

export type HealthItem = {
  state: HealthState
  text: string
  detail?: string
  action?: 'start-daemon' | 'restart-daemon' | 'wizard'
}

export type SyncSummary = {
  state: SessionState | 'empty'
  text: string
  total: number
  conflicts: number
  problems: number
  halted: number
  disconnected: number
  missing: number
  paused: number
}

export type Overview = {
  checking?: boolean
  windowsToMac: HealthItem
  macToWindows: HealthItem
  syncService: HealthItem
  devices: HealthItem
  shares?: SyncSummary
  setupDone: boolean
  checkedAt: string
}

export type FirewallState = 'restricted' | 'broad' | 'disabled' | 'missing'

export type WindowsSSH = {
  sshd: { installed: boolean; automatic: boolean; running: boolean }
  keyAuthorized: boolean
  sshRule: FirewallState
  sshRuleRemote?: string[]
  panelRuleOk: boolean
  panelRuleProblem?: string
  defaultShell: string
  macIp: string
  port: number
}

export type Settings = {
  devices: Device[]
  tailscale: boolean
  remoteEnabled: boolean
  keepRunning: boolean
  waitForSync: boolean

  mac: {
    tailscale_name?: string
    tailscale_ip?: string
    user?: string
    ssh_alias?: string
    host_key_fingerprint?: string
  }
  windows: { tailscale_ip?: string; user?: string; mac_side_alias?: string; mac_side_key?: string }
  port: number
  runningPort: number
  autostart: boolean
  defaultShell: string
  configFile: string
  logDir: string
  windowsSsh?: WindowsSSH
  exePath?: string
}

// ---- 操作（耗时操作的实时过程）----

export type OpStatus = 'running' | 'succeeded' | 'failed' | 'canceled'
export type LineKind = 'cmd' | 'in' | 'out' | 'err' | 'info' | 'warn' | 'error'

export type OpStep = {
  title: string
  firstSeq: number
  status: 'running' | 'skipped' | 'done' | 'failed' | 'canceled'
  startedAt: string
  finishedAt?: string
}

export type OpLine = { seq: number; time: string; kind: LineKind; text: string }

export type OpSummary = {
  deviceId?: string
  id: string
  kind: string
  title: string
  shareName?: string
  status: OpStatus
  startedAt: string
  finishedAt?: string
  error?: string
  current?: string
}

export type OpSnapshot = OpSummary & {
  steps: OpStep[]
  lines: OpLine[]
  lastSeq: number
  dropped?: number
  result?: unknown
}

export type Started = { opId: string }

// ---- 设置向导 ----

export type WizardStatus = 'done' | 'todo' | 'error' | 'blocked' | 'checking' | 'waiting' | 'unchecked'

export type WizardStep = {
  id: string
  status: WizardStatus
  text?: string
  detail?: string
  // 每一步的附加数据，形状因步骤而异，由各步骤的表单自己读取。
  data?: Record<string, unknown>
  checkedAt?: string
}

export type WizardState = {
  steps: WizardStep[]
  opId?: string
  busy: boolean
  running?: string
}

// 远程登录失效时，通知页面回到登录页。
export const EXIT_EVENT = 'bothside:exit'
export const UNAUTHORIZED_EVENT = 'bothside:unauthorized'

export class ApiError extends Error {
  status: number
  data: Record<string, unknown>

  constructor(status: number, message: string, data: Record<string, unknown>) {
    super(message)
    this.status = status
    this.data = data
  }
}

async function request<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const init: RequestInit = { method, credentials: 'same-origin', signal }
  // 后台只接受 JSON 格式的修改请求（防止其他网站冒充控制面板），所以没有内容时也发一个空对象。
  if (method !== 'GET') {
    init.headers = { 'Content-Type': 'application/json' }
    init.body = JSON.stringify(body ?? {})
  }
  let res: Response
  try {
    res = await fetch(path, init)
  } catch {
    throw new ApiError(0, tr(common, 'cannotConnect'), {})
  }
  const data = await res.json().catch(() => ({}))
  // 登录接口返回 401 只表示密码错误，不算登录失效。
  if (res.status === 401 && path !== '/api/login') {
    window.dispatchEvent(new Event(UNAUTHORIZED_EVENT))
  }
  if (!res.ok) {
    throw new ApiError(res.status, data.error ?? tr(common, 'requestFailed', { status: res.status }), data)
  }
  return data as T
}

const enc = encodeURIComponent

export const api = {
  session: () => request<SessionInfo>('GET', '/api/session'),
  login: (password: string) => request<void>('POST', '/api/login', { password }),
  logout: () => request<void>('POST', '/api/logout'),
  setPassword: (password: string) => request<void>('PUT', '/api/settings/password', { password }),

  sessions: () => request<{ sessions: SessionView[]; summary: SyncSummary }>('GET', '/api/sessions'),
  preflight: (req: CreateShareRequest, signal?: AbortSignal) =>
    request<ShareCheck>('POST', '/api/sessions/preflight', req, signal),
  createShare: (req: CreateShareRequest, confirmed: boolean) =>
    request<Started>('POST', '/api/sessions', { ...req, confirmed }),
  pause: (id: string) => request<void>('POST', `/api/sessions/${enc(id)}/pause`),
  resume: (id: string) => request<void>('POST', `/api/sessions/${enc(id)}/resume`),
  flush: (id: string) => request<void>('POST', `/api/sessions/${enc(id)}/flush`),
  adopt: (id: string) => request<Started>('POST', `/api/sessions/${enc(id)}/adopt`),
  deleteSession: (id: string) => request<Started>('DELETE', `/api/sessions/${enc(id)}`),
  updateIgnores: (id: string, ignoreVcs: boolean, ignores: string[]) =>
    request<Started>('PUT', `/api/sessions/${enc(id)}/ignores`, { ignoreVcs, ignores }),
  recreate: (name: string) => request<Started>('POST', `/api/shares/${enc(name)}/recreate`),
  removeMissing: (name: string) => request<void>('DELETE', `/api/shares/${enc(name)}`),

  listFolders: (device: string, path: string, signal?: AbortSignal) =>
    request<Listing>('GET', `/api/fs/${enc(device)}?path=${enc(path)}`, undefined, signal),
  makeFolder: (device: string, parent: string, name: string) =>
    request<{ path: string }>('POST', `/api/fs/${enc(device)}/mkdir`, { parent, name }),
  openWindowsFolder: (path: string) => request<void>('POST', '/api/fs/windows/open', { path }),

  overview: (fresh = false) => request<Overview>('GET', fresh ? '/api/overview?fresh=1' : '/api/overview'),
  testConnection: (id: string) => request<Started>('POST', '/api/overview/check', { id }),
  hostCatalog: (method: keyof HostCatalog, signal?: AbortSignal) =>
    request<Partial<HostCatalog>>('GET', '/api/hosts/catalog?method=' + enc(method), undefined, signal),
  fingerprint: (host: string, port: number, signal?: AbortSignal) =>
    request<{ fingerprint: string }>('POST', '/api/hosts/fingerprint', { host, port }, signal),
  saveDevice: (data: ConnectionInput) => request<Started>('POST', '/api/hosts', data),
  removeDevice: (id: string) => request<void>('DELETE', '/api/hosts/' + enc(id)),
  reverse: (id: string, enabled: boolean) => request<Started>('PUT', '/api/hosts/' + enc(id) + '/reverse', { enabled }),
  connectTailnet: () => request<Started>('POST', '/api/hosts/tailscale'),
  exit: () => request<void>('POST', '/api/exit'),
  panelAccess: (enabled: boolean) => request<void>('PUT', '/api/settings/remote', { enabled }),
  preferences: (data: Partial<Pick<Settings, 'keepRunning' | 'waitForSync'>>) =>
    request<void>('PUT', '/api/settings/background', data),
  stopDaemon: () => request<Started>('POST', '/api/daemon/stop'),
  waitForSync: (id: string) => request<Started>('POST', '/api/sessions/' + enc(id) + '/wait'),
  startDaemon: () => request<Started>('POST', '/api/daemon/start'),
  restartDaemon: () => request<Started>('POST', '/api/daemon/restart'),

  settings: () => request<Settings>('GET', '/api/settings'),
  setPort: (port: number) => request<void>('PUT', '/api/settings/port', { port }),
  setAutostart: (enabled: boolean) => request<void>('PUT', '/api/settings/autostart', { enabled }),
  setDefaultShell: (shell: Shell) => request<Started>('PUT', '/api/settings/default-shell', { shell }),
  openLogs: () => request<void>('POST', '/api/settings/open-logs'),

  ops: (query = '') => request<{ ops: OpSummary[] }>('GET', query ? '/api/ops?q=' + enc(query) : '/api/ops'),
  op: (id: string) => request<OpSnapshot>('GET', `/api/ops/${enc(id)}`),

  wizard: () => request<WizardState>('GET', '/api/wizard'),
  wizardCheck: (from: string) => request<Started>('POST', '/api/wizard/check', { from }),
  wizardRun: (step: string, input: unknown) => request<Started>('POST', `/api/wizard/${step}/run`, input),
}

export function errorText(e: unknown): string {
  return e instanceof Error ? e.message : String(e)
}
