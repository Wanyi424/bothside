import type { SessionView, OpSummary, OpStatus, OpSnapshot, OpLine } from '../api'
import { formatClock, formatDuration } from '../format'
import { batches, percentage, transferKey, type Batch, type FileEvent, type Receiver } from '../transfers'
import { displayName, shareKey } from '../status'

export type State = OpStatus | 'paused' | 'recorded'
export type TransferGroup = { receiver: Receiver; stage?: Batch; rows: FileEvent[] }
export type Task = {
  id: string
  title: string
  status: State
  kind: string
  startedAt: string
  share?: SessionView
  batch?: TransferGroup
  op?: OpSummary
}
export const label: Record<State, string> = {
  running: '进行中',
  failed: '失败',
  succeeded: '已完成',
  paused: '已暂停',
  canceled: '已取消',
  recorded: '本页记录',
}
export const pct = (b: Batch) => percentage(b.receivedFiles, b.expectedFiles)

// 活动摘要与文件传输分开接收。快照消失后只显示已观察到的记录，不推断任务成功或失败。
export function getTasks(shares: SessionView[], ops: OpSummary[], files: Map<string, FileEvent[]>): Task[] {
  const byName = new Map<string, SessionView | undefined>()
  for (const v of shares) if (v.name) byName.set(v.name, byName.has(v.name) ? undefined : v)
  const rows: Task[] = ops.map((op) => {
    const name = op.shareName
    return {
      id: op.id,
      status: op.status,
      kind: op.kind,
      title: op.title,
      startedAt: op.startedAt,
      op,
      share: name ? (byName.get(name) ?? shares.find((v) => v.id === name)) : undefined,
    }
  })
  const live: Task[] = [],
    recent: Task[] = []
  for (const share of shares) {
    const active = batches(share)
    const history = files.get(transferKey(share))
    for (const receiver of ['alpha', 'beta'] as const) {
      const stage = active.find((b) => b.receiver === receiver)
      const records = history?.filter((f) => f.receiver === receiver) ?? []
      if (!stage && !records.length) continue
      const task: Task = {
        id: 'transfer-' + shareKey(share) + '-' + receiver,
        kind: 'transfer',
        title: displayName(share),
        share,
        startedAt: records[0] ? new Date(records[0].seen).toISOString() : '',
        status: share.paused ? 'paused' : stage ? 'running' : 'recorded',
        batch: { stage, receiver, rows: records },
      }
      if (stage) live.push(task)
      else recent.push(task)
    }
  }
  return [
    ...live,
    ...rows.filter((r) => r.status === 'running'),
    ...recent.sort((a, b) => b.startedAt.localeCompare(a.startedAt)),
    ...rows.filter((r) => r.status !== 'running'),
  ]
}

export const timeGroup = (t: Task) => {
  if (t.status === 'running') return '当前任务'
  if (t.batch) return '本页传输'
  const before = new Date(t.startedAt)
  const today = new Date()
  if (before.toDateString() === today.toDateString()) return '今天'
  today.setDate(today.getDate() - 1)
  if (before.toDateString() === today.toDateString()) return '昨天'
  return before.getMonth() + 1 + '月' + before.getDate() + '日'
}
export function duration(begin: string, end?: string, now = Date.now()) {
  return Math.max(0, (end ? Date.parse(end) : now) - Date.parse(begin))
}
export function timeCost(ms: number) {
  return ms === 0 ? '< 1 毫秒' : ms < 100 ? Math.round(ms) + ' 毫秒' : formatDuration(ms)
}

export function stepOf(op: OpSnapshot, line: OpLine) {
  for (let i = op.steps.length - 1; i >= 0; i--) if (line.seq >= op.steps[i].firstSeq) return i
  return -1
}
export const lineText = (l: OpLine) => (l.kind === 'cmd' ? '$ ' : l.kind === 'in' ? '› ' : '') + l.text
export const logText = (l: OpLine) => formatClock(l.time) + '  ' + lineText(l)
