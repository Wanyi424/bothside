import { motion } from 'motion/react'
import { useState, type ReactNode } from 'react'
import { api, type HealthItem, type Overview, type SessionInfo, type SessionView, type Settings, type SyncSummary } from '../api'
import { overviewData, sessionsData, useOverview, useSessions, useSettings } from '../data'
import { formatAgo, formatCount, formatSize } from '../format'
import { useNow } from '../hooks'
import { runOp } from '../ops/activity'
import { goTo, href } from '../route'
import { Button, LinkButton } from '../ui/Button'
import { Logo, PathText, Skeleton } from '../ui/display'
import {
  IconArrowRight,
  IconCheck,
  IconChevronRight,
  IconCircleAlert,
  IconFolderOpen,
  IconMac,
  IconPause,
  IconPlay,
  IconPlus,
  IconRadar,
  IconRefresh,
  IconRetry,
  IconSync,
  IconTrash,
  IconWarning,
  IconWindows,
  IconZap,
} from '../ui/icons'
import { Menu, type MenuItem } from '../ui/Menu'
import { AddShare } from './AddShare'
import { conflictCount, displayName, shareActions, stagingPercent, stateLabel, stateTone, tones } from './shareUi'

// 首页：左列是 Windows，右列是 Mac，中间的主干是两台电脑之间的连接。
// 每个共享是一张横跨两边的卡片：两端是两边的文件夹，中间是名称和状态；点整张卡片进入详情。
// 当前状态下最该做的那件事（恢复、处理冲突、接管……）直接放在状态下面。
export function Bridge({ session }: { session: SessionInfo }) {
  const sessions = useSessions()
  const overview = useOverview()
  const settings = useSettings()
  const [adding, setAdding] = useState(false)
  const list = sessions.data ?? []
  const macHome = settings.data?.mac.user ? `/Users/${settings.data.mac.user}` : undefined

  return (
    <div className="bridge">
      <BridgeHead session={session} overview={overview.data} settings={settings.data} summary={sessions.summary} syncError={sessions.error} checkError={overview.error} />

      <div className="lanes">
        {sessions.loading && !sessions.data ? (
          <div className="lane lane--loading">
            <Skeleton lines={2} />
          </div>
        ) : (
          list.map((v, i) => <Lane key={v.id} v={v} index={i} macHome={macHome} local={!session.remote} />)
        )}
        <AddLane empty={list.length === 0 && !sessions.loading} disabled={!session.setupDone} onAdd={() => setAdding(true)} index={list.length} />
      </div>

      <AddShare open={adding} onClose={() => setAdding(false)} macHome={macHome} />
    </div>
  )
}

// ---- 顶部：两台电脑和它们之间的连接 ----

type LinkState = 'ok' | 'warn' | 'error' | 'off'

function itemLink(i?: HealthItem): LinkState {
  if (!i) return 'off'
  return i.state === 'ok' ? 'ok' : i.state === 'warning' ? 'warn' : i.state === 'error' ? 'error' : 'off'
}

const linkWord: Record<LinkState, string> = { ok: '正常', warn: '需要注意', error: '失败', off: '还没有配置' }

function BridgeHead({ session, overview, settings, summary, syncError, checkError }: {
  session: SessionInfo
  overview: Overview | null
  settings: Settings | null
  summary?: SyncSummary
  syncError: string
  checkError: string
}) {
  const now = useNow(true, 5000)
  const syncing = summary?.state === 'syncing'
  const macOnline = overview?.devices.state === 'ok'
  const macLink: LinkState = overview?.devices.state === 'warning' ? 'warn' : overview?.devices.state === 'error' ? 'error' : 'ok'
  // 右边两条线分别是两个方向的免密登录（箭头表示方向）。Mac 不在线时两条都断开。
  const toMac = macLink !== 'ok' ? macLink : itemLink(overview?.windowsToMac)
  const toWin = macLink !== 'ok' ? macLink : itemLink(overview?.macToWindows)
  const service = overview?.syncService

  const test = () => runOp(api.testConnection, { title: '测试连接', done: '连接测试完成', onFinish: () => void overviewData.reload() })

  // 重连中的目录和 SSH 测试各有独立结果，不能用其中一项推断另一项。
  let status: { tone: string; text: string; action?: ReactNode }
  if (checkError) status = { tone: 'warn', text: '无法更新连接状态' }
  else if (!overview || overview.checking) status = { tone: 'off', text: '正在检测连接…' }
  else if (!session.setupDone)
    status = {
      tone: 'warn',
      text: '还没完成初始设置',
      action: (
        <LinkButton href={href({ page: 'setup' })} variant="primary" size="sm">
          继续设置
        </LinkButton>
      ),
    }
  else if (service?.action === 'start-daemon' || service?.action === 'restart-daemon') {
    const restart = service.action === 'restart-daemon'
    status = {
      tone: 'error',
      text: restart ? '同步服务版本不一致' : '同步服务没有运行',
      action: (
        <Button
          size="sm"
          variant="primary"
          icon={<IconZap size={14} />}
          onClick={() =>
            runOp(restart ? api.restartDaemon : api.startDaemon, {
              title: restart ? '用内置版本重启同步服务' : '启动同步服务',
              done: '同步服务已启动',
              onSuccess: () => {
                void overviewData.reload()
                void sessionsData.reload()
              },
            })
          }
        >
          {restart ? '用内置版本重启' : '启动'}
        </Button>
      ),
    }
  } else if (service?.state === 'error') status = { tone: 'error', text: service.text }
  else if (overview.devices.state !== 'ok')
    status = {
      tone: overview.devices.state === 'warning' ? 'warn' : 'error',
      text: overview.devices.text,
      action: (
        <Button size="sm" icon={<IconRadar size={14} />} onClick={test}>
          测试连接
        </Button>
      ),
    }
  else if (toMac === 'error' || toWin === 'error')
    status = {
      tone: 'error',
      text: toMac === 'error' ? overview.windowsToMac.text : overview.macToWindows.text,
      action: (
        <LinkButton href={href({ page: 'connection' })} size="sm">
          查看连接
        </LinkButton>
      ),
    }
  else status = { tone: 'ok', text: '' }

  const sync = syncError ? { tone: 'error', text: '无法读取同步状态' }
    : summary ? { tone: tones[summary.state], text: summary.text }
    : { tone: 'off', text: '正在读取同步状态…' }
  const tone = status.text ? status.tone : sync.tone

  return (
    <header className="bridge-head">
      <div className="bridge-head__side">
        <Plate side="windows" name={session.hostname || 'Windows'} ip={settings?.windows.tailscale_ip} online />
        <Wire state="ok" local flow={syncing} delay={0.1} />
      </div>

      <div className="hub">
        <motion.div
          className={`hub__core hub__core--${tone}`}
          initial={{ scale: 0.6, opacity: 0 }}
          animate={{ scale: 1, opacity: 1 }}
          transition={{ type: 'spring', stiffness: 300, damping: 20 }}
          data-tip={service ? `同步服务：${service.text}` : undefined}
        >
          <span className="hub__ring" />
          <Logo size={30} linked={tone === 'ok' || tone === 'sync'} />
        </motion.div>
      </div>

      <div className="bridge-head__side bridge-head__side--mac">
        <div className="wires">
          <Wire state={toMac} dir="right" flow={toMac === 'ok' && syncing} tip={`Windows 登录 Mac：${overview?.windowsToMac.text ?? linkWord[toMac]}`} delay={0.25} />
          <Wire state={toWin} dir="left" tip={`Mac 登录 Windows：${overview?.macToWindows.text ?? linkWord[toWin]}`} delay={0.32} />
        </div>
        <Plate side="mac" name={settings?.mac.tailscale_name || 'Mac'} ip={settings?.mac.tailscale_ip} online={macOnline} />
      </div>

      <div className="hub-status">
        {session.setupDone && !(syncError && service?.action) && (
          <span className={`hub-status__text hub-status__text--${sync.tone}`} data-tip={syncError || undefined}>{sync.text}</span>
        )}
        {status.text && <span className={`hub-status__text hub-status__text--${status.tone}`} data-tip={checkError || undefined}>{status.text}</span>}
        {status.action}
        {overview && !overview.checking && !status.action && (
          <button className="hub-status__check" onClick={() => void test()} data-tip="重新测试两个方向的登录">
            {formatAgo(overview.checkedAt, now)}检测
            <IconRefresh size={12} />
          </button>
        )}
      </div>
    </header>
  )
}

function Plate({ side, name, ip, online }: { side: 'windows' | 'mac'; name: string; ip?: string; online?: boolean }) {
  return (
    <motion.div className={`plate plate--${side}`} initial={{ opacity: 0, x: side === 'windows' ? -12 : 12 }} animate={{ opacity: 1, x: 0 }} transition={{ type: 'spring', stiffness: 260, damping: 26 }}>
      <span className={`plate__icon ${online ? 'is-online' : ''}`}>{side === 'windows' ? <IconWindows size={22} /> : <IconMac size={22} />}</span>
      <span className="plate__text">
        <span className="plate__name">{name}</span>
        <span className="plate__ip mono">{ip ?? '—'}</span>
      </span>
    </motion.div>
  )
}

// Wire 是一段连接线：正常是实线，出问题是虚线并变色；dir 画出方向箭头；flow 时有光点沿线流动。
function Wire({ state, dir, flow, local, tip, delay = 0 }: { state: LinkState; dir?: 'left' | 'right'; flow?: boolean; local?: boolean; tip?: string; delay?: number }) {
  return (
    <div className={`wire wire--${state} ${dir ? `wire--${dir}` : ''} ${flow ? 'wire--flow' : ''} ${local ? 'wire--local' : ''}`} data-tip={tip}>
      <motion.span className="wire__line" initial={{ scaleX: 0 }} animate={{ scaleX: 1 }} transition={{ delay, duration: 0.55, ease: [0.2, 0.7, 0.2, 1] }} />
      {dir && <span className="wire__arrow" />}
    </div>
  )
}

// ---- 每个共享一张卡片 ----

const nodeIcon: Record<string, ReactNode> = {
  ok: <IconCheck size={12} strokeWidth={3} />,
  sync: <IconSync size={12} strokeWidth={2.5} />,
  wait: <IconRadar size={12} strokeWidth={2.5} />,
  warn: <IconWarning size={12} strokeWidth={2.5} />,
  error: <IconCircleAlert size={12} strokeWidth={2.5} />,
  muted: <IconPause size={12} strokeWidth={2.5} />,
}

function Lane({ v, index, macHome, local }: { v: SessionView; index: number; macHome?: string; local: boolean }) {
  const tone = stateTone(v)
  const pct = stagingPercent(v)
  const macDown = v.state === 'connecting' || v.state === 'disconnected'
  const dashed = v.paused || v.missing || v.state === 'halted'
  const open = () => goTo({ page: 'share', id: v.id })

  // 当前状态下最该做的一件事。
  let next: ReactNode = null
  if (v.missing) next = <NextAction icon={<IconRetry size={13} />} label="重新创建" onClick={() => shareActions.recreate(v)} />
  else if (v.paused) next = <NextAction icon={<IconPlay size={13} />} label="恢复同步" onClick={() => shareActions.resume(v)} />
  else if (v.state === 'halted') next = <NextAction label="查看原因" onClick={open} />
  else if (conflictCount(v) > 0) next = <NextAction label="处理冲突" onClick={open} />
  else if (!v.managed && v.adoptable) next = <NextAction label="接管" onClick={() => shareActions.adopt(v)} />

  const menu: MenuItem[] = [{ label: '查看详情', icon: <IconArrowRight size={15} />, onSelect: open }]
  if (v.missing) {
    menu.push({ label: '重新创建', icon: <IconRetry size={15} />, onSelect: () => void shareActions.recreate(v) })
    menu.push('divider', { label: '移除记录', icon: <IconTrash size={15} />, danger: true, onSelect: () => void shareActions.removeMissing(v) })
  } else {
    menu.push({ label: '立即同步', icon: <IconRefresh size={15} />, onSelect: () => void shareActions.flush(v) })
    if (v.paused) menu.push({ label: '恢复同步', icon: <IconPlay size={15} />, onSelect: () => void shareActions.resume(v) })
    else menu.push({ label: '暂停', icon: <IconPause size={15} />, onSelect: () => void shareActions.pause(v) })
    if (!v.managed && v.adoptable) menu.push({ label: '接管', icon: <IconCheck size={15} />, onSelect: () => void shareActions.adopt(v) })
    if (local) menu.push({ label: '在资源管理器中打开', icon: <IconFolderOpen size={15} />, onSelect: () => void shareActions.openWindows(v) })
    menu.push('divider', { label: '删除共享', icon: <IconTrash size={15} />, danger: true, onSelect: () => void shareActions.remove(v) })
  }

  return (
    <motion.article
      className={`lane lane--${tone} ${macDown ? 'lane--mac-down' : ''} ${dashed ? 'lane--dashed' : ''} ${v.state === 'syncing' ? 'lane--flowing' : ''}`}
      initial={{ opacity: 0, y: 12 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ delay: 0.12 + index * 0.05, duration: 0.35, ease: [0.2, 0.7, 0.2, 1] }}
      onClick={open}
      onKeyDown={(e) => {
        if (e.key === 'Enter' && e.target === e.currentTarget) open()
      }}
      role="link"
      tabIndex={0}
      aria-label={`${displayName(v)}，${stateLabel(v)}，打开详情`}
    >
      <div className="lane__end lane__end--win">
        <div className="lane__folder">
          <PathText path={v.alpha.path} />
          <Stats side={v.alpha} />
        </div>
        <span className="lane__wire" />
      </div>

      <div className="lane__node">
        <span className="lane__link" />
        <div className="lane__core">
        <span className="lane__name">
          <span className="lane__name-text">{displayName(v)}</span>
          <IconChevronRight className="lane__go" size={15} strokeWidth={2.5} />
        </span>
        <span className={`node-chip node-chip--${tone}`}>
          <span className="node-chip__icon">{nodeIcon[tone]}</span>
          {stateLabel(v)}
          {!v.managed && <span className="node-chip__extra">· 手动创建</span>}
        </span>
        {pct !== null && (
          <span className="lane__progress" aria-hidden="true">
            <span style={{ width: `${pct}%` }} />
          </span>
        )}
        {next}
        </div>
        <span className="lane__link lane__link--r" />
      </div>

      <div className="lane__end lane__end--mac">
        <span className="lane__wire" />
        <div className="lane__folder">
          <PathText path={v.beta.path} home={macHome} />
          <Stats side={v.beta} />
        </div>
      </div>

      <div className="lane__menu" onClick={(e) => e.stopPropagation()}>
        <Menu items={menu} />
      </div>
    </motion.article>
  )
}

// NextAction 是状态下面的那个按钮。外面包一层拦住点击：卡片本身点了会进入详情。
function NextAction({ icon, label, onClick }: { icon?: ReactNode; label: string; onClick: () => unknown }) {
  return (
    <span className="lane__next" onClick={(e) => e.stopPropagation()} onKeyDown={(e) => e.stopPropagation()}>
      <Button size="sm" variant="secondary" icon={icon} onClick={onClick}>
        {label}
      </Button>
    </span>
  )
}

function Stats({ side }: { side: SessionView['alpha'] }) {
  if (!side.scanned) return <span className="lane__stats">{side.connected ? '正在扫描…' : '未连接'}</span>
  return (
    <span className="lane__stats">
      {formatCount(side.files)} 个文件 · {formatSize(side.totalSize)}
    </span>
  )
}

// AddLane：主干末端一张虚线卡片，整张都可以点，点开后选两边的文件夹。
function AddLane({ empty, disabled, onAdd, index }: { empty: boolean; disabled: boolean; onAdd: () => void; index: number }) {
  return (
    <motion.div initial={{ opacity: 0, y: 12 }} animate={{ opacity: 1, y: 0 }} transition={{ delay: 0.16 + index * 0.05, duration: 0.35, ease: [0.2, 0.7, 0.2, 1] }}>
      <button type="button" className={`lane lane--add ${empty ? 'lane--add-empty' : ''}`} disabled={disabled} onClick={onAdd} data-tip={disabled ? '先完成初始设置' : undefined}>
        <span className="lane__end lane__end--win">
          <span className="ghost-folder">
            <IconWindows size={15} />
            Windows 文件夹
          </span>
          <span className="lane__wire" />
        </span>
        <span className="lane__node">
          <span className="lane__link" />
          <span className="lane__core">
            <span className="add-node">
              <IconPlus size={20} />
            </span>
            <span className="add-node__label">添加共享</span>
          </span>
          <span className="lane__link lane__link--r" />
        </span>
        <span className="lane__end lane__end--mac">
          <span className="lane__wire" />
          <span className="ghost-folder">
            Mac 文件夹
            <IconMac size={15} />
          </span>
        </span>
      </button>
      {empty && !disabled && <p className="lanes__hint">选一个 Windows 文件夹和一个 Mac 文件夹，两边的内容就会保持一致</p>}
    </motion.div>
  )
}
