import { useEffect, useState } from 'react'
import { CircleCheck, CircleX, LoaderCircle, Minus, RefreshCw, ArrowUpRight, TriangleAlert } from 'lucide-react'
import { api, type HealthItem, type WindowsSSH } from '../api'
import { overviewData } from '../data'
import { useData, useUI, errorText } from '../panel'
import { Button, Copy, Dialog, Disclosure, Platform } from '../ui/controls'
import { goTo } from '../route'
import { formatTime } from '../format'
import { Bridge } from './Header'
import { connection } from '../status'

const setup = () => goTo({ page: 'setup' })

export function ServiceButton({ item }: { item: HealthItem }) {
  const { run, notify, confirm } = useUI()
  const { ops } = useData()
  const [pending, setPending] = useState(false)
  if (!item.action) return null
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
            <Copy value={'ssh ' + alias} label="复制命令">
              <code>ssh {alias}</code>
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

export function Connection({ close }: { close: () => void }) {
  const { session, settings: s, overview: o, testing, summary, syncError, settingsError, overviewError } = useData()
  const { run, notify } = useUI()
  const [pending, setPending] = useState(false)
  // 先展示上次结果和检测时间，同时核对当前连接。
  useEffect(() => {
    void overviewData.reload(true)
  }, [])
  const test = async () => {
    setPending(true)
    try {
      await run(api.testConnection, { kind: 'check', title: '测试连接', quiet: true })
    } catch (e) {
      notify(errorText(e), true)
    } finally {
      setPending(false)
    }
  }
  const state = connection(o)
  const checked = o && Date.parse(o.checkedAt) > 0
  return (
    <Dialog title="设备连接" onClose={close} className="pair-sheet">
      <div className="dialog-body">
        <div className="machines" data-state={state.kind}>
          <div>
            <Platform side="windows" size={22} />
            <b>{session.hostname || 'Windows'}</b>
            {s?.windows.tailscale_ip && (
              <Copy label="复制 Windows 地址" value={s.windows.tailscale_ip}>
                <code>{s.windows.tailscale_ip}</code>
              </Copy>
            )}
          </div>
          <Bridge working={testing} />
          <div>
            <Platform side="mac" size={24} />
            <b>{s?.mac.tailscale_name || 'Mac'}</b>
            {s?.mac.tailscale_ip && (
              <Copy label="复制 Mac 地址" value={s.mac.tailscale_ip}>
                <code>{s.mac.tailscale_ip}</code>
              </Copy>
            )}
          </div>
        </div>
        {settingsError && <p className="error-line">{settingsError}</p>}
        {overviewError && <p className="error-line">{overviewError}</p>}
        {o?.devices.state && o.devices.state !== 'ok' && <Socket name="Tailscale" item={o.devices} />}
        {(o || !overviewError) && (
          <>
            <Socket name="Windows 登录 Mac" alias={s?.mac.ssh_alias} item={o?.windowsToMac} />
            <Socket name="Mac 登录 Windows" alias={s?.windows.mac_side_alias} item={o?.macToWindows} />
            <Socket name="同步服务" item={o?.syncService} />
          </>
        )}
        {(syncError || summary) && (
          <div className="sync-summary">
            <span>共享目录</span>
            <span>{syncError || summary?.text}</span>
          </div>
        )}
        {s && (
          <Disclosure title="连接详情">
            <dl className="facts">
              {(
                [
                  ['Windows 用户', s.windows.user],
                  ['默认命令行', s.defaultShell === 'powershell' ? 'PowerShell' : s.defaultShell],
                  ['Mac 登录密钥', s.windows.mac_side_key],
                  ['Mac 用户', s.mac.user],
                  ['Mac 主机指纹', s.mac.host_key_fingerprint],
                ] as const
              ).map(([label, value]) =>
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
            {s.windowsSsh && <Security ssh={s.windowsSsh} />}
          </Disclosure>
        )}
        <Button kind="text" small onClick={setup}>
          {session.setupDone ? '重新运行设置向导' : '继续设置'}
          <ArrowUpRight size={14} />
        </Button>
      </div>
      <div className="dialog-foot">
        <span className="small muted">
          {testing ? '正在测试连接' : checked ? formatTime(o.checkedAt) + ' 检测' : '尚未检测'}
        </span>
        <Button onClick={test} icon={RefreshCw} busy={testing || pending} kind="primary">
          测试连接
        </Button>
      </div>
    </Dialog>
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
