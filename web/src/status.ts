import type { Overview, SessionSide, SessionView } from './api'
import { formatCount, formatSize } from './format'
import { tr } from './i18n'
import { statusText as m } from './i18n/status'

export type StateKind = 'ok' | 'active' | 'pending' | 'paused' | 'warning' | 'error'
export const conflictCount = (v: SessionView) => v.conflicts.length + v.excludedConflicts
export const problemCount = (v: SessionView) => v.problems.length + v.excludedProblems

// 强制把“设备能否互登”和“目录是否同步”分开。任一方向未检查时，不展示双向连通。
export function connection(o: Overview | null) {
  if (!o) return { kind: 'pending', text: tr(m, 'waitingCheck') } as const
  if (o.checking) return { kind: 'active', text: tr(m, 'testing') } as const
  if ([o.devices, o.windowsToMac, o.macToWindows].some((item) => item.state === 'unconfigured'))
    return { kind: 'pending', text: tr(m, 'unconfigured') } as const
  if (!o.devices.state || o.devices.state === 'skipped') return { kind: 'pending', text: tr(m, 'notChecked') } as const
  const up = o.devices.state === 'ok'
  if (up && [o.windowsToMac, o.macToWindows].some((s) => s.state === 'skipped' || !s.state)) {
    const failed = [o.windowsToMac, o.macToWindows].find((s) => s.state === 'error')
    return { kind: failed ? 'error' : 'pending', text: failed?.text || tr(m, 'bothUnchecked') } as const
  }
  const forward = up && o.windowsToMac.state === 'ok'
  const reverse = up && o.macToWindows.state === 'ok'
  const status = !up
    ? ({ kind: 'error', text: o.devices.text || tr(m, 'macOffline') } as const)
    : forward && reverse
      ? ({ kind: 'ok', text: tr(m, 'bothConnected') } as const)
      : !forward && !reverse
        ? ({ kind: 'error', text: tr(m, 'notConnected') } as const)
        : ({ kind: 'warning', text: tr(m, !forward ? 'forwardBroken' : 'reverseBroken') } as const)
  return status
}

export function shareStatus(v: SessionView): { kind: StateKind; text: string } {
  if (v.rawStatus === 'daemon-stopped') return { kind: 'pending', text: v.stateText }
  if (v.missing) return { kind: 'error', text: tr(m, 'sessionMissing') }
  if (v.paused) return { kind: 'paused', text: tr(m, 'paused') }
  if (v.state === 'halted') return { kind: 'error', text: tr(m, 'halted') }
  if (conflictCount(v)) return { kind: 'warning', text: tr(m, 'conflicts', { n: conflictCount(v) }) }
  if (problemCount(v)) return { kind: 'warning', text: tr(m, 'problems', { n: problemCount(v) }) }
  if (v.state === 'synced') return { kind: 'ok', text: tr(m, 'synced') }
  if (v.state === 'syncing') return { kind: 'active', text: tr(m, 'syncing') }
  return { kind: 'pending', text: v.stateText || tr(m, 'waitingConnection') }
}
export function needsAttention(v: SessionView) {
  return ['warning', 'error', 'pending'].includes(shareStatus(v).kind) || !!conflictCount(v) || !!problemCount(v)
}
export function stats(s: SessionSide) {
  if (!s.scanned) return s.connected ? tr(m, 'scanning') : tr(m, 'disconnected')
  return tr(m, 'files', {
    n: s.files,
    count: formatCount(s.files),
    size: formatSize(s.totalSize).replace(/\.0 /, ' ').replace(' ', '\u00a0'),
  })
}
export function shortPath(path: string, user?: string) {
  const home = '/Users/' + user
  return user && (path === home || path.startsWith(home + '/')) ? '~' + path.slice(home.length) : path
}
export const shareKey = (v: SessionView) => v.id || 'missing:' + v.name
export const shareIdentity = (v: SessionView) => (v.managed ? 'managed:' + v.name : shareKey(v))
const shortModes: Record<string, keyof typeof m> = {
  '': 'modeTwoWay',
  'two-way-safe': 'modeTwoWay',
  'two-way-resolved': 'modeTwoWayResolved',
  'one-way-safe': 'modeOneWay',
  'one-way-replica': 'modeOneWayMirror',
}
export const shortMode = (v: SessionView) =>
  v.mode in shortModes ? tr(m, shortModes[v.mode]) : v.modeText || tr(m, 'modeTwoWay')
export const displayName = (v: SessionView) => v.name || tr(m, 'unnamed')
