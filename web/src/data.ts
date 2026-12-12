import { useSyncExternalStore } from 'react'
import { api, errorText, type Overview, type SessionView, type Settings } from './api'

// 几个页面共用的数据，每类只有一个定时读取，所有用到它的组件共享结果。
// 没有组件在用时停止读取；浏览器标签页不在前台时暂停，回到前台立即读取。
type Snapshot<T> = { data: T | null; error: string; loading: boolean }

function polled<T>(load: () => Promise<T>, intervalMs: number) {
  let snap: Snapshot<T> = { data: null, error: '', loading: true }
  const subs = new Set<() => void>()
  let timer: number | undefined
  let inflight: Promise<void> | null = null

  const emit = () => subs.forEach((l) => l())
  const tick = (): Promise<void> => {
    window.clearTimeout(timer)
    if (inflight) return inflight
    inflight = (async () => {
      if (document.visibilityState === 'visible') {
        try {
          snap = { data: await load(), error: '', loading: false }
        } catch (e) {
          snap = { ...snap, error: errorText(e), loading: false }
        }
        emit()
      }
      inflight = null
      if (subs.size > 0) timer = window.setTimeout(() => void tick(), intervalMs)
    })()
    return inflight
  }
  const subscribe = (l: () => void) => {
    subs.add(l)
    if (subs.size === 1) void tick()
    return () => {
      subs.delete(l)
      if (subs.size === 0) window.clearTimeout(timer)
    }
  }
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible' && subs.size > 0) void tick()
  })
  return {
    use: () => useSyncExternalStore(subscribe, () => snap),
    reload: tick,
  }
}

export const sessionsData = polled(() => api.sessions().then((r) => r.sessions), 3000)
export const overviewData = polled<Overview>(api.overview, 15000)
export const settingsData = polled<Settings>(api.settings, 60000)

export function useSessions() {
  return sessionsData.use() as Snapshot<SessionView[]>
}
export function useOverview() {
  return overviewData.use()
}
export function useSettings() {
  return settingsData.use()
}
