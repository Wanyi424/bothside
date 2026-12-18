import type { Overview, SessionSide, SessionView } from './api'
import { formatCount, formatSize } from './format'

export type StateKind = 'ok' | 'active' | 'pending' | 'paused' | 'warning' | 'error'
export const conflictCount = (v: SessionView) => v.conflicts.length + v.excludedConflicts
export const problemCount = (v: SessionView) => v.problems.length + v.excludedProblems

// 强制把“设备能否互登”和“目录是否同步”分开。任一方向未检查时，不展示双向连通。
export function connection(o: Overview | null) {
  if (!o) return { kind: 'pending', text: '等待检测' } as const
  if (o.checking) return { kind: 'active', text: '正在测试' } as const
  if ([o.devices, o.windowsToMac, o.macToWindows].some((item) => item.state === 'unconfigured'))
    return { kind: 'pending', text: '连接尚未配置' } as const
  if (!o.devices.state || o.devices.state === 'skipped') return { kind: 'pending', text: '尚未检测' } as const
  const up = o.devices.state === 'ok'
  if (up && [o.windowsToMac, o.macToWindows].some((s) => s.state === 'skipped' || !s.state)) {
    const failed = [o.windowsToMac, o.macToWindows].find((s) => s.state === 'error')
    return { kind: failed ? 'error' : 'pending', text: failed?.text || '双向连接尚未检测' } as const
  }
  const forward = up && o.windowsToMac.state === 'ok'
  const reverse = up && o.macToWindows.state === 'ok'
  const status = !up
    ? ({ kind: 'error', text: o.devices.text || 'Mac 未连接' } as const)
    : forward && reverse
      ? ({ kind: 'ok', text: '双向已连接' } as const)
      : !forward && !reverse
        ? ({ kind: 'error', text: '尚未连通' } as const)
        : ({ kind: 'warning', text: !forward ? 'Windows 无法登录 Mac' : 'Mac 无法登录 Windows' } as const)
  return status
}

export function shareStatus(v: SessionView): { kind: StateKind; text: string } {
  if (v.rawStatus === 'daemon-stopped') return { kind: 'pending', text: v.stateText }
  if (v.missing) return { kind: 'error', text: '会话缺失' }
  if (v.paused) return { kind: 'paused', text: '已暂停' }
  if (v.state === 'halted') return { kind: 'error', text: '同步中断' }
  if (conflictCount(v)) return { kind: 'warning', text: conflictCount(v) + ' 个冲突' }
  if (problemCount(v)) return { kind: 'warning', text: problemCount(v) + ' 个异常' }
  if (v.state === 'synced') return { kind: 'ok', text: '已同步' }
  if (v.state === 'syncing') return { kind: 'active', text: '同步中' }
  return { kind: 'pending', text: v.stateText || '等待连接' }
}
export function needsAttention(v: SessionView) {
  return ['warning', 'error', 'pending'].includes(shareStatus(v).kind) || !!conflictCount(v) || !!problemCount(v)
}
export function stats(s: SessionSide) {
  if (!s.scanned) return s.connected ? '正在扫描' : '未连接'
  return formatCount(s.files) + ' 个文件 · ' + formatSize(s.totalSize).replace(/\.0 /, ' ').replace(' ', '\u00a0')
}
export function shortPath(path: string, user?: string) {
  const home = '/Users/' + user
  return user && (path === home || path.startsWith(home + '/')) ? '~' + path.slice(home.length) : path
}
export const shareKey = (v: SessionView) => v.id || 'missing:' + v.name
export const shareIdentity = (v: SessionView) => (v.managed ? 'managed:' + v.name : shareKey(v))
export const shortMode = (v: SessionView) =>
  ({
    '': '双向同步',
    'two-way-safe': '双向同步',
    'two-way-resolved': '双向 · 左侧优先',
    'one-way-safe': '单向同步',
    'one-way-replica': '单向镜像',
    default: '双向同步',
  })[v.mode] ??
  (v.modeText || '双向同步')
export const displayName = (v: SessionView) => v.name || '未命名'
