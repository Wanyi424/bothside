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
import { tr, useT } from '../i18n'
import { common } from '../i18n/common'
import { settings } from '../i18n/settings'

// 主题选项的文字按当前语言取。
const themes = [
  { key: 'system', text: () => tr(settings, 'themeSystem') },
  { key: 'light', text: () => tr(settings, 'themeLight') },
  { key: 'dark', text: () => tr(settings, 'themeDark') },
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
  const t = useT()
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
    <div className="palette-options" role="radiogroup" aria-label={t(settings, 'appearance')}>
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
              {option.text()}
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

function Files({ settings: prefs }: { settings: Preferences }) {
  const t = useT()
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
        { label: t(settings, 'configFile'), path: prefs.configFile },
        { label: t(settings, 'logDir'), path: prefs.logDir },
        ...(prefs.exePath ? [{ label: t(settings, 'exePath'), path: prefs.exePath }] : []),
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
            <Copy value={path} label={t(settings, 'copyPath', { label })} />
            {i === 1 && !session.remote && (
              <IconButton icon={FolderOpen} label={t(settings, 'openLogDir')} onClick={open} size={16} />
            )}
          </dd>
        </div>
      ))}
    </dl>
  )
}

function Advanced({ s }: { s: Preferences }) {
  const t = useT()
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
      notify(t(settings, 'portSaved'))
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
        title: t(settings, 'switchShellTitle'),
        body: t(settings, 'switchShellBody', { shell: next === 'cmd' ? 'CMD' : 'PowerShell' }),
        action: t(settings, 'switchShell'),
      }))
    )
      return
    try {
      await run(() => api.setDefaultShell(next), { kind: 'settings', title: t(settings, 'switchShellOp') })
    } catch (e) {
      notify(errorText(e), true)
    }
  }
  return (
    <div className="remote-extra">
      {s.devices.some((d) => d.reverse) && (
        <div className="pref-control">
          <span>{t(settings, 'shellAfterLogin')}</span>
          <Segments<Shell>
            label={t(settings, 'shell')}
            disabled={session.remote || ops.some((o) => o.kind === 'settings' && o.status === 'running')}
            options={shells}
            value={s.defaultShell === 'powershell' ? 'powershell' : 'cmd'}
            onChange={shell}
          />
        </div>
      )}
      {session.remote && <small className="muted">{t(settings, 'changeOnWindows')}</small>}
      <div className="pref-control">
        <label htmlFor="prefs-port">{t(settings, 'panelPort')}</label>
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
              {t(common, 'save')}
            </Button>
          )}
        </div>
      </div>
      {!valid ? (
        <small role="alert" className="danger-text">
          {t(settings, 'portInvalid')}
        </small>
      ) : (
        (changed || s.port !== s.runningPort) && (
          <small className="muted">{t(settings, 'portRestart', { port: s.runningPort })}</small>
        )
      )}
    </div>
  )
}

function Background({ s }: { s: Preferences }) {
  const t = useT()
  const { overview, session, ops } = useData()
  const { confirm, notify, run } = useUI()
  const stopped = overview?.syncService.state !== 'ok'
  const [pending, set] = useState(false)
  const disabled = session.remote || pending || ops.some((o) => o.kind === 'daemon' && o.status === 'running')
  const prefs = async (data: Partial<Pick<Preferences, 'keepRunning' | 'waitForSync'>>) => {
    if (
      data.keepRunning === false &&
      !(await confirm({
        title: t(settings, 'stopAllTitle'),
        body: t(settings, 'stopAllBody'),
        danger: true,
        action: t(settings, 'confirmChange'),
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
        title: t(settings, 'stopServiceTitle'),
        body: t(settings, 'stopServiceBody'),
        danger: true,
        action: t(settings, 'stopService'),
      }))
    )
      return
    try {
      set(true)
      await run(stopped ? api.startDaemon : api.stopDaemon, {
        kind: 'daemon',
        title: t(settings, stopped ? 'startServiceOp' : 'stopServiceOp'),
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
        <span>{t(settings, 'keepSyncing')}</span>
        <Switch
          label={t(settings, 'keepSyncing')}
          value={s.keepRunning}
          disabled={disabled || session.remote}
          onChange={(v) => prefs({ keepRunning: v })}
        />
      </div>
      <div className="pref-control">
        <span>{t(settings, 'waitForSync')}</span>
        <Switch
          label={t(settings, 'waitForSync')}
          value={s.waitForSync}
          disabled={disabled}
          onChange={(v) => prefs({ waitForSync: v })}
        />
      </div>
      {s.waitForSync && <small className="muted">{t(settings, 'waitForSyncHint')}</small>}
      <div className="pref-control">
        <span>Mutagen 0.18.1</span>
        <Button small disabled={disabled} onClick={toggle}>
          {t(settings, stopped ? 'startService' : 'stopService')}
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
                  title: t(settings, 'quitTitle'),
                  body: t(settings, s.keepRunning ? 'quitBodyKeep' : 'quitBodyStop'),
                  action: t(settings, 'quit'),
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
          {t(settings, 'quitPanel')}
        </Button>
      )}
    </div>
  )
}
export function Settings() {
  const t = useT()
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
      notify(t(settings, enabled ? 'remoteSettingsOn' : 'remoteAccessOff'))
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
        <h3>{t(settings, 'appearance')}</h3>
        <Appearance />
      </section>
      {settingsError && (
        <p role="alert" className="error-line">
          {settingsError}
          <Button small onClick={() => settingsData.reload()}>
            {t(common, 'retry')}
          </Button>
        </p>
      )}
      {s ? (
        <section className="prefs-section">
          <h3>{t(settings, 'thisPc')}</h3>
          <div className="prefs-block">
            <div className="pref-row">
              <Power size={18} className="pref-icon" />
              <span className="pref-text">{t(settings, 'autostartWindows')}</span>
              <Switch label={t(settings, 'autostart')} value={s.autostart} onChange={start} disabled={starting || session.remote} />
            </div>
            <Fold
              title={t(settings, 'syncService')}
              icon={Server}
              summary={overview?.syncService.state === 'ok' ? t(settings, 'running') : t(settings, 'stopped')}
              {...fold('service')}
            >
              <Background s={s} />
            </Fold>
            <Fold title={t(settings, 'filesAndLogs')} icon={FolderClosed} {...fold('files')}>
              <Files settings={s} />
            </Fold>
          </div>
        </section>
      ) : (
        !settingsError && <p className="muted">{t(settings, 'loading')}</p>
      )}
      <section className="prefs-section">
        <h3>
          {t(settings, 'remoteAccess')}
          <span className="pref-online" data-ok={connected}>
            <i />
            {connected
              ? t(settings, 'accessOn')
              : access?.state === 'waiting'
                ? t(settings, 'accessWaiting')
                : access?.state === 'error'
                  ? t(settings, 'accessFailed')
                  : t(settings, 'accessOff')}
          </span>
        </h3>
        <div className="prefs-block">
          {connected || access?.state === 'waiting' || access?.state === 'error' ? (
            <div className="pref-row pref-url">
              <Link2 size={18} className="pref-icon" />
              <span className="pref-text">{t(settings, 'accessUrl')}</span>
              {connected && access.url ? (
                <Copy label={t(settings, 'copyAccessUrl')} value={access.url}>
                  <code>{access.url}</code>
                </Copy>
              ) : (
                <span className="pref-summary">
                  {access?.error || (access?.state === 'waiting' ? t(settings, 'waitingTailscale') : t(settings, 'setPasswordToEnable'))}
                </span>
              )}
            </div>
          ) : null}
          {session.remote || connected || (session.passwordSet && (s?.tailscale || s?.remoteEnabled)) ? (
            <div className="pref-row">
              <Power size={18} className="pref-icon" />
              <span className="pref-text">{t(settings, 'viaTailscale')}</span>
              <Switch
                label={t(settings, 'viaTailscale')}
                value={s?.remoteEnabled ?? connected}
                onChange={panel}
                disabled={session.remote}
              />
            </div>
          ) : (
            <Fold title={t(settings, 'viaTailscale')} icon={Link2} summary={t(settings, 'turnOn')} {...fold('access')}>
              {!s?.tailscale ? (
                <ConnectTailscale
                  changed={() => {
                    void refresh()
                    void settingsData.reload()
                  }}
                />
              ) : (
                <>
                  <p className="muted small">{t(settings, 'passwordHint')}</p>
                  <PasswordForm passwordSet={false} action={t(settings, 'setPasswordAndEnable')} done={() => panel(true)} />
                </>
              )}
            </Fold>
          )}
          {session.passwordSet && !session.remote && (
            <Fold
              title={t(settings, 'accessPassword')}
              icon={KeyRound}
              summary={t(settings, session.passwordSet ? 'change' : 'set')}
              {...fold('password')}
            >
              <PasswordForm
                passwordSet={session.passwordSet}
                done={async () => {
                  show(null)
                  notify(t(settings, 'accessPasswordUpdated'))
                  await refresh()
                }}
              />
            </Fold>
          )}
          {s && (
            <Fold
              title={t(settings, s.devices.some((d) => d.reverse) ? 'shellAndPort' : 'panelPortOnly')}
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
          {t(settings, 'signOut')}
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
