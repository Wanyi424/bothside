import { useSyncExternalStore } from 'react'
import { recordTransfers, type FileEvent } from './transfers'
import { api, errorText, type Overview, type Settings } from './api'

// 几个页面共用的数据，每类只有一个定时读取，所有用到它的组件共享结果。
// 没有组件在用时停止读取；浏览器标签页不在前台时暂停，回到前台立即读取。
type Snapshot<T> = { data: T | null; error: string; loading: boolean }

function polled<T>(load: (fresh: boolean) => Promise<T>, intervalMs: number, onReceive?: (data: T) => void) {
  let snap: Snapshot<T> = { data: null, error: '', loading: true }
  const subs = new Set<() => void>()
  let timer: number | undefined
  let interval = intervalMs
  let pendingFresh = false
  let version = 0

  const stop = () => {
    window.clearTimeout(timer)
    timer = undefined
    version++
  }
  const active = () => document.visibilityState === 'visible' && subs.size > 0
  const schedule = () => {
    if (active()) timer = window.setTimeout(tick, snap.error ? intervalMs : interval)
  }
  const update = (next: Snapshot<T>) => {
    stop()
    snap = next
    schedule()
    subs.forEach((l) => l())
  }
  // 主动刷新和推送都优先于尚未返回的旧查询。
  const push = (data: T) => {
    onReceive?.(data)
    update({ data, error: '', loading: false })
  }
  const tick = async (fresh = false) => {
    stop()
    // 直接打开连接页时，子组件可能先于数据订阅请求复查。留到首次可见读取时一起执行。
    if (!active()) {
      pendingFresh ||= fresh
      return
    }
    fresh ||= pendingFresh
    pendingFresh = false
    const request = version
    try {
      const data = await load(fresh)
      if (request === version) push(data)
    } catch (e) {
      if (request === version) update({ ...snap, error: errorText(e), loading: false })
    }
  }
  const subscribe = (l: () => void) => {
    subs.add(l)
    if (subs.size === 1) void tick()
    return () => {
      subs.delete(l)
      if (subs.size === 0) stop()
    }
  }
  document.addEventListener('visibilitychange', () => void tick())
  window.addEventListener('online', () => void tick(true))
  return {
    use: () => useSyncExternalStore(subscribe, () => snap),
    clear: () => {
      stop()
      interval = intervalMs
      pendingFresh = false
      snap = { data: null, error: '', loading: true }
    },
    // 推送可用时降低核对频率。断开时立即补查，并恢复原来的轮询间隔。
    setWatchInterval(ms = intervalMs) {
      if (interval === ms) return
      interval = ms
      if (ms === intervalMs) void tick()
      else if (timer !== undefined) {
        window.clearTimeout(timer)
        schedule()
      }
    },
    reload: tick,
    push,
  }
}

let files = new Map<string, FileEvent[]>()
export const sessionsData = polled(api.sessions, 3000, ({ sessions }) => {
  files = recordTransfers(files, sessions)
})
export const overviewData = polled<Overview>(api.overview, 30000)
export const settingsData = polled<Settings>(api.settings, 60000)

export function clearData() {
  sessionsData.clear()
  settingsData.clear()
  overviewData.clear()
  files = new Map()
}

export function refreshActive() {
  void sessionsData.reload()
  void overviewData.reload(true)
  void settingsData.reload()
}

export function useSessions() {
  const snap = sessionsData.use()
  return { ...snap, files, data: snap.data?.sessions ?? null, summary: snap.data?.summary }
}
export function useOverview() {
  return overviewData.use()
}
export function useSettings() {
  return settingsData.use()
}
