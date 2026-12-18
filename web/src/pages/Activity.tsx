import { useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent } from 'react'
import { AnimatePresence, motion, useReducedMotion } from 'motion/react'
import {
  Cable,
  Check,
  ChevronRight,
  CircleAlert,
  Clock3,
  FolderSync,
  History,
  LoaderCircle,
  Pause,
  Search,
  Server,
  Settings2,
  X,
} from 'lucide-react'
import { Dialog, IconButton, Button } from '../ui/controls'
import { useUI, useData, errorText } from '../panel'
import { formatClock } from '../format'
import { api, type SessionView } from '../api'
import { shareKey, displayName } from '../status'
import { useOp } from '../ops/useOp'
import { direction } from '../transfers'
import { categories, Emblem, useMarks } from './Marks'
import { duration, getTasks, label, pct, timeCost, timeGroup, type Task } from './tasks'
import { Execution } from './Execution'
import { Transfer } from './Transfer'
import { spring } from './art'
import { useT } from '../i18n'
import { activity } from '../i18n/activity'

type Scope = 'all' | 'running' | 'failed'
function useOutputSearch(key: string) {
  const [found, setFound] = useState<{ term: string; ids: Set<string>; error?: string }>()
  useEffect(() => {
    if (!key) {
      setFound(undefined)
      return
    }
    let active = true
    const timer = window.setTimeout(async () => {
      try {
        const { ops } = await api.ops(key)
        if (active) setFound({ term: key, ids: new Set(ops.map((o) => o.id)) })
      } catch (e) {
        if (active) setFound({ term: key, ids: new Set(), error: errorText(e) })
      }
    }, 200)
    return () => {
      active = false
      clearTimeout(timer)
    }
  }, [key])
  return found?.term === key ? found : undefined
}

function match(t: Task, scope: Scope, q: string, ids?: Set<string>) {
  if (scope !== 'all' && t.status !== scope) return false
  if (!q || ids?.has(t.id)) return true
  return [
    t.title,
    t.share?.name,
    label(t.status),
    t.op?.error,
    t.op?.current,
    ...(t.batch?.rows.map((f) => f.path) ?? []),
  ].some((item) => item?.toLowerCase().includes(q))
}

function useTone(t: Task) {
  const { kind } = useMarks()
  return t.share
    ? categories[kind(t.share)].hue
    : t.status === 'failed'
      ? 'tangerine'
      : t.kind === 'check'
        ? 'network'
        : 'plain'
}
function TaskAvatar({ task: t }: { task: Task }) {
  const { kind } = useMarks()
  const Icon =
    t.kind === 'check'
      ? Cable
      : t.kind === 'daemon'
        ? Server
        : t.kind === 'settings' || t.kind === 'shell'
          ? Settings2
          : FolderSync
  return (
    <span className={'mark-swatch jr-avatar ' + (!t.share ? 'system-icon' : '')}>
      {t.share ? <Emblem type={kind(t.share)} /> : <Icon size={18} />}
    </span>
  )
}

function Item({ task: t, active, select }: { task: Task; active: boolean; select: () => void }) {
  const tr = useT()
  const tone = useTone(t)
  const b = t.batch
  const target = b && t.share ? direction(t.share, b.receiver).to.label : ''
  const second = b
    ? b.stage
      ? tr(activity, 'sendingTo', { name: target, pct: pct(b.stage) })
      : target +
        ' · ' +
        (t.status === 'paused' ? tr(activity, 'paused') : formatClock(t.startedAt))
    : t.op?.status === 'running'
      ? t.op.current || tr(activity, 'starting')
      : t.op
        ? formatClock(t.op.startedAt) +
          ' · ' +
          (t.status === 'failed' ? tr(activity, 'scopeFailed') + ' · ' : '') +
          timeCost(duration(t.op.startedAt, t.op.finishedAt))
        : ''
  const Indicator =
    t.status === 'running'
      ? LoaderCircle
      : t.status === 'failed'
        ? CircleAlert
        : t.status === 'paused'
          ? Pause
          : t.status === 'recorded'
            ? Clock3
            : t.status === 'succeeded'
              ? Check
              : X
  return (
    <button
      type="button"
      className={'jr-item ' + tone}
      onClick={select}
      aria-current={active ? 'true' : undefined}
      data-status={t.status}
      aria-label={tr(activity, 'taskLabel', { title: t.title, second })}
      data-job={t.id}
    >
      {active && <motion.span className="jr-selected" layoutId="jr-highlight" transition={spring} />}
      <TaskAvatar task={t} />
      <span className="jr-key">
        <strong className="ellipsis" title={t.title}>
          {t.title}
        </strong>
        <small className="ellipsis">{second}</small>
      </span>
      <Indicator size={15} className={'jr-item-state ' + (t.status === 'running' ? 'spin' : '')} />
      <ChevronRight size={14} className="jr-chevron" />
    </button>
  )
}

function Detail({ task: t, retry, jump }: { task: Task; retry: () => void; jump: (v: SessionView) => void }) {
  const tr = useT()
  const { testing } = useData()
  const { op, error } = useOp(t.op?.id)
  const tone = useTone(t)
  const show = () => {
    if (t.share) jump(t.share)
  }
  return (
    <div className={'jr-content ' + tone} data-status={t.status}>
      {t.batch && t.share ? (
        <Transfer v={t.share} batch={t.batch} jump={show} />
      ) : op ? (
        <Execution task={t} op={op} retry={retry} jump={show} testing={testing} />
      ) : (
        <div className="jr-empty" role="status">
          {error || tr(activity, 'loadingRun')}
        </div>
      )}
    </div>
  )
}

type BoardProps = { initial: string; remember: (id: string) => void; jump: (v: SessionView) => void }
function Journal({ initial, remember, jump }: BoardProps) {
  const t = useT()
  const { run, closeActivity } = useUI()
  const { shares, ops, files } = useData()
  const reduce = useReducedMotion()
  const [targetId, setTargetId] = useState(initial.startsWith('share:') ? initial.slice(6) : '')
  const folder = shares.find((v) => shareKey(v) === targetId)
  const all = getTasks(shares, ops, files)
  const tasks = folder ? all.filter((t) => t.share === folder) : all
  const [scope, filter] = useState<Scope>('all')
  const [query, setQuery] = useState('')
  const [searching, setSearching] = useState(false)
  const [picked, setPicked] = useState((folder ? '' : initial) || tasks[0]?.id || '')
  const [dir, direction] = useState(1)
  const [failure, setFailure] = useState('')
  const list = useRef<HTMLDivElement>(null)
  const input = useRef<HTMLInputElement>(null)
  const target = useRef<SessionView | null>(null)
  const key = query.trim().toLowerCase()
  const found = useOutputSearch(key)
  const visible = tasks.filter((row) => match(row, scope, key, found?.ids))
  const current = visible.find((t) => t.id === picked) ?? visible[0]
  const active = current?.id
  const scopes: { key: Scope; name: string }[] = [
    { key: 'all', name: t(activity, 'scopeAll') },
    { key: 'running', name: t(activity, 'scopeRunning') },
    { key: 'failed', name: t(activity, 'scopeFailed') },
  ]
  function pick(id: string) {
    const i = tasks.findIndex((t) => t.id === id)
    const prev = tasks.findIndex((t) => t.id === active)
    direction(i < prev ? -1 : 1)
    setPicked(id)
  }
  const search = (value: boolean) => {
    setSearching(value)
    if (!value) {
      setQuery('')
      if (active) setPicked(active)
    } else requestAnimationFrame(() => input.current?.focus())
  }
  const reset = () => {
    search(false)
    filter('all')
    setTargetId('')
  }
  const retry = async () => {
    try {
      const opId = await run(() => api.testConnection(current?.op?.deviceId ?? ''), {
        kind: 'check',
        title: t(activity, 'testConnection'),
        quiet: true,
      })
      setFailure('')
      reset()
      direction(-1)
      setPicked(opId)
    } catch (err) {
      setFailure(errorText(err))
    }
  }
  const show = (v: SessionView) => {
    target.current = v
    const dialog = list.current?.closest('dialog')
    if (dialog?.requestClose) dialog.requestClose()
    else {
      closeActivity()
      jump(v)
    }
  }
  useLayoutEffect(() => {
    if (active) remember(active)
    const area = list.current
    const el = area?.querySelector<HTMLElement>('[aria-current=true]')
    if (!area || !el) return
    const horizontal = matchMedia('(max-width:760px)').matches
    const b = el.getBoundingClientRect(),
      container = area.getBoundingClientRect()
    const behavior = reduce ? 'instant' : 'smooth'
    if (horizontal) {
      if (b.left < container.left + 5 || b.right > container.right - 5)
        area.scrollBy({ left: b.left - container.left - 16, behavior })
    } else if (b.top < container.top || b.bottom > container.bottom) {
      area.scrollBy({
        top: b.top < container.top ? b.top - container.top - 26 : b.bottom - container.bottom + 10,
        behavior,
      })
    }
  }, [active, scope, reduce, remember])
  useEffect(() => {
    const keydown = (event: globalThis.KeyboardEvent) => {
      if (event.key === 'Escape' && searching) {
        event.stopPropagation()
        event.preventDefault()
        search(false)
        return
      }
      if (event.target instanceof HTMLInputElement || event.metaKey || event.altKey || event.ctrlKey) return
      if (event.key === '/') {
        event.preventDefault()
        search(true)
      }
      if (!visible.length || (event.target instanceof Element && event.target.closest('.jr-terminal,.jr-queue'))) return
      if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
        event.preventDefault()
        const index = visible.findIndex((t) => t.id === active)
        const next = visible[Math.min(visible.length - 1, Math.max(0, index + (event.key === 'ArrowDown' ? 1 : -1)))]
        pick(next.id)
        list.current
          ?.querySelectorAll<HTMLButtonElement>('.jr-item')
          [visible.indexOf(next)]?.focus({ preventScroll: true })
      }
    }
    document.addEventListener('keydown', keydown, true)
    return () => document.removeEventListener('keydown', keydown, true)
  })
  const stateOfPick = tasks.find((t) => t.id === picked)?.status
  useEffect(() => {
    if (scope === 'running' && stateOfPick && stateOfPick !== 'running') filter('all')
  }, [stateOfPick, scope])
  const handleArrows = (e: KeyboardEvent<HTMLDivElement>) => {
    if (!visible.length || !['ArrowLeft', 'ArrowRight'].includes(e.key)) return
    e.preventDefault()
    const i = visible.findIndex((t) => t.id === active) + (e.key === 'ArrowLeft' ? -1 : 1)
    if (!visible[i]) return
    pick(visible[i].id)
    list.current?.querySelectorAll<HTMLButtonElement>('.jr-item')[i]?.focus({ preventScroll: true })
  }
  const caption = folder ? (
    <button
      className="jr-restrict"
      title={t(activity, 'showAllFolders')}
      aria-label={t(activity, 'clearFolderFilter', { name: displayName(folder) })}
      type="button"
      onClick={() => setTargetId('')}
    >
      <span className="ellipsis">{displayName(folder)}</span>
      <X size={14} />
    </button>
  ) : null
  const tools = (
    <>
      {caption}
      <div className="jr-filters" aria-label={t(activity, 'activityStatus')} role="group">
        {scopes.map((s) => (
          <button
            type="button"
            aria-pressed={s.key === scope}
            data-scope={s.key}
            key={s.key}
            onClick={() => {
              filter(s.key)
              direction(1)
              if (s.key !== 'all' && (!current || current.status !== s.key))
                setPicked(tasks.find((t) => match(t, s.key, key, found?.ids))?.id || '')
            }}
          >
            {s.key === scope && <motion.i layoutId="jr-filter" transition={spring} />}
            {s.name}
            <span>{tasks.filter((t) => match(t, s.key, key, found?.ids)).length}</span>
          </button>
        ))}
      </div>
      <div className="jr-search-slot">
        <AnimatePresence initial={false}>
          {searching && (
            <motion.div
              className="jr-field jr-search"
              initial={{ opacity: 0, x: 16, scaleX: 0.8 }}
              animate={{ opacity: 1, x: 0, scaleX: 1 }}
              exit={{ opacity: 0, x: 15, scaleX: 0.8 }}
              transition={{ duration: 0.22, ease: 'easeOut' }}
            >
              <Search size={16} />
              <input
                ref={input}
                placeholder={t(activity, 'searchActivityPlaceholder')}
                aria-label={t(activity, 'searchActivity')}
                value={query}
                onChange={(e) => setQuery(e.target.value)}
              />
            </motion.div>
          )}
        </AnimatePresence>
        <IconButton
          icon={searching ? X : Search}
          size={18}
          label={searching ? t(activity, 'closeSearch') : t(activity, 'searchActivityKey')}
          onClick={() => search(!searching)}
        />
      </div>
    </>
  )
  return (
    <Dialog
      className={'journal' + (folder ? ' restricted' : '') + (searching ? ' jr-searching' : '')}
      title={
        <>
          <History size={21} />
          {t(activity, 'title')}
        </>
      }
      label={t(activity, 'title')}
      variant="drawer"
      actions={tools}
      onClose={() => {
        closeActivity()
        if (target.current) jump(target.current)
      }}
    >
      <div className="jr-workspace" data-empty={!current}>
        {current ? (
          <>
            <div className="jr-sidebar" ref={list} role="navigation" aria-label={t(activity, 'activityList')} onKeyDown={handleArrows}>
              {visible.map((task, i) => {
                const group = timeGroup(task)
                return (
                  <div key={task.id} className="jr-list-unit">
                    {(!i || timeGroup(visible[i - 1]) !== group) && <h3>{group}</h3>}
                    <Item task={task} active={task.id === active} select={() => pick(task.id)} />
                  </div>
                )
              })}
            </div>
            <div className="jr-detail">
              {(failure || found?.error) && (
                <p role="alert" className="error-line">
                  {failure || found?.error}
                </p>
              )}
              <AnimatePresence mode="sync" custom={dir} initial={false}>
                <motion.div
                  key={current.id}
                  className="jr-viewport"
                  custom={dir}
                  variants={{
                    enter: (d: number) => ({ opacity: 0, y: d * (reduce ? 0 : 15) }),
                    steady: {
                      opacity: 1,
                      y: 0,
                      transition: { duration: 0.33, delay: 0.06, ease: [0.16, 0.85, 0.25, 1] },
                    },
                    leave: (d: number) => ({
                      opacity: 0,
                      y: -d * (reduce ? 0 : 12),
                      pointerEvents: 'none',
                      transition: { duration: 0.115 },
                    }),
                  }}
                  initial="enter"
                  animate="steady"
                  exit="leave"
                >
                  <Detail task={current} retry={retry} jump={show} />
                </motion.div>
              </AnimatePresence>
            </div>
          </>
        ) : (
          <div className="jr-empty">
            <Clock3 size={26} />
            <span>
              {key
                ? !found
                  ? t(activity, 'searching')
                  : found.error || t(activity, 'noMatch')
                : scope === 'running'
                  ? t(activity, 'nothingRunning')
                  : scope === 'failed'
                    ? t(activity, 'noFailures')
                    : t(activity, 'noHistory')}
            </span>
            {!!all.length && (
              <Button small onClick={reset}>
                {t(activity, 'viewAll')}
              </Button>
            )}
          </div>
        )}
      </div>
    </Dialog>
  )
}

export function Activity({ jump }: { jump: (v: SessionView) => void }) {
  const { activity } = useUI()
  const remembered = useRef('')
  if (activity === null) return null
  return (
    <Journal
      key={activity}
      initial={activity || remembered.current}
      remember={(id) => {
        remembered.current = id
      }}
      jump={jump}
    />
  )
}
