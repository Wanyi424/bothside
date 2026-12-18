import { useLayoutEffect, useRef, useSyncExternalStore, type KeyboardEvent, type CSSProperties } from 'react'
import { AnimatePresence, motion, useReducedMotion } from 'motion/react'
import {
  ArrowLeft,
  ArrowRight,
  ArrowUp,
  ArrowLeftRight,
  ArrowRightLeft,
  ChevronDown,
  Plus,
  Check,
  ChevronRight,
  CircleAlert,
  Eye,
  EyeOff,
  Folder,
  FolderOpen,
  FolderPlus,
  HardDrive,
  Link2,
  LoaderCircle,
  Pencil,
  Search,
  X,
} from 'lucide-react'
import { baseName } from '../format'
import { useData } from '../panel'
import { displayPath, via, oneWay, osName } from '../endpoints'
import type { Folder as FolderInfo } from '../api'
import type { Device, Mode } from '../api'
export type Slot = 'alpha' | 'beta'
type SwitchEndpoint = (slot: Slot, device?: Device) => void
import { IconButton, Platform, Menu } from '../ui/controls'
import { association, type Explorer } from './useExplorer'
import { spring } from './art'

type ExplorerProps = { model: Explorer; other: Explorer; active: boolean; activate: () => void }
function inputKeys(e: KeyboardEvent<HTMLInputElement>, model: Explorer) {
  if (e.nativeEvent.isComposing) return
  if (e.key === 'Escape') {
    e.preventDefault()
    e.stopPropagation()
    model.cancel()
  }
  if (e.key === 'Enter' && model.mode !== 'filter') {
    e.preventDefault()
    model.confirm()
  }
}
function InlineEdit({ model }: { model: Explorer }) {
  const { label, draft, mode, busy } = model
  const create = mode === 'mkdir'
  const input = useRef<HTMLInputElement>(null)
  useLayoutEffect(() => {
    input.current?.focus({ preventScroll: true })
    input.current?.select()
  }, [])
  return (
    <div className="pick-edit">
      {create && <FolderPlus size={17} />}
      <input
        ref={input}
        spellCheck={false}
        autoComplete="off"
        aria-label={label + (create ? ' 新文件夹名称' : ' 输入路径')}
        placeholder={
          create
            ? '新文件夹名称'
            : model.side === 'windows'
              ? 'D:\\Work'
              : model.side === 'docker'
                ? '/app/src'
                : '~/Documents'
        }
        disabled={busy}
        value={draft}
        onKeyDown={(e) => inputKeys(e, model)}
        onChange={(e) => model.change(e.target.value)}
      />
      <IconButton
        icon={busy ? LoaderCircle : Check}
        className={busy ? 'loading' : ''}
        label={label + (create ? ' 确认新建' : ' 前往路径')}
        size={16}
        disabled={busy || !draft.trim()}
        onClick={model.confirm}
      />
      <IconButton icon={X} label={label + ' 取消编辑'} size={15} disabled={busy} onClick={model.cancel} />
    </div>
  )
}

const compact = window.matchMedia('(max-width:720px)')
const trackSize = (onChange: () => void) => {
  compact.addEventListener('change', onChange)
  return () => compact.removeEventListener('change', onChange)
}
const isCompact = () => compact.matches

function Location({
  model: m,
  active,
  activate,
  slot,
  onDevice,
  stacked,
}: Omit<ExplorerProps, 'other'> & { slot: Slot; onDevice: SwitchEndpoint; stacked: boolean }) {
  const { shares, settings, session } = useData()
  const { label, side, picked } = m
  const clash = association(picked, m.device, shares)
  const editing = m.mode === 'path'
  const location = displayPath(picked, m.device)
  const selected = picked && !clash
  const split = location.lastIndexOf(side === 'windows' ? '\\' : '/') + 1
  const edit = () => {
    activate()
    if (!editing) m.edit('path', picked || '')
    else document.querySelector<HTMLInputElement>('.compact-editor input')?.focus()
  }
  const pickPanel = () => {
    if (!active && window.matchMedia('(max-width:720px)').matches) activate()
    else edit()
  }
  const host = m.device.name
  const indicator = (
    <AnimatePresence mode="popLayout" initial={false}>
      {(!!picked || m.busy) && (
        <motion.span
          key={m.busy ? 'busy' : clash ? 'warn' : 'ok'}
          className="pick-indicator"
          initial={{ scale: 0.6, opacity: 0 }}
          animate={{ opacity: 1, scale: 1 }}
          exit={{ scale: 0.65, opacity: 0 }}
          transition={spring}
        >
          {m.busy ? (
            <LoaderCircle className="spin" size={15} />
          ) : clash ? (
            <CircleAlert size={16} />
          ) : (
            <Check size={14} strokeWidth={2.6} />
          )}
        </motion.span>
      )}
    </AnimatePresence>
  )
  const pre = slot === 'alpha' ? '左侧' : '右侧'
  const devices = settings?.devices.filter((d) => !d.external) ?? [m.device]
  return (
    <div
      className={'address ' + (slot === 'beta' ? 'target-right' : 'target-left')}
      data-picked={!!selected}
      data-active={active}
      data-clash={!!clash}
      data-editing={editing}
    >
      <div
        className="address-trigger"
        onClick={(e) => {
          if (e.target === e.currentTarget) pickPanel()
        }}
      >
        <div className="pick-platform">
          <Menu
            label={pre + '切换设备 · ' + host}
            icon={ChevronDown}
            size={15}
            className="endpoint-trigger"
            popupClass="device-menu"
            items={[
              ...devices.map((d) => ({
                text: d.name,
                leading: <Platform side={d.os} />,
                detail: [osName[d.os], via[d.method], d.unchecked ? '待检测' : !d.online ? '离线' : '']
                  .filter(Boolean)
                  .join(' · '),
                checked: d.id === m.device.id,
                disabled: !d.online,
                onPick: () => onDevice(slot, d),
              })),
              ...(session.remote
                ? []
                : [{ text: '添加连接', divider: true, icon: Plus, onPick: () => onDevice(slot) }]),
            ]}
          >
            <Platform side={side} size={side === 'mac' ? 18 : 16} />
            <b className="endpoint-name ellipsis">
              {m.device.id === 'local' ? (
                <>
                  <span className="on-desktop">{host}</span>
                  <span className="on-mobile">本机</span>
                </>
              ) : (
                host
              )}
            </b>
            <span className="pick-host ellipsis">{m.device.id === 'local' ? '本机' : label}</span>
            <span className="change-device">
              切换<span>设备</span>
            </span>
          </Menu>
          {!stacked && indicator}
        </div>
        <div className="path-slot">
          <AnimatePresence mode="sync" initial={false}>
            {editing && !stacked ? (
              <motion.div
                key="input"
                className="path-layer is-input"
                initial={{ opacity: 0, y: 4 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: 3, pointerEvents: 'none' }}
                transition={{ duration: 0.2, ease: [0.18, 0.86, 0.26, 1] }}
              >
                <InlineEdit model={m} />
              </motion.div>
            ) : (
              <motion.div
                key="path"
                className="path-layer"
                initial={{ opacity: 0, y: -3 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -4, pointerEvents: 'none', transition: { duration: 0.1 } }}
                transition={{ duration: 0.17, ease: 'easeOut', delay: 0.055 }}
              >
                <button
                  type="button"
                  className="chosen-path"
                  aria-pressed={active}
                  aria-label={pre + ' · ' + (picked || '选择文件夹')}
                  title={picked || label + ' · ' + host}
                  onClick={pickPanel}
                  disabled={m.busy && active}
                >
                  {stacked && indicator}
                  <AnimatePresence mode="popLayout" initial={false}>
                    <motion.span
                      key={location || 'none'}
                      className={'pick-value' + (picked ? '' : ' none')}
                      initial={{ opacity: 0, y: 6 }}
                      animate={{ opacity: 1, y: 0 }}
                      exit={{ opacity: 0, y: -5 }}
                      transition={{ duration: 0.17, ease: 'easeOut' }}
                    >
                      {picked ? (
                        <bdi>
                          <span className="on-desktop">{location}</span>
                          <span className="path-mobile">
                            {split < location.length && <span>{location.slice(0, split)}</span>}
                            <b>{split === location.length ? location : location.slice(split)}</b>
                          </span>
                        </bdi>
                      ) : (
                        <>
                          <span className="on-desktop">选择或粘贴路径</span>
                          <span className="on-mobile">选择文件夹</span>
                        </>
                      )}
                    </motion.span>
                  </AnimatePresence>
                </button>
                <IconButton
                  label={label + ' 编辑路径'}
                  icon={Pencil}
                  className="edit-location"
                  size={14}
                  onClick={edit}
                />
              </motion.div>
            )}
          </AnimatePresence>
        </div>
      </div>
    </div>
  )
}

export function LocationPair({
  left,
  right,
  side,
  setSide,
  ready,
  working,
  onDevice,
  mode,
  swap,
}: {
  left: Explorer
  right: Explorer
  side: Slot
  setSide: (s: Slot) => void
  ready: boolean
  working: boolean
  onDevice: SwitchEndpoint
  mode: Mode
  swap: () => void
}) {
  const count = Number(!!left.picked) + Number(!!right.picked)
  const stacked = useSyncExternalStore(trackSize, isCompact)
  const current = side === 'alpha' ? left : right
  return (
    <>
      <div className="address-pair" aria-label="同步路径" data-count={count} data-linked={ready}>
        <Location
          slot="alpha"
          stacked={stacked}
          onDevice={onDevice}
          model={left}
          active={side === 'alpha'}
          activate={() => setSide('alpha')}
        />
        <Location
          slot="beta"
          stacked={stacked}
          onDevice={onDevice}
          model={right}
          active={side === 'beta'}
          activate={() => setSide('beta')}
        />
        <button
          type="button"
          className="pair-knot"
          onClick={swap}
          aria-label="交换两端"
          title="交换两端"
          disabled={left.busy || right.busy || left.inEditor || right.inEditor}
        >
          <motion.span
            animate={{ rotate: ready && !oneWay(mode) ? 180 : 0 }}
            transition={{ ...spring, stiffness: 245 }}
          >
            {working ? (
              <LoaderCircle size={19} className="spin" />
            ) : oneWay(mode) ? (
              <ArrowRight size={20} />
            ) : (
              <ArrowLeftRight size={20} />
            )}
          </motion.span>
          <ArrowRightLeft className="knot-swap" size={19} />
        </button>
      </div>
      <AnimatePresence initial={false}>
        {stacked && current.mode === 'path' && (
          <motion.div
            key={side}
            className="compact-editor"
            initial={{ height: 0, opacity: 0, y: -4 }}
            animate={{ height: 'auto', opacity: 1, y: 0 }}
            exit={{ height: 0, opacity: 0, y: -4, pointerEvents: 'none' }}
            transition={{ duration: 0.24, ease: [0.18, 0.86, 0.26, 1] }}
          >
            <InlineEdit model={current} />
          </motion.div>
        )}
      </AnimatePresence>
    </>
  )
}

function Trail({ model: m, other }: Pick<ExplorerProps, 'model' | 'other'>) {
  const { mode, label, busy } = m
  const crumbs = useRef<HTMLElement>(null)
  useLayoutEffect(() => {
    const nav = crumbs.current
    if (nav) nav.scrollLeft = nav.scrollWidth
  }, [m.current, mode])
  if (mode === 'filter')
    return (
      <div className="pick-filter">
        <Search size={16} />
        <input
          autoFocus
          aria-label={label + ' 筛选文件夹'}
          value={m.draft}
          placeholder="筛选文件夹"
          onChange={(e) => m.change(e.target.value)}
          onKeyDown={(e) => {
            inputKeys(e, m)
            if (!e.nativeEvent.isComposing && (e.key === 'Enter' || e.key === 'ArrowDown')) {
              e.preventDefault()
              const item = e.currentTarget
                .closest('.picker-pane')
                ?.querySelector<HTMLButtonElement>('.dir-page:not([inert]) .dir-item')
              if (e.key === 'Enter') item?.click()
              else item?.focus()
            }
          }}
        />
        <IconButton label={label + ' 关闭搜索'} icon={X} onClick={m.cancel} size={16} />
      </div>
    )
  return (
    <div className="pick-tools">
      <HistoryButtons model={m} />
      <IconButton
        label={label + ' 上一级'}
        icon={ArrowUp}
        size={16}
        disabled={!m.canParent || busy}
        onClick={() => m.up(true)}
      />
      <nav ref={crumbs} className="pick-crumbs" aria-label={label + ' 路径'}>
        {m.trail.map((c, i) => {
          const last = i === m.trail.length - 1
          return (
            <span key={c.path}>
              {i > 0 && <ChevronRight size={13} />}
              <button
                type="button"
                disabled={busy}
                onClick={() => (last ? m.useCurrent() : m.visitPath(c.path, 'up', true))}
                aria-current={last ? 'location' : undefined}
                title={last && c.path ? '选用 ' + c.path : c.path || c.name}
              >
                {c.name}
              </button>
            </span>
          )
        })}
      </nav>
      {m.hasHidden && (
        <IconButton
          icon={m.hidden ? EyeOff : Eye}
          size={16}
          label={label + (m.hidden ? ' 隐藏特殊目录' : ' 显示隐藏项')}
          onClick={m.showHidden}
          disabled={busy}
        />
      )}
      <IconButton label={label + ' 搜索'} icon={Search} size={16} disabled={busy} onClick={() => m.edit('filter')} />
      <IconButton
        label={label + ' 新建文件夹'}
        icon={FolderPlus}
        size={17}
        onClick={() => m.mkdir(other.picked)}
        disabled={!m.current || busy}
      />
    </div>
  )
}

type Node = { item: FolderInfo; level: number; isAncestor: boolean; isCurrent: boolean; hasChildren: boolean }
function treeRows(m: Explorer) {
  const rows: Node[] = []
  const query = m.mode === 'filter' ? m.draft.trim().toLowerCase() : ''
  const append = (level: number) => {
    const dir = m.branch[level]
    if (!dir) return
    const open = m.branch[level + 1]
    for (const item of dir.folders) {
      const expanded = item.path === open?.path
      if (!m.hidden && item.hidden && !expanded) continue
      const isCurrent = item.path === m.current
      const ancestor = expanded && !isCurrent
      const showContents = expanded && (!isCurrent || !m.folded)
      const hasChildren = expanded && open.folders.some((f) => !f.hidden || m.hidden)
      if (!query || item.name.toLowerCase().includes(query))
        rows.push({ item, level: query ? 0 : level, isAncestor: ancestor, isCurrent, hasChildren })
      if (showContents) append(level + 1)
    }
  }
  append(0)
  return rows
}

function FolderTree({ model: m, other }: Pick<ExplorerProps, 'model' | 'other'>) {
  const { shares } = useData()
  const box = useRef<HTMLDivElement>(null)
  const visit = m.visit!
  const reduce = useReducedMotion()
  const rows = treeRows(m)
  const match = baseName(other.picked).toLowerCase()
  const query = m.mode === 'filter'
  const drives = !m.current && m.side === 'windows'
  const currentIndex = rows.findIndex((r) => r.isCurrent)
  const inserting = m.mode === 'mkdir'
  const editLevel = currentIndex === -1 ? 0 : rows[currentIndex].level + 1
  const input = (
    <motion.div
      layout="position"
      className="new-inline"
      key="create"
      initial={{ opacity: 0, y: -4 }}
      animate={{ opacity: 1, y: 0 }}
      style={{ '--indent': Math.min(editLevel, 4) } as CSSProperties}
    >
      <InlineEdit model={m} />
    </motion.div>
  )

  useLayoutEffect(() => {
    const el = box.current
    if (!el) return
    const buttons = Array.from(el.querySelectorAll<HTMLButtonElement>('.dir-item'))
    const current = buttons.find((node) => node.dataset.path === m.current)
    const previous = buttons.find((node) => node.dataset.path === visit.from)
    const focus = visit.direction === -1 ? previous || current : current
    if (query) {
      el.scrollTop = 0
      return
    }
    if (!inserting && visit.focus) (focus || el).focus({ preventScroll: true })
    // 只滚动本栏。先保住选中行，再尽量露出它的子目录。
    const front = inserting ? el.querySelector<HTMLElement>('.new-inline') : current || focus
    if (!front) return
    const row = front.offsetHeight
    const count =
      inserting || m.folded ? 0 : Math.min(4, visit.listing.folders.filter((f) => !f.hidden || m.hidden).length)
    const amount = Math.min(row * (1 + count), el.clientHeight)
    const offset = front.offsetParent === el ? front.offsetTop : front.offsetTop + (front.parentElement?.offsetTop ?? 0)
    const nextTop = offset - 4,
      edge = nextTop + amount + 6
    if (nextTop < el.scrollTop || edge > el.scrollTop + el.clientHeight) {
      el.scrollTo({
        top: Math.min(nextTop, Math.max(0, edge - el.clientHeight)),
        behavior: reduce ? 'instant' : 'smooth',
      })
    }
  }, [visit, inserting, query, m.folded, m.hidden, reduce])

  useLayoutEffect(() => {
    const el = box.current
    if (!el) return
    let previousHeight = el.clientHeight
    const observer = new ResizeObserver(() => {
      const height = el.clientHeight
      // 合并提示与预检结果只影响面板高度，不应把当前行顶出浏览区。
      if (height && height < previousHeight) {
        const row = el.querySelector<HTMLElement>('.dir-item[data-current=true]')?.parentElement
        if (row && row.offsetTop < el.scrollTop + previousHeight && row.offsetTop >= el.scrollTop) {
          const bottom = row.offsetTop + row.offsetHeight + 4
          if (bottom > el.scrollTop + height) el.scrollTop = bottom - height
        }
      }
      previousHeight = height
    })
    observer.observe(el)
    return () => observer.disconnect()
  }, [])

  return (
    <motion.div layoutScroll className="dir-scroll" tabIndex={-1} ref={box} aria-label={m.label + ' 目录内容'}>
      {inserting && currentIndex === -1 && input}
      {rows.map(({ item: f, level, isAncestor, isCurrent, hasChildren }) => {
        const overlap = association(f.path, m.device, shares)
        const chosen = f.path === m.picked
        const same = !!match && !overlap && !chosen && f.name.toLowerCase() === match
        const expanded = isAncestor || (isCurrent && !m.folded)
        const Icon = drives || /^[a-z]:$/i.test(f.name) ? HardDrive : expanded ? FolderOpen : Folder
        const info = overlap?.label === '已同步' ? '已同步' : same ? '同名' : ''
        const depth = Math.min(level, 4)
        return (
          <motion.div
            key={f.path}
            layout="position"
            transition={{ layout: { duration: 0.25, ease: [0.18, 0.84, 0.22, 1] }, opacity: { duration: 0.17 } }}
            className="tree-row"
            data-depth={depth}
            style={{ '--indent': depth } as CSSProperties}
            initial={level ? { opacity: 0 } : false}
            animate={{ opacity: 1 }}
          >
            <button
              type="button"
              key={f.path}
              data-same={same}
              data-hidden={f.hidden}
              data-path={f.path}
              data-previous={f.path === visit.from && !expanded}
              data-current={chosen}
              data-branch={isAncestor}
              data-conflict={!!overlap}
              className="dir-item"
              onClick={(e) => {
                if (m.busy || e.detail > 1) return
                if (isCurrent && !query) {
                  if (hasChildren) m.fold(!m.folded)
                  return
                }
                void m.visitPath(f.path, isAncestor ? 'up' : 'open', true)
              }}
              aria-label={'进入 ' + m.label + ' ' + f.name + (info ? ' ' + info : '')}
              aria-current={chosen ? 'location' : undefined}
              aria-expanded={hasChildren ? expanded : undefined}
              title={overlap?.reason || f.path}
              disabled={m.busy}
            >
              <span className="dir-symbol">
                <Icon size={18} />
              </span>
              <span className="dir-title ellipsis">{f.name}</span>
              {info && (
                <motion.span initial={{ opacity: 0, x: 4 }} animate={{ opacity: 1, x: 0 }} className="dir-hint">
                  {overlap && <Link2 size={12} />}
                  {info}
                </motion.span>
              )}
              {chosen && !overlap && <Check size={15} className="dir-check" />}
              {(!isCurrent || hasChildren) && <ChevronRight className="dir-enter" size={15} />}
            </button>
            {isCurrent && inserting && input}
          </motion.div>
        )
      })}
      {!rows.length && !inserting && (
        <div className="no-dirs">
          {query ? (
            <>
              <Search size={22} />
              <span>没有匹配的文件夹</span>
            </>
          ) : (
            <>
              <FolderOpen size={27} />
              <span>{drives ? '没有可用磁盘' : '没有子文件夹'}</span>
            </>
          )}
        </div>
      )}
    </motion.div>
  )
}

export function DirectoryPicker({ model: m, other, active, activate }: ExplorerProps) {
  const { shares } = useData()
  const reduce = useReducedMotion()

  const clash = association(m.picked, m.device, shares)
  const { mode } = m

  const onKey = (e: KeyboardEvent<HTMLElement>) => {
    if (e.defaultPrevented || e.nativeEvent.isComposing || e.target instanceof HTMLInputElement || m.busy) return
    if (e.altKey && ['ArrowLeft', 'ArrowRight'].includes(e.key)) {
      e.preventDefault()
      m.history(e.key === 'ArrowLeft' ? -1 : 1, true)
      return
    }
    if (e.key === 'ArrowLeft' || e.key === 'Backspace' || (e.altKey && e.key === 'ArrowUp')) {
      e.preventDefault()
      m.up(true)
      return
    }
    if (e.key === '/' || (e.key.toLowerCase() === 'f' && (e.metaKey || e.ctrlKey))) {
      e.preventDefault()
      m.edit('filter')
      return
    }
    if (e.key === 'Escape' && mode) {
      e.preventDefault()
      e.stopPropagation()
      m.cancel()
      return
    }
    const all = Array.from(e.currentTarget.querySelectorAll<HTMLButtonElement>('.dir-scroll:not([inert]) .dir-item'))
    if (!all.length) return
    const index = all.indexOf(e.target as HTMLButtonElement)
    if (e.key === 'ArrowRight' && index !== -1) {
      e.preventDefault()
      if (all[index].getAttribute('aria-expanded') === 'true') all[index + 1]?.focus()
      else all[index].click()
      return
    }
    const to: Record<string, number> = {
      ArrowDown: Math.min(all.length - 1, index + 1),
      ArrowUp: index < 0 ? all.length - 1 : Math.max(0, index - 1),
      Home: 0,
      End: all.length - 1,
    }
    if (Object.hasOwn(to, e.key)) {
      e.preventDefault()
      all[to[e.key]]?.focus()
    }
  }
  return (
    <section
      className={'picker-pane ' + m.side}
      aria-busy={m.busy}
      aria-label={m.label + ' 文件夹'}
      data-active={active}
      onPointerDown={activate}
      onFocusCapture={activate}
      onKeyDown={onKey}
    >
      <Trail model={m} other={other} />
      <div className="pick-main">
        <AnimatePresence mode="sync" initial={false} custom={m.visit?.direction ?? 1}>
          {m.visit && (
            <motion.div
              className="dir-page"
              key={m.branch[0]?.path}
              custom={m.visit.direction}
              variants={{
                enter: (d: number) => ({ opacity: 0, x: reduce ? 0 : d * 24 }),
                settled: { opacity: 1, x: 0, transition: { duration: 0.26, ease: [0.16, 0.85, 0.26, 1] } },
                leave: (d: number) => ({
                  opacity: 0,
                  x: reduce ? 0 : -d * 18,
                  pointerEvents: 'none',
                  transition: { duration: 0.115, ease: 'easeOut' },
                }),
              }}
              initial="enter"
              animate="settled"
              exit="leave"
            >
              <FolderTree model={m} other={other} />
            </motion.div>
          )}
        </AnimatePresence>
      </div>
      {m.error || clash ? (
        <div className="location-alert" role="status" data-fatal={!!m.error}>
          <CircleAlert size={15} />
          <span>{m.error || clash?.reason}</span>
          {m.error &&
            (!m.visit ? (
              <button type="button" onClick={m.reset}>
                重试
              </button>
            ) : (
              <IconButton label="关闭提示" size={14} icon={X} onClick={m.dismissError} />
            ))}
        </div>
      ) : null}
    </section>
  )
}

export function HistoryButtons({ model: m }: { model: Explorer }) {
  return (
    <div className="pick-history">
      <IconButton
        label={m.label + ' 后退'}
        icon={ArrowLeft}
        size={15}
        disabled={m.busy || !m.canBack}
        onClick={() => m.history(-1, true)}
      />
      <IconButton
        label={m.label + ' 前进'}
        icon={ArrowRight}
        size={15}
        disabled={m.busy || !m.canForward}
        onClick={() => m.history(1, true)}
      />
    </div>
  )
}
