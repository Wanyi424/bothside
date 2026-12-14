import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { AnimatePresence } from 'motion/react'
import { CircleAlert, FolderPlus, LoaderCircle, Settings2 } from 'lucide-react'
import { useData, useUI } from '../panel'
import { refreshActive } from '../data'
import type { SessionView } from '../api'
import type { Rules } from '../ui/Rules'
import { Button, Dialog } from '../ui/controls'
import { goTo, type Route } from '../route'
import { shareKey } from '../status'
import { transferKey } from '../transfers'
import { Activity } from './Activity'
import { AddShare } from './AddShare'
import { Header, Bridge } from './Header'
import { Settings } from './Settings'
import { Library } from './Library'
import { Inspector } from './Inspector'
import { categories, Emblem, useMarks } from './Marks'
import { Connection, ServiceButton } from './Connection'

function Advisory() {
  const { session, syncError, overviewError, overview } = useData()
  const service = overview?.syncService
  const issue = !session.setupDone
    ? '请先完成两台电脑的连接设置'
    : service?.action && service.state !== 'ok'
      ? service.text
      : syncError || overviewError || (overview?.devices.state === 'error' ? overview.devices.text : '')
  if (!issue) return null
  return (
    <div role="status" className="advisory">
      <CircleAlert size={17} />
      <span>{issue}</span>
      {!session.setupDone ? (
        <Button small kind="primary" onClick={() => goTo({ page: 'setup' })}>
          继续设置
        </Button>
      ) : service?.action ? (
        <ServiceButton item={service} />
      ) : syncError || overviewError ? (
        <Button small onClick={refreshActive}>
          重试
        </Button>
      ) : (
        <Button small onClick={() => goTo({ page: 'connection' })}>
          查看连接
        </Button>
      )}
    </div>
  )
}

export function Desk({ route }: { route: Route }) {
  const { shares, session, syncError, loading } = useData()
  const { notify } = useUI()
  const [creating, create] = useState(false)
  const [generation, bump] = useState(0)
  const [drafts, setDrafts] = useState<Record<string, Rules>>({})
  const last = useRef<SessionView | undefined>(undefined)
  const [createdName, setCreatedName] = useState('')
  const modal = route.page === 'settings' || route.page === 'connection'
  const targetId = route.page === 'share' ? route.id : modal && last.current ? shareKey(last.current) : ''
  // 重建、接管会更换会话编号。只在原共享两端路径相同时跟随它切换编号。
  const target = shares.find((v) => shareKey(v) === targetId)
  const previous = last.current
  const replacement =
    !target && previous && targetId === shareKey(previous)
      ? shares.find((v) => transferKey(v) === transferKey(previous))
      : undefined
  const selected = target ?? replacement ?? shares[0]
  const { kind } = useMarks()
  const color = selected ? categories[kind(selected)].hue : 'lime'
  useLayoutEffect(() => {
    document.documentElement.dataset.ink = color
  }, [color])

  const choose = useCallback((v: SessionView, replace = false) => {
    goTo({ page: 'share', id: shareKey(v) }, replace)
    if (window.scrollY > 100)
      window.scrollTo({
        top: 0,
        behavior: matchMedia('(prefers-reduced-motion:reduce)').matches ? 'instant' : 'smooth',
      })
  }, [])
  const reset = () => {
    goTo({ page: 'sync' })
    bump((n) => n + 1)
  }
  const created = useCallback((name: string) => {
    setCreatedName(name)
  }, [])

  useEffect(() => {
    if (loading || syncError) return
    const fresh = createdName && shares.find((v) => v.name === createdName && !v.missing)
    if (fresh) {
      setCreatedName('')
      bump((n) => n + 1)
      choose(fresh, true)
      return
    }
    if (!target && route.page === 'share') {
      if (replacement) choose(replacement, true)
      else if (!previous || shareKey(previous) !== targetId) {
        notify('找不到这个共享目录', true)
        goTo({ page: 'sync' }, true)
      }
    }
    if (target || !targetId || replacement) last.current = selected
  }, [
    shares,
    createdName,
    route.page,
    loading,
    syncError,
    selected,
    target,
    previous,
    replacement,
    targetId,
    choose,
    notify,
  ])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (
        e.defaultPrevented ||
        document.querySelector('dialog[open],.menu') ||
        e.target instanceof HTMLInputElement ||
        e.target instanceof HTMLTextAreaElement ||
        e.target instanceof HTMLButtonElement
      )
        return
      if (e.key === 'n' && !e.metaKey && !e.ctrlKey && session.setupDone) create(true)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [session.setupDone])
  const add = () => (session.setupDone ? create(true) : goTo({ page: 'setup' }))
  const close = () => {
    if (window.history.state?.fromDesk) window.history.back()
    else goTo({ page: 'sync' }, true)
  }
  return (
    <>
      <Header onSettings={() => goTo({ page: 'settings' })} pair={route.page === 'connection'} reset={reset} />
      <Advisory />
      {!shares.length ? (
        <main className="first-share">
          {loading ? (
            <div className="loading-state" role="status">
              <LoaderCircle className="spin" size={22} />
              正在读取共享目录
            </div>
          ) : (
            !syncError &&
            session.setupDone && (
              <button className="first-action" type="button" aria-label="添加共享" onClick={add}>
                <span className="first-illustration" aria-hidden="true">
                  <span className="lime">
                    <Emblem type="folder" />
                  </span>
                  <Bridge />
                  <span className="sea">
                    <Emblem type="folder" />
                  </span>
                </span>
                <span className="btn btn-primary">
                  <FolderPlus size={18} />
                  添加第一个共享
                </span>
              </button>
            )
          )}
        </main>
      ) : (
        <main className="desk">
          <Library key={generation} selected={selected} shares={shares} select={choose} add={add} />
          <div className="console">
            <AnimatePresence mode="sync">
              {selected && (
                <Inspector
                  key={shareKey(selected)}
                  v={selected}
                  draft={drafts[shareKey(selected)]}
                  edit={(r) => setDrafts((prev) => ({ ...prev, [shareKey(selected)]: r }))}
                />
              )}
            </AnimatePresence>
          </div>
        </main>
      )}
      {creating && <AddShare onClose={() => create(false)} onCreated={created} />}
      {route.page === 'settings' && (
        <Dialog
          title={
            <>
              <Settings2 size={21} />
              设置
            </>
          }
          label="设置"
          variant="drawer"
          className="preferences"
          onClose={close}
        >
          <Settings />
        </Dialog>
      )}
      {route.page === 'connection' && <Connection close={close} />}
      <Activity
        jump={(v) => {
          create(false)
          bump((n) => n + 1)
          choose(v)
        }}
      />
    </>
  )
}
