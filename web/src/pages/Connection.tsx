import { motion } from 'motion/react'
import type { ReactNode } from 'react'
import { api, type HealthItem, type SessionInfo, type WindowsSSH } from '../api'
import { overviewData, sessionsData, settingsData, useOverview, useSessions, useSettings } from '../data'
import { formatAgo } from '../format'
import { useNow } from '../hooks'
import { useLive } from '../live'
import { runOp } from '../ops/activity'
import { href } from '../route'
import { Button, LinkButton } from '../ui/Button'
import { Chip, Copyable, Skeleton } from '../ui/display'
import { tones } from './shareUi'
import { IconCheck, IconMac, IconRadar, IconWindows, IconX } from '../ui/icons'

// 连接页：左右是两台电脑，中间两条带方向的轨道就是两个方向的免密登录，轨道上是登录命令。
// 方向、是否正常都由轨道本身表达，不再重复写"Windows""Mac""正常"。
export function Connection({ session }: { session: SessionInfo }) {
  const overview = useOverview()
  const { summary, error } = useSessions()
  const settings = useSettings()
  const now = useNow(true, 5000)
  const s = settings.data
  const o = overview.data
  const { ops } = useLive()
  const testing = !!o?.checking || !!ops?.some((op) => op.kind === 'check' && op.status === 'running')

  const test = () => {
    // 不打开活动面板：轨道上的信号就是进度；结束后右上角提示，可以点开看过程。
    return runOp(api.testConnection, {
      title: '测试连接',
      done: '连接测试完成',
      quiet: true,
      onFinish: () => {
        void overviewData.reload()
        void sessionsData.reload()
        void settingsData.reload()
      },
    })
  }

  if (!s) {
    return (
      <div className="connection">
        <div className="link-map">
          <Skeleton lines={4} />
        </div>
      </div>
    )
  }

  const macOnline = o?.devices.state === 'ok'
  return (
    <div className="connection">
      <section className="link-map" aria-label="两台电脑之间的连接">
        <Machine side="windows" name={session.hostname || 'Windows'} ip={s.windows.tailscale_ip} online />

        <div className="tracks">
          <Track dir="right" item={o?.windowsToMac} command={s.mac.ssh_alias ? `ssh ${s.mac.ssh_alias}` : ''} hint="在 Windows 终端里运行，登录 Mac" testing={testing} />
          <Track dir="left" item={o?.macToWindows} command={s.windows.mac_side_alias ? `ssh ${s.windows.mac_side_alias}` : ''} hint="在 Mac 终端里运行，登录这台 Windows" testing={testing} />
          <div className="tracks__test">
            <Button size="sm" variant="ghost" icon={<IconRadar size={14} />} busy={testing} onClick={test} tip={o && !testing ? `${formatAgo(o.checkedAt, now)}检测过` : undefined}>
              {testing ? '正在测试…' : '测试连接'}
            </Button>
          </div>
        </div>

        <Machine side="mac" name={s.mac.tailscale_name || 'Mac'} ip={s.mac.tailscale_ip} online={macOnline} offline={o && !macOnline ? o.devices.text : undefined} />
      </section>

      <div className="sync-facts">
        {o?.syncService.state && (
          <Chip tone={o.syncService.state === 'ok' ? 'ok' : 'error'}>同步服务 · {o.syncService.text}</Chip>
        )}
        {error ? <Chip tone="error">无法读取同步状态</Chip> : summary && (
          <a href={href({ page: 'sync' })}><Chip tone={tones[summary.state]}>共享目录 · {summary.text}</Chip></a>
        )}
        {overview.error && <Chip tone="warn">无法更新连接状态</Chip>}
      </div>

      <div className="machine-details">
        <section className="panel" aria-label="这台 Windows">
          <Facts
            rows={[
              ['登录用户名', s.windows.user],
              ['Mac 登录后使用', shellName(s.defaultShell)],
              ['Mac 用来登录的密钥', s.windows.mac_side_key && <span className="mono small">{s.windows.mac_side_key}</span>],
            ]}
          />
          {s.windowsSsh && <Security ssh={s.windowsSsh} />}
        </section>
        <section className="panel" aria-label="Mac">
          <Facts
            rows={[
              ['登录用户名', s.mac.user],
              ['Windows 上的别名', s.mac.ssh_alias && <span className="mono">{s.mac.ssh_alias}</span>],
              ['主机指纹', s.mac.host_key_fingerprint && <span className="mono small">{s.mac.host_key_fingerprint}</span>],
            ]}
          />
        </section>
      </div>

      <div className="connection__foot">
        <LinkButton href={href({ page: 'setup' })} variant="ghost" size="sm">
          重新运行设置向导
        </LinkButton>
      </div>
    </div>
  )
}

function shellName(v: string): string {
  if (v === 'cmd') return 'CMD'
  if (v === 'powershell') return 'PowerShell'
  return v || '—'
}

function Machine({ side, name, ip, online, offline }: { side: 'windows' | 'mac'; name: string; ip?: string; online?: boolean; offline?: string }) {
  return (
    <motion.div className={`machine machine--${side}`} initial={{ opacity: 0, y: 10 }} animate={{ opacity: 1, y: 0 }} transition={{ duration: 0.35, ease: [0.2, 0.7, 0.2, 1] }}>
      <span className={`machine__screen ${online ? 'is-online' : ''}`} data-tip={online ? '在线' : offline}>
        {side === 'windows' ? <IconWindows size={34} strokeWidth={1.5} /> : <IconMac size={34} strokeWidth={1.5} />}
        <span className="machine__led" />
      </span>
      <span className="machine__name">{name}</span>
      {ip ? <Copyable text={ip} size="sm" /> : <span className="muted">—</span>}
      {offline && <span className="machine__offline">{offline}</span>}
    </motion.div>
  )
}

// Track 是一个方向的登录：轨道的颜色和终点的小圆标表示是否正常，轨道中间是可以复制的命令。
function Track({ dir, item, command, hint, testing }: { dir: 'left' | 'right'; item?: HealthItem; command: string; hint: string; testing: boolean }) {
  const pending = testing && !item?.state
  const state = item?.state || 'unconfigured'
  return (
    <div className={`track track--${dir} track--${state} ${pending ? 'is-testing' : ''}`}>
      <div className="track__rail">
        <span className="track__line" />
        <span className="track__pulse" />
        <span className="track__end" data-tip={item?.text}>
          {state === 'ok' ? <IconCheck size={12} strokeWidth={3} /> : state === 'error' ? <IconX size={12} strokeWidth={3} /> : null}
        </span>
        <span className="track__cmd" data-tip={hint}>
          {command ? <Copyable text={command} size="md" prefix="$" /> : <span className="track__none">还没有配置</span>}
        </span>
      </div>
      {state === 'error' && item?.detail && <p className="track__detail">{item.detail}</p>}
      {state === 'skipped' && <p className="track__detail muted">未检测 · {item?.detail}</p>}
    </div>
  )
}

function Facts({ rows }: { rows: [string, ReactNode][] }) {
  return (
    <dl className="facts">
      {rows.map(([k, v]) => (
        <div key={k} className="facts__row">
          <dt>{k}</dt>
          <dd>{v || '—'}</dd>
        </div>
      ))}
    </dl>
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
    [ssh.sshd.installed && ssh.sshd.automatic && ssh.sshd.running, 'SSH 服务', ssh.sshd.installed ? (ssh.sshd.running ? (ssh.sshd.automatic ? '运行中，开机自动启动' : '运行中，但不会开机启动') : '没有运行') : '没有安装'],
    [ruleOk, 'SSH 防火墙', ruleText],
    [ssh.panelRuleOk, `控制面板防火墙（${ssh.port}）`, ssh.panelRuleOk ? '只允许 Mac' : ssh.panelRuleProblem ?? '没有规则'],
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
        <LinkButton href={href({ page: 'setup' })} variant="primary" size="sm">
          去修复
        </LinkButton>
      )}
    </div>
  )
}
