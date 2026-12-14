import { useEffect, useId, useLayoutEffect, useRef, useState, type ButtonHTMLAttributes, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { Check, ChevronDown, Copy as CopyGlyph, LoaderCircle, X, type LucideIcon } from 'lucide-react'
import { faWindows } from '@fortawesome/free-brands-svg-icons/faWindows'
import { faApple } from '@fortawesome/free-brands-svg-icons/faApple'
import type { Side } from '../api'

export function Platform({ side, size = 16 }: { side: Side; size?: number }) {
  const [w, h, , , path] = (side === 'mac' ? faApple : faWindows).icon
  return (
    <svg className="platform" viewBox={`0 0 ${w} ${h}`} width={size} height={size} aria-hidden="true">
      <path d={String(path)} fill="currentColor" />
    </svg>
  )
}

type BtnProps = ButtonHTMLAttributes<HTMLButtonElement> & {
  kind?: 'primary' | 'neutral' | 'ghost' | 'danger' | 'text'
  small?: boolean
  busy?: boolean
  icon?: LucideIcon
}
export function Button({
  kind = 'neutral',
  small,
  busy,
  icon: Icon,
  children,
  disabled,
  className = '',
  ...rest
}: BtnProps) {
  return (
    <button
      type="button"
      {...rest}
      disabled={disabled || busy}
      aria-busy={busy || undefined}
      className={`btn btn-${kind} ${small ? 'small' : ''} ${className}`}
    >
      {busy ? <LoaderCircle className="spin" size={16} /> : Icon && <Icon size={small ? 15 : 17} />}
      {children}
    </button>
  )
}
type IconProps = ButtonHTMLAttributes<HTMLButtonElement> & { label: string; icon: LucideIcon; size?: number }
export function IconButton({ label, icon: Icon, size = 18, className = '', ...props }: IconProps) {
  return (
    <button type="button" title={label} aria-label={label} className={'icon-btn ' + className} {...props}>
      <Icon size={size} />
    </button>
  )
}

export function Switch({
  label,
  value,
  onChange,
  disabled,
}: {
  label: string
  value: boolean
  onChange: (v: boolean) => void
  disabled?: boolean
}) {
  return (
    <button
      className="switch"
      type="button"
      role="switch"
      aria-label={label}
      aria-checked={value}
      disabled={disabled}
      onClick={() => onChange(!value)}
    >
      <span />
    </button>
  )
}

export function Segments<T extends string>({
  value,
  options,
  onChange,
  label,
  disabled,
}: {
  value: T
  options: readonly { key: T; text: string; icon?: LucideIcon }[]
  onChange: (v: T) => void
  label: string
  disabled?: boolean
}) {
  return (
    <div className="segments" role="group" aria-label={label}>
      {options.map(({ key, text, icon: Icon }) => (
        <button key={key} type="button" aria-pressed={key === value} disabled={disabled} onClick={() => onChange(key)}>
          {Icon && <Icon size={15} />}
          {text}
        </button>
      ))}
    </div>
  )
}

export function Disclosure({
  title,
  badge,
  children,
  initial = false,
}: {
  title: string
  badge?: ReactNode
  children: ReactNode
  initial?: boolean
}) {
  const [open, setOpen] = useState(initial)
  const id = useId()
  return (
    <section className="disclosure">
      <button
        className="disclosure-toggle"
        type="button"
        onClick={() => setOpen(!open)}
        aria-expanded={open}
        aria-controls={id}
      >
        {title}
        {badge}
        <ChevronDown className="caret" size={16} />
      </button>
      <div className="reveal" data-open={open} id={id} inert={!open}>
        <div>
          <div className="disclosure-body">{children}</div>
        </div>
      </div>
    </section>
  )
}

export async function copyText(value: string) {
  try {
    await navigator.clipboard.writeText(value)
  } catch {
    const previous = document.activeElement
    const el = document.createElement('textarea')
    el.value = value
    el.style.cssText = 'position:fixed;opacity:0;left:0;bottom:0'
    const dialogs = document.querySelectorAll('dialog[open]')
    ;(dialogs[dialogs.length - 1] || document.body).appendChild(el)
    el.select()
    const ok = document.execCommand('copy')
    el.remove()
    if (previous instanceof HTMLElement) previous.focus({ preventScroll: true })
    if (!ok) throw Error('复制失败，请手动选择内容')
  }
}
export function Copy({
  value,
  label = '复制',
  children,
  className = '',
}: {
  value: string
  label?: string
  children?: ReactNode
  className?: string
}) {
  const [state, setState] = useState<'idle' | 'done' | 'failed'>('idle')
  useEffect(() => {
    if (state === 'idle') return
    const t = window.setTimeout(() => setState('idle'), 1700)
    return () => clearTimeout(t)
  }, [state])
  const title = state === 'done' ? '已复制' : state === 'failed' ? '请手动复制' : label
  return (
    <button
      type="button"
      className={`copy ${children ? '' : 'icon-btn'} ${className}`}
      title={title}
      aria-label={children ? value + '，' + title : title}
      data-copy={state}
      onClick={async (e) => {
        e.stopPropagation()
        try {
          await copyText(value)
          setState('done')
        } catch {
          setState('failed')
        }
      }}
    >
      {children}
      {state === 'done' ? <Check size={15} /> : state === 'failed' ? <X size={15} /> : <CopyGlyph size={15} />}
      <span className="sr-only" aria-live="polite">
        {state !== 'idle' && title}
      </span>
    </button>
  )
}

type DialogProps = {
  onClose: () => void
  title: ReactNode
  label?: string
  children: ReactNode
  actions?: ReactNode
  variant?: 'drawer' | 'modal' | 'wide' | 'confirm'
  locked?: boolean
  className?: string
  onBack?: () => void
}
export function Dialog({
  onClose,
  title,
  label,
  children,
  actions,
  variant = 'modal',
  locked,
  className = '',
  onBack,
}: DialogProps) {
  const ref = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  const backdrop = useRef(false)
  const leave = () => {
    const node = ref.current
    if (!node || locked || node.dataset.exiting) return
    if (onBack) return onBack()
    if (matchMedia('(prefers-reduced-motion: reduce)').matches) return onClose()
    node.dataset.exiting = 'true'
    window.setTimeout(() => {
      if (node.isConnected) onClose()
    }, 185)
  }
  useLayoutEffect(() => {
    const node = ref.current!
    const trigger = document.activeElement
    node.showModal()
    const focus =
      node.querySelector<HTMLElement>('[data-initial-focus]') || node.querySelector<HTMLElement>('.dialog-title')
    focus?.focus({ preventScroll: true })
    return () => {
      node.close()
      if (trigger instanceof HTMLElement && trigger.isConnected) trigger.focus({ preventScroll: true })
    }
  }, [])
  const outside = (x: number, y: number) => {
    const r = ref.current!.getBoundingClientRect()
    return x < r.left || x > r.right || y < r.top || y > r.bottom
  }
  return createPortal(
    <dialog
      className={`dialog ${variant} ${className}`}
      ref={ref}
      aria-labelledby={label ? undefined : titleId}
      aria-label={label}
      onPointerDown={(e) => {
        backdrop.current = outside(e.clientX, e.clientY)
      }}
      onClick={(e) => {
        if (!locked && backdrop.current && e.target === e.currentTarget && outside(e.clientX, e.clientY)) leave()
        backdrop.current = false
      }}
      onCancel={(e) => {
        e.preventDefault()
        if (!locked) leave()
      }}
    >
      <div className="dialog-head">
        <h2 className="dialog-title" id={titleId} tabIndex={-1}>
          {title}
        </h2>
        {actions}
        <IconButton label={onBack ? '返回' : '关闭'} icon={X} onClick={leave} disabled={locked} />
      </div>
      {children}
    </dialog>,
    document.body,
  )
}

export type MenuOption = {
  text: string
  icon?: LucideIcon
  onPick: () => void
  danger?: boolean
  divider?: boolean
  checked?: boolean
  disabled?: boolean
  extra?: ReactNode
}
export function Menu({
  label,
  icon: Icon,
  items,
  active = false,
  size = 19,
  className = '',
}: {
  label: string
  icon: LucideIcon
  items: MenuOption[]
  active?: boolean
  size?: number
  className?: string
}) {
  const [open, setOpen] = useState(false)
  const btn = useRef<HTMLButtonElement>(null)
  const panel = useRef<HTMLDivElement>(null)
  const id = useId()
  const dismiss = (focus = false) => {
    setOpen(false)
    if (focus) btn.current?.focus({ preventScroll: true })
  }
  useLayoutEffect(() => {
    if (!open) return
    const trigger = btn.current!,
      list = panel.current!
    const position = () => {
      const box = trigger.getBoundingClientRect()
      const w = window.innerWidth,
        h = window.innerHeight
      const root = trigger.closest('dialog')?.getBoundingClientRect()
      const left = Math.max(10, Math.min(w - list.offsetWidth - 10, box.right - list.offsetWidth))
      const top =
        box.bottom + list.offsetHeight + 12 < h ? box.bottom + 6 : Math.max(8, box.top - list.offsetHeight - 6)
      list.style.left = Math.max(root?.left ?? 0, left) + 'px'
      list.style.top = top + 'px'
    }
    position()
    list.querySelector<HTMLButtonElement>('button:not(:disabled)')?.focus({ preventScroll: true })
    const outside = (e: Event) => {
      if (!list.contains(e.target as Node) && !trigger.contains(e.target as Node)) dismiss()
    }
    const key = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault()
        e.stopPropagation()
        dismiss(true)
      }
      if (e.key === 'Tab') dismiss(true)
    }
    document.addEventListener('pointerdown', outside, true)
    document.addEventListener('keydown', key, true)
    document.addEventListener('scroll', position, true)
    window.addEventListener('resize', position)
    return () => {
      document.removeEventListener('pointerdown', outside, true)
      document.removeEventListener('keydown', key, true)
      document.removeEventListener('scroll', position, true)
      window.removeEventListener('resize', position)
    }
  }, [open])
  return (
    <>
      <button
        className={`icon-btn menu-trigger ${className}`}
        ref={btn}
        type="button"
        aria-label={label}
        title={label}
        data-active={active}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        onClick={() => setOpen(!open)}
        onKeyDown={(e) => {
          if (e.key === 'ArrowDown') {
            e.preventDefault()
            setOpen(true)
          }
        }}
      >
        <Icon size={size} />
      </button>
      {open &&
        createPortal(
          <div
            role="menu"
            ref={panel}
            id={id}
            className="menu"
            aria-label={label}
            onKeyDown={(e) => {
              const list = Array.from(e.currentTarget.querySelectorAll<HTMLButtonElement>('button:enabled'))
              const idx = list.indexOf(document.activeElement as HTMLButtonElement)
              const positions: Record<string, number> = {
                ArrowDown: (idx + 1) % list.length,
                ArrowUp: (idx + list.length - 1) % list.length,
                Home: 0,
                End: list.length - 1,
              }
              if (e.key in positions) {
                e.preventDefault()
                list[positions[e.key]]?.focus()
              }
            }}
          >
            {items.map(({ text, icon: I, onPick, danger, checked, disabled, divider, extra }) => (
              <div role="none" key={text}>
                {divider && <div className="menu-divider" role="separator" />}
                <button
                  role={checked === undefined ? 'menuitem' : 'menuitemradio'}
                  type="button"
                  tabIndex={-1}
                  aria-checked={checked}
                  disabled={disabled}
                  className={danger ? 'danger-text' : ''}
                  onClick={() => {
                    dismiss(true)
                    onPick()
                  }}
                >
                  {I && <I size={16} />}
                  <span>{text}</span>
                  {extra}
                  {checked && <Check size={15} className="accent" />}
                </button>
              </div>
            ))}
          </div>,
          btn.current?.closest('dialog') || document.body,
        )}
    </>
  )
}
