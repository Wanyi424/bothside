import { useLayoutEffect, useRef, useState, useSyncExternalStore, type KeyboardEvent } from 'react'
import { motion, useReducedMotion } from 'motion/react'
import {
  Plus,
  Ellipsis,
  Pencil,
  Trash2,
  Search,
  X,
  ChevronRight,
  ChevronLeft,
  CircleCheck,
  CircleX,
  LoaderCircle,
  Minus,
  RefreshCw,
  ArrowUpRight,
  TriangleAlert,
  CircleAlert,
  SlidersHorizontal,
  ArrowLeftRight,
  ArrowRight,
  FolderSync,
  Laptop,
} from 'lucide-react'
import { via, command, hostFor, osName, local, includesDevice, inScope, displayPath, oneWay } from '../endpoints'
import { useDeviceEditor, ReverseAccess } from './DeviceEditor'
import { categories, Emblem, useMarks } from './Marks'
import { api, type Device, type SessionView, type HealthItem, type WindowsSSH } from '../api'
import { useData, useUI, errorText } from '../panel'
import { Button, Copy, Dialog, Platform, IconButton, Menu } from '../ui/controls'
import { goTo } from '../route'
import { formatTime } from '../format'
import { displayName, shareStatus } from '../status'
import { tr, useT, type Translate } from '../i18n'
import { connections } from '../i18n/connections'
import { spring, glide } from './art'

const setup = () => goTo({ page: 'setup' })

export function ServiceButton({ item }: { item: HealthItem }) {
  const { run, notify, confirm } = useUI()
  const { ops, session } = useData()
  const [pending, setPending] = useState(false)
  const t = useT()
  if (session.remote || !item.action) return null
  if (item.action === 'wizard')
    return (
      <Button small onClick={setup}>
        {t(connections, 'setupWizard')}
      </Button>
    )
  const restart = item.action === 'restart-daemon'
  const title = restart ? t(connections, 'restartService') : t(connections, 'startService')
  const start = async () => {
    if (
      restart &&
      !(await confirm({
        title: t(connections, 'restartServiceConfirm'),
        body: t(connections, 'restartServiceBody'),
        action: t(connections, 'restart'),
      }))
    )
      return
    setPending(true)
    try {
      await run(restart ? api.restartDaemon : api.startDaemon, { kind: 'daemon', title })
    } catch (e) {
      notify(errorText(e), true)
    } finally {
      setPending(false)
    }
  }
  return (
    <Button
      small
      kind="primary"
      busy={pending || ops.some((o) => o.status === 'running' && o.kind === 'daemon')}
      onClick={start}
    >
      {title}
    </Button>
  )
}

function Socket({ name, alias, item }: { name: string; alias?: string; item?: HealthItem }) {
  const t = useT()
  const status = item?.state
  const Icon = !status
    ? LoaderCircle
    : status === 'ok'
      ? CircleCheck
      : status === 'skipped'
        ? Minus
        : status === 'error'
          ? CircleX
          : TriangleAlert
  return (
    <>
      <div className="socket" data-state={status || 'loading'}>
        <div>
          {name}
          {alias && (
            <Copy value={alias} label={t(connections, 'copyCommand')}>
              <code>{alias}</code>
            </Copy>
          )}
        </div>
        <Icon size={17} className={status ? '' : 'spin'} />
        <span>{item?.text || t(connections, 'checking')}</span>
      </div>
      {status && status !== 'ok' && item?.detail && <p className="socket-detail">{item.detail}</p>}
      {item?.action && item.action !== 'wizard' && <ServiceButton item={item} />}
    </>
  )
}

type ConnectionProps = {
  close: () => void
  target?: string
  scope: string
  switchDevice: (id: string) => void
  active?: SessionView
  jump: (v: SessionView) => void
  add: (id: string) => void
}

const narrow = matchMedia('(max-width: 760px)')
const monitorSize = (notify: () => void) => {
  narrow.addEventListener('change', notify)
  return () => narrow.removeEventListener('change', notify)
}
const isNarrow = () => narrow.matches
const issue = (d: Device) =>
  !d.online ? tr(connections, 'offline') : d.reverse === 'failed' ? tr(connections, 'reverseError') : ''
const address = (d: Device) =>
  d.method === 'local' ? osName[d.os] : d.host + (d.port && d.port !== 22 ? ':' + d.port : '')
// 标签名称按当前语言在渲染时取值。
const tabs = [
  { id: 'tasks', name: 'tabTasks' },
  { id: 'info', name: 'tabInfo' },
  { id: 'health', name: 'tabHealth' },
] as const
type Tab = (typeof tabs)[number]['id']
const tabName = (t: Translate, id: Tab) => {
  const tab = tabs.find((item) => item.id === id)
  return tab ? t(connections, tab.name) : ''
}

function LinkedTask({ task, device, go }: { task: SessionView; device: Device; go: () => void }) {
  const t = useT()
  const state = shareStatus(task)
  const first = task.alpha.deviceId === device.id
  const here = first ? task.alpha : task.beta
  const there = first ? task.beta : task.alpha
  return (
    <button type="button" className="linked-task" onClick={go} aria-label={t(connections, 'openTask', { name: displayName(task) })}>
      <TaskIcon task={task} />
      <span className="linked-title">
        <b className="ellipsis">{displayName(task)}</b>
        <span title={here.path} className="linked-path ellipsis">
          {displayPath(here.path, device)}
        </span>
      </span>
      <span className="task-destination" title={there.label}>
        {oneWay(task.mode) ? (
          <ArrowRight size={14} style={{ rotate: first ? '0deg' : '180deg' }} />
        ) : (
          <ArrowLeftRight size={14} />
        )}
        <span className="ellipsis">
          {there.deviceId === device.id && there.os === 'windows'
            ? there.path.slice(0, 2)
            : there.deviceId === local.id
              ? t(connections, 'thisPc')
              : there.label}
        </span>
      </span>
      <small data-kind={state.kind}>{state.text}</small>
      <ChevronRight size={15} />
    </button>
  )
}

export function Connection({ close, active, target, jump, add, switchDevice, scope }: ConnectionProps) {
  const { session, settings: s, overview: o, shares, ops, settingsError, overviewError } = useData()
  const { run, notify, confirm, openActivity } = useUI()
  const t = useT()
  const mobile = useSyncExternalStore(monitorSize, isNarrow)
  const reduced = useReducedMotion()
  const devices = s?.devices ?? [local]
  const remotes = devices.filter((d) => d.method !== 'local')
  const self = devices.find((d) => d.method === 'local') ?? local
  const direct = target && target !== 'all' ? target : ''
  const first =
    direct ||
    scope ||
    (active && [active.beta, active.alpha].find((ep) => ep.deviceId !== self.id)?.deviceId) ||
    remotes[0]?.id ||
    ''
  const [selected, choose] = useState(first)
  const [showDetail, setShowDetail] = useState(!!direct)
  const [section, showSection] = useState<Tab>(() => {
    const host = hostFor(devices, first)
    return host && issue(host) ? 'health' : direct ? 'info' : 'tasks'
  })
  const [editor, edit] = useState<Device | 'new' | null>(null)
  const [filter, setFilter] = useState('')
  const [attention, onlyIssues] = useState(false)
  const [sending, setSending] = useState('')
  const list = useRef<HTMLDivElement>(null)
  const savedScroll = useRef<number | null>(null)
  const search = useRef<HTMLInputElement>(null)
  const back = useRef<HTMLButtonElement>(null)
  const words = filter.trim().toLowerCase().split(/\s+/)
  const faults = remotes.filter(issue).length
  const only = attention && faults > 0
  const matches = remotes.filter((d) => {
    if (only && !issue(d)) return false
    const values = [d.name, d.alias, d.host, d.user, via(d.method), osName[d.os], issue(d) || t(connections, 'online')]
      .join(' ')
      .toLowerCase()
    return words.every((word) => values.includes(word))
  })
  const d = selected === self.id || !remotes.length ? self : (hostFor(matches, selected) ?? matches[0])
  const id = d?.id ?? ''
  const current = d?.method === 'local'
  const connected = d?.online
  const related = shares.filter((task) => inScope(task, id))
  const tests = ops.filter((op) => op.kind === 'check' && op.deviceId === id)
  const check = tests[0]
  const testing = sending === id || tests.some((t) => t.status === 'running')
  const ready = o?.syncService.state === 'ok'
  const canAdd = connected && ready
  const detail = mobile && showDetail && !!d
  function showDevice(deviceId: string) {
    choose(deviceId)
    setShowDetail(true)
  }
  function clearFilter() {
    setFilter('')
    onlyIssues(false)
    search.current?.focus()
  }
  function resetSelection() {
    if (selected === self.id) choose('')
    if (list.current) list.current.scrollTop = 0
  }
  function backToList() {
    setShowDetail(false)
  }
  function move(e: KeyboardEvent<HTMLElement>) {
    if (e.nativeEvent.isComposing) return
    if (e.key === 'Escape' && detail) {
      e.preventDefault()
      e.stopPropagation()
      backToList()
      return
    }
    const fromSearch = e.target === search.current
    if (fromSearch && e.key === 'Escape' && (filter || only)) {
      e.preventDefault()
      e.stopPropagation()
      clearFilter()
      return
    }
    if (fromSearch && e.key === 'Enter' && matches.length) {
      e.preventDefault()
      showDevice(!current && d ? d.id : matches[0].id)
      if (!mobile) list.current?.querySelector<HTMLElement>('[aria-pressed=true]')?.focus()
      return
    }
    if (!fromSearch && !(e.target instanceof Element && e.target.matches('.managed-host'))) return
    const rows = [...(list.current?.querySelectorAll<HTMLButtonElement>('.managed-host') ?? [])]
    if (
      !rows.length ||
      !(e.key === 'ArrowDown' || e.key === 'ArrowUp' || (!fromSearch && ['Home', 'End'].includes(e.key)))
    )
      return
    e.preventDefault()
    e.stopPropagation()
    const i = rows.indexOf(e.target as HTMLButtonElement)
    const at =
      e.key === 'Home'
        ? 0
        : e.key === 'End'
          ? rows.length - 1
          : Math.max(0, Math.min(rows.length - 1, i + (e.key === 'ArrowDown' ? 1 : -1)))
    rows[at].focus()
    if (!mobile) choose(matches[at].id)
  }
  useLayoutEffect(() => {
    const node = list.current
    if (!node || editor) return
    // 取消编辑恢复浏览位置。查询变化时，仅在选中行跑出可视区时移动列表。
    if (savedScroll.current !== null) {
      node.scrollTop = savedScroll.current
      savedScroll.current = null
      return
    }
    const row = node.querySelector<HTMLButtonElement>('[aria-pressed=true]')
    if (!row) return
    const reveal = () => {
      const r = row.getBoundingClientRect(),
        box = node.getBoundingClientRect()
      if (r.top < box.top) node.scrollTop += r.top - box.top - 4
      else if (r.bottom > box.bottom) node.scrollTop += r.bottom - box.bottom + 4
    }
    reveal()
    const resize = new ResizeObserver(reveal)
    resize.observe(node)
    return () => resize.disconnect()
  }, [editor, id, filter, only, mobile])
  useLayoutEffect(() => {
    if (!mobile || editor) return
    if (detail) back.current?.focus({ preventScroll: true })
    else if (showDetail === false && document.activeElement === document.body)
      list.current?.querySelector<HTMLButtonElement>('[aria-pressed=true]')?.focus({ preventScroll: true })
  }, [mobile, detail, editor, showDetail])
  const test = async () => {
    showSection('health')
    setSending(id)
    try {
      await run(() => api.testConnection(id), { kind: 'check', title: t(connections, 'testConnection'), quiet: true })
    } catch (e) {
      notify(errorText(e), true)
    } finally {
      setSending('')
    }
  }
  const remove = async (device: Device) => {
    if (
      !(await confirm({
        title: t(connections, 'removeTitle', { name: device.name }),
        body: t(connections, 'removeBody'),
        action: t(connections, 'removeConnection'),
        danger: true,
      }))
    )
      return
    try {
      await api.removeDevice(id)
      const neighbors = matches.filter((h) => h.id !== device.id)
      choose(neighbors[Math.max(0, matches.indexOf(device) - 1)]?.id || '')
      setShowDetail(false)
      notify(t(connections, 'connectionRemoved'))
    } catch (e) {
      notify(errorText(e), true)
    }
  }
  function openForm(value: Device | 'new') {
    savedScroll.current = list.current?.scrollTop ?? 0
    edit(value)
  }
  const editorPage = useDeviceEditor(!!editor, {
    edit: editor && editor !== 'new' ? editor : undefined,
    close: () => edit(null),
    done: (item) => {
      savedScroll.current = null
      edit(null)
      if (editor === 'new' || !matches.some((h) => h.id === item.id)) {
        setFilter('')
        onlyIssues(false)
      }
      if (editor === 'new') showSection('tasks')
      showDevice(item.id)
    },
  })
  if (editor) return <Dialog {...editorPage} onBack={editorPage.onClose} />
  return (
    <Dialog
      flow="manager"
      direction={-1}
      title={
        <>
          {detail && (
            <button
              type="button"
              className="return-connections"
              aria-label={t(connections, 'backToList')}
              ref={back}
              onClick={backToList}
            >
              <ChevronLeft size={20} />
            </button>
          )}
          {t(connections, mobile ? 'manageShort' : 'manageConnections')}
          {!detail && remotes.length > 0 && <small>{remotes.length}</small>}
        </>
      }
      className={'pair-sheet device-sheet manager' + (remotes.length <= 3 ? ' few-connections' : '')}
      onClose={close}
      actions={
        !session.remote && (
          <Button
            kind="primary"
            className="add-connection"
            icon={Plus}
            aria-label={t(connections, 'addConnection')}
            onClick={() => openForm('new')}
          >
            {t(connections, mobile ? 'addShort' : 'addConnection')}
          </Button>
        )
      }
    >
      {(settingsError || overviewError) && <p className="error-line">{settingsError || overviewError}</p>}
      <div className="manager-frame" data-detail={detail} onKeyDown={move}>
        <nav className="connection-index" aria-label={t(connections, 'connectionsList')} inert={detail}>
          {!!remotes.length && (
            <div className="index-tools">
              <div className="host-search">
                <Search size={16} />
                <input
                  ref={search}
                  value={filter}
                  aria-label={t(connections, 'searchConnections')}
                  placeholder={t(connections, 'searchPlaceholder')}
                  autoComplete="off"
                  spellCheck={false}
                  onChange={(e) => {
                    resetSelection()
                    setFilter(e.target.value)
                  }}
                />
                {filter && (
                  <IconButton
                    icon={X}
                    label={t(connections, 'clearSearch')}
                    size={14}
                    onClick={() => {
                      setFilter('')
                      search.current?.focus()
                    }}
                  />
                )}
              </div>
              {faults > 0 && (
                <button
                  type="button"
                  className="issue-filter"
                  aria-label={only ? t(connections, 'showAll') : t(connections, 'onlyIssues')}
                  title={only ? t(connections, 'showAll') : t(connections, 'onlyIssuesTitle')}
                  aria-pressed={only}
                  onClick={() => {
                    resetSelection()
                    onlyIssues(!only)
                  }}
                >
                  <CircleAlert size={16} />
                  {faults}
                </button>
              )}
            </div>
          )}
          <div className="connection-list" ref={list}>
            {matches.map((device) => {
              const problem = issue(device)
              const count = shares.filter((t) => includesDevice(t, device.id)).length
              return (
                <button
                  key={device.id}
                  type="button"
                  className="managed-host"
                  data-host={device.id}
                  aria-label={t(connections, 'viewDevice', {
                    name: device.name,
                    status: problem || (device.unchecked ? t(connections, 'notChecked') : t(connections, 'online')),
                    n: count,
                  })}
                  aria-pressed={id === device.id}
                  onClick={() => showDevice(device.id)}
                >
                  <span className="host-glyph">
                    <Platform side={device.os} size={19} />
                    {!problem && <i className="host-online" data-unchecked={device.unchecked} />}
                  </span>
                  <span className="host-item-text">
                    <b>{device.name}</b>
                    {problem && <small className={device.online ? 'warning-text' : 'danger-text'}>{problem}</small>}
                    <span className="host-item-meta">
                      <span className="ellipsis" title={address(device)}>
                        {address(device)}
                      </span>
                      <span>{t(connections, 'taskCount', { n: count })}</span>
                    </span>
                  </span>
                  {mobile && <ChevronRight size={15} />}
                </button>
              )
            })}
            {!matches.length && (mobile || !remotes.length) && (
              <div className="index-empty" role="status">
                {remotes.length ? t(connections, 'noMatch') : t(connections, 'noRemote')}
                {!!remotes.length && (
                  <Button kind="text" small onClick={clearFilter}>
                    {t(connections, 'clearFilters')}
                  </Button>
                )}
              </div>
            )}
          </div>
          <div className="index-bottom">
            <button className="this-machine" type="button" aria-pressed={current} onClick={() => showDevice(self.id)}>
              <Laptop size={18} />
              <span className="ellipsis">{self.name}</span>
              <small>{t(connections, 'thisPc')}</small>
            </button>
            {!session.remote && (
              <Menu
                label={t(connections, 'advanced')}
                icon={SlidersHorizontal}
                size={16}
                items={[{ text: t(connections, 'dualWizard'), icon: ArrowUpRight, onPick: setup }]}
              />
            )}
          </div>
        </nav>

        <section className="connection-workspace" aria-label={t(connections, 'deviceInfo')} inert={mobile && !detail}>
          {d ? (
            <>
              <div className="connection-title">
                <span className="device-avatar">
                  <Platform side={d.os} size={25} />
                </span>
                <div className="connection-name">
                  <h3>{d.name}</h3>
                  <div className="connection-meta">
                    <span
                      className="connection-health"
                      data-state={
                        d.unchecked ? 'unknown' : !connected ? 'offline' : d.reverse === 'failed' ? 'warn' : 'online'
                      }
                    >
                      {issue(d) || (d.unchecked ? t(connections, 'notChecked') : t(connections, 'online'))}
                    </span>
                    <span>{via(d.method)}</span>
                    {current ? (
                      <span>{osName[d.os]}</span>
                    ) : (
                      <Copy value={address(d)} label={t(connections, 'copyAddress')}>
                        <code>{address(d)}</code>
                      </Copy>
                    )}
                  </div>
                </div>
                {!current && !d.external && !session.remote && (
                  <Menu
                    label={t(connections, 'connectionActions')}
                    icon={Ellipsis}
                    items={[
                      { text: t(connections, 'editName'), icon: Pencil, onPick: () => openForm(d) },
                      {
                        text: t(connections, 'removeConnection'),
                        divider: true,
                        danger: true,
                        icon: Trash2,
                        disabled: !!related.length,
                        extra: related.length ? <small>{t(connections, 'usedBy', { n: related.length })}</small> : undefined,
                        onPick: () => remove(d),
                      },
                    ]}
                  />
                )}
              </div>
              <nav className="under-tabs connection-tabs" aria-label={t(connections, 'deviceInfoTabs')}>
                {tabs.map((tab) => (
                  <button type="button" aria-pressed={section === tab.id} key={tab.id} onClick={() => showSection(tab.id)}>
                    {tab.id === 'tasks' && current ? t(connections, 'thisPcTasks') : t(connections, tab.name)}
                    {tab.id === 'tasks' && <small>{related.length}</small>}
                    {tab.id === 'health' && testing && <LoaderCircle className="spin" size={14} />}
                    {tab.id === 'health' && !testing && (issue(d) || !ready) && (
                      <CircleAlert className="warning-text" size={14} />
                    )}
                    {section === tab.id && (
                      <motion.span className="tab-mark" layoutId="connection-tab" transition={spring} />
                    )}
                  </button>
                ))}
              </nav>
              <div
                key={id + '-' + section}
                className="connection-panel"
                tabIndex={0}
                aria-label={tabName(t, section)}
              >
                <motion.div
                  initial={reduced ? false : { opacity: 0, y: 4 }}
                  animate={{ opacity: 1, y: 0 }}
                  transition={glide}
                >
                  {section === 'tasks' && (
                    <div className="connection-tasks">
                      {related.map((job) => (
                        <LinkedTask key={job.id || job.name} task={job} device={d} go={() => jump(job)} />
                      ))}
                      {!related.length && (
                        <div className="no-related">
                          <FolderSync size={32} />
                          <span>{t(connections, 'noRelated')}</span>
                        </div>
                      )}
                      {d.external ? null : canAdd ? (
                        <Button className="new-host-task" kind="ghost" icon={Plus} onClick={() => add(id)}>
                          {t(connections, 'newSync')}
                        </Button>
                      ) : (
                        <button className="blocked-task" onClick={() => showSection('health')}>
                          {t(connections, connected ? 'serviceNotRunning' : 'deviceOffline')}
                          <span>
                            {t(connections, 'viewChecks')}
                            <ChevronRight size={14} />
                          </span>
                        </button>
                      )}
                    </div>
                  )}

                  {section === 'info' && (
                    <>
                      <dl className="facts">
                        {[
                          [t(connections, 'factMethod'), via(d.method)],
                          [t(connections, 'factOs'), d.os === 'ssh' ? '' : osName[d.os]],
                          [t(connections, 'factHost'), current ? '' : d.host],
                          [
                            t(connections, d.os === 'docker' ? 'enterContainer' : 'loginCommand'),
                            current || d.external ? '' : command(d),
                          ],
                          [t(connections, 'loginAccount'), d.user],
                          [t(connections, 'sshAlias'), !current && d.os !== 'docker' ? d.alias : ''],
                          [t(connections, 'port'), d.port ? String(d.port) : ''],
                          [t(connections, 'hostFingerprint'), d.fingerprint],
                          [t(connections, 'windowsUser'), d.id === 'mac' && d.reverse ? s?.windows.user : ''],
                          [t(connections, 'defaultShell'), d.reverse ? s?.defaultShell : ''],
                          [t(connections, 'macKey'), d.id === 'mac' && d.reverse ? s?.windows.mac_side_key : ''],
                        ].map(([label, value]) =>
                          value ? (
                            <div key={label}>
                              <dt>{label}</dt>
                              <dd>
                                <Copy value={value}>
                                  <code>{value}</code>
                                </Copy>
                              </dd>
                            </div>
                          ) : null,
                        )}
                      </dl>
                      {d.id === 'mac' && s?.windowsSsh && d.reverse && <Security ssh={s.windowsSsh} />}

                      {!session.remote && d.os === 'mac' && <ReverseAccess device={d} />}
                    </>
                  )}
                  {section === 'health' && (
                    <div className="connection-diagnostics">
                      {d.method === 'tailscale' && (
                        <Socket
                          name="Tailscale"
                          item={
                            d.tailOnline === undefined
                              ? { state: 'skipped', text: t(connections, 'notChecked') }
                              : {
                                  state: d.tailOnline ? 'ok' : 'error',
                                  text: t(connections, d.tailOnline ? 'deviceOnline' : 'deviceOfflineState'),
                                }
                          }
                        />
                      )}
                      <Socket
                        name={
                          d.external
                            ? t(connections, 'mutagenSession')
                            : current
                              ? t(connections, 'thisPcAccess')
                              : d.os === 'docker'
                                ? t(connections, 'dockerContainer')
                                : t(connections, 'windowsLogin', { os: osName[d.os] })
                        }
                        alias={current || d.external ? undefined : command(d)}
                        item={
                          d.unchecked || d.tailOnline === false
                            ? { state: 'skipped', text: t(connections, 'notChecked') }
                            : connected
                              ? {
                                  state: 'ok',
                                  text: t(
                                    connections,
                                    d.external
                                      ? 'connected'
                                      : current
                                        ? 'accessible'
                                        : d.os === 'docker'
                                          ? 'running'
                                          : 'passwordless',
                                  ),
                                }
                              : { state: 'error', text: t(connections, 'connectionLost'), detail: d.error }
                        }
                      />
                      {d.reverse && (
                        <Socket
                          name={t(connections, 'macLoginWindows')}
                          alias={'ssh ' + (d.reverseAlias || s?.windows.mac_side_alias || '')}
                          item={
                            !connected || d.reverse === 'unknown'
                              ? { state: 'skipped', text: t(connections, 'notTested') }
                              : d.reverse === 'ok'
                                ? { state: 'ok', text: t(connections, 'passwordless') }
                                : { state: 'error', text: t(connections, 'reverseFailed'), detail: d.error }
                          }
                        />
                      )}
                      <Socket name={t(connections, 'syncService')} item={o?.syncService} />
                      {!session.remote && connected && d.reverse === 'failed' && <ReverseAccess device={d} />}
                      {check && (
                        <button type="button" className="last-check" onClick={() => openActivity(check.id)}>
                          {t(connections, testing ? 'viewChecking' : 'viewCheckLog')}
                          <span>
                            {testing
                              ? check.current
                              : t(
                                  connections,
                                  check.status === 'failed'
                                    ? 'failed'
                                    : check.status === 'succeeded'
                                      ? 'succeeded'
                                      : 'cancelled',
                                )}
                          </span>
                          <ChevronRight size={14} />
                        </button>
                      )}
                    </div>
                  )}
                </motion.div>
              </div>
              <div className="connection-foot">
                <span className="check-time" role="status">
                  {d.external
                    ? t(connections, 'fromMutagen')
                    : testing
                      ? t(connections, 'checkingEllipsis')
                      : check?.status === 'failed'
                        ? t(connections, 'checkFailed')
                        : check?.status === 'succeeded'
                          ? t(connections, 'checkPassed')
                          : d.checkedAt
                            ? t(connections, 'checkedAt', { time: formatTime(d.checkedAt) })
                            : t(connections, 'neverChecked')}
                </span>
                {!d.external && (
                  <Button className="test-host" busy={testing} icon={RefreshCw} onClick={test}>
                    {t(connections, 'testConnection')}
                  </Button>
                )}
                <Button kind="ghost" className="view-device-tasks" onClick={() => switchDevice(id)}>
                  {t(connections, scope === id ? 'backHome' : 'viewOnHome')}
                  <ArrowUpRight size={15} />
                </Button>
              </div>
            </>
          ) : (
            <div className="manager-blank" role="status">
              <Search size={32} />
              <p>{t(connections, 'noMatch')}</p>
              <Button kind="text" small onClick={clearFilter}>
                {t(connections, 'clearFilters')}
              </Button>
            </div>
          )}
        </section>
      </div>
    </Dialog>
  )
}

function TaskIcon({ task }: { task: SessionView }) {
  const { kind } = useMarks()
  const category = kind(task)
  return (
    <span className={'host-emblem ' + categories[category].hue}>
      <Emblem type={category} />
    </span>
  )
}

const ruleWord: Record<WindowsSSH['sshRule'], [boolean, keyof typeof connections]> = {
  restricted: [true, 'ruleRestricted'],
  broad: [true, 'ruleBroad'],
  disabled: [false, 'ruleDisabled'],
  missing: [false, 'ruleMissing'],
}

function Security({ ssh }: { ssh: WindowsSSH }) {
  const t = useT()
  const [ruleOk, ruleKey] = ruleWord[ssh.sshRule]
  const ruleText = t(connections, ruleKey)
  const items: [boolean, string, string][] = [
    [
      ssh.sshd.installed && ssh.sshd.automatic && ssh.sshd.running,
      t(connections, 'sshService'),
      ssh.sshd.installed
        ? ssh.sshd.running
          ? ssh.sshd.automatic
            ? t(connections, 'sshAuto')
            : t(connections, 'sshRunning')
          : t(connections, 'sshStopped')
        : t(connections, 'sshMissing'),
    ],
    [ruleOk, t(connections, 'sshFirewall'), ruleText],
    [
      ssh.panelRuleOk,
      t(connections, 'panelFirewall', { port: ssh.port }),
      ssh.panelRuleOk ? t(connections, 'ruleRestricted') : (ssh.panelRuleProblem ?? t(connections, 'ruleMissing')),
    ],
  ]
  const broken = items.some(([ok]) => !ok)
  return (
    <div className="security">
      <ul className="checklist">
        {items.map(([ok, label, text]) => (
          <li key={label} className={ok ? 'is-ok' : 'is-bad'}>
            <span className="checklist__dot" />
            <span className="checklist__label">{label}</span>
            <span className="checklist__text">{text}</span>
          </li>
        ))}
      </ul>
      {broken && (
        <Button kind="text" small onClick={setup}>
          {t(connections, 'fixIt')}
        </Button>
      )}
    </div>
  )
}
