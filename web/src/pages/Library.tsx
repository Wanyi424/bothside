import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties } from 'react'
import { motion, AnimatePresence } from 'motion/react'
import {
  Check,
  Plus,
  Search,
  X,
  Pause,
  CircleAlert,
  RefreshCw,
  ListFilter,
  CircleCheck,
  TriangleAlert,
  Layers,
  SquareTerminal,
} from 'lucide-react'
import type { SessionView } from '../api'
import { stats, shareStatus, needsAttention, shareKey, displayName, shortMode } from '../status'
import { deviceName, oneWay, hostFor } from '../endpoints'
import { IconButton, Menu, Button, Platform } from '../ui/controls'
import { progress } from '../transfers'
import { useData } from '../panel'
import { useT } from '../i18n'
import { activity } from '../i18n/activity'
import { glide } from './art'
import { categories, Cover, useMarks } from './Marks'

type Props = {
  shares: SessionView[]
  selected: SessionView | undefined
  select: (v: SessionView) => void
  add: () => void
  scope: string
}

function Status({ v, scope }: { v: SessionView; scope: string }) {
  const t = useT()
  const { settings, shares } = useData()
  const multi =
    !scope && shares.some((t) => t.alpha.deviceId !== v.alpha.deviceId || t.beta.deviceId !== v.beta.deviceId)
  const target = v.beta.os === 'windows' && v.alpha.os !== 'windows' ? v.alpha : v.beta
  const device =
    target.os === 'windows'
      ? v.alpha.path.slice(0, 2) + (oneWay(v.mode) ? ' → ' : ' ⇄ ') + v.beta.path.slice(0, 2)
      : deviceName(settings?.devices ?? [], target)
  const status = shareStatus(v)
  const ratio = progress(v)
  return (
    <div className="sleeve-status">
      {status.kind === 'active' ? (
        <span className="dancing-bars" aria-hidden="true">
          <i />
          <i />
          <i />
          <i />
          <i />
        </span>
      ) : status.kind === 'ok' ? (
        <CircleCheck size={15} />
      ) : status.kind === 'paused' ? (
        <Pause size={14} fill="currentColor" />
      ) : (
        <TriangleAlert size={15} />
      )}
      <span>
        {status.kind === 'active' ? t(activity, 'syncing') : status.text}
        {ratio !== null && <b className="share-pct"> {ratio.percent}%</b>}
      </span>
      {(multi || !v.managed) && (
        <span className="sleeve-target" title={device}>
          {!v.managed ? <SquareTerminal size={14} /> : <Platform side={target.os} size={13} />}
          <span className="ellipsis">{device}</span>
        </span>
      )}
    </div>
  )
}

export function Library({ shares, selected, select, add, scope }: Props) {
  const t = useT()
  const { kind } = useMarks()
  const { settings, overview } = useData()
  const scoped=hostFor(settings?.devices??[],scope)
  const disconnected=scoped?.online===false
  const devices = settings?.devices ?? []
  const selectedKey = selected && shareKey(selected)
  const [search, setSearch] = useState(false)
  const [query, setQuery] = useState('')
  const [filter, setFilter] = useState('all')
  const field = useRef<HTMLInputElement>(null)
  const box = useRef<HTMLDivElement>(null)
  const swiping = useRef(false)
  const firstDisplay = useRef(true)
  const show = () => {
    setSearch(true)
    requestAnimationFrame(() => field.current?.focus())
  }
  const reset = () => {
    setQuery('')
    setSearch(false)
    setFilter('all')
  }
  const filters = [
    { id: 'all', name: t(activity, 'allStates'), icon: Layers, check: () => true },
    { id: 'problems', name: t(activity, 'needsAttention'), icon: CircleAlert, check: needsAttention },
    { id: 'sync', name: t(activity, 'syncing'), icon: RefreshCw, check: (v: SessionView) => v.state === 'syncing' },
    { id: 'done', name: t(activity, 'synced'), icon: Check, check: (v: SessionView) => v.state === 'synced' },
    { id: 'paused', name: t(activity, 'paused'), icon: Pause, check: (v: SessionView) => v.paused },
  ]
  const activeFilter = filters.find((f) => f.id === filter) ?? filters[0]
  const results = shares.filter(
    (v) =>
      activeFilter.check(v) &&
      [
        v.name,
        v.alpha.path,
        v.beta.path,
        deviceName(devices, v.alpha),
        deviceName(devices, v.beta),
        v.alpha.host,
        v.beta.host,
      ]
        .join(' ')
        .toLowerCase()
        .includes(query.trim().toLowerCase()),
  )
  const selectRelative = (dir: number) => {
    const i = results.findIndex((s) => shareKey(s) === selectedKey)
    const v = results[i < 0 ? 0 : (i + dir + results.length) % results.length]
    if (v) {
      select(v)
      box.current
        ?.querySelector<HTMLElement>('[data-id="' + CSS.escape(shareKey(v)) + '"]')
        ?.focus({ preventScroll: true })
    }
  }
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (
        e.defaultPrevented ||
        document.querySelector('dialog[open],.menu') ||
        e.target instanceof HTMLInputElement ||
        e.target instanceof HTMLTextAreaElement
      )
        return
      const mobile = matchMedia('(max-width:780px)').matches
      if (e.key === '/' || ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k')) {
        e.preventDefault()
        show()
        return
      }
      if (e.ctrlKey || e.metaKey || e.altKey) return
      if (e.key === 'Escape' && (search || filter !== 'all')) reset()
      if (['ArrowUp', 'ArrowDown'].includes(e.key) || (mobile && ['ArrowLeft', 'ArrowRight'].includes(e.key))) {
        e.preventDefault()
        selectRelative(e.key === 'ArrowDown' || e.key === 'ArrowRight' ? 1 : -1)
      }
    }
    window.addEventListener('keydown', key)
    return () => window.removeEventListener('keydown', key)
  })
  useLayoutEffect(() => {
    const el = box.current?.querySelector<HTMLElement>('[data-selected=true]')
    if (!el) return
    const container = box.current!,
      start = container.getBoundingClientRect()
    const b = el.getBoundingClientRect()
    // 切换设备会重新挂载任务栏。初次恢复位置不从第一个任务滚过来，避免和正在开始的手势争用滚动。
    const motion = firstDisplay.current || matchMedia('(prefers-reduced-motion:reduce)').matches ? 'instant' : 'smooth'
    firstDisplay.current = false
    if (matchMedia('(max-width:780px)').matches) {
      swiping.current = false
      container.scrollTo({
        left: el.offsetLeft - parseFloat(getComputedStyle(container).paddingLeft),
        behavior: motion,
      })
    } else if (b.top < start.top + 4 || b.bottom > start.bottom - 60) {
      const delta = b.top < start.top ? b.top - start.top : b.bottom - start.bottom + 12
      if (container.scrollHeight > container.clientHeight + 10) container.scrollBy({ top: delta, behavior: motion })
    }
  }, [selectedKey])
  useEffect(() => {
    const el = box.current
    if (!el) return
    const end = () => {
      if (!swiping.current || !matchMedia('(max-width:780px)').matches) return
      swiping.current = false
      const left = el.scrollLeft + parseFloat(getComputedStyle(el).paddingLeft)
      const cards = [...el.querySelectorAll<HTMLElement>('.sleeve')]
      const nearest = cards.sort((a, b) => Math.abs(a.offsetLeft - left) - Math.abs(b.offsetLeft - left))[0]
      const next = results.find((v) => shareKey(v) === nearest?.dataset.id)
      if (next && shareKey(next) !== selectedKey) select(next)
    }
    el.addEventListener('scrollend', end)
    return () => el.removeEventListener('scrollend', end)
  })
  const rows = results.map((v) => (selectedKey === shareKey(v) ? 'var(--tall)' : 'var(--short)')).join(' ')
  return (
    <section className="library" aria-label={t(activity, 'syncs')}>
      <div className="shelf-head">
        <AnimatePresence mode="popLayout" initial={false}>
          {search ? (
            <motion.div
              className="shelf-search"
              key="search"
              initial={{ opacity: 0, x: -14 }}
              animate={{ opacity: 1, x: 0 }}
              exit={{ opacity: 0, x: -10 }}
              transition={glide}
            >
              <Search size={17} />
              <input
                ref={field}
                value={query}
                aria-label={t(activity, 'searchSyncs')}
                placeholder={t(activity, 'searchSyncsPlaceholder')}
                onChange={(e) => setQuery(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Escape') reset()
                  if (e.key === 'Enter' && !e.nativeEvent.isComposing && results.length) {
                    select(results[0])
                    reset()
                  }
                }}
              />
              <IconButton icon={X} size={15} label={t(activity, 'closeSearch')} onClick={reset} />
            </motion.div>
          ) : (
            <motion.div
              key="title"
              className="shelf-heading"
              initial={{ opacity: 0, x: 14 }}
              animate={{ opacity: 1, x: 0 }}
              exit={{ opacity: 0, x: 10 }}
              transition={glide}
            >
              <h1 className="ellipsis">
                <span>{activeFilter.id === 'all' ? t(activity, 'syncs') : activeFilter.name}</span>
                <span className="short-heading">
                  {activeFilter.id === 'all'
                    ? t(activity, 'compactSyncs')
                    : activeFilter.id === 'problems'
                      ? t(activity, 'issues')
                      : activeFilter.name}
                </span>
              </h1>
              <span>{results.length}</span>
              <IconButton label={t(activity, 'searchSyncsKey')} icon={Search} onClick={show} />
            </motion.div>
          )}
        </AnimatePresence>
        <Menu
          label={t(activity, 'filterSyncs')}
          popupClass="task-filter"
          icon={ListFilter}
          active={activeFilter.id !== 'all'}
          items={filters.map((f) => ({
            text: f.name,
            icon: f.icon,
            checked: f.id === activeFilter.id,
            extra: <small>{shares.filter(f.check).length}</small>,
            onPick: () => {
              setFilter(f.id)
              const next = shares.find(f.check)
              if (next && !results.find((v) => shareKey(v) === selectedKey && f.check(v))) select(next)
            },
          }))}
        />
        <button
          className="new-folder"
          type="button"
          onClick={add}
          title={
            scoped?.external
              ? t(activity, 'addDeviceFirst')
              : disconnected
                ? t(activity, 'deviceOffline')
                : t(activity, 'newSync')
          }
          aria-label={t(activity, 'newSync')}
          disabled={scoped?.external||disconnected||overview?.syncService.state!=='ok'}
        >
          <Plus size={19} />
          <span>{t(activity, 'newSync')}</span>
        </button>
      </div>
      <div
        className="pile"
        ref={box}
        onPointerDown={(event) => {
          swiping.current = event.pointerType !== 'touch'
        }}
        onTouchMove={() => {
          swiping.current = true
        }}
        onWheel={(e) => {
          if (Math.abs(e.deltaX) > Math.abs(e.deltaY)) swiping.current = true
        }}
        style={{ '--rows': rows || 'auto' } as CSSProperties}
      >
        {results.map((v, i) => {
          const chosen = selectedKey === shareKey(v)
          const color = categories[kind(v)].hue
          return (
            <button
              key={shareKey(v)}
              data-id={shareKey(v)}
              data-selected={chosen}
              aria-pressed={chosen}
              data-playing={v.state === 'syncing'}
              className={'sleeve ' + color}
              type="button"
              onClick={() => {
                swiping.current = false
                select(v)
              }}
              style={{ '--index': i } as CSSProperties}
            >
              <Cover v={v} />
              <div className="jacket-copy">
                <b title={displayName(v)}>{displayName(v)}</b>
                <div className="jacket-stats">
                  <span>{v.missing || v.paused ? shortMode(v) : stats(v.alpha)}</span>
                  <span>{shortMode(v)}</span>
                </div>
                <Status v={v} scope={scope} />
              </div>
            </button>
          )
        })}
        {!results.length && (
          <div className="no-shares">
            <p>{t(activity, 'noMatchingSyncs')}</p>
            <Button small onClick={reset}>
              {t(activity, 'viewAll')}
            </Button>
          </div>
        )}
      </div>
    </section>
  )
}
