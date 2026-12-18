import { History, Sun, Moon, Settings, Languages } from 'lucide-react'
import { flushSync } from 'react-dom'
import {
  animateSingleValue,
  motion,
  AnimatePresence,
  useMotionValue,
  useReducedMotion,
  useTransform,
} from 'motion/react'
import { useData, useUI, type Theme } from '../panel'
import type { ReactNode } from 'react'
import { batches } from '../transfers'
import { define, setLocale, useLocale, useT } from '../i18n'

// 双圆轻回弹，末帧准确落在目标位置。
function wordmarkSpring(t: number) {
  return t >= 1 ? 1 : 1 - Math.exp(-7.4 * t) * (Math.cos(8.55 * t) + (7.4 / 8.55) * Math.sin(8.55 * t))
}

const text = define({
  home: ['bothside 首页', 'bothside home'],
  toLight: ['切换浅色', 'Switch to light mode'],
  toDark: ['切换深色', 'Switch to dark mode'],
  activity: ['活动', 'Activity'],
  activityRunning: ['活动，{n} 个任务进行中', 'Activity, {n} task in progress | Activity, {n} tasks in progress'],
  running: ['{n} 个任务进行中', '{n} task in progress | {n} tasks in progress'],
  settings: ['设置', 'Settings'],
})

// 语言切换：用目标语言标注切换按钮，让看不懂当前界面的用户也能找到入口。
export function LocaleButton() {
  const next = useLocale() === 'en' ? 'zh' : 'en'
  const label = next === 'en' ? 'Switch to English' : '切换到中文'
  return (
    <button
      type="button"
      className="icon-btn locale-button"
      lang={next === 'en' ? 'en' : 'zh-CN'}
      onClick={() => setLocale(next)}
      aria-label={label}
      title={label}
    >
      <Languages size={19} />
    </button>
  )
}

export function Wordmark({ go }: { go?: () => void }) {
  const t = useT()
  const reduce = useReducedMotion()
  const halfGap = useMotionValue(7)
  const opacity = useMotionValue(1)
  const left = useTransform(halfGap, (x) => 20 - x)
  const right = useTransform(halfGap, (x) => 20 + x)
  // 交点始终在 x = 20 上。合拢时沿用原标志的弧线端点，移动时按半径 12 求交点。
  const overlap = useTransform(halfGap, (x) => {
    const h = x === 7 ? 9.75 : Math.sqrt(12 ** 2 - x ** 2)
    return `M20 ${13 - h}A12 12 0 0 1 20 ${13 + h}A12 12 0 0 1 20 ${13 - h}Z`
  })

  function spread(open: boolean) {
    const target = open ? 11 : 7
    const alpha = open ? 0 : 1
    if (reduce) {
      halfGap.jump(target)
      opacity.jump(alpha)
      return
    }
    // 中途反向时，从当前位置接续，并按剩余距离缩短时长。
    const distance = Math.abs(target - halfGap.get()) / 4
    const duration = 0.5 * Math.min(1, Math.max(0.4, Math.sqrt(distance)))
    animateSingleValue(halfGap, target, { duration, ease: wordmarkSpring })
    animateSingleValue(opacity, alpha, { duration: duration / 2, ease: [0.25, 0.1, 0.25, 1] })
  }

  return (
    <button
      className="wordmark"
      onClick={go}
      onPointerEnter={() => spread(true)}
      onPointerLeave={() => spread(false)}
      type="button"
      aria-label={t(text, 'home')}
    >
      <svg width="40" height="26" viewBox="0 0 40 26" aria-hidden="true">
        <motion.circle cx={left} cy="13" r="12" fill="currentColor" />
        <motion.circle cx={right} cy="13" r="12" fill="var(--accent)" opacity=".94" />
        <motion.path d={overlap} fill="var(--paper)" opacity={opacity} />
      </svg>
      <span>bothside</span>
    </button>
  )
}
export function useThemeTransition() {
  const { dark, theme, setTheme } = useUI()
  const reduce = useReducedMotion()
  return (next: Theme, origin: HTMLElement) => {
    if (next === theme) return
    const swap = () => setTheme(next)
    const node = document.documentElement
    const willBeDark = next === 'system' ? matchMedia('(prefers-color-scheme:dark)').matches : next === 'dark'
    if (willBeDark === dark || !document.startViewTransition || reduce) return swap()
    const box = origin.getBoundingClientRect()
    const x = box.left + box.width / 2,
      y = box.top + box.height / 2
    const radius = Math.hypot(Math.max(x, innerWidth - x), Math.max(y, innerHeight - y))
    node.style.setProperty('--theme-from', `circle(0 at ${x}px ${y}px)`)
    node.style.setProperty('--theme-to', `circle(${radius + 6}px at ${x}px ${y}px)`)
    document.startViewTransition(() => flushSync(swap))
  }
}
export function ThemeButton() {
  const { dark } = useUI()
  const t = useT()
  const change = useThemeTransition()
  return (
    <button
      className="icon-btn theme-button"
      onClick={(e) => change(dark ? 'light' : 'dark', e.currentTarget)}
      aria-label={t(text, dark ? 'toLight' : 'toDark')}
      title={t(text, dark ? 'toLight' : 'toDark')}
    >
      <AnimatePresence initial={false} mode="popLayout">
        <motion.span
          key={dark ? 'sun' : 'moon'}
          initial={{ rotate: 110, opacity: 0, scale: 0.45 }}
          animate={{ rotate: 0, opacity: 1, scale: 1 }}
          exit={{ rotate: -110, opacity: 0, scale: 0.4 }}
        >
          {dark ? <Sun size={19} /> : <Moon size={19} />}
        </motion.span>
      </AnimatePresence>
    </button>
  )
}

export function Bridge({ working = false }: { working?: boolean }) {
  return (
    <span className={'bridge' + (working ? ' working' : '')} aria-hidden="true">
      {Array.from({ length: 9 }, (_, i) => (
        <i key={i} style={{ animationDelay: i * 0.095 + 's' }} />
      ))}
    </span>
  )
}

export function Header({
  onSettings,
  reset,
  children,
}: {
  onSettings: () => void
  reset: () => void
  children: ReactNode
}) {
  const { ops, shares } = useData()
  const count = ops.filter((o) => o.status === 'running').length + shares.reduce((n, v) => n + batches(v).length, 0)
  const { openActivity } = useUI()
  const t = useT()
  return (
    <>
      <header className="bar">
        <div className="bar-inner">
          <Wordmark go={reset} />
          {children}
          <div className="nav-tools">
            <button
              type="button"
              className="history"
              onClick={() => openActivity()}
              aria-label={count ? t(text, 'activityRunning', { n: count }) : t(text, 'activity')}
            >
              <History size={18} />
              <span>{t(text, 'activity')}</span>
              {count > 0 && (
                <motion.b
                  className="job-count"
                  key={count}
                  initial={{ opacity: 0, scale: 0.65 }}
                  animate={{ opacity: 1, scale: 1 }}
                  title={t(text, 'running', { n: count })}
                >
                  {count}
                </motion.b>
              )}
            </button>
            <span className="separator" />
            <ThemeButton />
            <LocaleButton />
            <button
              type="button"
              className="icon-btn options"
              onClick={onSettings}
              aria-label={t(text, 'settings')}
              title={t(text, 'settings')}
            >
              <Settings size={19} />
            </button>
          </div>
        </div>
      </header>
    </>
  )
}
