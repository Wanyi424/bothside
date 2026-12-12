import { AnimatePresence, motion } from 'motion/react'
import { useEffect, useRef, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { IconX } from './icons'

// 弹层（对话框、侧边面板）放在页面根节点之外。打开期间把页面主体设为 inert：
// 键盘焦点不会跑到背后的页面上，读屏软件也只读弹层。
let openCount = 0
function useInertRoot(open: boolean) {
  useEffect(() => {
    if (!open) return
    const root = document.getElementById('root')
    openCount++
    if (root) root.inert = true
    return () => {
      openCount--
      if (root && openCount === 0) root.inert = false
    }
  }, [open])
}

function useEscape(open: boolean, onClose: () => void, enabled: boolean) {
  const cb = useRef(onClose)
  cb.current = onClose
  useEffect(() => {
    if (!open || !enabled) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') cb.current()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [open, enabled])
}

function useAutoFocus(open: boolean) {
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!open) return
    const t = window.setTimeout(() => {
      const el = ref.current?.querySelector<HTMLElement>('[autofocus], input, textarea, button:not(.overlay__close)')
      ;(el ?? ref.current)?.focus()
    }, 30)
    return () => window.clearTimeout(t)
  }, [open])
  return ref
}

const spring = { type: 'spring', stiffness: 420, damping: 34, mass: 0.8 } as const

// Modal 是居中的对话框。dismissable 为 false 时（比如操作进行中）不能用 Esc 或点背景关闭。
export function Modal({
  open,
  onClose,
  title,
  children,
  footer,
  size = 'md',
  dismissable = true,
}: {
  open: boolean
  onClose: () => void
  title?: ReactNode
  children?: ReactNode
  footer?: ReactNode
  size?: 'sm' | 'md' | 'lg' | 'xl'
  dismissable?: boolean
}) {
  useInertRoot(open)
  useEscape(open, onClose, dismissable)
  const ref = useAutoFocus(open)
  return createPortal(
    <AnimatePresence>
      {open && (
        <motion.div className="overlay" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} transition={{ duration: 0.16 }}>
          <div className="overlay__scrim" onClick={() => dismissable && onClose()} />
          <motion.div
            ref={ref}
            tabIndex={-1}
            role="dialog"
            aria-modal="true"
            className={`modal modal--${size}`}
            initial={{ opacity: 0, y: 16, scale: 0.97 }}
            animate={{ opacity: 1, y: 0, scale: 1 }}
            exit={{ opacity: 0, y: 10, scale: 0.98 }}
            transition={spring}
          >
            {(title || dismissable) && (
              <header className="modal__head">
                {title && <h2 className="modal__title">{title}</h2>}
                {dismissable && (
                  <button className="overlay__close" aria-label="关闭" onClick={onClose}>
                    <IconX size={18} />
                  </button>
                )}
              </header>
            )}
            {children && <div className="modal__body">{children}</div>}
            {footer && <footer className="modal__foot">{footer}</footer>}
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>,
    document.body,
  )
}

// Sheet 是从右侧滑出的面板，不挡住整个页面的视线。
export function Sheet({ open, onClose, title, actions, children }: { open: boolean; onClose: () => void; title: ReactNode; actions?: ReactNode; children: ReactNode }) {
  useInertRoot(open)
  useEscape(open, onClose, true)
  const ref = useAutoFocus(open)
  return createPortal(
    <AnimatePresence>
      {open && (
        <motion.div className="overlay overlay--sheet" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} transition={{ duration: 0.18 }}>
          <div className="overlay__scrim overlay__scrim--light" onClick={onClose} />
          <motion.aside
            ref={ref}
            tabIndex={-1}
            role="dialog"
            aria-modal="true"
            className="sheet"
            initial={{ x: '100%' }}
            animate={{ x: 0 }}
            exit={{ x: '100%' }}
            transition={{ type: 'spring', stiffness: 380, damping: 40 }}
          >
            <header className="sheet__head">
              <h2 className="sheet__title">{title}</h2>
              <div className="sheet__actions">
                {actions}
                <button className="overlay__close" aria-label="关闭" onClick={onClose}>
                  <IconX size={18} />
                </button>
              </div>
            </header>
            <div className="sheet__body">{children}</div>
          </motion.aside>
        </motion.div>
      )}
    </AnimatePresence>,
    document.body,
  )
}
