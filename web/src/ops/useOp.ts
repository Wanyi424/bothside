import { useEffect, useState } from 'react'
import { api, errorText, type OpSnapshot } from '../api'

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
      setOp((prev) => {
        if (!prev || prev.id !== next.id) return next
        const fresh = next.lines.filter((l) => l.seq > prev.lastSeq)
        let lines = fresh.length ? prev.lines.concat(fresh) : prev.lines
        if (lines.length > MAX_LINES) lines = lines.slice(lines.length - MAX_LINES)
        return { ...next, lines }
      })
    })
    es.addEventListener('end', () => {
      closed = true
      es.close()
    })
    es.onerror = () => {
      // 服务端拒绝（比如操作已经不存在）时不会自动重连，改为直接读一次。
      if (es.readyState === EventSource.CLOSED && !closed) {
        api
          .op(id)
          .then(setOp)
          .catch((err) => setError(errorText(err)))
      }
    }
    return () => {
      closed = true
      es.close()
    }
  }, [id])

  return { op, error }
}
