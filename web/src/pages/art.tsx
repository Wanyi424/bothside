import { useEffect, useRef } from 'react'
import { useReducedMotion } from 'motion/react'

const range = (n: number) => Array.from({ length: n }, (_, i) => i)
export function Reels({ value, pad = 0 }: { value: number; pad?: number }) {
  const last = useRef(value)
  const reduced = useReducedMotion()
  const text = String(value).padStart(pad, '0')
  const elements = useRef<HTMLSpanElement>(null)
  useEffect(() => {
    const before = String(last.current).padStart(pad, '0')
    last.current = value
    if (reduced || text === before) return
    elements.current?.querySelectorAll<HTMLElement>('.number-reel').forEach((el, i) => {
      const previous = before[before.length - text.length + i]
      const n = Number(text[i])
      if (previous === undefined || +previous === n) return
      const diff = (n - Number(previous) + 10) % 10
      const from = n - (diff > 5 ? diff - 10 : diff)
      el.getAnimations().forEach((animation) => animation.cancel())
      el.animate(
        [
          { transform: `translate3d(0,${(-(from + 10) * 100) / 30}%,0)` },
          { transform: `translate3d(0,${(-(n + 10) * 100) / 30}%,0)` },
        ],
        { duration: 530, delay: i * 18, fill: 'backwards', easing: 'cubic-bezier(.18,.9,.3,1.04)' },
      )
    })
  }, [text, value, pad, reduced])
  return (
    <span className="reels" ref={elements} aria-label={text}>
      {Array.from(text, (digit, i) => (
        <span key={text.length - i} className="number-window" aria-hidden="true">
          <span
            className="number-reel"
            style={{ transform: `translate3d(0,${(-(Number(digit) + 10) * 100) / 30}%,0)` }}
          >
            {range(30).map((j) => (
              <span key={j}>{j % 10}</span>
            ))}
          </span>
        </span>
      ))}
    </span>
  )
}

export const spring = { type: 'spring', stiffness: 395, damping: 35, mass: 0.93 } as const
export const glide = { duration: 0.45, ease: [0.175, 0.85, 0.23, 1] } as const
