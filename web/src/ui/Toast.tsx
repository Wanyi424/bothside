import { AnimatePresence, motion } from 'motion/react'
import { useSyncExternalStore } from 'react'
import { createPortal } from 'react-dom'
import { IconCircleCheck, IconCircleX, IconSparkles, IconX } from './icons'

// 右上角的短暂提示。成功提示几秒后自动消失，出错提示要手动关掉。
type Kind = 'success' | 'error' | 'info'
type Item = { id: number; kind: Kind; text: string; action?: { label: string; run: () => void } }

let items: Item[] = []
let nextId = 1
const listeners = new Set<() => void>()
const emit = () => listeners.forEach((l) => l())

function push(kind: Kind, text: string, action?: Item['action']) {
  const id = nextId++
  items = [...items, { id, kind, text, action }].slice(-4)
  emit()
  if (kind !== 'error') window.setTimeout(() => dismiss(id), 4000)
}

function dismiss(id: number) {
  items = items.filter((i) => i.id !== id)
  emit()
}

export const toast = {
  success: (text: string, action?: Item['action']) => push('success', text, action),
  error: (text: string, action?: Item['action']) => push('error', text, action),
  info: (text: string, action?: Item['action']) => push('info', text, action),
}

export function Toaster() {
  const list = useSyncExternalStore(
    (l) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
    () => items,
  )
  return createPortal(
    <div className="toaster" role="status" aria-live="polite">
      <AnimatePresence initial={false}>
        {list.map((t) => (
          <motion.div
            key={t.id}
            layout
            className={`toast toast--${t.kind}`}
            initial={{ opacity: 0, x: 40, scale: 0.96 }}
            animate={{ opacity: 1, x: 0, scale: 1 }}
            exit={{ opacity: 0, x: 40, transition: { duration: 0.18 } }}
            transition={{ type: 'spring', stiffness: 500, damping: 36 }}
          >
            <span className="toast__icon">
              {t.kind === 'success' ? <IconCircleCheck size={18} /> : t.kind === 'error' ? <IconCircleX size={18} /> : <IconSparkles size={18} />}
            </span>
            <div className="toast__text">{t.text}</div>
            {t.action && (
              <button
                className="toast__action"
                onClick={() => {
                  dismiss(t.id)
                  t.action!.run()
                }}
              >
                {t.action.label}
              </button>
            )}
            <button className="toast__close" aria-label="关闭" onClick={() => dismiss(t.id)}>
              <IconX size={14} />
            </button>
          </motion.div>
        ))}
      </AnimatePresence>
    </div>,
    document.body,
  )
}
