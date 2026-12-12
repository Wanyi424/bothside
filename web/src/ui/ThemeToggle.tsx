import { AnimatePresence, motion } from 'motion/react'
import { setTheme, useResolvedTheme, useTheme } from '../theme'
import { IconMoon, IconSun } from './icons'

// ThemeToggle 在浅色和深色之间切换（"跟随系统"在设置页里选）。
export function ThemeToggle() {
  const pref = useTheme()
  const dark = useResolvedTheme() === 'dark'
  return (
    <button
      type="button"
      className="theme-toggle"
      aria-label={dark ? '切换到浅色' : '切换到深色'}
      data-tip={pref === 'system' ? `跟随系统（现在是${dark ? '深色' : '浅色'}）` : dark ? '切换到浅色' : '切换到深色'}
      onClick={() => setTheme(dark ? 'light' : 'dark')}
    >
      <AnimatePresence mode="wait" initial={false}>
        <motion.span
          key={dark ? 'moon' : 'sun'}
          className="theme-toggle__icon"
          initial={{ rotate: -90, scale: 0.4, opacity: 0 }}
          animate={{ rotate: 0, scale: 1, opacity: 1 }}
          exit={{ rotate: 90, scale: 0.4, opacity: 0 }}
          transition={{ type: 'spring', stiffness: 500, damping: 30 }}
        >
          {dark ? <IconMoon size={17} /> : <IconSun size={17} />}
        </motion.span>
      </AnimatePresence>
    </button>
  )
}
