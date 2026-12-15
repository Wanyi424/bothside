import type { SessionView, Staging, Side } from './api'

export type Receiver = 'alpha' | 'beta'
export type Batch = Staging & { receiver: Receiver }
export type FileEvent = Batch & { path: string; seen: number }
const receivers: Receiver[] = ['alpha', 'beta']
const recentFileLimit = 100

// 同一组路径的会话重建后继续展示本页记录，换了路径的同名共享则独立计数。
export const transferKey = (v: SessionView) => JSON.stringify([v.name, v.alpha.path, v.beta.path])
export const sameFile = (a: FileEvent, b: FileEvent) => a.receiver === b.receiver && a.path === b.path

export function batches(v: SessionView): Batch[] {
  const active: Batch[] = []
  for (const receiver of receivers) {
    const stage = v[receiver].staging
    if (stage && (stage.expectedFiles || stage.path)) active.push({ ...stage, receiver })
  }
  return active
}

export function progress(v: SessionView) {
  if (!v.alpha.staging && !v.beta.staging) return null
  const active = batches(v)
  const total = active.reduce((n, b) => n + b.expectedFiles, 0)
  if (!total) return null
  const received = active.reduce((n, b) => n + b.receivedFiles, 0)
  return { received, total, percent: percentage(received, total) }
}

// 达到总数前保留最后一个百分点，避免大批文件仍在接收时显示 100%。
export function percentage(received: number, total: number) {
  if (!total) return 0
  return received >= total ? 100 : Math.min(99, Math.round((received / total) * 100))
}

export const platform = (label: string): Side => (label === 'Mac' ? 'mac' : 'windows')

export function direction(v: SessionView, receiver: Receiver) {
  return { from: v[receiver === 'beta' ? 'alpha' : 'beta'], to: v[receiver] }
}

export function fullPath(root: string, path: string) {
  const win = root.includes('\\')
  const separator = win ? '\\' : '/'
  return root.replace(/[\\/]+$/, '') + separator + (win ? path.replaceAll('/', '\\') : path)
}

// 接口给的是快照，短时传输可能只看到其中几项。每个路径和接收端只保留最近一次观察。
// 在每次推送时记录，即使 React 把多次渲染合并，也保留中间看到的文件。
export function recordTransfers(last: Map<string, FileEvent[]>, shares: SessionView[], now = Date.now()) {
  if (!last.size && !shares.some((v) => v.alpha.staging?.path || v.beta.staging?.path)) return last
  const next = new Map<string, FileEvent[]>()
  for (const v of shares) {
    const key = transferKey(v)
    let rows = last.get(key) ?? []
    for (const receiver of receivers) {
      const stage = v[receiver].staging
      if (!stage?.path) continue
      const { path, receivedSize, expectedSize } = stage
      const old = rows.find((r) => r.receiver === receiver)
      if (
        old &&
        old.path === path &&
        old.receivedSize === receivedSize &&
        old.expectedSize === expectedSize &&
        old.receivedFiles === stage.receivedFiles &&
        old.expectedFiles === stage.expectedFiles
      ) {
        continue
      }
      const entry = { ...stage, receiver, path, seen: now }
      const updated = [entry]
      for (const row of rows) {
        if (!sameFile(row, entry)) updated.push(row)
        if (updated.length === recentFileLimit) break
      }
      rows = updated
    }
    if (rows.length) next.set(key, rows)
  }
  return next
}
