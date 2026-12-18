import { lazy, Suspense, useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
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
import { DeviceRail } from './DeviceRail'
import { hostFor, inScope, local } from '../endpoints'
import { Header, Bridge } from './Header'
import { Library } from './Library'
import { Inspector } from './Inspector'
import { categories, Emblem, useMarks } from './Marks'
import { Connection, ServiceButton } from './Connection'
import { useT } from '../i18n'
import { common } from '../i18n/common'
import { activity } from '../i18n/activity'

const AddShare = lazy(() => import('./AddShare').then((m) => ({ default: m.AddShare })))
const Settings = lazy(() => import('./Settings').then((m) => ({ default: m.Settings })))

function Advisory() {
  const t = useT()
  const { syncError, overviewError, overview } = useData()
  const service = overview?.syncService
  const issue = service?.action && service.state !== 'ok' ? service.text : syncError || overviewError
  if (!issue) return null
  return (
    <div role="status" className="advisory">
      <CircleAlert size={17} />
      <span>{issue}</span>
      {service?.action ? (
        <ServiceButton item={service} />
      ) : (
        <Button small onClick={refreshActive}>
          {t(common, 'retry')}
        </Button>
      )}
    </div>
  )
}

export function Desk({ route }: { route: Route }) {
  const t = useT()
  const { shares: allShares, settings, overview, syncError, loading } = useData()
  const devices = settings?.devices ?? [local]
  const { notify } = useUI()
  const [creating, create] = useState<string | null>(null)
  const ready = overview?.syncService.state === 'ok'
  const [generation, bump] = useState(0)
  const [drafts, setDrafts] = useState<Record<string, Rules>>({})
  const last = useRef<SessionView | undefined>(undefined)
  const [createdName, setCreatedName] = useState('')
  const modal = route.page === 'settings' || route.page === 'connection'
  const lastScope = useRef('')
  const memory = useRef(new Map<string, string>())
  const requested = modal
    ? lastScope.current
    : route.page === 'sync' || route.page === 'share'
      ? route.device || ''
      : ''
  const scope = requested && (!settings || hostFor(devices, requested)) ? requested : ''
  const scoped = hostFor(devices, scope)
  const shares = scope ? allShares.filter((v) => inScope(v, scope)) : allShares
  const targetId = route.page === 'share' ? route.id : modal && last.current ? shareKey(last.current) : ''
  // 重建、接管会更换会话编号。只在原共享两端路径相同时跟随它切换编号。
  const target = shares.find((v) => shareKey(v) === targetId)
  const previous = last.current
  const replacement =
    !target && previous && targetId === shareKey(previous)
      ? shares.find((v) => transferKey(v) === transferKey(previous))
      : undefined
  const selected = target ?? replacement ?? shares[0]
  useLayoutEffect(() => {
    if (!modal) {
      lastScope.current = scope
      if (selected) memory.current.set(scope, shareKey(selected))
    }
  }, [scope, selected, modal])
  const { kind } = useMarks()
  const color = selected ? categories[kind(selected)].hue : 'lime'
  useLayoutEffect(() => {
    document.documentElement.dataset.ink = color
  }, [color])

  const choose = useCallback(
    (v: SessionView, replace = false) => {
      const device = inScope(v, scope) ? scope : v.beta.os === 'windows' ? v.alpha.deviceId : v.beta.deviceId
      goTo({ page: 'share', id: shareKey(v), device }, replace)
      if (window.scrollY > 100)
        window.scrollTo({
          top: 0,
          behavior: matchMedia('(prefers-reduced-motion:reduce)').matches ? 'instant' : 'smooth',
        })
    },
    [scope],
  )
  const switchDevice = (id: string) => {
    if (id === scope) {
      if (modal) close()
      return
    }
    const own = allShares.filter((t) => inScope(t, id))
    const previous = own.find((t) => shareKey(t) === memory.current.get(id))
    const next = previous || own.find((t) => t === selected) || own[0]
    const route = next
      ? { page: 'share' as const, id: shareKey(next), device: id }
      : { page: 'sync' as const, device: id }
    goTo(route, modal)
  }
  const reset = () => {
    goTo({ page: 'sync' })
    bump((n) => n + 1)
  }
  const created = useCallback((name: string) => {
    setCreatedName(name)
  }, [])

  useEffect(() => {
    if (loading || syncError) return
    const fresh = createdName && allShares.find((v) => v.name === createdName && !v.missing)
    if (fresh) {
      setCreatedName('')
      bump((n) => n + 1)
      choose(fresh, true)
      return
    }
    if (!target && route.page === 'share') {
      if (requested && !scope && settings) {
        goTo({ page: 'sync' }, true)
        return
      }
      if (replacement) choose(replacement, true)
      else if (!previous || shareKey(previous) !== targetId) {
        notify(t(activity, 'syncNotFound'), true)
        goTo({ page: 'sync' }, true)
      }
    }
    if (target || !targetId || replacement) last.current = selected
  }, [
    shares,
    createdName,
    allShares,
    requested,
    scope,
    settings,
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
    t,
  ])

  const add = useCallback(() => {
    if (!ready) return
    if (scoped && (!scoped.online || scoped.external)) {
      goTo({ page: 'connection', id: scoped.id })
      return
    }
    // 全部任务下沿用当前任务的目标；已限定设备时始终优先使用所选设备。
    create(scope || selected?.beta.deviceId || '')
  }, [ready, scope, scoped, selected?.beta.deviceId])
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (
        e.defaultPrevented ||
        document.querySelector('dialog[open],.menu') ||
        e.target instanceof HTMLInputElement ||
        e.target instanceof HTMLTextAreaElement ||
        (e.target instanceof HTMLButtonElement && !e.target.closest('.device-rail'))
      )
        return
      if (e.key === 'n' && !e.metaKey && !e.ctrlKey) add()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [add])
  const close = () => {
    if (window.history.state?.fromDesk) window.history.back()
    else goTo({ page: 'sync' }, true)
  }
  return (
    <>
      <Header onSettings={() => goTo({ page: 'settings' })} reset={reset}>
        <DeviceRail current={scope} switchDevice={switchDevice} />
      </Header>
      <Advisory />
      {!shares.length ? (
        <main className="first-share" key={scope}>
          {loading ? (
            <div className="loading-state" role="status">
              <LoaderCircle className="spin" size={22} />
              {t(activity, 'loadingSyncs')}
            </div>
          ) : (
            !syncError &&
            ready && (
              <button
                className="first-action"
                type="button"
                aria-label={scoped && !scoped.online ? t(activity, 'checkConnection') : t(activity, 'newSync')}
                onClick={add}
              >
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
                  {scoped ? (
                    <span className="ellipsis">
                      {!scoped.online
                        ? t(activity, 'checkDeviceConnection', { name: scoped.name })
                        : scoped.method === 'local'
                          ? t(activity, 'newLocalSync')
                          : t(activity, 'newSyncWith', { name: scoped.name })}
                    </span>
                  ) : (
                    t(activity, 'firstSync')
                  )}
                </span>
              </button>
            )
          )}
        </main>
      ) : (
        <main className="desk">
          <Library
            key={scope + '-' + generation}
            selected={selected}
            shares={shares}
            select={choose}
            add={add}
            scope={scope}
          />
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
      {creating !== null && (
        <Suspense fallback={null}>
          <AddShare preset={creating} onClose={() => create(null)} onCreated={created} />
        </Suspense>
      )}
      {route.page === 'settings' && (
        <Dialog
          title={
            <>
              <Settings2 size={21} />
              {t(activity, 'settings')}
            </>
          }
          label={t(activity, 'settings')}
          variant="drawer"
          className="preferences"
          onClose={close}
        >
          <Suspense fallback={null}>
            <Settings />
          </Suspense>
        </Dialog>
      )}
      {route.page === 'connection' && (
        <Connection
          active={selected}
          scope={scope}
          switchDevice={switchDevice}
          target={route.id}
          close={close}
          jump={(v) => {
            bump((n) => n + 1)
            choose(v, true)
          }}
          add={(id) => {
            close()
            create(id)
          }}
        />
      )}
      <Activity
        jump={(v) => {
          create(null)
          bump((n) => n + 1)
          choose(v)
        }}
      />
    </>
  )
}
