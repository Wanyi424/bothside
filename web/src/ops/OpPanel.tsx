import { AnimatePresence, motion } from 'motion/react'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import type { OpLine, OpSnapshot, OpStep } from '../api'
import { formatClock, formatDuration } from '../format'
import { useNow } from '../hooks'
import { Multiline, writeClipboard } from '../ui/display'
import { IconCheck, IconChevronDown, IconCopy, IconSpinner, IconTerminal, IconX } from '../ui/icons'
import { useOp } from './useOp'

// OpPanel 显示一个操作的实时过程：
//   - 步骤时间线，每步的耗时；
//   - "详细过程"：像终端一样实时滚动显示每条命令和输出。
// "详细过程"进行中默认展开；成功后自动收起，失败保持展开；手动切换后以手动为准。
// bare 为 true 时不显示标题行（外面已经显示了操作名称，比如活动面板）。
export function OpPanel({
  opId,
  onDone,
  hint,
  bare,
  className,
}: {
  opId: string | null | undefined
  onDone?: (op: OpSnapshot) => void
  hint?: string
  bare?: boolean
  className?: string
}) {
  const { op, error } = useOp(opId)
  const [manual, setManual] = useState<boolean | null>(null)
  const doneFor = useRef<string | null>(null)
  const running = op?.status === 'running'
  const now = useNow(!!running)

  useEffect(() => setManual(null), [opId])
  useEffect(() => {
    if (op && op.status !== 'running' && doneFor.current !== op.id) {
      doneFor.current = op.id
      onDone?.(op)
    }
  }, [op, onDone])

  if (!opId) return null
  if (error) return <div className="op op--failed"><div className="op__error">无法读取操作过程：{error}</div></div>
  if (!op) {
    return (
      <div className={`op op--loading ${className ?? ''}`}>
        <div className="op__head">
          <IconSpinner className="spin" size={16} />
          <span className="op__title">正在开始…</span>
        </div>
      </div>
    )
  }

  const expanded = manual ?? (op.status === 'running' || op.status === 'failed')
  const end = op.finishedAt ? new Date(op.finishedAt).getTime() : now
  const elapsed = end - new Date(op.startedAt).getTime()
  const last = op.lines[op.lines.length - 1]
  const silentFor = running && last ? now - new Date(last.time).getTime() : 0

  return (
    <div className={`op op--${op.status} ${bare ? 'op--bare' : ''} ${className ?? ''}`}>
      {!bare && (
        <div className="op__head">
          <span className="op__status">
            {op.status === 'running' && <IconSpinner className="spin" size={16} />}
            {op.status === 'succeeded' && <IconCheck size={16} />}
            {op.status === 'failed' && <IconX size={16} />}
            {op.status === 'canceled' && <IconX size={16} />}
          </span>
          <span className="op__title">{op.title}</span>
          <span className="op__meta">
            {op.status === 'running' ? `已用 ${formatDuration(elapsed)}` : op.status === 'succeeded' ? `完成 · ${formatDuration(elapsed)}` : op.status === 'failed' ? `失败 · ${formatDuration(elapsed)}` : '已取消'}
          </span>
        </div>
      )}

      {running && hint && <div className="op__hint">{hint}</div>}

      {op.steps.length > 0 && (
        <ol className="op__steps">
          <AnimatePresence initial={false}>
            {op.steps.map((s, i) => (
              <StepRow key={i} step={s} now={now} silentFor={s.status === 'running' ? silentFor : 0} />
            ))}
          </AnimatePresence>
        </ol>
      )}

      {op.status === 'failed' && op.error && (
        <div className="op__error">
          <Multiline text={op.error} />
        </div>
      )}

      <div className={`term ${expanded ? 'is-open' : ''}`}>
        <div className="term__bar">
          <button type="button" className="term__toggle" onClick={() => setManual(!expanded)} aria-expanded={expanded}>
            <IconChevronDown className="term__chev" size={15} />
            <IconTerminal size={14} />
            详细过程
            {running && <span className="term__live">实时</span>}
            <span className="term__count">{op.lastSeq} 行</span>
          </button>
          {expanded && <CopyLog op={op} />}
        </div>
        <AnimatePresence initial={false}>
          {expanded && (
            <motion.div initial={{ height: 0 }} animate={{ height: 'auto' }} exit={{ height: 0 }} transition={{ type: 'spring', stiffness: 380, damping: 38 }} style={{ overflow: 'hidden' }}>
              <Lines lines={op.lines} dropped={op.dropped ?? 0} live={running} />
            </motion.div>
          )}
        </AnimatePresence>
      </div>
    </div>
  )
}

function StepRow({ step, now, silentFor }: { step: OpStep; now: number; silentFor: number }) {
  const end = step.finishedAt ? new Date(step.finishedAt).getTime() : now
  return (
    <motion.li className={`op-step op-step--${step.status}`} initial={{ opacity: 0, x: -6 }} animate={{ opacity: 1, x: 0 }} transition={{ duration: 0.2 }}>
      <span className="op-step__dot">
        {step.status === 'running' && <IconSpinner className="spin" size={12} />}
        {step.status === 'done' && <IconCheck size={12} strokeWidth={3} />}
        {step.status === 'skipped' && '–'}
        {(step.status === 'failed' || step.status === 'canceled') && <IconX size={12} strokeWidth={3} />}
      </span>
      <span className="op-step__title">
        {step.title}
        {silentFor > 10000 && <span className="op-step__silent">{Math.round(silentFor / 1000)} 秒没有新输出，仍在进行</span>}
      </span>
      <span className="op-step__time">{step.status === 'skipped' ? '未检测' : formatDuration(end - new Date(step.startedAt).getTime())}</span>
    </motion.li>
  )
}

function lineText(l: OpLine): string {
  if (l.kind === 'cmd') return '$ ' + l.text
  if (l.kind === 'in') return '│ ' + l.text
  return l.text
}

function CopyLog({ op }: { op: OpSnapshot }) {
  const [copied, setCopied] = useState(false)
  return (
    <button
      type="button"
      className="term__copy"
      onClick={async () => {
        const body = op.lines.map((l) => `${formatClock(l.time)}  ${lineText(l)}`).join('\n')
        await writeClipboard(`${op.title}（${op.status}）\n${body}${op.error ? `\n\n错误：${op.error}` : ''}`)
        setCopied(true)
        window.setTimeout(() => setCopied(false), 1400)
      }}
    >
      {copied ? <IconCheck size={13} /> : <IconCopy size={13} />}
      {copied ? '已复制' : '复制全部'}
    </button>
  )
}

// Lines 停在底部时自动跟随新内容；往上翻看时不打扰，并提供"跳到最新"。
function Lines({ lines, dropped, live }: { lines: OpLine[]; dropped: number; live: boolean }) {
  const box = useRef<HTMLDivElement>(null)
  const [follow, setFollow] = useState(true)
  useLayoutEffect(() => {
    if (follow && box.current) box.current.scrollTop = box.current.scrollHeight
  }, [lines, follow])
  return (
    <div className="term__wrap">
      <div
        className="term__body"
        ref={box}
        onScroll={(e) => {
          const el = e.currentTarget
          setFollow(el.scrollHeight - el.scrollTop - el.clientHeight < 24)
        }}
      >
        {dropped > 0 && <div className="tl tl--info">（前面 {dropped} 行太早，已省略）</div>}
        {lines.length === 0 && <div className="tl tl--info">（还没有输出）</div>}
        {lines.map((l) => (
          <div key={l.seq} className={`tl tl--${l.kind} ${l.kind === 'info' && l.text.startsWith('▶ ') ? 'tl--step' : ''}`}>
            <span className="tl__time">{formatClock(l.time)}</span>
            <span className="tl__text">{lineText(l)}</span>
          </div>
        ))}
        {live && <div className="tl__cursor" aria-hidden="true" />}
      </div>
      {!follow && (
        <button type="button" className="term__jump" onClick={() => setFollow(true)}>
          跳到最新
        </button>
      )}
    </div>
  )
}
