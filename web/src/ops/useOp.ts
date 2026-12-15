import { useEffect, useState } from 'react'
import { api, ApiError, errorText, type OpSnapshot } from '../api'

const MAX_LINES = 5000

// useOp 实时接收一个操作的过程（/api/ops/{id}/events）。断线时浏览器会自动重连，
// 并带上最后收到的行号，只补发之后的内容。
export function useOp(id: string | null | undefined): { op: OpSnapshot | null; error: string } {
  const [op, setOp] = useState<OpSnapshot | null>(null)
  const [error, setError] = useState('')

  useEffect(() => {
    setOp(null)
    setError('')
    if (!id) return
    let closed = false
    const es = new EventSource(`/api/ops/${encodeURIComponent(id)}/events`)
    es.addEventListener('update', (e) => {
      const next = JSON.parse((e as MessageEvent).data) as OpSnapshot
      next.steps ??= []
      setOp((prev) => {
        if (!prev || prev.id !== next.id) return next
        // 正常推送已经按序号递增，只有重连补发出现重叠时才需要过滤。
        const fresh =
          next.lines.length && next.lines[0].seq <= prev.lastSeq
            ? next.lines.filter((l) => l.seq > prev.lastSeq)
            : next.lines
        if (fresh.length === MAX_LINES && fresh === next.lines) return next
        let lines = fresh.length ? prev.lines.concat(fresh) : prev.lines
        if (lines.length > MAX_LINES) lines = lines.slice(lines.length - MAX_LINES)
        return { ...next, lines }
      })
    })
    es.addEventListener('end', () => {
      closed = true
      es.close()
    })
    let timer: number | undefined
    const needsPoll = () => !closed && es.readyState !== EventSource.OPEN
    const poll = async () => {
      if (!needsPoll()) return
      try {
        const snapshot = await api.op(id)
        if (!needsPoll()) return
        setOp({ ...snapshot, steps: snapshot.steps ?? [] })
        setError('')
        if (snapshot.status !== 'running') {
          closed = true
          es.close()
          return
        }
      } catch (err) {
        if (needsPoll()) setError(errorText(err))
        if (err instanceof ApiError && err.status === 404) return
      }
      if (needsPoll()) timer = window.setTimeout(poll, 3000)
    }
    es.onopen = () => {
      window.clearTimeout(timer)
      setError('')
    }
    es.onerror = () => {
      window.clearTimeout(timer)
      if (!closed) timer = window.setTimeout(poll, 1000)
    }
    return () => {
      closed = true
      window.clearTimeout(timer)
      es.close()
    }
  }, [id])

  return { op: op?.id === id ? op : null, error }
}
