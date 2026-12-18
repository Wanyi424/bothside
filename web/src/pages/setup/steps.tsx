import { useState, type ReactNode } from 'react'
import type { WizardStep } from '../../api'
import { Button, Platform, Segments, Switch } from '../../ui/controls'
import { KeyRound, ShieldCheck, Zap } from 'lucide-react'
import { PasswordForm } from '../PasswordForm'
import { HostIdentity } from '../HostIdentity'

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
  return (
    <ul className="changes" aria-label="会改动的地方">
      {items.map((it, i) => (
        <li key={i}>{it}</li>
      ))}
    </ul>
  )
}

export function StepAction(props: StepProps) {
  switch (props.step.id) {
    case 'password':
      return <PasswordStep {...props} />
    case 'tailscale':
      return <GuideStep {...props} button="已装好并登录" />
    case 'mac':
      return <MacStep {...props} />
    case 'remote-login':
      return <GuideStep {...props} button="已开启，重新检测" />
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
  return (
    <div className="form-block">
      <PasswordForm passwordSet={passwordSet} done={onPasswordSaved} action="保存并继续" />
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
  const { step, run, recheck, busy } = props
  const macs = (step.data?.macs as MacChoice[] | undefined) ?? []
  const [ip, setIp] = useState<string>((step.data?.selectedIp as string) || (macs.length === 1 ? macs[0].ip : ''))
  const chosen = macs.find((m) => m.ip === ip)
  const [user, setUser] = useState<string>((step.data?.user as string) || chosen?.suggestedUser || '')
  if (macs.length === 0) return <GuideStep {...props} button="重新查找" />
  return (
    <div className="form-block">
      <div className="mac-choices" role="radiogroup" aria-label="选择 Mac">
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
            <span className="mac-choice__state">{m.online ? '在线' : 'Tailscale 显示不在线'}</span>
          </button>
        ))}
      </div>
      <Field label="Mac 的登录用户名" hint="Mac 终端里输入 whoami 显示的名字">
        <input className="input mono" value={user} onChange={(e) => setUser(e.target.value)} placeholder="zhangsan" />
      </Field>
      <div className="form-block__actions">
        <Button
          kind="primary"
          disabled={busy || !ip || user.trim() === ''}
          onClick={() => run({ ip, user: user.trim() })}
        >
          使用这台 Mac
        </Button>
        <Button kind="ghost" disabled={busy} onClick={recheck}>
          刷新列表
        </Button>
      </div>
    </div>
  )
}

function WinToMacStep({ step, run, busy }: StepProps) {
  const [alias, setAlias] = useState<string>((step.data?.defaultAlias as string) ?? 'bothside-mac')
  const [password, setPassword] = useState('')
  const [fingerprint, accept] = useState('')
  const host = String(step.data?.host || '')
  if (step.status !== 'todo') return null
  return (
    <div className="form-block">
      <div className="form-grid">
        <Field label="Mac 的登录密码" hint="只用这一次，不保存，也不会出现在执行过程里">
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
          label="SSH 别名"
          hint={step.data?.defaultAliasTaken ? '已有同名别名：指向这台 Mac 就沿用，否则请换一个' : undefined}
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
          配置免密登录
        </Button>
      </div>
      <Changes
        items={[
          <>
            Windows 生成 <code>~/.ssh/bothside_mac_ed25519</code>（已有就沿用）
          </>,
          <>
            Mac 的 <code>~/.ssh/authorized_keys</code> 加入这把密钥
          </>,
          <>
            Windows 的 <code>~/.ssh/config</code> 末尾追加 <code>{alias || '…'}</code>
          </>,
        ]}
      />
    </div>
  )
}

function MacKeyStep({ step, run, busy }: StepProps) {
  if (step.status !== 'todo') return null
  return (
    <div className="form-block">
      <div className="form-block__actions">
        <Button kind="primary" icon={KeyRound} disabled={busy} onClick={() => run({})}>
          在 Mac 上生成密钥
        </Button>
      </div>
      <Changes
        items={[
          <>
            Mac 生成 <code>~/.ssh/bothside_win_ed25519</code>（已有就沿用）
          </>,
        ]}
      />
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
  const inspect = step.data?.inspect as Inspect | undefined
  const missing = (step.data?.missing as string[] | undefined) ?? []
  const [tighten, setTighten] = useState(false)
  const [shell, setShell] = useState<'keep' | 'cmd' | 'powershell'>('keep')
  if (!inspect) return <p className="error-line">未能读取 Windows 的 SSH 状态，请重新检测。</p>
  const shellName =
    inspect.defaultShell === 'cmd' ? 'CMD' : inspect.defaultShell === 'powershell' ? 'PowerShell' : inspect.defaultShell
  const todo = missing.filter((m) => !(m.startsWith('（可选）') && !tighten))
  const nothing = todo.length === 0 && shell === 'keep'
  const rows: [boolean, string, string?][] = [
    [inspect.sshd.installed, 'SSH 服务已安装'],
    [inspect.sshd.automatic && inspect.sshd.running, 'SSH 服务开机自动启动'],
    [inspect.keyAuthorized, 'Mac 的密钥已授权'],
    [
      inspect.sshRule === 'restricted' || inspect.sshRule === 'broad',
      'SSH 防火墙规则',
      inspect.sshRule === 'broad'
        ? `允许：${(inspect.sshRuleRemote ?? []).join('、')}`
        : inspect.sshRule === 'restricted'
          ? '只允许 Mac'
          : inspect.sshRule === 'disabled'
            ? '被停用'
            : '没有规则',
    ],
    [inspect.panelRuleOk, `控制面板防火墙（${inspect.port}）`, inspect.panelRuleProblem],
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
          收紧 SSH 防火墙规则，只允许 Mac 连接
        </label>
      )}
      <div className="inline-field">
        <span className="inline-field__label">Mac 登录后的命令行</span>
        <Segments
          label="默认命令行"
          disabled={busy || remote}
          value={shell}
          onChange={setShell}
          options={[
            { key: 'keep', text: `不变（${shellName}）` },
            { key: 'cmd', text: 'CMD' },
            { key: 'powershell', text: 'PowerShell' },
          ]}
        />
      </div>
      {remote ? (
        <p className="form-note">这一步会弹出管理员确认框，请在 Windows 本机上操作</p>
      ) : (
        <div className="form-block__actions">
          <Button
            kind="primary"
            icon={ShieldCheck}
            disabled={busy || nothing}
            onClick={() => run({ tightenSsh: tighten, defaultShell: shell })}
          >
            以管理员身份执行
          </Button>
        </div>
      )}
      {!nothing && (
        <Changes
          items={[
            ...todo,
            ...(shell !== 'keep' ? [`Mac 登录后默认使用 ${shell === 'cmd' ? 'CMD' : 'PowerShell'}`] : []),
          ]}
        />
      )}
    </div>
  )
}

function MacToWinStep({ step, run, busy }: StepProps) {
  const [alias, setAlias] = useState<string>((step.data?.defaultAlias as string) ?? 'bothside-win')
  if (step.status !== 'todo') return null
  return (
    <div className="form-block">
      <Field
        label="Mac 上的 SSH 别名"
        hint={
          step.data?.defaultAliasTaken
            ? '已有同名别名：指向这台 Windows 就沿用，否则请换一个'
            : `之后在 Mac 终端输入 ssh ${alias || '别名'}`
        }
      >
        <input className="input mono" value={alias} onChange={(e) => setAlias(e.target.value)} />
      </Field>
      <div className="form-block__actions">
        <Button kind="primary" icon={KeyRound} disabled={busy || !alias} onClick={() => run({ alias })}>
          配置 Mac 登录 Windows
        </Button>
      </div>
      <Changes
        items={[
          <>
            Mac 的 <code>~/.ssh/known_hosts</code> 记下这台 Windows
          </>,
          <>
            Mac 的 <code>~/.ssh/config</code> 末尾追加 <code>{alias || '…'}</code>
          </>,
        ]}
      />
    </div>
  )
}

function SyncStep({ step, run, busy }: StepProps) {
  const [autostart, setAutostart] = useState<boolean>(step.data?.autostart === undefined ? true : !!step.data.autostart)
  if (step.status === 'error') return null
  return (
    <div className="form-block">
      <div className="inline-field">
        <span className="inline-field__label">
          开机自启
          <span className="inline-field__note">出门只带 Mac 时需要 bothside 在这台 Windows 上运行</span>
        </span>
        <Switch label="开机自启" disabled={busy} value={autostart} onChange={setAutostart} />
      </div>
      <div className="form-block__actions">
        <Button kind="primary" icon={Zap} disabled={busy} onClick={() => run({ autostart })}>
          启动同步服务并完成
        </Button>
      </div>
    </div>
  )
}
