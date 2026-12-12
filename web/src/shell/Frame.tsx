import { AnimatePresence, motion } from 'motion/react'
import { api, type SessionInfo } from '../api'
import { ActivityButton } from '../ops/activity'
import { Connection } from '../pages/Connection'
import { Settings } from '../pages/Settings'
import { ShareDetail } from '../pages/ShareDetail'
import { Bridge } from '../pages/Bridge'
import { href, type Route } from '../route'
import { Logo } from '../ui/display'
import { IconLogout } from '../ui/icons'
import { ThemeToggle } from '../ui/ThemeToggle'

const nav = [
  { page: 'sync', label: '同步' },
  { page: 'connection', label: '连接' },
  { page: 'settings', label: '设置' },
] as const

// Frame 是日常使用的整体框架：顶栏（标志、页面切换、活动、深浅色）+ 内容。
export function Frame({ session, route, onChanged }: { session: SessionInfo; route: Route; onChanged: () => Promise<void> }) {
  const active = route.page === 'share' ? 'sync' : route.page
  const key = route.page === 'share' ? 'share-' + route.id : route.page
  return (
    <div className="frame">
      <header className="topbar">
        <a className="wordmark" href="#/" aria-label="bothside 首页">
          <Logo size={26} />
          <span>bothside</span>
        </a>
        <nav className="tabs" aria-label="页面">
          {nav.map((item) => (
            <a key={item.page} href={href({ page: item.page })} className={`tabs__item ${active === item.page ? 'is-active' : ''}`} aria-current={active === item.page ? 'page' : undefined}>
              {active === item.page && <motion.span layoutId="tab-thumb" className="tabs__thumb" transition={{ type: 'spring', stiffness: 480, damping: 38 }} />}
              <span className="tabs__label">{item.label}</span>
            </a>
          ))}
        </nav>
        <div className="topbar__end">
          {session.remote && (
            <button
              className="remote-badge"
              data-tip="退出登录"
              onClick={async () => {
                await api.logout().catch(() => undefined)
                await onChanged()
              }}
            >
              <span className="remote-badge__dot" />
              Mac 远程
              <IconLogout size={13} />
            </button>
          )}
          <ActivityButton />
          <ThemeToggle />
        </div>
      </header>
      <AnimatePresence mode="wait">
        <motion.main
          key={key}
          className="content"
          initial={{ opacity: 0, y: 10 }}
          animate={{ opacity: 1, y: 0 }}
          exit={{ opacity: 0, y: -6, transition: { duration: 0.12 } }}
          transition={{ type: 'spring', stiffness: 380, damping: 36 }}
        >
          {route.page === 'sync' && <Bridge session={session} />}
          {route.page === 'share' && <ShareDetail id={route.id} session={session} />}
          {route.page === 'connection' && <Connection session={session} />}
          {route.page === 'settings' && <Settings session={session} onChanged={onChanged} />}
        </motion.main>
      </AnimatePresence>
    </div>
  )
}
