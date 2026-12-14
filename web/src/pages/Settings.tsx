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
  type LucideIcon,
} from 'lucide-react'
import { api, type Shell, type Settings as Preferences } from '../api'
import { settingsData } from '../data'
import { useData, useUI, errorText } from '../panel'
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

type Area = 'files' | 'password' | 'connection'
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
      {session.remote && <small className="muted">请在 Windows 本机修改</small>}
      <div className="pref-control">
        <label htmlFor="prefs-port">控制面板端口</label>
        <div className="port-editor">
          <input
            id="prefs-port"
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

export function Settings() {
  const { notify } = useUI()
  const { session, settings: s, settingsError, refresh } = useData()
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
              <Switch label="开机自启" value={s.autostart} onChange={start} disabled={starting} />
            </div>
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
          <Fold title="访问密码" icon={KeyRound} summary={session.passwordSet ? '修改' : '设置'} {...fold('password')}>
            <PasswordForm
              passwordSet={session.passwordSet}
              done={async () => {
                show(null)
                notify('访问密码已更新')
                await refresh()
              }}
            />
          </Fold>
          {s && (
            <Fold
              title="命令行与端口"
              icon={SlidersHorizontal}
              summary={(s.defaultShell === 'powershell' ? 'PowerShell' : 'CMD') + ' · ' + s.port}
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
