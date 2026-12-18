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
import { spring, glide } from './art'

const setup = () => goTo({ page: 'setup' })

export function ServiceButton({ item }: { item: HealthItem }) {
  const { run, notify, confirm } = useUI()
  const { ops, session } = useData()
  const [pending, setPending] = useState(false)
  if (session.remote || !item.action) return null
  if (item.action === 'wizard')
    return (
      <Button small onClick={setup}>
        设置向导
      </Button>
    )
  const restart = item.action === 'restart-daemon'
  const title = restart ? '重启同步服务' : '启动同步服务'
  const start = async () => {
    if (
      restart &&
      !(await confirm({
        title: '重启同步服务？',
        body: '所有共享会短暂中断，随后由内置版本继续同步。',
        action: '重启',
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
            <Copy value={alias} label="复制命令">
              <code>{alias}</code>
            </Copy>
          )}
        </div>
        <Icon size={17} className={status ? '' : 'spin'} />
        <span>{item?.text || '检测中'}</span>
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
const issue = (d: Device) => (!d.online ? '离线' : d.reverse === 'failed' ? '回连异常' : '')
const address = (d: Device) =>
  d.method === 'local' ? osName[d.os] : d.host + (d.port && d.port !== 22 ? ':' + d.port : '')
const tabs = [
  { id: 'tasks', name: '关联任务' },
  { id: 'info', name: '连接详情' },
  { id: 'health', name: '连接检测' },
] as const
type Tab = (typeof tabs)[number]['id']

function LinkedTask({ task, device, go }: { task: SessionView; device: Device; go: () => void }) {
  const state = shareStatus(task)
  const first = task.alpha.deviceId === device.id
  const here = first ? task.alpha : task.beta
  const there = first ? task.beta : task.alpha
  return (
    <button type="button" className="linked-task" onClick={go} aria-label={'打开任务 ' + displayName(task)}>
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
              ? '本机'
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
    const values = [d.name, d.alias, d.host, d.user, via[d.method], osName[d.os], issue(d) || '在线']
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
      await run(() => api.testConnection(id), { kind: 'check', title: '测试连接', quiet: true })
    } catch (e) {
      notify(errorText(e), true)
    } finally {
      setSending('')
    }
  }
  const remove = async (device: Device) => {
    if (
      !(await confirm({
        title: '移除「' + device.name + '」？',
        body: '只移除面板中的连接记录，保留设备上的文件和 SSH 配置。',
        action: '移除连接',
        danger: true,
      }))
    )
      return
    try {
      await api.removeDevice(id)
      const neighbors = matches.filter((h) => h.id !== device.id)
      choose(neighbors[Math.max(0, matches.indexOf(device) - 1)]?.id || '')
      setShowDetail(false)
      notify('已移除连接')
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
              aria-label="返回连接列表"
              ref={back}
              onClick={backToList}
            >
              <ChevronLeft size={20} />
            </button>
          )}
          管理连接
          {!detail && remotes.length > 0 && <small>{remotes.length}</small>}
        </>
      }
      className={'pair-sheet device-sheet manager' + (remotes.length <= 3 ? ' few-connections' : '')}
      onClose={close}
      actions={
        !session.remote && (
          <Button kind="primary" className="add-connection" icon={Plus} onClick={() => openForm('new')}>
            添加连接
          </Button>
        )
      }
    >
      {(settingsError || overviewError) && <p className="error-line">{settingsError || overviewError}</p>}
      <div className="manager-frame" data-detail={detail} onKeyDown={move}>
        <nav className="connection-index" aria-label="连接列表" inert={detail}>
          {!!remotes.length && (
            <div className="index-tools">
              <div className="host-search">
                <Search size={16} />
                <input
                  ref={search}
                  value={filter}
                  aria-label="搜索连接"
                  placeholder="搜索设备、地址或别名"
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
                    label="清空搜索"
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
                  aria-label={only ? '显示全部连接' : '只看异常设备'}
                  title={only ? '显示全部连接' : '只看离线和回连异常的设备'}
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
                  aria-label={
                    '查看 ' +
                    device.name +
                    '，' +
                    (problem || (device.unchecked ? '待检测' : '在线')) +
                    '，' +
                    count +
                    ' 个任务'
                  }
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
                      <span>{count} 个任务</span>
                    </span>
                  </span>
                  {mobile && <ChevronRight size={15} />}
                </button>
              )
            })}
            {!matches.length && (mobile || !remotes.length) && (
              <div className="index-empty" role="status">
                {remotes.length ? '没有匹配的设备' : '尚未添加远程连接'}
                {!!remotes.length && (
                  <Button kind="text" small onClick={clearFilter}>
                    清除筛选
                  </Button>
                )}
              </div>
            )}
          </div>
          <div className="index-bottom">
            <button className="this-machine" type="button" aria-pressed={current} onClick={() => showDevice(self.id)}>
              <Laptop size={18} />
              <span className="ellipsis">{self.name}</span>
              <small>本机</small>
            </button>
            {!session.remote && (
              <Menu
                label="高级设置"
                icon={SlidersHorizontal}
                size={16}
                items={[{ text: 'Windows 与 Mac 双机向导', icon: ArrowUpRight, onPick: setup }]}
              />
            )}
          </div>
        </nav>

        <section className="connection-workspace" aria-label="设备信息" inert={mobile && !detail}>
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
                      {issue(d) || (d.unchecked ? '待检测' : '在线')}
                    </span>
                    <span>{via[d.method]}</span>
                    {current ? (
                      <span>{osName[d.os]}</span>
                    ) : (
                      <Copy value={address(d)} label="复制设备地址">
                        <code>{address(d)}</code>
                      </Copy>
                    )}
                  </div>
                </div>
                {!current && !d.external && !session.remote && (
                  <Menu
                    label="连接操作"
                    icon={Ellipsis}
                    items={[
                      { text: '编辑名称', icon: Pencil, onPick: () => openForm(d) },
                      {
                        text: '移除连接',
                        divider: true,
                        danger: true,
                        icon: Trash2,
                        disabled: !!related.length,
                        extra: related.length ? <small>被 {related.length} 个任务使用</small> : undefined,
                        onPick: () => remove(d),
                      },
                    ]}
                  />
                )}
              </div>
              <nav className="under-tabs connection-tabs" aria-label="设备信息栏目">
                {tabs.map((t) => (
                  <button type="button" aria-pressed={section === t.id} key={t.id} onClick={() => showSection(t.id)}>
                    {t.id === 'tasks' && current ? '本机任务' : t.name}
                    {t.id === 'tasks' && <small>{related.length}</small>}
                    {t.id === 'health' && testing && <LoaderCircle className="spin" size={14} />}
                    {t.id === 'health' && !testing && (issue(d) || !ready) && (
                      <CircleAlert className="warning-text" size={14} />
                    )}
                    {section === t.id && (
                      <motion.span className="tab-mark" layoutId="connection-tab" transition={spring} />
                    )}
                  </button>
                ))}
              </nav>
              <div
                key={id + '-' + section}
                className="connection-panel"
                tabIndex={0}
                aria-label={tabs.find((t) => t.id === section)?.name}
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
                          <span>暂无关联任务</span>
                        </div>
                      )}
                      {d.external ? null : canAdd ? (
                        <Button className="new-host-task" kind="ghost" icon={Plus} onClick={() => add(id)}>
                          新建同步
                        </Button>
                      ) : (
                        <button className="blocked-task" onClick={() => showSection('health')}>
                          {connected ? '同步服务未运行' : '设备已离线'}
                          <span>
                            查看检测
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
                          ['连接方式', via[d.method]],
                          ['操作系统', d.os === 'ssh' ? '' : osName[d.os]],
                          ['主机地址', current ? '' : d.host],
                          [d.os === 'docker' ? '进入容器' : '登录命令', current || d.external ? '' : command(d)],
                          ['登录账户', d.user],
                          ['SSH 别名', !current && d.os !== 'docker' ? d.alias : ''],
                          ['端口', d.port ? String(d.port) : ''],
                          ['主机指纹', d.fingerprint],
                          ['Windows 用户', d.id === 'mac' && d.reverse ? s?.windows.user : ''],
                          ['默认命令行', d.reverse ? s?.defaultShell : ''],
                          ['Mac 登录密钥', d.id === 'mac' && d.reverse ? s?.windows.mac_side_key : ''],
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
                              ? { state: 'skipped', text: '待检测' }
                              : { state: d.tailOnline ? 'ok' : 'error', text: d.tailOnline ? '设备在线' : '设备离线' }
                          }
                        />
                      )}
                      <Socket
                        name={
                          d.external
                            ? 'Mutagen 会话'
                            : current
                              ? '本机访问'
                              : d.os === 'docker'
                                ? 'Docker 容器'
                                : 'Windows 登录 ' + osName[d.os]
                        }
                        alias={current || d.external ? undefined : command(d)}
                        item={
                          d.unchecked || d.tailOnline === false
                            ? { state: 'skipped', text: '待检测' }
                            : connected
                              ? {
                                  state: 'ok',
                                  text: d.external
                                    ? '已连接'
                                    : current
                                      ? '可访问'
                                      : d.os === 'docker'
                                        ? '运行中'
                                        : '可以免密登录',
                                }
                              : { state: 'error', text: '连接中断', detail: d.error }
                        }
                      />
                      {d.reverse && (
                        <Socket
                          name="Mac 登录 Windows"
                          alias={'ssh ' + (d.reverseAlias || s?.windows.mac_side_alias || '')}
                          item={
                            !connected || d.reverse === 'unknown'
                              ? { state: 'skipped', text: '未检测' }
                              : d.reverse === 'ok'
                                ? { state: 'ok', text: '可以免密登录' }
                                : { state: 'error', text: '回连失败', detail: d.error }
                          }
                        />
                      )}
                      <Socket name="同步服务" item={o?.syncService} />
                      {!session.remote && connected && d.reverse === 'failed' && <ReverseAccess device={d} />}
                      {check && (
                        <button type="button" className="last-check" onClick={() => openActivity(check.id)}>
                          {testing ? '查看检测过程' : '查看检测记录'}
                          <span>
                            {testing
                              ? check.current
                              : check.status === 'failed'
                                ? '失败'
                                : check.status === 'succeeded'
                                  ? '成功'
                                  : '已取消'}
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
                    ? '来自 Mutagen'
                    : testing
                      ? '正在检测…'
                      : check?.status === 'failed'
                        ? '检测失败'
                        : check?.status === 'succeeded'
                          ? '检测通过'
                          : d.checkedAt
                            ? formatTime(d.checkedAt) + ' 检测'
                            : '尚未检测'}
                </span>
                {!d.external && (
                  <Button className="test-host" busy={testing} icon={RefreshCw} onClick={test}>
                    测试连接
                  </Button>
                )}
                <Button kind="ghost" className="view-device-tasks" onClick={() => switchDevice(id)}>
                  {scope === id ? '返回主页' : '在主页查看'}
                  <ArrowUpRight size={15} />
                </Button>
              </div>
            </>
          ) : (
            <div className="manager-blank" role="status">
              <Search size={32} />
              <p>没有匹配的设备</p>
              <Button kind="text" small onClick={clearFilter}>
                清除筛选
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

const ruleWord: Record<WindowsSSH['sshRule'], [boolean, string]> = {
  restricted: [true, '只允许 Mac'],
  broad: [true, '允许的地址比 Mac 多'],
  disabled: [false, '被停用'],
  missing: [false, '没有规则'],
}

function Security({ ssh }: { ssh: WindowsSSH }) {
  const [ruleOk, ruleText] = ruleWord[ssh.sshRule]
  const items: [boolean, string, string][] = [
    [
      ssh.sshd.installed && ssh.sshd.automatic && ssh.sshd.running,
      'SSH 服务',
      ssh.sshd.installed
        ? ssh.sshd.running
          ? ssh.sshd.automatic
            ? '运行中，开机自动启动'
            : '运行中，但不会开机启动'
          : '没有运行'
        : '没有安装',
    ],
    [ruleOk, 'SSH 防火墙', ruleText],
    [
      ssh.panelRuleOk,
      `控制面板防火墙（${ssh.port}）`,
      ssh.panelRuleOk ? '只允许 Mac' : (ssh.panelRuleProblem ?? '没有规则'),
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
          去修复
        </Button>
      )}
    </div>
  )
}
