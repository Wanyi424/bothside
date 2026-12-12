import { motion } from 'motion/react'
import { useLayoutEffect, useRef, useState, type InputHTMLAttributes, type ReactNode } from 'react'
import { IconX } from './icons'

export function Field({ label, hint, error, children }: { label: ReactNode; hint?: ReactNode; error?: string; children: ReactNode }) {
  return (
    <label className={`field ${error ? 'field--error' : ''}`}>
      <span className="field__label">{label}</span>
      {children}
      {error ? <span className="field__error">{error}</span> : hint && <span className="field__hint">{hint}</span>}
    </label>
  )
}

export function Input({ mono, className, ...rest }: InputHTMLAttributes<HTMLInputElement> & { mono?: boolean }) {
  return <input {...rest} className={`input ${mono ? 'mono' : ''} ${className ?? ''}`} />
}

// Switch 是开关。滑块只在开关状态变化时移动（用 CSS 过渡），页面其他地方变动不会带动它。
export function Switch({ checked, onChange, disabled, label }: { checked: boolean; onChange: (v: boolean) => void; disabled?: boolean; label: string }) {
  return (
    <button type="button" role="switch" aria-checked={checked} aria-label={label} disabled={disabled} className={`switch ${checked ? 'is-on' : ''}`} onClick={() => onChange(!checked)}>
      <span className="switch__knob" />
    </button>
  )
}

export function Checkbox({ checked, onChange, label, description }: { checked: boolean; onChange: (v: boolean) => void; label: ReactNode; description?: ReactNode }) {
  return (
    <label className="check">
      <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} />
      <span className="check__box" aria-hidden="true">
        <svg viewBox="0 0 16 16">
          <path d="M3.5 8.5l3 3 6-7" />
        </svg>
      </span>
      <span className="check__text">
        <span className="check__label">{label}</span>
        {description && <span className="check__desc">{description}</span>}
      </span>
    </label>
  )
}

// Segmented 是几个选项排成一排、只能选一个。选中的底块按选项在控件里的相对位置移动（CSS 过渡），
// 所以只有切换选项时才会滑动，页面上下移动时不会自己动。
export function Segmented<T extends string>({ value, options, onChange, disabled }: { value: T; options: { value: T; label: ReactNode }[]; onChange: (v: T) => void; disabled?: boolean }) {
  const box = useRef<HTMLDivElement>(null)
  const [thumb, setThumb] = useState<{ x: number; w: number; animate: boolean } | null>(null)
  const measure = (animate: boolean) => {
    const el = box.current?.querySelector<HTMLButtonElement>('.seg__item.is-active')
    if (el) setThumb({ x: el.offsetLeft, w: el.offsetWidth, animate })
  }
  useLayoutEffect(() => measure(true), [value, options.length])
  // 字体加载完、窗口变化时选项宽度会变，这时直接对齐，不播放滑动。
  useLayoutEffect(() => {
    const ro = new ResizeObserver(() => measure(false))
    if (box.current) ro.observe(box.current)
    return () => ro.disconnect()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])
  return (
    <div ref={box} className={`seg ${disabled ? 'is-disabled' : ''}`} role="radiogroup">
      {thumb && <span className={`seg__thumb ${thumb.animate ? '' : 'is-instant'}`} style={{ transform: `translateX(${thumb.x}px)`, width: thumb.w }} />}
      {options.map((o) => (
        <button key={o.value} type="button" role="radio" aria-checked={value === o.value} disabled={disabled} className={`seg__item ${value === o.value ? 'is-active' : ''}`} onClick={() => onChange(o.value)}>
          <span className="seg__label">{o.label}</span>
        </button>
      ))}
    </div>
  )
}

// TagInput 编辑一组短文本（忽略规则）：输入后按回车添加，点 × 删除。
export function TagInput({ value, onChange, placeholder }: { value: string[]; onChange: (v: string[]) => void; placeholder?: string }) {
  const [draft, setDraft] = useState('')
  const add = () => {
    const parts = draft
      .split(/[\n,，]/)
      .map((s) => s.trim())
      .filter(Boolean)
    if (parts.length === 0) return
    onChange([...value, ...parts.filter((p) => !value.includes(p))])
    setDraft('')
  }
  return (
    <div className="tags">
      {value.map((t) => (
        <motion.span key={t} className="tag mono" initial={{ opacity: 0, scale: 0.85 }} animate={{ opacity: 1, scale: 1 }} transition={{ duration: 0.16 }}>
          {t}
          <button type="button" aria-label={`删除 ${t}`} onClick={() => onChange(value.filter((v) => v !== t))}>
            <IconX size={12} />
          </button>
        </motion.span>
      ))}
      <input
        className="tags__input mono"
        value={draft}
        placeholder={value.length === 0 ? placeholder : '继续添加…'}
        onChange={(e) => setDraft(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault()
            add()
          }
          if (e.key === 'Backspace' && draft === '' && value.length > 0) onChange(value.slice(0, -1))
        }}
        onBlur={add}
      />
    </div>
  )
}
