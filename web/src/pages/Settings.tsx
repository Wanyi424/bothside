import { Fragment, useEffect, useId, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { AnimatePresence, motion, useReducedMotion } from 'motion/react'
import {
  Check,
  ChevronDown,
  FolderOpen,
  FolderClosed,
  KeyRound,
  Link2,
  Power,
  SlidersHorizontal,
  LogOut,
  Server,
  type LucideIcon,
} from 'lucide-react'
import { api, EXIT_EVENT, type Shell, type Settings as Preferences } from '../api'
import { settingsData } from '../data'
import { useData, useUI, errorText } from '../panel'
import { ConnectTailscale } from './DeviceEditor'
import { Button, Copy, IconButton, Segments, Switch } from '../ui/controls'
import { PasswordForm } from './PasswordForm'
import { useThemeTransition } from './Header'
import { Emblem, categories, type Category } from './Marks'
import { glide, spring } from './art'

const themes = [
  { key: 'system', text: '跟随系统' },
  { key: 'light', text: '浅色' },
  { key: 'dark', text: '深色' },
] as const
const shells = [
  { key: 'cmd', text: 'CMD' },
  { key: 'powershell', text: 'PowerShell' },
] as const
const previewTypes: Category[] = ['design', 'docs', 'code', 'photo', 'archive']

// 缩略图沿用目录标识和实际界面的布局比例，主题切换前就能直接比较。
function SmallWindow({ mode }: { mode: 'dark' | 'light' }) {
  return (
    <span className={'mini-window mini-' + mode}>
      <span className="mini-bar">
        <i />
        <i />
        <i />
      </span>
      <span className="mini-area">
        <span className="mini-list">
          {previewTypes.map((type) => (
            <span key={type} className={'mini-folder ' + categories[type].hue}>
              <i />
              <Emblem type={type} />
            </span>
          ))}
        </span>
        <span className="mini-board">
          <span className="mini-head">
            <i />
            <i />
          </span>
          <span className="mini-data">
            <span className="mini-number">
              64<span>%</span>
            </span>
            <span className="mini-pixels" />
          </span>
          <span className="mini-pair">
            <i />
            <i />
          </span>
          <span className="mini-log">
            <i />
            <i />
            <i />
          </span>
        </span>
      </span>
    </span>
  )
}

function Appearance() {
  const { theme } = useUI()
  const switchTheme = useThemeTransition()
  const refs = useRef<(HTMLButtonElement | null)[]>([])
  const onKey = (event: KeyboardEvent, index: number) => {
    const to: Record<string, number> = {
      ArrowRight: (index + 1) % 3,
      ArrowDown: (index + 1) % 3,
      ArrowLeft: (index + 2) % 3,
      ArrowUp: (index + 2) % 3,
      Home: 0,
      End: 2,
    }
    if (!Object.hasOwn(to, event.key)) return
    event.preventDefault()
    const i = to[event.key],
      node = refs.current[i]
    if (node) {
      node.focus()
      switchTheme(themes[i].key, node)
    }
  }
  return (
    <div className="palette-options" role="radiogroup" aria-label="外观">
      {themes.map((option, index) => {
        const selected = option.key === theme
        return (
          <button
            role="radio"
            key={option.key}
            type="button"
            aria-checked={selected}
            data-choice={option.key}
            tabIndex={selected ? 0 : -1}
            ref={(node) => {
              refs.current[index] = node
            }}
            onKeyDown={(e) => onKey(e, index)}
            onClick={(e) => switchTheme(option.key, e.currentTarget)}
          >
            <span className="appearance-preview" aria-hidden="true">
              <span className="mini-clip">
                {option.key !== 'dark' && <SmallWindow mode="light" />}
                {option.key !== 'light' && <SmallWindow mode="dark" />}
              </span>
              {selected && <motion.span className="pref-frame" layoutId="appearance-frame" transition={spring} />}
            </span>
            <span className="choice-title">
              <span className="choice-bullet">
                <AnimatePresence>
                  {selected && (
                    <motion.span
                      initial={{ scale: 0.3, opacity: 0 }}
                      animate={{ scale: 1, opacity: 1 }}
                      exit={{ opacity: 0, scale: 0.6 }}
                      transition={spring}
                    >
                      <Check size={12} />
                    </motion.span>
                  )}
                </AnimatePresence>
              </span>
              {option.text}
            </span>
          </button>
        )
      })}
    </div>
  )
}

type Area = 'files' | 'password' | 'connection' | 'service' | 'access'
type FoldProps = {
  icon: LucideIcon
  title: string
  summary?: string
  open: boolean
  toggle: () => void
  children: ReactNode
}
function Fold({ icon: Icon, title, summary, open, toggle, children }: FoldProps) {
  const region = useId()
  const item = useRef<HTMLDivElement>(null)
  const reduce = useReducedMotion()
  const reveal = () => {
    if (!open || !item.current) return
    const body = item.current.closest<HTMLElement>('.dialog-body')
    if (!body) return
    const area = body.getBoundingClientRect(),
      bounds = item.current.getBoundingClientRect()
    const diff = Math.min(bounds.bottom - area.bottom + 18, bounds.top - area.top - 10)
    if (diff > 1) body.scrollBy({ top: diff, behavior: reduce ? 'instant' : 'smooth' })
  }
  return (
    <div className="pref-fold" ref={item} data-open={open}>
      <button type="button" className="pref-row" aria-expanded={open} aria-controls={region} onClick={toggle}>
        <Icon className="pref-icon" size={18} />
        <span className="pref-text">{title}</span>
        {summary && !open && <span className="pref-summary">{summary}</span>}
        <ChevronDown className="pref-chevron" size={16} />
      </button>
      <div id={region} inert={!open}>
        <AnimatePresence initial={false}>
          {open && (
            <motion.div
              style={{ overflow: 'hidden' }}
              onAnimationComplete={reveal}
              initial={{ height: 0, opacity: 0 }}
              animate={{ height: 'auto', opacity: 1 }}
              exit={{ height: 0, opacity: 0 }}
              transition={reduce ? { duration: 0 } : { ...glide, duration: 0.315 }}
            >
              <div className="pref-expand">{children}</div>
            </motion.div>
          )}
        </AnimatePresence>
      </div>
    </div>
  )
}

function Files({ settings }: { settings: Preferences }) {
  const { session } = useData()
  const { notify } = useUI()
  const open = async () => {
    try {
      await api.openLogs()
    } catch (e) {
      notify(errorText(e), true)
    }
  }
  return (
    <dl className="pref-paths">
      {[
        { label: '配置文件', path: settings.configFile },
        { label: '日志目录', path: settings.logDir },
        ...(settings.exePath ? [{ label: '程序位置', path: settings.exePath }] : []),
      ].map(({ label, path }, i) => (
        <div key={label}>
          <dt>{label}</dt>
          <dd>
            <code>
              {path.split(/(?<=[\\/])/).map((part, i) => (
                <Fragment key={i}>
                  {i > 0 && <wbr />}
                  {part}
                </Fragment>
              ))}
            </code>
            <Copy value={path} label={'复制' + label + '路径'} />
            {i === 1 && !session.remote && (
              <IconButton icon={FolderOpen} label="打开日志目录" onClick={open} size={16} />
            )}
          </dd>
        </div>
      ))}
    </dl>
  )
}

function Advanced({ s }: { s: Preferences }) {
  const { session, ops } = useData()
  const { run, confirm, notify } = useUI()
  const [port, setPort] = useState(String(s.port))
  const [busy, setBusy] = useState(false)
  const valid = /^\d{1,5}$/.test(port) && +port >= 1 && +port <= 65535
  const changed = Number(port) !== s.port
  const save = async () => {
    if (!changed || !valid || busy) return
    setBusy(true)
    try {
      await api.setPort(Number(port))
      await settingsData.reload()
      setPort(String(Number(port)))
      notify('端口已保存，重启后生效')
    } catch (e) {
      notify(errorText(e), true)
    } finally {
      setBusy(false)
    }
  }
  const shell = async (next: Shell) => {
    if (next === s.defaultShell) return
    if (
      !(await confirm({
        title: '切换默认命令行？',
        body:
          'Mac 下次登录 Windows 时将使用 ' +
          (next === 'cmd' ? 'CMD' : 'PowerShell') +
          '。此操作需要 Windows 管理员权限。',
        action: '切换',
      }))
    )
      return
    try {
      await run(() => api.setDefaultShell(next), { kind: 'settings', title: '切换默认命令行' })
    } catch (e) {
      notify(errorText(e), true)
    }
  }
  return (
    <div className="remote-extra">
      {s.devices.some((d) => d.reverse) && (
        <div className="pref-control">
          <span>登录 Windows 后使用</span>
          <Segments<Shell>
            label="命令行"
            disabled={session.remote || ops.some((o) => o.kind === 'settings' && o.status === 'running')}
            options={shells}
            value={s.defaultShell === 'powershell' ? 'powershell' : 'cmd'}
            onChange={shell}
          />
        </div>
      )}
      {session.remote && <small className="muted">请在 Windows 本机修改</small>}
      <div className="pref-control">
        <label htmlFor="prefs-port">控制面板端口</label>
        <div className="port-editor">
          <input
            id="prefs-port"
            disabled={session.remote}
            className="input mono port-input"
            inputMode="numeric"
            spellCheck={false}
            aria-invalid={!valid}
            value={port}
            onChange={(e) => setPort(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') void save()
              if (e.key === 'Escape' && port !== String(s.port)) {
                e.preventDefault()
                e.stopPropagation()
                setPort(String(s.port))
              }
            }}
          />
          {changed && (
            <Button small onClick={save} disabled={!valid} busy={busy} kind="primary">
              保存
            </Button>
          )}
        </div>
      </div>
      {!valid ? (
        <small role="alert" className="danger-text">
          请输入 1 至 65535 之间的端口号
        </small>
      ) : (
        (changed || s.port !== s.runningPort) && <small className="muted">重启后生效，当前端口为 {s.runningPort}</small>
      )}
    </div>
  )
}

function Background({ s }: { s: Preferences }) {
  const { overview, session, ops } = useData()
  const { confirm, notify, run } = useUI()
  const stopped = overview?.syncService.state !== 'ok'
  const [pending, set] = useState(false)
  const disabled = session.remote || pending || ops.some((o) => o.kind === 'daemon' && o.status === 'running')
  const prefs = async (data: Partial<Pick<Preferences, 'keepRunning' | 'waitForSync'>>) => {
    if (
      data.keepRunning === false &&
      !(await confirm({
        title: '退出面板时停止全部同步？',
        body: '退出 Bothside 将停止 Mutagen，包括命令行创建的会话。',
        danger: true,
        action: '确认更改',
      }))
    )
      return
    try {
      set(true)
      await api.preferences(data)
      await settingsData.reload()
    } catch (e) {
      notify(errorText(e), true)
    } finally {
      set(false)
    }
  }
  const toggle = async () => {
    if (
      !stopped &&
      !(await confirm({
        title: '停止同步服务？',
        body: '包括命令行会话在内的所有同步任务都会停止，文件和配置都会保留。',
        danger: true,
        action: '停止服务',
      }))
    )
      return
    try {
      set(true)
      await run(stopped ? api.startDaemon : api.stopDaemon, {
        kind: 'daemon',
        title: stopped ? '启动同步服务' : '停止同步服务',
      })
    } catch (e) {
      notify(errorText(e), true)
    } finally {
      set(false)
    }
  }
  return (
    <div className="remote-extra">
      <div className="pref-control">
        <span>退出面板后继续同步</span>
        <Switch
          label="退出面板后继续同步"
          value={s.keepRunning}
          disabled={disabled || session.remote}
          onChange={(v) => prefs({ keepRunning: v })}
        />
      </div>
      <div className="pref-control">
        <span>等待本轮同步完成</span>
        <Switch
          label="等待本轮同步完成"
          value={s.waitForSync}
          disabled={disabled}
          onChange={(v) => prefs({ waitForSync: v })}
        />
      </div>
      {s.waitForSync && <small className="muted">「立即同步」改为「同步并等待」，完成后显示本轮检查结果。</small>}
      <div className="pref-control">
        <span>Mutagen 0.18.1</span>
        <Button small disabled={disabled} onClick={toggle}>
          {stopped ? '启动服务' : '停止服务'}
        </Button>
      </div>
      {!session.remote && (
        <Button
          kind="text"
          small
          disabled={disabled}
          icon={LogOut}
          onClick={async () => {
            try {
              if (
                !(await confirm({
                  title: '退出 bothside？',
                  body: s.keepRunning
                    ? '控制面板将关闭，已运行的 Mutagen 服务会继续同步。'
                    : '控制面板和 Mutagen 将一起停止，包括所有命令行同步会话。',
                  action: '退出',
                  danger: !s.keepRunning,
                }))
              )
                return
              await api.exit()
              window.dispatchEvent(new CustomEvent(EXIT_EVENT, { detail: s.keepRunning }))
            } catch (e) {
              notify(errorText(e), true)
            }
          }}
        >
          退出面板
        </Button>
      )}
    </div>
  )
}
export function Settings() {
  const { notify } = useUI()
  const { session, settings: s, settingsError, refresh, overview } = useData()
  const [expanded, show] = useState<Area | null>(null)
  const [starting, setStarting] = useState(false)
  useEffect(() => {
    void refresh()
  }, [refresh])
  const access = session.remoteAccess
  const connected = access?.state === 'listening'
  const fold = (area: Area) => ({ open: expanded === area, toggle: () => show(expanded === area ? null : area) })
  const start = async (next: boolean) => {
    setStarting(true)
    try {
      await api.setAutostart(next)
      await settingsData.reload()
    } catch (e) {
      notify(errorText(e), true)
    } finally {
      setStarting(false)
    }
  }
  const panel = async (enabled: boolean) => {
    try {
      await api.panelAccess(enabled)
      await Promise.all([refresh(), settingsData.reload()])
      show(null)
      notify(enabled ? '已启用远程访问设置' : '已关闭远程访问')
    } catch (e) {
      notify(errorText(e), true)
    }
  }
  const logout = async () => {
    try {
      await api.logout()
      await refresh()
    } catch (e) {
      notify(errorText(e), true)
    }
  }
  return (
    <div className="dialog-body prefs-body">
      <section className="prefs-section appearance">
        <h3>外观</h3>
        <Appearance />
      </section>
      {settingsError && (
        <p role="alert" className="error-line">
          {settingsError}
          <Button small onClick={() => settingsData.reload()}>
            重试
          </Button>
        </p>
      )}
      {s ? (
        <section className="prefs-section">
          <h3>本机</h3>
          <div className="prefs-block">
            <div className="pref-row">
              <Power size={18} className="pref-icon" />
              <span className="pref-text">Windows 开机自启</span>
              <Switch label="开机自启" value={s.autostart} onChange={start} disabled={starting || session.remote} />
            </div>
            <Fold
              title="同步服务"
              icon={Server}
              summary={overview?.syncService.state === 'ok' ? '运行中' : '已停止'}
              {...fold('service')}
            >
              <Background s={s} />
            </Fold>
            <Fold title="文件与日志" icon={FolderClosed} {...fold('files')}>
              <Files settings={s} />
            </Fold>
          </div>
        </section>
      ) : (
        !settingsError && <p className="muted">正在读取设置</p>
      )}
      <section className="prefs-section">
        <h3>
          远程访问
          <span className="pref-online" data-ok={connected}>
            <i />
            {connected
              ? '已开启'
              : access?.state === 'waiting'
                ? '等待连接'
                : access?.state === 'error'
                  ? '开启失败'
                  : '未开启'}
          </span>
        </h3>
        <div className="prefs-block">
          {connected || access?.state === 'waiting' || access?.state === 'error' ? (
            <div className="pref-row pref-url">
              <Link2 size={18} className="pref-icon" />
              <span className="pref-text">访问地址</span>
              {connected && access.url ? (
                <Copy label="复制访问地址" value={access.url}>
                  <code>{access.url}</code>
                </Copy>
              ) : (
                <span className="pref-summary">
                  {access?.error || (access?.state === 'waiting' ? '等待 Tailscale 连接' : '设置密码后开启')}
                </span>
              )}
            </div>
          ) : null}
          {session.remote || connected || (session.passwordSet && (s?.tailscale || s?.remoteEnabled)) ? (
            <div className="pref-row">
              <Power size={18} className="pref-icon" />
              <span className="pref-text">通过 Tailscale 访问面板</span>
              <Switch
                label="通过 Tailscale 访问面板"
                value={s?.remoteEnabled ?? connected}
                onChange={panel}
                disabled={session.remote}
              />
            </div>
          ) : (
            <Fold title="通过 Tailscale 访问面板" icon={Link2} summary="开启" {...fold('access')}>
              {!s?.tailscale ? (
                <ConnectTailscale
                  changed={() => {
                    void refresh()
                    void settingsData.reload()
                  }}
                />
              ) : (
                <>
                  <p className="muted small">设置访问密码后，可从同一 Tailscale 网络的设备登录。</p>
                  <PasswordForm passwordSet={false} action="设置密码并开启" done={() => panel(true)} />
                </>
              )}
            </Fold>
          )}
          {session.passwordSet && !session.remote && (
            <Fold
              title="访问密码"
              icon={KeyRound}
              summary={session.passwordSet ? '修改' : '设置'}
              {...fold('password')}
            >
              <PasswordForm
                passwordSet={session.passwordSet}
                done={async () => {
                  show(null)
                  notify('访问密码已更新')
                  await refresh()
                }}
              />
            </Fold>
          )}
          {s && (
            <Fold
              title={s.devices.some((d) => d.reverse) ? '命令行与端口' : '面板端口'}
              icon={SlidersHorizontal}
              summary={
                s.devices.some((d) => d.reverse)
                  ? (s.defaultShell === 'powershell' ? 'PowerShell' : 'CMD') + ' · ' + s.port
                  : String(s.port)
              }
              {...fold('connection')}
            >
              <Advanced s={s} />
            </Fold>
          )}
        </div>
      </section>
      {session.remote && (
        <Button kind="ghost" icon={LogOut} onClick={logout}>
          退出登录
        </Button>
      )}
      <footer className="pref-version">
        bothside{' '}
        <code>
          {/^\d/.test(session.version) ? 'v' : ''}
          {session.version}
        </code>
      </footer>
    </div>
  )
}
