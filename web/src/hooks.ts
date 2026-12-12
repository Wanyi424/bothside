import { useEffect, useRef, useState } from 'react'
import { errorText } from './api'

// usePolling 定时读取数据。浏览器标签页不在前台时暂停，回到前台立即读取一次。
// 返回的 reload 用于操作之后马上刷新。
export function usePolling<T>(load: () => Promise<T>, intervalMs: number) {
  const [data, setData] = useState<T | null>(null)
  const [error, setError] = useState('')
  const loadRef = useRef(load)
  const tickRef = useRef<() => Promise<void>>(async () => {})

  useEffect(() => {
    loadRef.current = load
  })

  useEffect(() => {
    let cancelled = false
    let timer: number | undefined
    const tick = async () => {
      window.clearTimeout(timer)
      if (document.visibilityState === 'visible') {
        try {
          const result = await loadRef.current()
          if (!cancelled) {
            setData(result)
            setError('')
          }
        } catch (e) {
          if (!cancelled) setError(errorText(e))
        }
      }
      if (!cancelled) timer = window.setTimeout(tick, intervalMs)
    }
    tickRef.current = tick
    const onVisible = () => {
      if (document.visibilityState === 'visible') void tick()
    }
    document.addEventListener('visibilitychange', onVisible)
    void tick()
    return () => {
      cancelled = true
      window.clearTimeout(timer)
      document.removeEventListener('visibilitychange', onVisible)
    }
  }, [intervalMs])

  return { data, error, reload: () => tickRef.current() }
}

// useNow 每隔 intervalMs 返回当前时间，用于显示"已用 N 秒"。active 为 false 时不再刷新。
export function useNow(active: boolean, intervalMs = 1000): number {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    if (!active) return
    setNow(Date.now())
    const t = window.setInterval(() => setNow(Date.now()), intervalMs)
    return () => window.clearInterval(t)
  }, [active, intervalMs])
  return now
}

// useStored 是保存在浏览器里的设置（比如"详细过程"默认展开还是收起）。
export function useStored<T>(key: string, initial: T): [T, (v: T) => void] {
  const [value, setValue] = useState<T>(() => {
    try {
      const raw = window.localStorage.getItem('bothside.' + key)
      return raw === null ? initial : (JSON.parse(raw) as T)
    } catch {
      return initial
    }
  })
  const save = (v: T) => {
    setValue(v)
    try {
      window.localStorage.setItem('bothside.' + key, JSON.stringify(v))
    } catch {
      // 浏览器不允许保存时只在本次有效。
    }
  }
  return [value, save]
}
