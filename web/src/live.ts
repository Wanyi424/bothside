import { useSyncExternalStore } from 'react'
import { UNAUTHORIZED_EVENT, type OpSummary, type WizardState } from './api'

// 全局实时状态：后台通过 /api/events 推送操作列表和向导状态，页面不用反复询问。
type LiveState = {
  ops: OpSummary[] | null
  wizard: WizardState | null
  connected: boolean
}

let state: LiveState = { ops: null, wizard: null, connected: false }
const listeners = new Set<() => void>()
let source: EventSource | null = null
let retryTimer: number | undefined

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
  es.onopen = () => set({ connected: true })
  es.addEventListener('ops', (e) => set({ ops: JSON.parse((e as MessageEvent).data) as OpSummary[] }))
  es.addEventListener('wizard', (e) => set({ wizard: JSON.parse((e as MessageEvent).data) as WizardState }))
  es.onerror = () => {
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

export function disconnectLive() {
  window.clearTimeout(retryTimer)
  source?.close()
  source = null
  set({ connected: false })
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
  if (state.ops && !state.ops.some((o) => o.id === op.id)) set({ ops: [op, ...state.ops] })
}

// onOpFinished 在某个操作结束时调用一次 cb（依据推送的操作列表，不额外建立连接）。
export function onOpFinished(id: string, cb: (op: OpSummary) => void): () => void {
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
  return () => {
    done = true
    listeners.delete(check)
  }
}
