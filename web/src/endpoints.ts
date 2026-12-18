import type { Device, Mode, SessionView, Location, SessionSide, Side } from './api'
import { define, tr } from './i18n'

export const local: Device = {
  id: 'local',
  name: 'Windows',
  method: 'local',
  os: 'windows',
  user: '',
  port: 0,
  host: 'localhost',
  alias: 'localhost',
  online: true,
}
export const osName: Record<Side, string> = {
  windows: 'Windows',
  mac: 'Mac',
  linux: 'Linux',
  docker: 'Docker',
  ssh: 'SSH',
}

export const text = define({
  viaLocal: ['本机', 'This PC'],
  modeSafeTwoWayTitle: ['安全双向', 'Two-way (safe)'],
  modeSafeTwoWayDetail: ['保留两端冲突，等待手动处理', 'Keeps both versions if changes conflict'],
  modeTwoWayTitle: ['双向 · 左侧优先', 'Two-way (prefer left)'],
  modeTwoWayDetail: ['冲突时用左侧版本覆盖右侧', 'Uses the left side for conflicts, including deletions'],
  modeSafeOneWayTitle: ['安全单向', 'One-way (safe)'],
  modeSafeOneWayDetail: ['从左到右，保留右侧的独立修改', 'Syncs left to right and protects edits on the right'],
  modeMirrorTitle: ['单向镜像', 'One-way mirror'],
  modeMirrorDetail: ['按左侧镜像，删除右侧多余文件', 'Overwrites changes and deletes extra files on the right'],
  thisPc: ['本机 ', 'This PC '],
  leftSide: [' · 左侧', ' · left'],
  rightSide: [' · 右侧', ' · right'],
})

// via 和 modes 按当前语言取值，调用方所在组件需要用 useT() 订阅语言变化。
const methods = { ssh: 'SSH', tailscale: 'Tailscale', docker: 'Docker' }
export const via = (method: Device['method']) => (method === 'local' ? tr(text, 'viaLocal') : methods[method])
export const modes: Record<Mode, () => { title: string; detail: string }> = {
  'two-way-safe': () => ({ title: tr(text, 'modeSafeTwoWayTitle'), detail: tr(text, 'modeSafeTwoWayDetail') }),
  'two-way-resolved': () => ({ title: tr(text, 'modeTwoWayTitle'), detail: tr(text, 'modeTwoWayDetail') }),
  'one-way-safe': () => ({ title: tr(text, 'modeSafeOneWayTitle'), detail: tr(text, 'modeSafeOneWayDetail') }),
  'one-way-replica': () => ({ title: tr(text, 'modeMirrorTitle'), detail: tr(text, 'modeMirrorDetail') }),
}
export const oneWay = (mode: string) => mode.startsWith('one-way')
export const homeOf = (d: Device) =>
  d.home ||
  (d.method === 'local'
    ? ''
    : d.os === 'docker'
      ? '/app'
      : d.os === 'mac'
        ? '/Users/' + d.user
        : d.user === 'root'
          ? '/root'
          : '/home/' + d.user)
export const displayPath = (path: string, d: Device) => {
  const home = homeOf(d)
  return home && d.os !== 'docker' && (path === home || path.startsWith(home + '/'))
    ? '~' + path.slice(home.length)
    : path
}
export const localPath = (p: string) => p.slice(0, 2).toUpperCase()
export const hostFor = (devices: Device[], id: string) => devices.find((d) => d.id === id)
export function pairLabel(d: Device, endpoint: Location, other: Location, slot: '左' | '右') {
  if (endpoint.deviceId === other.deviceId) {
    if (d.os === 'windows' && localPath(endpoint.path) !== localPath(other.path))
      return tr(text, 'thisPc') + localPath(endpoint.path)
    return d.name + tr(text, slot === '左' ? 'leftSide' : 'rightSide')
  }
  return d.os === 'windows' ? 'Windows' : d.name
}
export function deviceName(devices: Device[], side: SessionSide) {
  return hostFor(devices, side.deviceId)?.name || side.label
}
// 命令行会话可出现在设备范围中。未保存的主机只展示 Mutagen 已报告的信息。
export function visibleDevices(saved: Device[], tasks: SessionView[]) {
  const devices = new Map(saved.map((d) => [d.id, d]))
  const links = new Map<string, boolean>()
  for (const task of tasks) {
    for (const ep of [task.alpha, task.beta]) {
      if (ep.deviceId === 'local') continue
      if (ep.external && !devices.has(ep.deviceId)) {
        const docker = ep.os === 'docker'
        devices.set(ep.deviceId, {
          id: ep.deviceId,
          os: ep.os,
          method: docker ? 'docker' : 'ssh',
          name: ep.label,
          host: ep.host || ep.label,
          alias: docker ? ep.host || '' : '',
          user: ep.user || '',
          port: ep.port || 0,
          online: true,
          unchecked: true,
          external: true,
        })
      }
      if (!task.paused && !task.missing && task.rawStatus !== 'daemon-stopped')
        links.set(ep.deviceId, !!links.get(ep.deviceId) || ep.connected)
    }
  }
  return Array.from(devices.values(), (d) => {
    const online = links.get(d.id)
    if (online === undefined || (!online && d.checkedAt && Date.now() - Date.parse(d.checkedAt) < 30000)) return d
    if (online === d.online && !d.unchecked) return d
    return { ...d, online, unchecked: false, tailOnline: online && d.tailOnline === false ? undefined : d.tailOnline }
  })
}

export const hostLabel = (d: Device) =>
  d.method === 'local'
    ? tr(text, 'viaLocal')
    : d.method === 'docker'
      ? d.alias
      : d.user + '@' + d.host + (d.port !== 22 ? ':' + d.port : '')
export function command(d: Device) {
  if (d.method === 'docker') return 'docker exec -it ' + d.alias + ' sh'
  return 'ssh ' + (d.alias || (d.port === 22 ? '' : '-p ' + d.port + ' ') + d.user + '@' + d.host)
}
// “仅本机”只列出两端均为本机的任务。远端则取出任意一端为该设备的任务。
export function inScope(t: SessionView, id?: string) {
  return !id || (id === local.id ? t.alpha.deviceId === id && t.beta.deviceId === id : includesDevice(t, id))
}

export const includesDevice = (t: SessionView, id: string) => t.alpha.deviceId === id || t.beta.deviceId === id
export function pathKey(path: string, os: Side) {
  const key = path.replaceAll('\\', '/').replace(/\/+$/, '') + '/'
  return os === 'windows' || os === 'mac' ? key.toLowerCase() : key
}
export function overlaps(d: Device, x: string, y: string) {
  const a = pathKey(x, d.os),
    b = pathKey(y, d.os)
  return a.startsWith(b) || b.startsWith(a)
}
