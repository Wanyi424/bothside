import { useSyncExternalStore, type ReactNode } from 'react'
import { Button } from './Button'
import { Modal } from './Overlay'

// confirm 弹出确认框，代替浏览器自带的 window.confirm。
type Options = { title: string; body?: ReactNode; confirmText?: string; danger?: boolean }
type Pending = Options & { resolve: (ok: boolean) => void }

let pending: Pending | null = null
const listeners = new Set<() => void>()
const emit = () => listeners.forEach((l) => l())

export function confirm(options: Options): Promise<boolean> {
  return new Promise((resolve) => {
    pending?.resolve(false)
    pending = { ...options, resolve }
    emit()
  })
}

function settle(ok: boolean) {
  pending?.resolve(ok)
  pending = null
  emit()
}

export function ConfirmHost() {
  const p = useSyncExternalStore(
    (l) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
    () => pending,
  )
  return (
    <Modal
      open={!!p}
      size="sm"
      onClose={() => settle(false)}
      title={p?.title}
      footer={
        <>
          <Button variant="ghost" onClick={() => settle(false)}>
            取消
          </Button>
          <Button variant={p?.danger ? 'danger' : 'primary'} onClick={() => settle(true)} autoFocus>
            {p?.confirmText ?? '确定'}
          </Button>
        </>
      }
    >
      {p?.body && <div className="confirm-body">{p.body}</div>}
    </Modal>
  )
}
