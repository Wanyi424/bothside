import { useSyncExternalStore } from 'react'
import { api, UNAUTHORIZED_EVENT, type OpSummary, type WizardState } from './api'
import { clearData, overviewData, refreshActive, sessionsData, settingsData } from './data'

// 全局推送还会直接更新连接页和共享目录使用的数据。
type LiveState = {
  ops: OpSummary[] | null
  wizard: WizardState | null
  connected: boolean
}

let state: LiveState = { ops: null, wizard: null, connected: false }
const listeners = new Set<() => void>()
let source: EventSource | null = null
let retryTimer: number | undefined
let fallbackTimer: number | undefined

// 推送中断时继续读取操作和向导。操作仍在进行时也核对完成状态，
// 避免日志流已经结束，页面却还在等全局推送。
function reconcile() {
  if (document.visibilityState !== 'visible') return
  const prev = state
  if (!prev.connected || prev.ops?.some((op) => op.status === 'running')) {
    void api
      .ops()
      .then(({ ops }) => {
        if (state.ops === prev.ops && fallbackTimer !== undefined) set({ ops })
      })
      .catch(() => {})
  }
  if (!prev.connected || prev.wizard?.busy) {
    void api
      .wizard()
      .then((wizard) => {
        if (state.wizard === prev.wizard && fallbackTimer !== undefined) set({ wizard })
      })
      .catch(() => {})
  }
}

function set(patch: Partial<LiveState>) {
  state = { ...state, ...patch }
  listeners.forEach((l) => l())
}

// connectLive 建立推送连接。浏览器会自动重连；如果服务端拒绝（比如远程登录已失效），
// 先通知页面重新确认登录状态，过一会儿再试。
export function connectLive() {
  if (source) return
  const es = new EventSource('/api/events')
  source = es
  let reconnecting = state.ops !== null
  es.onopen = () => {
    set({ connected: true })
    if (reconnecting) refreshActive()
    reconnecting = true
  }
  fallbackTimer ??= window.setInterval(reconcile, 3000)
  document.addEventListener('visibilitychange', reconcile)
  es.addEventListener('settingsChanged', () => {
    void settingsData.reload()
    void sessionsData.reload()
  })
  es.addEventListener('settings', (e) => settingsData.push(JSON.parse((e as MessageEvent).data)))
  es.addEventListener('overview', (e) => overviewData.push(JSON.parse(e.data)))
  // SSE 连通后，仍要等 Mutagen 监视进程送来首份快照，才能放慢定时查询。
  es.addEventListener('sessionWatch', (e) => sessionsData.setWatchInterval(JSON.parse(e.data) ? 30000 : undefined))
  es.addEventListener('sessionState', (e) => sessionsData.push(JSON.parse(e.data)))
  es.addEventListener('ops', (e) => set({ ops: JSON.parse((e as MessageEvent).data) as OpSummary[] }))
  es.addEventListener('wizard', (e) => set({ wizard: JSON.parse((e as MessageEvent).data) as WizardState }))
  es.onerror = () => {
    sessionsData.setWatchInterval()
    set({ connected: false })
    if (es.readyState === EventSource.CLOSED) {
      es.close()
      source = null
      window.dispatchEvent(new Event(UNAUTHORIZED_EVENT))
      window.clearTimeout(retryTimer)
      retryTimer = window.setTimeout(connectLive, 3000)
    }
  }
}

// reconnectLive 按页面当前的语言重新订阅：订阅建立时后台读取语言 Cookie。
export function reconnectLive() {
  if (!source) return
  source.close()
  source = null
  connectLive()
}

export function disconnectLive() {
  window.clearTimeout(retryTimer)
  window.clearInterval(fallbackTimer)
  fallbackTimer = undefined
  document.removeEventListener('visibilitychange', reconcile)
  source?.close()
  source = null
  clearData()
  set({ connected: false, ops: null, wizard: null })
}

function subscribe(l: () => void) {
  listeners.add(l)
  return () => listeners.delete(l)
}

export function useLive(): LiveState {
  return useSyncExternalStore(subscribe, () => state)
}

// 让刚开始的操作立即出现在列表里，不用等推送。
export function noteOpStarted(op: OpSummary) {
  if (!state.ops?.some((o) => o.id === op.id)) set({ ops: [op, ...(state.ops ?? [])] })
}

// onOpFinished 在某个操作结束时调用一次 cb（依据推送的操作列表，不额外建立连接）。
export function onOpFinished(id: string, cb: (op: OpSummary) => void): (() => void) | undefined {
  let done = false
  const check = () => {
    if (done) return
    const op = state.ops?.find((o) => o.id === id)
    if (op && op.status !== 'running') {
      done = true
      listeners.delete(check)
      cb(op)
    }
  }
  listeners.add(check)
  check()
  if (done) return
  return () => {
    done = true
    listeners.delete(check)
  }
}
