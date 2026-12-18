import { Fragment, useState, type ReactNode } from 'react'
import type { WizardStep } from '../../api'
import { Button, Platform, Segments, Switch } from '../../ui/controls'
import { KeyRound, ShieldCheck, Zap } from 'lucide-react'
import { PasswordForm } from '../PasswordForm'
import { HostIdentity } from '../HostIdentity'
import { useT } from '../../i18n'
import { settings } from '../../i18n/settings'

// 把文案里的 {a} {b} 换成给定的节点。
function fill(text: string, parts: Partial<Record<'a' | 'b', ReactNode>>) {
  return text.split(/(\{[ab]\})/).map((part, i) => (
    <Fragment key={i}>{part === '{a}' ? parts.a : part === '{b}' ? parts.b : part}</Fragment>
  ))
}

function Field({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) {
  return (
    <label className="field">
      {label}
      {children}
      {hint && <small className="muted">{hint}</small>}
    </label>
  )
}

// 设置向导每一步的操作区。只有点了按钮才会改动系统；按钮旁边列出会改动的地方。

export type StepProps = {
  step: WizardStep
  run: (input?: unknown) => Promise<void>
  recheck: () => Promise<void>
  busy: boolean
  remote: boolean
  passwordSet: boolean
  onPasswordSaved: () => Promise<void>
}

// Changes 是"会改动的地方"，紧跟在执行按钮下面。
function Changes({ items }: { items: ReactNode[] }) {
  const t = useT()
  return (
    <ul className="changes" aria-label={t(settings, 'changes')}>
      {items.map((it, i) => (
        <li key={i}>{it}</li>
      ))}
    </ul>
  )
}

export function StepAction(props: StepProps) {
  const t = useT()
  switch (props.step.id) {
    case 'password':
      return <PasswordStep {...props} />
    case 'tailscale':
      return <GuideStep {...props} button={t(settings, 'installedSignedIn')} />
    case 'mac':
      return <MacStep {...props} />
    case 'remote-login':
      return <GuideStep {...props} button={t(settings, 'turnedOnRecheck')} />
    case 'win-to-mac':
      return <WinToMacStep {...props} />
    case 'mac-key':
      return <MacKeyStep {...props} />
    case 'windows-ssh':
      return <WindowsSSHStep {...props} />
    case 'mac-to-win':
      return <MacToWinStep {...props} />
    case 'sync':
      return <SyncStep {...props} />
    default:
      return null
  }
}

function PasswordStep({ passwordSet, onPasswordSaved }: StepProps) {
  const t = useT()
  return (
    <div className="form-block">
      <PasswordForm passwordSet={passwordSet} done={onPasswordSaved} action={t(settings, 'saveAndContinue')} />
    </div>
  )
}

function GuideStep({ step, recheck, busy, button }: StepProps & { button: string }) {
  return (
    <div className="form-block">
      {step.detail && <div className="guide">{step.detail}</div>}
      <div className="form-block__actions">
        <Button kind="primary" disabled={busy} onClick={recheck}>
          {button}
        </Button>
      </div>
    </div>
  )
}

type MacChoice = { name: string; ip: string; online: boolean; suggestedUser?: string }

function MacStep(props: StepProps) {
  const t = useT()
  const { step, run, recheck, busy } = props
  const macs = (step.data?.macs as MacChoice[] | undefined) ?? []
  const [ip, setIp] = useState<string>((step.data?.selectedIp as string) || (macs.length === 1 ? macs[0].ip : ''))
  const chosen = macs.find((m) => m.ip === ip)
  const [user, setUser] = useState<string>((step.data?.user as string) || chosen?.suggestedUser || '')
  if (macs.length === 0) return <GuideStep {...props} button={t(settings, 'searchAgain')} />
  return (
    <div className="form-block">
      <div className="mac-choices" role="radiogroup" aria-label={t(settings, 'stepMac')}>
        {macs.map((m) => (
          <button
            key={m.ip}
            type="button"
            role="radio"
            aria-checked={ip === m.ip}
            className={`mac-choice ${ip === m.ip ? 'is-selected' : ''}`}
            onClick={() => {
              setIp(m.ip)
              if (!user || user === chosen?.suggestedUser) setUser(m.suggestedUser || '')
            }}
          >
            <span className="mac-choice__icon">
              <Platform side="mac" size={24} />
              <span className={`mac-choice__led ${m.online ? 'is-online' : ''}`} />
            </span>
            <span className="mac-choice__name">{m.name}</span>
            <span className="mac-choice__ip mono">{m.ip}</span>
            <span className="mac-choice__state">{m.online ? t(settings, 'online') : t(settings, 'offlineTailscale')}</span>
          </button>
        ))}
      </div>
      <Field label={t(settings, 'macUsername')} hint={t(settings, 'macUsernameHint')}>
        <input className="input mono" value={user} onChange={(e) => setUser(e.target.value)} placeholder="zhangsan" />
      </Field>
      <div className="form-block__actions">
        <Button
          kind="primary"
          disabled={busy || !ip || user.trim() === ''}
          onClick={() => run({ ip, user: user.trim() })}
        >
          {t(settings, 'useThisMac')}
        </Button>
        <Button kind="ghost" disabled={busy} onClick={recheck}>
          {t(settings, 'refreshList')}
        </Button>
      </div>
    </div>
  )
}

function WinToMacStep({ step, run, busy }: StepProps) {
  const t = useT()
  const [alias, setAlias] = useState<string>((step.data?.defaultAlias as string) ?? 'bothside-mac')
  const [password, setPassword] = useState('')
  const [fingerprint, accept] = useState('')
  const host = String(step.data?.host || '')
  if (step.status !== 'todo') return null
  return (
    <div className="form-block">
      <div className="form-grid">
        <Field label={t(settings, 'macPassword')} hint={t(settings, 'macPasswordHint')}>
          <input
            className="input"
            type="password"
            autoComplete="off"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            autoFocus
          />
        </Field>
        <Field
          label={t(settings, 'sshAlias')}
          hint={step.data?.defaultAliasTaken ? t(settings, 'aliasTakenMac') : undefined}
        >
          <input className="input mono" value={alias} onChange={(e) => setAlias(e.target.value)} />
        </Field>
      </div>
      <HostIdentity key={host} host={host} port={22} value={fingerprint} accept={accept} />
      <div className="form-block__actions">
        <Button
          kind="primary"
          icon={KeyRound}
          disabled={busy || !password || !alias || !fingerprint}
          onClick={() => {
            setPassword('')
            void run({ alias, password, fingerprint })
          }}
        >
          {t(settings, 'setPasswordless')}
        </Button>
      </div>
      <Changes
        items={[
          fill(t(settings, 'winGenerateKey'), { a: <code>~/.ssh/bothside_mac_ed25519</code> }),
          fill(t(settings, 'macAuthorizedKeys'), { a: <code>~/.ssh/authorized_keys</code> }),
          fill(t(settings, 'winConfigAppend'), {
            a: <code>~/.ssh/config</code>,
            b: <code>{alias || '…'}</code>,
          }),
        ]}
      />
    </div>
  )
}

function MacKeyStep({ step, run, busy }: StepProps) {
  const t = useT()
  if (step.status !== 'todo') return null
  return (
    <div className="form-block">
      <div className="form-block__actions">
        <Button kind="primary" icon={KeyRound} disabled={busy} onClick={() => run({})}>
          {t(settings, 'generateKeyOnMac')}
        </Button>
      </div>
      <Changes items={[fill(t(settings, 'macGenerateKey'), { a: <code>~/.ssh/bothside_win_ed25519</code> })]} />
    </div>
  )
}

type Inspect = {
  sshd: { installed: boolean; automatic: boolean; running: boolean }
  keyAuthorized: boolean
  sshRule: 'restricted' | 'broad' | 'disabled' | 'missing'
  sshRuleRemote?: string[]
  panelRuleOk: boolean
  panelRuleProblem?: string
  defaultShell: string
  macIp: string
  port: number
}

function WindowsSSHStep({ step, run, busy, remote }: StepProps) {
  const t = useT()
  const inspect = step.data?.inspect as Inspect | undefined
  const missing = (step.data?.missing as string[] | undefined) ?? []
  const [tighten, setTighten] = useState(false)
  const [shell, setShell] = useState<'keep' | 'cmd' | 'powershell'>('keep')
  if (!inspect) return <p className="error-line">{t(settings, 'sshStatusUnread')}</p>
  const shellName =
    inspect.defaultShell === 'cmd' ? 'CMD' : inspect.defaultShell === 'powershell' ? 'PowerShell' : inspect.defaultShell
  // 后台给出的可选事项，中文以“（可选）”开头，英文以 “(optional)” 开头。
  const todo = missing.filter((m) => !(/^(（可选）|\(optional\))/.test(m) && !tighten))
  const nothing = todo.length === 0 && shell === 'keep'
  const rows: [boolean, string, string?][] = [
    [inspect.sshd.installed, t(settings, 'sshInstalled')],
    [inspect.sshd.automatic && inspect.sshd.running, t(settings, 'sshAutomatic')],
    [inspect.keyAuthorized, t(settings, 'macKeyAuthorized')],
    [
      inspect.sshRule === 'restricted' || inspect.sshRule === 'broad',
      t(settings, 'sshFirewallRule'),
      inspect.sshRule === 'broad'
        ? t(settings, 'firewallAllows', { list: (inspect.sshRuleRemote ?? []).join(t(settings, 'listSeparator')) })
        : inspect.sshRule === 'restricted'
          ? t(settings, 'macOnly')
          : inspect.sshRule === 'disabled'
            ? t(settings, 'ruleDisabled')
            : t(settings, 'noRule'),
    ],
    [inspect.panelRuleOk, t(settings, 'panelFirewall', { port: inspect.port }), inspect.panelRuleProblem],
  ]
  return (
    <div className="form-block">
      <ul className="checklist checklist--grid">
        {rows.map(([ok, label, text]) => (
          <li key={label} className={ok ? 'is-ok' : 'is-bad'}>
            <span className="checklist__dot" />
            <span className="checklist__label">{label}</span>
            {text && <span className="checklist__text">{text}</span>}
          </li>
        ))}
      </ul>
      {inspect.sshRule === 'broad' && (
        <label className="check">
          <input
            type="checkbox"
            disabled={busy || remote}
            checked={tighten}
            onChange={(e) => setTighten(e.target.checked)}
          />
          {t(settings, 'tightenRule')}
        </label>
      )}
      <div className="inline-field">
        <span className="inline-field__label">{t(settings, 'shellAfterMacLogin')}</span>
        <Segments
          label={t(settings, 'defaultShell')}
          disabled={busy || remote}
          value={shell}
          onChange={setShell}
          options={[
            { key: 'keep', text: t(settings, 'keepShell', { shell: shellName }) },
            { key: 'cmd', text: 'CMD' },
            { key: 'powershell', text: 'PowerShell' },
          ]}
        />
      </div>
      {remote ? (
        <p className="form-note">{t(settings, 'adminOnWindows')}</p>
      ) : (
        <div className="form-block__actions">
          <Button
            kind="primary"
            icon={ShieldCheck}
            disabled={busy || nothing}
            onClick={() => run({ tightenSsh: tighten, defaultShell: shell })}
          >
            {t(settings, 'runAsAdmin')}
          </Button>
        </div>
      )}
      {!nothing && (
        <Changes
          items={[
            ...todo,
            ...(shell !== 'keep' ? [t(settings, 'macDefaultShell', { shell: shell === 'cmd' ? 'CMD' : 'PowerShell' })] : []),
          ]}
        />
      )}
    </div>
  )
}

function MacToWinStep({ step, run, busy }: StepProps) {
  const t = useT()
  const [alias, setAlias] = useState<string>((step.data?.defaultAlias as string) ?? 'bothside-win')
  if (step.status !== 'todo') return null
  return (
    <div className="form-block">
      <Field
        label={t(settings, 'aliasOnMac')}
        hint={
          step.data?.defaultAliasTaken
            ? t(settings, 'aliasTakenWindows')
            : t(settings, 'thenSsh', { alias: alias || t(settings, 'alias') })
        }
      >
        <input className="input mono" value={alias} onChange={(e) => setAlias(e.target.value)} />
      </Field>
      <div className="form-block__actions">
        <Button kind="primary" icon={KeyRound} disabled={busy || !alias} onClick={() => run({ alias })}>
          {t(settings, 'setupMacSignIn')}
        </Button>
      </div>
      <Changes
        items={[
          fill(t(settings, 'macKnownHosts'), { a: <code>~/.ssh/known_hosts</code> }),
          fill(t(settings, 'macConfigAppend'), {
            a: <code>~/.ssh/config</code>,
            b: <code>{alias || '…'}</code>,
          }),
        ]}
      />
    </div>
  )
}

function SyncStep({ step, run, busy }: StepProps) {
  const t = useT()
  const [autostart, setAutostart] = useState<boolean>(step.data?.autostart === undefined ? true : !!step.data.autostart)
  if (step.status === 'error') return null
  return (
    <div className="form-block">
      <div className="inline-field">
        <span className="inline-field__label">
          {t(settings, 'autostart')}
          <span className="inline-field__note">{t(settings, 'autostartNote')}</span>
        </span>
        <Switch label={t(settings, 'autostart')} disabled={busy} value={autostart} onChange={setAutostart} />
      </div>
      <div className="form-block__actions">
        <Button kind="primary" icon={Zap} disabled={busy} onClick={() => run({ autostart })}>
          {t(settings, 'startSyncAndFinish')}
        </Button>
      </div>
    </div>
  )
}
