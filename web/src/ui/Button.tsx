import { useState, type ButtonHTMLAttributes, type ReactNode } from 'react'
import { errorText } from '../api'
import { IconSpinner } from './icons'
import { toast } from './Toast'

type Variant = 'primary' | 'secondary' | 'ghost' | 'danger' | 'quiet'

type Props = Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'onClick'> & {
  variant?: Variant
  size?: 'sm' | 'md' | 'lg'
  icon?: ReactNode
  busy?: boolean
  // tip 是悬停时显示的说明（图标按钮必须有）。
  tip?: string
  // onClick 返回 Promise 时，执行期间按钮自动显示转圈；出错时弹出提示。
  onClick?: () => unknown
}

export function Button({ variant = 'secondary', size = 'md', icon, busy, tip, onClick, children, className, disabled, ...rest }: Props) {
  const [running, setRunning] = useState(false)
  const loading = busy || running
  const click = async () => {
    if (!onClick) return
    const result = onClick()
    if (result instanceof Promise) {
      setRunning(true)
      try {
        await result
      } catch (e) {
        toast.error(errorText(e))
      } finally {
        setRunning(false)
      }
    }
  }
  const iconOnly = !children
  return (
    <button
      type="button"
      {...rest}
      data-tip={tip}
      aria-label={iconOnly ? tip : rest['aria-label']}
      className={`btn btn--${variant} btn--${size} ${iconOnly ? 'btn--icon' : ''} ${loading ? 'is-loading' : ''} ${className ?? ''}`}
      disabled={disabled || loading}
      onClick={() => void click()}
    >
      {loading ? <IconSpinner className="spin" size={size === 'sm' ? 14 : 16} /> : icon}
      {children && <span className="btn__label">{children}</span>}
    </button>
  )
}

// LinkButton 是长得像按钮的链接。
export function LinkButton({ href, variant = 'secondary', size = 'md', icon, children }: { href: string; variant?: Variant; size?: 'sm' | 'md' | 'lg'; icon?: ReactNode; children: ReactNode }) {
  return (
    <a href={href} className={`btn btn--${variant} btn--${size}`}>
      {icon}
      <span className="btn__label">{children}</span>
    </a>
  )
}
