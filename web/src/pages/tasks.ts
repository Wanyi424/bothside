import type { SessionView, OpSummary, OpStatus, OpSnapshot, OpLine } from '../api'
import { formatClock, formatDuration } from '../format'
import { batches, percentage, transferKey, type Batch, type FileEvent, type Receiver } from '../transfers'
import { displayName, shareKey } from '../status'
import { define, tr } from '../i18n'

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
const text = define({
  running: ['进行中', 'In progress'],
  failed: ['失败', 'Failed'],
  succeeded: ['已完成', 'Done'],
  paused: ['已暂停', 'Paused'],
  canceled: ['已取消', 'Canceled'],
  recorded: ['本页记录', 'Since opening this page'],
  current: ['当前任务', 'Current task'],
  pageTransfer: ['本页传输', 'Recent transfers'],
  today: ['今天', 'Today'],
  yesterday: ['昨天', 'Yesterday'],
  day: ['{month}月{day}日', '{month}/{day}'],
  underMs: ['< 1 毫秒', '< 1 ms'],
  ms: ['{n} 毫秒', '{n} ms'],
})
const labels: Record<State, keyof typeof text> = {
  running: 'running',
  failed: 'failed',
  succeeded: 'succeeded',
  paused: 'paused',
  canceled: 'canceled',
  recorded: 'recorded',
}
export const label = (state: State) => tr(text, labels[state])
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
  if (t.status === 'running') return tr(text, 'current')
  if (t.batch) return tr(text, 'pageTransfer')
  const before = new Date(t.startedAt)
  const today = new Date()
  if (before.toDateString() === today.toDateString()) return tr(text, 'today')
  today.setDate(today.getDate() - 1)
  if (before.toDateString() === today.toDateString()) return tr(text, 'yesterday')
  return tr(text, 'day', { month: before.getMonth() + 1, day: before.getDate() })
}
export function duration(begin: string, end?: string, now = Date.now()) {
  return Math.max(0, (end ? Date.parse(end) : now) - Date.parse(begin))
}
export function timeCost(ms: number) {
  return ms === 0 ? tr(text, 'underMs') : ms < 100 ? tr(text, 'ms', { n: Math.round(ms) }) : formatDuration(ms)
}

export function stepOf(op: OpSnapshot, line: OpLine) {
  for (let i = op.steps.length - 1; i >= 0; i--) if (line.seq >= op.steps[i].firstSeq) return i
  return -1
}
export const lineText = (l: OpLine) => (l.kind === 'cmd' ? '$ ' : l.kind === 'in' ? '› ' : '') + l.text
export const logText = (l: OpLine) => formatClock(l.time) + '  ' + lineText(l)
