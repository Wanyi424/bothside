import { AnimatePresence, motion } from 'motion/react'
import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { IconMore } from './icons'

export type MenuItem = { label: string; icon?: ReactNode; onSelect: () => void; danger?: boolean; disabled?: boolean } | 'divider'

const MENU_WIDTH = 220
const GAP = 6

// Menu 是"…"按钮弹出的操作菜单。菜单画在页面最外层（不会被任何卡片或按钮挡住、裁掉），
// 按按钮的位置定位；下方放不下时向上弹出。点外面、滚动页面或按 Esc 关闭，支持方向键选择。
export function Menu({ items, label = '更多操作' }: { items: MenuItem[]; label?: string }) {
  const [open, setOpen] = useState(false)
  const [pos, setPos] = useState<{ top: number; left: number; up: boolean } | null>(null)
  const trigger = useRef<HTMLButtonElement>(null)
  const list = useRef<HTMLDivElement>(null)

  useLayoutEffect(() => {
    if (!open || !trigger.current) {
      setPos(null)
      return
    }
    const r = trigger.current.getBoundingClientRect()
    const height = list.current?.offsetHeight ?? items.length * 38 + 12
    const up = r.bottom + GAP + height > window.innerHeight - 12 && r.top - GAP - height > 12
    const left = Math.min(Math.max(12, r.right - MENU_WIDTH), window.innerWidth - MENU_WIDTH - 12)
    setPos({ top: up ? r.top - GAP - height : r.bottom + GAP, left, up })
  }, [open, items.length])

  useEffect(() => {
    if (!open) return
    const close = () => setOpen(false)
    const onDown = (e: MouseEvent) => {
      const t = e.target as Node
      if (!list.current?.contains(t) && !trigger.current?.contains(t)) close()
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        close()
        trigger.current?.focus()
      }
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault()
        const buttons = Array.from(list.current?.querySelectorAll<HTMLButtonElement>('.menu__item:not(:disabled)') ?? [])
        const i = buttons.indexOf(document.activeElement as HTMLButtonElement)
        const next = e.key === 'ArrowDown' ? (i + 1) % buttons.length : (i - 1 + buttons.length) % buttons.length
        buttons[next]?.focus()
      }
    }
    document.addEventListener('mousedown', onDown)
    document.addEventListener('keydown', onKey)
    window.addEventListener('scroll', close, true)
    window.addEventListener('resize', close)
    return () => {
      document.removeEventListener('mousedown', onDown)
      document.removeEventListener('keydown', onKey)
      window.removeEventListener('scroll', close, true)
      window.removeEventListener('resize', close)
    }
  }, [open])

  return (
    <>
      <button
        ref={trigger}
        type="button"
        className={`btn btn--quiet btn--sm btn--icon menu-trigger ${open ? 'is-open' : ''}`}
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={open}
        data-tip={open ? undefined : label}
        onClick={(e) => {
          e.stopPropagation()
          setOpen(!open)
        }}
        onKeyDown={(e) => e.stopPropagation()}
      >
        <IconMore size={17} />
      </button>
      {createPortal(
        <AnimatePresence>
          {open && (
            <motion.div
              ref={list}
              className="menu__list"
              role="menu"
              style={{
                top: pos?.top ?? 0,
                left: pos?.left ?? 0,
                width: MENU_WIDTH,
                visibility: pos ? 'visible' : 'hidden',
                transformOrigin: pos?.up ? 'bottom right' : 'top right',
              }}
              initial={{ opacity: 0, scale: 0.96 }}
              animate={{ opacity: 1, scale: 1 }}
              exit={{ opacity: 0, scale: 0.97, transition: { duration: 0.1 } }}
              transition={{ type: 'spring', stiffness: 600, damping: 38 }}
              onClick={(e) => e.stopPropagation()}
            >
              {items.map((item, i) =>
                item === 'divider' ? (
                  <div key={i} className="menu__divider" />
                ) : (
                  <button
                    key={i}
                    type="button"
                    role="menuitem"
                    className={`menu__item ${item.danger ? 'menu__item--danger' : ''}`}
                    disabled={item.disabled}
                    onClick={() => {
                      setOpen(false)
                      item.onSelect()
                    }}
                  >
                    {item.icon}
                    <span>{item.label}</span>
                  </button>
                ),
              )}
            </motion.div>
          )}
        </AnimatePresence>,
        document.body,
      )}
    </>
  )
}
