import { useNow } from '../hooks'
import { Check, CircleAlert, LoaderCircle, Minus } from 'lucide-react'
import type { OpSnapshot } from '../api'
import { useOp } from '../ops/useOp'
import { formatDuration } from '../format'
import { TerminalOutput } from './TerminalOutput'
import { useT } from '../i18n'
import { activity } from '../i18n/activity'

export function Duration({ begin, end }: { begin: string; end?: string }) {
  useT()
  const now = useNow(!end, 250)
  return <span className="elapsed">{formatDuration((end ? Date.parse(end) : now) - Date.parse(begin))}</span>
}

export function Job({ id }: { id: string }) {
  const t = useT()
  const { op, error } = useOp(id)
  if (!op)
    return (
      <p role="status" className={error ? 'error-line' : 'muted'}>
        {error || t(activity, 'loadingRun')}
      </p>
    )
  return <JobView op={op} />
}

export function JobView({ op }: { op: OpSnapshot }) {
  const t = useT()
  return (
    <div className="job-view" aria-live="polite">
      <ol className="job-steps">
        {op.steps.map((s, i) => (
          <li key={i}>
            {s.status === 'running' ? (
              <LoaderCircle size={15} className="spin accent" />
            ) : s.status === 'skipped' ? (
              <Minus size={15} className="muted" />
            ) : s.status !== 'done' ? (
              <CircleAlert size={15} className="danger-text" />
            ) : (
              <Check size={15} className="green" />
            )}
            <span>{s.title}</span>
            {s.status === 'skipped' ? t(activity, 'skipped') : <Duration begin={s.startedAt} end={s.finishedAt} />}
          </li>
        ))}
      </ol>
      {op.error && (
        <p role="alert" className="error-line">
          {op.error}
        </p>
      )}
      <TerminalOutput op={op} />
    </div>
  )
}
