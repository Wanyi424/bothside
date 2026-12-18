import { AnimatePresence, motion } from 'motion/react'
import { useEffect, useRef, useState } from 'react'
import { api, errorText, type SessionInfo, type Settings, type WizardState, type WizardStep } from '../api'
import { formatClock, formatDuration } from '../format'
import { useLive } from '../live'
import { useUI } from '../panel'
import { goTo } from '../route'
import { ThemeButton, LocaleButton, Wordmark } from './Header'
import { Button, Copy, Platform } from '../ui/controls'
import { Check, CircleAlert, RefreshCw, LoaderCircle, TriangleAlert, X } from 'lucide-react'
import { Job } from './JobView'
import { StepAction } from './setup/steps'
import { tr, useT } from '../i18n'
import { common } from '../i18n/common'
import { settings } from '../i18n/settings'

// 设置向导：顶部是一座正在搭建的桥，左右是两台电脑，四个阶段是桥上的四个节点，
// 完成一个阶段就点亮一段。下面是当前阶段要做的事和实时的执行过程。
//   - 打开时自动从头检测，遇到第一个需要处理的地方就停下；
//   - 同一时间只有一个检测或执行；检测进行中当前阶段保持不变，页面不会跳。

type Stage = { id: string; title: () => string; steps: string[] }

const STAGES: Stage[] = [
  { id: 'password', title: () => tr(settings, 'stagePassword'), steps: ['password'] },
  { id: 'connect', title: () => tr(settings, 'stageConnect'), steps: ['tailscale', 'mac', 'remote-login'] },
  { id: 'keys', title: () => tr(settings, 'stageKeys'), steps: ['win-to-mac', 'mac-key', 'windows-ssh', 'mac-to-win'] },
  { id: 'finish', title: () => tr(settings, 'stageFinish'), steps: ['sync'] },
]

// 步骤标题按当前语言取。
const STEP_TITLES: Record<string, () => string> = {
  password: () => tr(settings, 'stepPassword'),
  tailscale: () => tr(settings, 'stepTailscale'),
  mac: () => tr(settings, 'stepMac'),
  'remote-login': () => tr(settings, 'stepRemoteLogin'),
  'win-to-mac': () => tr(settings, 'stepWinToMac'),
  'mac-key': () => tr(settings, 'stepMacKey'),
  'windows-ssh': () => tr(settings, 'stepWindowsSsh'),
  'mac-to-win': () => tr(settings, 'stepMacToWin'),
  sync: () => tr(settings, 'stepSync'),
}

type StageStatus = 'done' | 'current' | 'pending' | 'error'

export function Setup({ session, onChanged }: { session: SessionInfo; onChanged: () => Promise<void> }) {
  const t = useT()
  const { notify } = useUI()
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
        if (st.busy && st.opId) {
          setScanned(!!st.running)
          if (!st.running) setFirstCheck(st.opId)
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
  const [settled, setSettled] = useState({
    current: liveCurrent,
    allDone: liveAllDone,
    statuses: {} as Record<string, StageStatus>,
  })
  useEffect(() => {
    if (busy) return
    if (settled.current !== liveCurrent) setViewing(null)
    setSettled({
      current: liveCurrent,
      allDone: liveAllDone,
      statuses: Object.fromEntries(STAGES.map((st) => [st.id, stageStatus(st)])),
    })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [busy, liveCurrent, liveAllDone])
  const current = STAGES.find((st) => st.id === settled.current) ?? STAGES[0]
  const allDone = settled.allDone && scanned
  useEffect(() => {
    if (allDone) void onChanged()
  }, [allDone, onChanged])
  const shown = STAGES.find((st) => st.id === viewing) ?? current

  const check = async (from: string) => {
    try {
      await api.wizardCheck(from)
    } catch (e) {
      notify(errorText(e), true)
    }
  }
  const run = async (stepId: string, input?: unknown) => {
    try {
      await api.wizardRun(stepId, input ?? {})
    } catch (e) {
      notify(errorText(e), true)
    }
  }

  return (
    <div className={`setup ${allDone ? 'setup--done' : ''}`}>
      <header className="setup__top">
        <Wordmark go={() => goTo({ page: 'sync' })} />
        <div className="setup__top-end">
          <ThemeButton />
          <LocaleButton />
          <a className="text-btn text-btn--quiet" href="#/">
            {session.setupDone ? t(settings, 'backToPanel') : t(settings, 'setUpLater')}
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
        {startError && (
          <div className="setup-error">
            <p className="error-line">{startError}</p>
            <Button onClick={() => location.reload()}>{t(common, 'retry')}</Button>
          </div>
        )}
        <AnimatePresence mode="wait">
          {startError ? null : !wizard || !scanned ? (
            <motion.section key="scan" className="stage" {...stageMotion}>
              <h1 className="stage__title">{t(settings, 'checkingSettings')}</h1>
              {wizard?.opId && <Job id={wizard.opId} />}
            </motion.section>
          ) : allDone && !viewing ? (
            <Finished key="done" session={session} wizard={wizard} check={() => check('password')} />
          ) : (
            <motion.section key={shown.id} className="stage" {...stageMotion}>
              <h1 className={shown.steps.length === 1 ? 'sr-only' : 'stage__title'}>{shown.title()}</h1>

              <ol className="steps">
                {shown.steps.map((id) => {
                  const s = steps.get(id) ?? ({ id, status: 'unchecked' } as WizardStep)
                  const open = shown.steps.find((x) => steps.get(x)?.status !== 'done') === id
                  const isRunning = running === id
                  return (
                    <li key={id} className={`step step--${isRunning ? 'checking' : s.status} ${open ? 'is-open' : ''}`}>
                      {!(id === 'password' && s.status === 'todo' && open) && (
                        <div className="step__head">
                          <StepIcon status={isRunning ? 'checking' : s.status} />
                          <span className="step__title">{STEP_TITLES[id]()}</span>
                          <span className="step__result">{resultText(s, isRunning)}</span>
                          {s.checkedAt && s.status !== 'checking' && !isRunning && (
                            <span className="step__time">{formatClock(s.checkedAt)}</span>
                          )}
                        </div>
                      )}
                      <AnimatePresence initial={false}>
                        {open && (s.status === 'todo' || s.status === 'error') && (
                          <motion.div
                            className="step__body"
                            initial={{ height: 0, opacity: 0 }}
                            animate={{ height: 'auto', opacity: 1 }}
                            exit={{ height: 0, opacity: 0 }}
                            transition={{ type: 'spring', stiffness: 320, damping: 34 }}
                          >
                            <div className={'step__inner' + (id === 'password' ? ' step-password' : '')}>
                              {s.status === 'error' && s.detail && <div className="step__error">{s.detail}</div>}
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
                <Button kind="ghost" small icon={RefreshCw} disabled={busy} onClick={() => check(shown.steps[0])}>
                  {t(settings, 'recheck')}
                </Button>
                {viewing && (
                  <button className="text-btn" onClick={() => setViewing(null)}>
                    {t(settings, 'backToCurrent')}
                  </button>
                )}
              </div>

              <WizardOp
                wizard={wizard}
                hint={running === 'windows-ssh' ? t(settings, 'uacHint') : undefined}
              />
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
  const t = useT()
  const { openActivity } = useUI()
  const { ops } = useLive()
  const op = ops?.find((o) => o.id === wizard.opId)
  if (!wizard.opId) return null
  if (wizard.busy || !op || op.status === 'failed')
    return (
      <div className="stage__op">
        {hint && <p>{hint}</p>}
        <Job id={wizard.opId} />
      </div>
    )
  const took = op.finishedAt ? formatDuration(new Date(op.finishedAt).getTime() - new Date(op.startedAt).getTime()) : ''
  return (
    <button type="button" className="stage__last" onClick={() => openActivity(op.id)}>
      <Check size={13} strokeWidth={3} />
      {op.title} · {t(settings, 'opDone')}
      {took && t(settings, 'opTook', { took })}
      <span className="stage__last-link">{t(settings, 'viewProcess')}</span>
    </button>
  )
}

function resultText(s: WizardStep, running: boolean): string {
  if (running) return tr(settings, 'runningStep')
  switch (s.status) {
    case 'checking':
      return tr(settings, 'checkingStep')
    case 'waiting':
      return tr(settings, 'waitPrevious')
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
        <LoaderCircle className="spin" size={14} />
      ) : status === 'done' ? (
        <Check size={13} strokeWidth={3} />
      ) : status === 'todo' ? (
        <TriangleAlert size={13} strokeWidth={2.5} />
      ) : status === 'error' ? (
        <CircleAlert size={13} strokeWidth={2.5} />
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
  const t = useT()
  const lit = (i: number) => (i === 0 ? true : statuses[STAGES[i - 1].id] === 'done')
  return (
    <section
      className={`build ${scanning ? 'build--scanning' : ''} ${done ? 'build--done' : ''}`}
      aria-label={t(settings, 'setupProgress')}
    >
      <div className="build__machine">
        <span className="build__icon is-on">
          <Platform side="windows" size={26} />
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
                aria-label={t(settings, 'stageAria', {
                  title: st.title(),
                  state:
                    status === 'done'
                      ? t(common, 'done')
                      : status === 'current'
                        ? t(settings, 'inProgress')
                        : status === 'error'
                          ? t(settings, 'stageError')
                          : t(settings, 'notStarted'),
                })}
              >
                <motion.span
                  className="build__dot"
                  initial={false}
                  animate={{ scale: status === 'done' ? 1 : status === 'current' ? 1.08 : 0.9 }}
                  transition={{ type: 'spring', stiffness: 400, damping: 14 }}
                >
                  {status === 'done' ? (
                    <Check size={14} strokeWidth={3} />
                  ) : status === 'error' ? (
                    <X size={14} strokeWidth={3} />
                  ) : (
                    i + 1
                  )}
                </motion.span>
                <span className="build__title">{st.title()}</span>
              </button>
            </div>
          )
        })}
        <Segment lit={done} active={false} delay={0.5} last />
      </div>
      <div className="build__machine build__machine--mac">
        <span className={`build__icon ${done ? 'is-on' : ''}`}>
          <Platform side="mac" size={28} />
        </span>
        <span className="build__label">Mac</span>
      </div>
    </section>
  )
}

function Segment({ lit, active, delay, last }: { lit: boolean; active: boolean; delay: number; last?: boolean }) {
  return (
    <span className={`build__seg ${active ? 'is-active' : ''} ${last ? 'build__seg--last' : ''}`}>
      <motion.span
        className="build__seg-fill"
        initial={false}
        animate={{ scaleX: lit ? 1 : 0 }}
        transition={{ delay: lit ? delay : 0, duration: 0.6, ease: [0.2, 0.7, 0.2, 1] }}
      />
    </span>
  )
}

// Finished：全部完成。列出以后最常用的几样东西。
function Finished({ session, wizard, check }: { session: SessionInfo; wizard: WizardState; check: () => void }) {
  const t = useT()
  const [prefs, setPrefs] = useState<Settings | null>(null)
  useEffect(() => {
    void api
      .settings()
      .then(setPrefs)
      .catch(() => undefined)
  }, [])
  const sync = wizard.steps.find((s) => s.id === 'sync')
  return (
    <motion.section className="stage stage--done" {...stageMotion}>
      <h1 className="stage__title stage__title--big">{t(settings, 'connectedTitle')}</h1>
      <div className="handy">
        <div className="handy__item">
          <span className="handy__label">
            <Platform side="windows" size={14} /> {t(settings, 'signInMac')}
          </span>
          {prefs ? (
            <Copy value={`ssh ${prefs.mac.ssh_alias ?? ''}`} label={t(common, 'copy')}>
              <code>{`ssh ${prefs.mac.ssh_alias ?? ''}`}</code>
            </Copy>
          ) : (
            <span className="skeleton__bar" />
          )}
        </div>
        <div className="handy__item">
          <span className="handy__label">
            <Platform side="mac" size={14} /> {t(settings, 'signInWindows')}
          </span>
          {prefs ? (
            <Copy value={`ssh ${prefs.windows.mac_side_alias ?? ''}`} label={t(common, 'copy')}>
              <code>{`ssh ${prefs.windows.mac_side_alias ?? ''}`}</code>
            </Copy>
          ) : (
            <span className="skeleton__bar" />
          )}
        </div>
        <div className="handy__item">
          <span className="handy__label">
            <Platform side="mac" size={14} /> {t(settings, 'openPanelOnMac')}
          </span>
          {session.remoteAccess?.url ? (
            <Copy value={session.remoteAccess.url} label={t(common, 'copy')}>
              <code>{session.remoteAccess.url}</code>
            </Copy>
          ) : (
            <span className="muted">{t(settings, 'waitingTailscale')}</span>
          )}
        </div>
      </div>
      <p className="stage__intro">
        {sync?.text}
        {t(settings, 'sentenceEnd')}
        {t(settings, 'travelNote')}
      </p>
      <div className="stage__foot">
        <Button kind="primary" onClick={() => goTo({ page: 'sync' })}>
          {t(settings, 'getStarted')}
        </Button>
        <Button kind="ghost" small icon={RefreshCw} disabled={wizard.busy} onClick={check}>
          {t(settings, 'recheck')}
        </Button>
      </div>
      {wizard.busy && wizard.opId && <Job id={wizard.opId} />}
    </motion.section>
  )
}
