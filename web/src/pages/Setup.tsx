import { AnimatePresence, motion } from 'motion/react'
import { useEffect, useRef, useState } from 'react'
import { api, errorText, type SessionInfo, type Settings, type WizardState, type WizardStep } from '../api'
import { formatClock, formatDuration } from '../format'
import { useLive } from '../live'
import { openActivity } from '../ops/activity'
import { OpPanel } from '../ops/OpPanel'
import { href } from '../route'
import { ThemeToggle } from '../ui/ThemeToggle'
import { Button, LinkButton } from '../ui/Button'
import { Copyable, Logo, Multiline } from '../ui/display'
import { IconCheck, IconCircleAlert, IconMac, IconRefresh, IconSpinner, IconWarning, IconWindows, IconX } from '../ui/icons'
import { toast } from '../ui/Toast'
import { StepAction } from './setup/steps'

// 设置向导：顶部是一座正在搭建的桥，左右是两台电脑，四个阶段是桥上的四个节点，
// 完成一个阶段就点亮一段。下面是当前阶段要做的事和实时的执行过程。
//   - 打开时自动从头检测，遇到第一个需要处理的地方就停下；
//   - 同一时间只有一个检测或执行；检测进行中当前阶段保持不变，页面不会跳。

type Stage = { id: string; title: string; steps: string[]; intro: string }

const STAGES: Stage[] = [
  { id: 'password', title: '访问密码', steps: ['password'], intro: '从 Mac 打开控制面板时要用到它。' },
  { id: 'connect', title: '找到 Mac', steps: ['tailscale', 'mac', 'remote-login'], intro: '两台电脑通过 Tailscale 互相找到，在哪个网络下都一样。' },
  { id: 'keys', title: '互相免密登录', steps: ['win-to-mac', 'mac-key', 'windows-ssh', 'mac-to-win'], intro: '同步靠 Windows 登录 Mac；出门只带 Mac 时，靠 Mac 登录 Windows。已有的密钥和别名都会沿用。' },
  { id: 'finish', title: '开始同步', steps: ['sync'], intro: '启动同步服务。' },
]

const STEP_TITLES: Record<string, string> = {
  password: '访问密码',
  tailscale: 'Tailscale',
  mac: '选择 Mac',
  'remote-login': 'Mac 的远程登录',
  'win-to-mac': 'Windows 登录 Mac',
  'mac-key': 'Mac 端的密钥',
  'windows-ssh': 'Windows 的 SSH 服务和防火墙',
  'mac-to-win': 'Mac 登录 Windows',
  sync: '同步服务',
}

type StageStatus = 'done' | 'current' | 'pending' | 'error'

export function Setup({ session, onChanged }: { session: SessionInfo; onChanged: () => Promise<void> }) {
  const live = useLive()
  const [initial, setInitial] = useState<WizardState | null>(null)
  const [startError, setStartError] = useState('')
  const [viewing, setViewing] = useState<string | null>(null)
  const [scanned, setScanned] = useState(false)
  const started = useRef(false)
  const [firstCheck, setFirstCheck] = useState<string | null>(null)
  const wizard = live.wizard ?? initial

  useEffect(() => {
    if (started.current) return
    started.current = true
    void (async () => {
      try {
        const st = await api.wizard()
        setInitial(st)
        if (st.busy && st.running) {
          setScanned(true)
          return
        }
        setFirstCheck((await api.wizardCheck('password')).opId)
      } catch (e) {
        setStartError(errorText(e))
        setScanned(true)
      }
    })()
  }, [])
  useEffect(() => {
    if (!scanned && wizard && firstCheck && wizard.opId === firstCheck && !wizard.busy) setScanned(true)
  }, [wizard, scanned, firstCheck])

  const steps = new Map((wizard?.steps ?? []).map((s) => [s.id, s]))
  const stageStatus = (st: Stage): StageStatus => {
    const list = st.steps.map((id) => steps.get(id))
    if (list.every((s) => s?.status === 'done')) return 'done'
    if (list.some((s) => s?.status === 'error')) return 'error'
    const first = STAGES.find((x) => x.steps.some((id) => steps.get(id)?.status !== 'done'))
    return first?.id === st.id ? 'current' : 'pending'
  }
  const busy = !!wizard?.busy
  const running = wizard?.running

  // 当前阶段和"全部完成"只在没有检测、执行进行时更新，检测过程中页面保持不动。
  const liveCurrent = (STAGES.find((st) => stageStatus(st) !== 'done') ?? STAGES[STAGES.length - 1]).id
  const liveAllDone = !!wizard && wizard.steps.length > 0 && wizard.steps.every((s) => s.status === 'done')
  const [settled, setSettled] = useState({ current: liveCurrent, allDone: liveAllDone, statuses: {} as Record<string, StageStatus> })
  useEffect(() => {
    if (busy) return
    if (settled.current !== liveCurrent) setViewing(null)
    setSettled({ current: liveCurrent, allDone: liveAllDone, statuses: Object.fromEntries(STAGES.map((st) => [st.id, stageStatus(st)])) })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [busy, liveCurrent, liveAllDone])
  const current = STAGES.find((st) => st.id === settled.current) ?? STAGES[0]
  const allDone = settled.allDone && scanned
  const shown = STAGES.find((st) => st.id === viewing) ?? current

  const check = async (from: string) => {
    try {
      await api.wizardCheck(from)
    } catch (e) {
      toast.error(errorText(e))
    }
  }
  const run = async (stepId: string, input?: unknown) => {
    try {
      await api.wizardRun(stepId, input ?? {})
    } catch (e) {
      toast.error(errorText(e))
    }
  }

  return (
    <div className={`setup ${allDone ? 'setup--done' : ''}`}>
      <header className="setup__top">
        <a className="wordmark" href="#/">
          <Logo size={24} />
          <span>bothside</span>
        </a>
        <div className="setup__top-end">
          <ThemeToggle />
          <a className="text-btn text-btn--quiet" href="#/">
            {session.setupDone ? '返回控制面板' : '稍后再设置'}
          </a>
        </div>
      </header>

      <BuildTrack
        statuses={scanned ? settled.statuses : {}}
        shown={scanned && !allDone ? shown.id : null}
        scanning={!scanned}
        done={allDone}
        hostname={session.hostname}
        onPick={(id) => setViewing(id === current.id ? null : id)}
      />

      <main className="setup__stage">
        {startError && <p className="error-text">无法开始检测：{startError}</p>}
        <AnimatePresence mode="wait">
          {!wizard || !scanned ? (
            <motion.section key="scan" className="stage" {...stageMotion}>
              <h1 className="stage__title">正在检测已有的设置</h1>
              <p className="stage__intro">已经配置好的会直接沿用。</p>
              {wizard?.opId && <OpPanel opId={wizard.opId} className="stage__op" />}
            </motion.section>
          ) : allDone && !viewing ? (
            <Finished key="done" session={session} wizard={wizard} />
          ) : (
            <motion.section key={shown.id} className="stage" {...stageMotion}>
              <h1 className="stage__title">{shown.title}</h1>
              <p className="stage__intro">{shown.intro}</p>

              <ol className="steps">
                {shown.steps.map((id) => {
                  const s = steps.get(id) ?? ({ id, status: 'unchecked' } as WizardStep)
                  const open = shown.steps.find((x) => steps.get(x)?.status !== 'done') === id
                  const isRunning = running === id
                  return (
                    <li key={id} className={`step step--${isRunning ? 'checking' : s.status} ${open ? 'is-open' : ''}`}>
                      <div className="step__head">
                        <StepIcon status={isRunning ? 'checking' : s.status} />
                        <span className="step__title">{STEP_TITLES[id]}</span>
                        <span className="step__result">{resultText(s, isRunning)}</span>
                        {s.checkedAt && s.status !== 'checking' && !isRunning && <span className="step__time">{formatClock(s.checkedAt)}</span>}
                      </div>
                      <AnimatePresence initial={false}>
                        {(open && (s.status === 'todo' || s.status === 'error')) && (
                          <motion.div className="step__body" initial={{ height: 0, opacity: 0 }} animate={{ height: 'auto', opacity: 1 }} exit={{ height: 0, opacity: 0 }} transition={{ type: 'spring', stiffness: 320, damping: 34 }}>
                            <div className="step__inner">
                              {s.status === 'error' && s.detail && (
                                <div className="step__error">
                                  <Multiline text={s.detail} />
                                </div>
                              )}
                              {s.status === 'todo' && (
                                <StepAction
                                  step={s}
                                  busy={busy}
                                  remote={session.remote}
                                  passwordSet={session.passwordSet}
                                  run={(input) => run(id, input)}
                                  recheck={() => check(id)}
                                  onPasswordSaved={async () => {
                                    await onChanged()
                                    await check('password')
                                  }}
                                />
                              )}
                            </div>
                          </motion.div>
                        )}
                      </AnimatePresence>
                    </li>
                  )
                })}
              </ol>

              <div className="stage__foot">
                <Button variant="ghost" size="sm" icon={<IconRefresh size={14} />} disabled={busy && !!running} onClick={() => check(shown.steps[0])}>
                  重新检测
                </Button>
                {viewing && (
                  <button className="text-btn" onClick={() => setViewing(null)}>
                    回到当前步骤
                  </button>
                )}
              </div>

              <WizardOp wizard={wizard} hint={running === 'windows-ssh' ? '请在 Windows 弹出的管理员确认框里点「是」' : undefined} />
            </motion.section>
          )}
        </AnimatePresence>
      </main>
    </div>
  )
}

const stageMotion = {
  initial: { opacity: 0, y: 16 },
  animate: { opacity: 1, y: 0 },
  exit: { opacity: 0, y: -10, transition: { duration: 0.15 } },
  transition: { type: 'spring', stiffness: 300, damping: 30 },
} as const

// WizardOp：检测或执行进行中、或者失败时，显示完整过程；成功后上面的清单已经说明了结果，
// 这里只留一行，需要时点开活动面板看过程。
function WizardOp({ wizard, hint }: { wizard: WizardState; hint?: string }) {
  const { ops } = useLive()
  const op = ops?.find((o) => o.id === wizard.opId)
  if (!wizard.opId) return null
  if (wizard.busy || !op || op.status === 'failed') return <OpPanel className="stage__op" opId={wizard.opId} hint={hint} />
  const took = op.finishedAt ? formatDuration(new Date(op.finishedAt).getTime() - new Date(op.startedAt).getTime()) : ''
  return (
    <button type="button" className="stage__last" onClick={() => openActivity(op.id)}>
      <IconCheck size={13} strokeWidth={3} />
      {op.title} · 完成{took && `，用时 ${took}`}
      <span className="stage__last-link">查看过程</span>
    </button>
  )
}

function resultText(s: WizardStep, running: boolean): string {
  if (running) return '正在执行…'
  switch (s.status) {
    case 'checking':
      return '正在检测…'
    case 'waiting':
      return '等前一项'
    case 'unchecked':
      return ''
    default:
      return s.text ?? ''
  }
}

function StepIcon({ status }: { status: WizardStep['status'] }) {
  return (
    <span className={`step__icon step__icon--${status}`}>
      {status === 'checking' ? (
        <IconSpinner className="spin" size={14} />
      ) : status === 'done' ? (
        <IconCheck size={13} strokeWidth={3} />
      ) : status === 'todo' ? (
        <IconWarning size={13} strokeWidth={2.5} />
      ) : status === 'error' ? (
        <IconCircleAlert size={13} strokeWidth={2.5} />
      ) : null}
    </span>
  )
}

// BuildTrack 是顶部的"桥"：Windows —①—②—③—④— Mac。完成的段点亮，当前节点在呼吸。
function BuildTrack({
  statuses,
  shown,
  scanning,
  done,
  hostname,
  onPick,
}: {
  statuses: Record<string, StageStatus>
  shown: string | null
  scanning: boolean
  done: boolean
  hostname?: string
  onPick: (id: string) => void
}) {
  const lit = (i: number) => (i === 0 ? true : statuses[STAGES[i - 1].id] === 'done')
  return (
    <section className={`build ${scanning ? 'build--scanning' : ''} ${done ? 'build--done' : ''}`} aria-label="设置进度">
      <div className="build__machine">
        <span className="build__icon is-on">
          <IconWindows size={26} strokeWidth={1.6} />
        </span>
        <span className="build__label">{hostname || 'Windows'}</span>
      </div>
      <div className="build__track">
        {STAGES.map((st, i) => {
          const status = statuses[st.id] ?? 'pending'
          return (
            <div key={st.id} className="build__unit">
              <Segment lit={lit(i)} active={status === 'current' || status === 'error'} delay={i * 0.12} />
              <button
                type="button"
                className={`build__node build__node--${status} ${shown === st.id ? 'is-shown' : ''}`}
                disabled={status === 'pending' || scanning}
                onClick={() => onPick(st.id)}
                aria-label={`${st.title}：${status === 'done' ? '已完成' : status === 'current' ? '进行中' : status === 'error' ? '出错' : '未开始'}`}
              >
                <motion.span className="build__dot" initial={false} animate={{ scale: status === 'done' ? 1 : status === 'current' ? 1.08 : 0.9 }} transition={{ type: 'spring', stiffness: 400, damping: 14 }}>
                  {status === 'done' ? <IconCheck size={14} strokeWidth={3} /> : status === 'error' ? <IconX size={14} strokeWidth={3} /> : i + 1}
                </motion.span>
                <span className="build__title">{st.title}</span>
              </button>
            </div>
          )
        })}
        <Segment lit={done} active={false} delay={0.5} last />
      </div>
      <div className="build__machine build__machine--mac">
        <span className={`build__icon ${done ? 'is-on' : ''}`}>
          <IconMac size={26} strokeWidth={1.6} />
        </span>
        <span className="build__label">Mac</span>
      </div>
    </section>
  )
}

function Segment({ lit, active, delay, last }: { lit: boolean; active: boolean; delay: number; last?: boolean }) {
  return (
    <span className={`build__seg ${active ? 'is-active' : ''} ${last ? 'build__seg--last' : ''}`}>
      <motion.span className="build__seg-fill" initial={false} animate={{ scaleX: lit ? 1 : 0 }} transition={{ delay: lit ? delay : 0, duration: 0.6, ease: [0.2, 0.7, 0.2, 1] }} />
    </span>
  )
}

// Finished：全部完成。列出以后最常用的几样东西。
function Finished({ session, wizard }: { session: SessionInfo; wizard: WizardState }) {
  const [settings, setSettings] = useState<Settings | null>(null)
  useEffect(() => {
    void api.settings().then(setSettings).catch(() => undefined)
  }, [])
  const sync = wizard.steps.find((s) => s.id === 'sync')
  return (
    <motion.section className="stage stage--done" {...stageMotion}>
      <h1 className="stage__title stage__title--big">两台电脑已经连通</h1>
      <div className="handy">
        <div className="handy__item">
          <span className="handy__label">
            <IconWindows size={14} /> 登录 Mac
          </span>
          {settings ? <Copyable text={`ssh ${settings.mac.ssh_alias ?? ''}`} size="lg" prefix="$" /> : <span className="skeleton__bar" />}
        </div>
        <div className="handy__item">
          <span className="handy__label">
            <IconMac size={14} /> 登录 Windows
          </span>
          {settings ? <Copyable text={`ssh ${settings.windows.mac_side_alias ?? ''}`} size="lg" prefix="$" /> : <span className="skeleton__bar" />}
        </div>
        <div className="handy__item">
          <span className="handy__label">
            <IconMac size={14} /> 在 Mac 浏览器里打开控制面板
          </span>
          {session.remoteAccess?.url ? <Copyable text={session.remoteAccess.url} size="lg" /> : <span className="muted">等待 Tailscale 连接</span>}
        </div>
      </div>
      <p className="stage__intro">{sync?.text}。出门只带 Mac 时，家里的 Windows 要保持开机、不睡眠。</p>
      <div className="stage__foot">
        <LinkButton href={href({ page: 'sync' })} variant="primary" size="lg">
          开始使用
        </LinkButton>
        <Button variant="ghost" size="sm" icon={<IconRefresh size={14} />} disabled={wizard.busy} onClick={() => api.wizardCheck('password')}>
          重新检测
        </Button>
      </div>
      {wizard.busy && wizard.opId && <OpPanel className="stage__op" opId={wizard.opId} />}
    </motion.section>
  )
}
