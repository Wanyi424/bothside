import { ChevronDown, History, Cable, Sun, Moon, Settings, CircleAlert } from 'lucide-react'
import { flushSync } from 'react-dom'
import { animateSingleValue, motion, AnimatePresence, useMotionValue, useReducedMotion, useTransform } from 'motion/react'
import { useData, useUI, type Theme } from '../panel'
import { Platform } from '../ui/controls'
import { connection } from '../status'
import { goTo } from '../route'
import { batches } from '../transfers'

// 双圆轻回弹，末帧准确落在目标位置。
function wordmarkSpring(t: number) {
  return t >= 1 ? 1 : 1 - Math.exp(-7.4 * t) * (Math.cos(8.55 * t) + (7.4 / 8.55) * Math.sin(8.55 * t))
}

export function Wordmark({ go }: { go?: () => void }) {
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
      aria-label="bothside 首页"
    >
      <svg width="40" height="26" viewBox="0 0 40 26" aria-hidden="true">
        <motion.circle cx={left} cy="13" r="12" fill="currentColor" />
        <motion.circle cx={right} cy="13" r="12" fill="var(--accent)" opacity=".94" />
        <motion.path d={overlap} fill="var(--paper)" opacity={opacity} />
      </svg>
      bothside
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
  const change = useThemeTransition()
  return (
    <button
      className="icon-btn theme-button"
      onClick={(e) => change(dark ? 'light' : 'dark', e.currentTarget)}
      aria-label={dark ? '切换浅色' : '切换深色'}
      title={dark ? '切换浅色' : '切换深色'}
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

export function Header({ onSettings, reset, pair }: { onSettings: () => void; reset: () => void; pair: boolean }) {
  const { session, settings, overview, ops, shares, testing, overviewError } = useData()
  const count = ops.filter((o) => o.status === 'running').length + shares.reduce((n, v) => n + batches(v).length, 0)
  const { openActivity } = useUI()
  const open = () => goTo({ page: 'connection' })
  const state = testing
    ? { kind: 'active', text: '正在测试' }
    : overviewError
      ? { kind: 'error', text: overviewError }
      : connection(overview)
  const trouble = state.kind === 'error' || state.kind === 'warning'
  return (
    <>
      <header className="bar">
        <div className="bar-inner">
          <Wordmark go={reset} />
          <button
            className="devices"
            data-state={state.kind}
            type="button"
            onClick={open}
            aria-haspopup="dialog"
            aria-expanded={pair}
            title={state.text + ' · 查看设备连接'}
            aria-description={state.text + '，查看设备连接'}
          >
            <span>
              <Platform side="windows" size={15} />
              <span className="ellipsis">{session.hostname || 'Windows'}</span>
            </span>
            {trouble ? <CircleAlert size={16} className="danger-text" /> : <Bridge working={testing} />}
            <span>
              <Platform side="mac" size={17} />
              <span className="ellipsis">{settings?.mac.tailscale_name || 'Mac'}</span>
              <ChevronDown className="pair-disclosure" size={15} />
            </span>
          </button>
          <div className="nav-tools">
            <button
              className={'icon-btn mobile-pair' + (trouble ? ' danger-text' : '')}
              title={state.text}
              onClick={open}
              aria-label="查看设备连接"
              aria-haspopup="dialog"
              aria-expanded={pair}
            >
              <Cable size={18} />
            </button>
            <button
              type="button"
              className="history"
              onClick={() => openActivity()}
              aria-label={count ? '活动 ' + count + ' 个任务进行中' : '活动'}
            >
              <History size={18} />
              <span>活动</span>
              {count > 0 && (
                <motion.b
                  className="job-count"
                  key={count}
                  initial={{ opacity: 0, scale: 0.65 }}
                  animate={{ opacity: 1, scale: 1 }}
                  title={count + ' 个任务进行中'}
                >
                  {count}
                </motion.b>
              )}
            </button>
            <span className="separator" />
            <ThemeButton />
            <button type="button" className="icon-btn options" onClick={onSettings} aria-label="设置" title="设置">
              <Settings size={19} />
            </button>
          </div>
        </div>
      </header>
    </>
  )
}
