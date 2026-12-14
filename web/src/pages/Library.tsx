import { useEffect, useRef, useState, type CSSProperties } from 'react'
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
} from 'lucide-react'
import type { SessionView } from '../api'
import { stats, shareStatus, needsAttention, shareKey, displayName, shortMode } from '../status'
import { IconButton, Menu, Button } from '../ui/controls'
import { progress } from '../transfers'
import { useData } from '../panel'
import { glide } from './art'
import { categories, Cover, useMarks } from './Marks'

type Props = {
  shares: SessionView[]
  selected: SessionView | undefined
  select: (v: SessionView) => void
  add: () => void
}

function Status({ v }: { v: SessionView }) {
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
        {status.kind === 'active' ? '同步中' : status.text}
        {ratio !== null && <b className="share-pct">{ratio.percent}%</b>}
      </span>
    </div>
  )
}

export function Library({ shares, selected, select, add }: Props) {
  const { kind } = useMarks()
  const { session } = useData()
  const selectedKey = selected && shareKey(selected)
  const [search, setSearch] = useState(false)
  const [query, setQuery] = useState('')
  const [filter, setFilter] = useState('all')
  const field = useRef<HTMLInputElement>(null)
  const box = useRef<HTMLDivElement>(null)
  const swiping = useRef(false)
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
    { id: 'all', name: '全部共享', icon: Layers, check: () => true },
    { id: 'problems', name: '待处理', icon: CircleAlert, check: needsAttention },
    { id: 'sync', name: '同步中', icon: RefreshCw, check: (v: SessionView) => v.state === 'syncing' },
    { id: 'done', name: '已同步', icon: Check, check: (v: SessionView) => v.state === 'synced' },
    { id: 'paused', name: '已暂停', icon: Pause, check: (v: SessionView) => v.paused },
  ]
  const activeFilter = filters.find((f) => f.id === filter)!
  const results = shares.filter(
    (v) =>
      activeFilter.check(v) &&
      [v.name, v.alpha.path, v.beta.path].join(' ').toLowerCase().includes(query.trim().toLowerCase()),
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
  useEffect(() => {
    const el = box.current?.querySelector<HTMLElement>('[data-selected=true]')
    if (!el) return
    const container = box.current!,
      start = container.getBoundingClientRect()
    const b = el.getBoundingClientRect()
    const motion = matchMedia('(prefers-reduced-motion:reduce)').matches ? 'instant' : 'smooth'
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
    <section className="library" aria-label="共享目录">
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
                aria-label="搜索共享"
                placeholder="搜索名称或路径"
                onChange={(e) => setQuery(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Escape') reset()
                  if (e.key === 'Enter' && !e.nativeEvent.isComposing && results.length) {
                    select(results[0])
                    reset()
                  }
                }}
              />
              <IconButton icon={X} size={15} label="关闭搜索" onClick={reset} />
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
              <h1>{filter === 'all' ? '共享目录' : activeFilter.name}</h1>
              <span>{results.length}</span>
              <IconButton label="搜索共享 (/)" icon={Search} onClick={show} />
            </motion.div>
          )}
        </AnimatePresence>
        <Menu
          label="筛选共享"
          icon={ListFilter}
          active={filter !== 'all'}
          items={filters.map((f) => ({
            text: f.name,
            icon: f.icon,
            checked: f.id === filter,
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
          title="添加共享"
          aria-label="添加共享"
          disabled={!session.setupDone}
        >
          <Plus size={19} />
          <span>添加共享</span>
        </button>
      </div>
      <div
        className="pile"
        ref={box}
        onPointerDown={() => {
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
                <Status v={v} />
              </div>
            </button>
          )
        })}
        {!results.length && (
          <div className="no-shares">
            <p>没有匹配的目录</p>
            <Button small onClick={reset}>
              查看全部
            </Button>
          </div>
        )}
      </div>
    </section>
  )
}
