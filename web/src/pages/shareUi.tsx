import { api, type SessionSide, type SessionView } from '../api'
import { sessionsData } from '../data'
import { runOp } from '../ops/activity'
import { goTo } from '../route'
import { confirm } from '../ui/confirm'
import { type Tone } from '../ui/display'
import { toast } from '../ui/Toast'

// 共享目录在各个页面上的显示方式和常用操作。

const tones: Record<SessionView['state'], Tone> = {
  synced: 'ok',
  syncing: 'sync',
  connecting: 'wait',
  disconnected: 'wait',
  halted: 'error',
  paused: 'muted',
  missing: 'muted',
  unknown: 'muted',
}

export function stateTone(v: SessionView): Tone {
  if (v.conflicts.length + v.excludedConflicts > 0 && v.state !== 'halted') return 'warn'
  return tones[v.state] ?? 'muted'
}

// stagingPercent 是正在传输文件时的真实进度；没有在传输时返回 null。
export function stagingPercent(v: SessionView): number | null {
  const sides = [v.alpha.staging, v.beta.staging].filter(Boolean) as NonNullable<SessionSide['staging']>[]
  const expected = sides.reduce((n, s) => n + s.expectedFiles, 0)
  if (expected === 0) return null
  const received = sides.reduce((n, s) => n + s.receivedFiles, 0)
  return Math.min(100, Math.round((received / expected) * 100))
}

export function conflictCount(v: SessionView) {
  return v.conflicts.length + v.excludedConflicts
}

export function displayName(v: SessionView): string {
  return v.name || '未命名'
}

// stateLabel 是节点上显示的状态文字；有冲突时优先显示冲突。
export function stateLabel(v: SessionView): string {
  const c = conflictCount(v)
  if (c > 0 && v.state !== 'halted') return `${c} 个冲突`
  const pct = stagingPercent(v)
  if (pct !== null) return `同步中 ${pct}%`
  return v.stateText
}

async function quick(action: () => Promise<void>, done: string) {
  await action()
  toast.success(done)
  await sessionsData.reload()
}

export const shareActions = {
  flush: (v: SessionView) => quick(() => api.flush(v.id), `「${displayName(v)}」正在检查两边的变化`),
  pause: (v: SessionView) => quick(() => api.pause(v.id), `已暂停「${displayName(v)}」`),
  resume: (v: SessionView) => quick(() => api.resume(v.id), `已恢复「${displayName(v)}」`),
  openWindows: (v: SessionView) => api.openWindowsFolder(v.alpha.path),

  adopt: async (v: SessionView) => {
    const ok = await confirm({
      title: `接管「${displayName(v)}」`,
      body: (
        <>
          <p>按原来的设置重建一次这个同步会话，并交给 bothside 管理，之后就能在这里修改它的设置。</p>
          <p className="muted">重建只需要几秒，两边的文件不受影响；失败会自动按原设置恢复。</p>
        </>
      ),
      confirmText: '接管',
    })
    if (!ok) return
    await runOp(() => api.adopt(v.id), { title: `接管「${displayName(v)}」`, done: `已接管「${displayName(v)}」`, onSuccess: () => void sessionsData.reload() })
  },

  recreate: (v: SessionView) =>
    runOp(() => api.recreate(v.name), { title: `重新创建「${displayName(v)}」`, done: `「${displayName(v)}」已重新开始同步`, onSuccess: () => void sessionsData.reload() }),

  removeMissing: async (v: SessionView) => {
    const ok = await confirm({
      title: `移除「${displayName(v)}」的记录`,
      body: <p>它已经没有在同步。只删掉 bothside 里的这条记录，两边的文件不受影响。</p>,
      confirmText: '移除',
      danger: true,
    })
    if (!ok) return
    await quick(() => api.removeMissing(v.name), `已移除「${displayName(v)}」`)
    goTo({ page: 'sync' })
  },

  remove: async (v: SessionView) => {
    const ok = await confirm({
      title: `删除「${displayName(v)}」`,
      body: (
        <>
          <p>只删除同步关系。两边的文件都保留，之后各改各的。</p>
          <div className="confirm-paths mono">
            <span>{v.alpha.path}</span>
            <span>{v.beta.path}</span>
          </div>
        </>
      ),
      confirmText: '删除共享',
      danger: true,
    })
    if (!ok) return
    await runOp(() => api.deleteSession(v.id), {
      title: `删除「${displayName(v)}」`,
      done: `已删除「${displayName(v)}」，两边的文件都还在`,
      onSuccess: () => {
        void sessionsData.reload()
        if (window.location.hash.startsWith('#/share/')) goTo({ page: 'sync' })
      },
    })
  },
}
