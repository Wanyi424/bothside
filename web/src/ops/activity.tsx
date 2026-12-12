import { AnimatePresence, motion } from 'motion/react'
import { useSyncExternalStore } from 'react'
import { errorText, type OpSummary, type Started } from '../api'
import { formatDuration, formatTime } from '../format'
import { useNow } from '../hooks'
import { noteOpStarted, onOpFinished, useLive } from '../live'
import { IconChevronRight, IconCircleCheck, IconCircleX, IconSpinner, IconX } from '../ui/icons'
import { Sheet } from '../ui/Overlay'
import { toast } from '../ui/Toast'
import { OpPanel } from './OpPanel'

// "活动"面板：从右侧滑出，实时显示正在进行和最近的操作。耗时操作开始后自动打开，
// 关掉面板操作也会继续，结束时右上角提示结果。

type State = { open: boolean; focus: string | null }
let state: State = { open: false, focus: null }
const listeners = new Set<() => void>()
const set = (s: Partial<State>) => {
  state = { ...state, ...s }
  listeners.forEach((l) => l())
}

export function openActivity(focus?: string) {
  set({ open: true, focus: focus ?? state.focus })
}
export function closeActivity() {
  set({ open: false })
}
function useActivity() {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
    () => state,
  )
}

// runOp 开始一个耗时操作并打开活动面板。结束时提示结果；成功后调用 onSuccess。
export async function runOp(
  start: () => Promise<Started>,
  opts: { title: string; done?: string; onSuccess?: () => void; onFinish?: (op: OpSummary) => void; quiet?: boolean },
): Promise<boolean> {
  let opId: string
  try {
    opId = (await start()).opId
  } catch (e) {
    toast.error(`${opts.title}：${errorText(e)}`)
    return false
  }
  noteOpStarted({ id: opId, kind: '', title: opts.title, status: 'running', startedAt: new Date().toISOString() })
  if (!opts.quiet) openActivity(opId)
  onOpFinished(opId, (op) => {
    opts.onFinish?.(op)
    if (op.status === 'succeeded') {
      opts.onSuccess?.()
      toast.success(opts.done ?? `${op.title}：完成`, { label: '查看过程', run: () => openActivity(op.id) })
    } else if (op.status === 'failed') {
      toast.error(op.kind === 'check' && op.error ? op.error : `${op.title}：没有完成`, { label: '查看原因', run: () => openActivity(op.id) })
    }
  })
  return true
}

export function ActivitySheet() {
  const { open, focus } = useActivity()
  const { ops } = useLive()
  const list = ops ?? []
  const expanded = focus ?? list[0]?.id ?? null
  return (
    <Sheet open={open} onClose={closeActivity} title="活动">
      {list.length === 0 ? (
        <div className="activity-empty">
          <div className="activity-empty__art" aria-hidden="true">
            <span />
            <span />
            <span />
          </div>
          <p>添加共享、测试连接、设置向导的每一步，都会在这里实时显示执行过程。</p>
        </div>
      ) : (
        <ul className="activity">
          {list.map((o) => (
            <ActivityRow key={o.id} op={o} expanded={o.id === expanded} onToggle={() => set({ focus: o.id === expanded ? '' : o.id })} />
          ))}
        </ul>
      )}
    </Sheet>
  )
}

function ActivityRow({ op, expanded, onToggle }: { op: OpSummary; expanded: boolean; onToggle: () => void }) {
  const now = useNow(op.status === 'running')
  const end = op.finishedAt ? new Date(op.finishedAt).getTime() : now
  return (
    <li className={`activity__item activity__item--${op.status} ${expanded ? 'is-open' : ''}`}>
      <button type="button" className="activity__row" onClick={onToggle} aria-expanded={expanded}>
        <span className="activity__icon">
          {op.status === 'running' ? <IconSpinner className="spin" size={16} /> : op.status === 'succeeded' ? <IconCircleCheck size={16} /> : op.status === 'failed' ? <IconCircleX size={16} /> : <IconX size={16} />}
        </span>
        <span className="activity__text">
          <span className="activity__title">{op.title}</span>
          <span className="activity__meta">
            {op.status === 'running' && op.current ? op.current : formatTime(op.startedAt)} · {formatDuration(end - new Date(op.startedAt).getTime())}
          </span>
        </span>
        <IconChevronRight className="activity__chev" size={16} />
      </button>
      <AnimatePresence initial={false}>
        {expanded && (
          <motion.div className="activity__detail" initial={{ height: 0, opacity: 0 }} animate={{ height: 'auto', opacity: 1 }} exit={{ height: 0, opacity: 0 }} transition={{ type: 'spring', stiffness: 400, damping: 40 }}>
            <OpPanel opId={op.id} bare />
          </motion.div>
        )}
      </AnimatePresence>
    </li>
  )
}

// ActivityButton 是顶栏的"活动"按钮：有操作进行时显示转动的圆环和数量。
export function ActivityButton() {
  const { ops } = useLive()
  const running = ops?.filter((o) => o.status === 'running').length ?? 0
  const failedRecently = ops?.[0]?.status === 'failed'
  return (
    <button
      type="button"
      className={`activity-btn ${running ? 'is-running' : ''} ${failedRecently ? 'is-failed' : ''}`}
      onClick={() => openActivity()}
      aria-label="活动"
      data-tip={running ? `${running} 个操作进行中` : '活动'}
    >
      <svg className="activity-btn__ring" viewBox="0 0 36 36" aria-hidden="true">
        <circle cx="18" cy="18" r="15" />
      </svg>
      <span className="activity-btn__bars" aria-hidden="true">
        <i />
        <i />
        <i />
      </span>
      {running > 0 && <span className="activity-btn__count">{running}</span>}
    </button>
  )
}
