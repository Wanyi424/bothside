import { useCallback, useEffect, useState } from 'react'
import { AnimatePresence, motion } from 'motion/react'
import { ArrowUpRight, Check, ChevronRight, LoaderCircle, Minus, RefreshCw, X } from 'lucide-react'
import { TerminalOutput } from './TerminalOutput'
import type { OpSnapshot } from '../api'
import { formatTime } from '../format'
import { duration, timeCost, label, type Task } from './tasks'
import { glide } from './art'
import { useT } from '../i18n'
import { activity } from '../i18n/activity'

type JobProps = { task: Task; op: OpSnapshot; jump: () => void; retry: () => void; testing: boolean }
export function Execution({ task, op, jump, retry, testing }: JobProps) {
  const t = useT()
  const failedStep = op.steps.findIndex((s) => s.status === 'failed')
  const [step, setStep] = useState(failedStep)
  useEffect(() => {
    if (failedStep >= 0) setStep(failedStep)
  }, [failedStep])
  const [large, setLarge] = useState(false)
  const reset = useCallback(() => setStep(-1), [])
  const expand = useCallback(() => setLarge((v) => !v), [])
  const [clock, setClock] = useState(Date.now)
  const running = op.status === 'running'
  useEffect(() => {
    if (!running) return
    const t = window.setInterval(() => setClock(Date.now()), 170)
    return () => window.clearInterval(t)
  }, [running])
  const total = duration(op.startedAt, op.finishedAt, clock)
  const now = op.finishedAt ? Date.parse(op.finishedAt) : clock
  const last = op.lines.at(-1)
  const silent = running ? Math.floor((now - Date.parse(last?.time || op.startedAt)) / 1000) : 0
  const select = (i: number) => setStep((current) => (current === i ? -1 : i))
  const costs = op.steps.map((s) => duration(s.startedAt, s.finishedAt, now))
  const canTest = task.kind === 'check' && !running
  const Status = op.status === 'failed' ? X : op.status === 'succeeded' ? Check : running ? LoaderCircle : Minus
  return (
    <div className="jr-job" data-large={large}>
      <div className="jr-receipt">
        <div className="jr-receipt-top">
          <span className="jr-outcome">
            <Status className={running ? 'spin' : ''} size={16} />
            {label(op.status)}
          </span>
          <time>{formatTime(op.startedAt)}</time>
          {canTest && (
            <button type="button" className="jr-ink-button" onClick={retry} disabled={testing}>
              <RefreshCw size={14} />
              {testing ? t(activity, 'testing') : t(activity, 'testAgain')}
            </button>
          )}
          {task.share && (
            <button type="button" className="jr-ink-button" onClick={jump}>
              {t(activity, 'viewFolder')}
              <ArrowUpRight size={14} />
            </button>
          )}
        </div>
        <h3>{op.title}</h3>
        {op.error && <p role="alert">{op.error}</p>}
      </div>
      <div className="jr-time-summary">
        <strong>{t(activity, large ? 'runOutput' : 'runSteps')}</strong>
        <span>
          {t(activity, running ? 'elapsed' : 'totalTime')} <b>{timeCost(total)}</b>
        </span>
      </div>
      <div className="jr-stage-collapse" data-open={!large} inert={large}>
        <div>
          <ol className="jr-steps">
            <AnimatePresence initial={false}>
              {op.steps.map((s, i) => {
                const Mark =
                  s.status === 'done'
                    ? Check
                    : s.status === 'running'
                      ? LoaderCircle
                      : s.status === 'skipped'
                        ? Minus
                        : X
                const base = (Date.parse(s.startedAt) - Date.parse(op.startedAt)) / Math.max(total, 1)
                const width = costs[i] / Math.max(total, 1)
                return (
                  <motion.li
                    key={s.startedAt + i}
                    initial={{ opacity: 0, y: 6 }}
                    animate={{ opacity: 1, y: 0 }}
                    transition={glide}
                  >
                    <button
                      type="button"
                      aria-pressed={step === i}
                      aria-description={t(activity, 'viewStepOutput')}
                      className="jr-step"
                      data-status={s.status}
                      onClick={() => select(i)}
                    >
                      <i className="jr-node">
                        <Mark size={13} strokeWidth={2.6} className={s.status === 'running' ? 'spin' : ''} />
                      </i>
                      <span className="jr-step-name">{s.title}</span>
                      <span className="jr-cost" aria-hidden="true">
                        <i
                          style={{
                            left: Math.min(99, Math.max(0, base * 100)) + '%',
                            width: width * 100 + '%',
                            animationDelay: i * 0.055 + 's',
                          }}
                        />
                      </span>
                      <span className="jr-duration">{s.status === 'skipped' ? t(activity, 'skipped') : timeCost(costs[i])}</span>
                      <ChevronRight size={14} />
                    </button>
                  </motion.li>
                )
              })}
            </AnimatePresence>
          </ol>
          {silent > 10 && <p className="jr-silent">{t(activity, 'silent', { n: silent })}</p>}
        </div>
      </div>
      <TerminalOutput op={op} step={step} reset={reset} large={large} expand={expand} />
    </div>
  )
}
