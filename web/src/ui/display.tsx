import { useState, type ReactNode } from 'react'
import { IconCheck, IconCircleAlert, IconCircleCheck, IconCopy, IconInfo, IconWarning } from './icons'

// bothside 的标志：两个相交的圆，代表两台电脑。linked 为 true 时两个圆靠得更近。
export function Logo({ size = 24, linked = true }: { size?: number; linked?: boolean }) {
  return (
    <svg className={`logo ${linked ? 'is-linked' : ''}`} width={size} height={size} viewBox="0 0 32 32" aria-hidden="true">
      <circle className="logo__b" cx="20.5" cy="16" r="9" />
      <circle className="logo__a" cx="11.5" cy="16" r="9" />
    </svg>
  )
}

export type Tone = 'ok' | 'sync' | 'wait' | 'warn' | 'error' | 'muted'

export function Chip({ tone, children, pulse }: { tone: Tone; children: ReactNode; pulse?: boolean }) {
  return (
    <span className={`chip chip--${tone}`}>
      <span className={`chip__dot ${pulse ? 'is-pulse' : ''}`} />
      {children}
    </span>
  )
}

const calloutIcon = {
  info: <IconInfo size={17} />,
  ok: <IconCircleCheck size={17} />,
  warn: <IconWarning size={17} />,
  error: <IconCircleAlert size={17} />,
}

export function Callout({ tone, title, children, actions }: { tone: keyof typeof calloutIcon; title?: ReactNode; children?: ReactNode; actions?: ReactNode }) {
  return (
    <div className={`callout callout--${tone}`}>
      <span className="callout__icon">{calloutIcon[tone]}</span>
      <div className="callout__body">
        {title && <div className="callout__title">{title}</div>}
        {children && <div className="callout__text">{children}</div>}
      </div>
      {actions && <div className="callout__actions">{actions}</div>}
    </div>
  )
}

export function Skeleton({ lines = 3 }: { lines?: number }) {
  return (
    <div className="skeleton" aria-busy="true" aria-label="正在读取">
      {Array.from({ length: lines }, (_, i) => (
        <div key={i} className="skeleton__bar" style={{ width: `${88 - i * 19}%` }} />
      ))}
    </div>
  )
}

async function writeClipboard(text: string) {
  try {
    await navigator.clipboard.writeText(text)
  } catch {
    // 通过 http 访问时部分浏览器不允许脚本写剪贴板，改用旧方法。
    const ta = document.createElement('textarea')
    ta.value = text
    document.body.appendChild(ta)
    ta.select()
    document.execCommand('copy')
    ta.remove()
  }
}

// Copyable 是一段可以一键复制的文字（命令、地址、路径）。
export function Copyable({ text, size = 'md', prefix }: { text: string; size?: 'sm' | 'md' | 'lg'; prefix?: ReactNode }) {
  const [copied, setCopied] = useState(false)
  return (
    <button
      type="button"
      className={`copyable copyable--${size} ${copied ? 'is-copied' : ''}`}
      data-tip={copied ? '已复制' : '点击复制'}
      onClick={async (e) => {
        e.stopPropagation()
        await writeClipboard(text)
        setCopied(true)
        window.setTimeout(() => setCopied(false), 1400)
      }}
    >
      {prefix && <span className="copyable__prefix">{prefix}</span>}
      <span className="copyable__text">{text}</span>
      <span className="copyable__icon">{copied ? <IconCheck size={13} /> : <IconCopy size={13} />}</span>
    </button>
  )
}

export { writeClipboard }

export function Multiline({ text }: { text: string }) {
  return <div className="multiline">{text}</div>
}

// splitPath 把路径分成上级部分和最后一级文件夹名，最后一级单独加粗显示。
export function splitPath(path: string): { parent: string; leaf: string } {
  const m = path.match(/^(.*[\\/])([^\\/]+)[\\/]?$/)
  if (!m) return { parent: '', leaf: path }
  return { parent: m[1], leaf: m[2] }
}

export function PathText({ path, home }: { path: string; home?: string }) {
  let shown = path
  if (home && (path === home || path.startsWith(home + '/'))) shown = '~' + path.slice(home.length)
  const { parent, leaf } = splitPath(shown)
  return (
    <span className="pathtext mono" title={path}>
      <span className="pathtext__parent">{parent}</span>
      <span className="pathtext__leaf">{leaf}</span>
    </span>
  )
}
