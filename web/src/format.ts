// 把字节数显示成容易读的大小。
export function formatSize(bytes: number): string {
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let value = bytes
  let unit = 0
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024
    unit++
  }
  return `${unit === 0 ? value : value.toFixed(1)} ${units[unit]}`
}

export function formatCount(n: number): string {
  return n.toLocaleString('zh-CN')
}

function toDate(iso: string | number | Date): Date {
  return iso instanceof Date ? iso : new Date(iso)
}

// 日志和文件列表会一次显示很多时间，按需创建并复用同一个格式器。
let clock: Intl.DateTimeFormat | undefined
function clockText(date: Date) {
  clock ??= new Intl.DateTimeFormat('zh-CN', { hour: 'numeric', minute: 'numeric', second: 'numeric', hour12: false })
  return clock.format(date)
}

// 时间：今天只显示时分秒，其他日子带上日期。
export function formatTime(iso: string | number | Date): string {
  const d = toDate(iso)
  if (Number.isNaN(d.getTime())) return String(iso)
  const now = new Date()
  const time = clockText(d)
  if (d.toDateString() === now.toDateString()) return time
  return `${d.getMonth() + 1}月${d.getDate()}日 ${time}`
}

export function formatClock(iso: string | number): string {
  const d = toDate(iso)
  return Number.isNaN(d.getTime()) ? String(iso) : clockText(d)
}

// 时长：不到 10 秒保留一位小数。
export function formatDuration(ms: number): string {
  if (ms < 0) ms = 0
  const s = ms / 1000
  if (s < 10) return `${s.toFixed(1)} 秒`
  if (s < 60) return `${Math.round(s)} 秒`
  const m = Math.floor(s / 60)
  const rest = Math.round(s % 60)
  return rest ? `${m} 分 ${rest} 秒` : `${m} 分钟`
}

// 相对时间，比如"12 秒前"。
export function formatAgo(iso: string | number, now = Date.now()): string {
  const d = toDate(iso).getTime()
  if (Number.isNaN(d)) return ''
  const s = Math.max(0, Math.round((now - d) / 1000))
  if (s < 5) return '刚刚'
  if (s < 60) return `${s} 秒前`
  const m = Math.round(s / 60)
  if (m < 60) return `${m} 分钟前`
  return formatTime(iso)
}

// 路径里最后一级文件夹的名字。
export function baseName(path: string): string {
  const parts = path.split(/[\\/]+/).filter(Boolean)
  const last = parts[parts.length - 1] ?? ''
  return /^[A-Za-z]:$/.test(last) ? '' : last
}
