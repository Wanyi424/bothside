import { memo, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { ArrowDown, ClipboardCheck, Copy, Maximize2, Minimize2, Terminal, X } from 'lucide-react'
import { IconButton, copyText } from '../ui/controls'
import { formatClock, formatTime } from '../format'
import type { OpLine, OpSnapshot } from '../api'
import { label, logText, stepOf } from './tasks'
import { useT } from '../i18n'
import { common } from '../i18n/common'
import { activity } from '../i18n/activity'

const Line = memo(function Line({ line }: { line: OpLine }) {
  useT()
  const cmd = line.kind === 'cmd'
  const error = line.kind === 'error' || line.kind === 'err'
  const binary = cmd ? line.text.match(/^\S+/)?.[0] : undefined
  return (
    <div className="jr-output-line" data-kind={line.kind}>
      <time>{formatClock(line.time)}</time>
      <code>
        <span aria-hidden="true" className="cli-leader">
          {cmd ? '$' : error ? '!' : line.kind === 'in' ? '›' : ''}
        </span>
        <span>
          {binary ? (
            <>
              <b>{binary}</b>
              {line.text.slice(binary.length)}
            </>
          ) : (
            line.text
          )}
        </span>
      </code>
    </div>
  )
})

type Props = { op: OpSnapshot; step?: number; reset?: () => void; large?: boolean; expand?: () => void }
export const TerminalOutput = memo(function TerminalOutput({ op, step = -1, reset, large = false, expand }: Props) {
  const t = useT()
  const [follow, setFollow] = useState(true)
  const [copied, setCopied] = useState<'yes' | 'error' | ''>('')
  const box = useRef<HTMLDivElement>(null)
  const selected = op.steps[step]
  const lines = selected ? op.lines.filter((l) => stepOf(op, l) === step) : op.lines
  const live = op.status === 'running' && (!selected || selected.status === 'running')
  useEffect(() => {
    if (!copied) return
    const id = window.setTimeout(() => setCopied(''), 1550)
    return () => clearTimeout(id)
  }, [copied])
  useLayoutEffect(() => {
    const node = box.current
    if (!node) return
    setFollow(true)
    node.scrollTop = live || selected?.status === 'failed' ? node.scrollHeight : 0
    setCopied('')
  }, [step, op.id])
  useLayoutEffect(() => {
    const node = box.current
    if (node && follow && live) node.scrollTop = node.scrollHeight
  }, [op.lastSeq, follow, live, large])
  const copy = async () => {
    const prefix = [op.title, formatTime(op.startedAt), label(op.status), selected?.title].filter(Boolean).join(' · ')
    const text = [prefix, ...lines.map(logText)]
    if (op.error && !lines.some((l) => l.text === op.error) && (!selected || selected.status === 'failed'))
      text.push(op.error)
    try {
      await copyText(text.join('\n'))
      setCopied('yes')
    } catch {
      setCopied('error')
    }
  }
  const text =
    copied === 'yes'
      ? t(common, 'copied')
      : copied === 'error'
        ? t(activity, 'copyManually')
        : t(activity, selected ? 'copyStep' : 'copyAll')
  return (
    <section className="jr-terminal dark-theme" data-large={large} aria-label={t(activity, 'terminalOutput')}>
      <div className="jr-terminal-top">
        <Terminal size={17} className="cli-sign" />
        <strong>{t(activity, 'terminal')}</strong>
        {live && <i className="terminal-live" title={t(activity, 'receivingOutput')} aria-label={t(activity, 'liveOutput')} />}
        {selected ? (
          <button
            type="button"
            className="jr-step-remove"
            onClick={reset}
            title={t(activity, 'viewAllOutput')}
            aria-label={t(activity, 'filteredTo', { title: selected.title })}
          >
            <span className="ellipsis">{selected.title}</span>
            <X size={13} />
          </button>
        ) : (
          <small className="jr-lines-total">{t(activity, 'lineCount', { n: lines.length })}</small>
        )}
        <button
          type="button"
          className="jr-clip"
          disabled={!lines.length}
          title={text}
          aria-label={text}
          onClick={copy}
        >
          {copied === 'yes' ? <ClipboardCheck size={15} /> : <Copy size={15} />}
          <span>{text}</span>
        </button>
        {expand && (
          <IconButton
            label={t(activity, large ? 'backToSteps' : 'expandOutput')}
            size={15}
            icon={large ? Minimize2 : Maximize2}
            onClick={expand}
          />
        )}
      </div>
      <div className="jr-output-wrap">
        <div
          className="jr-output"
          aria-label={t(activity, 'operationOutput')}
          tabIndex={0}
          ref={box}
          onScroll={(e) => {
            const el = e.currentTarget
            setFollow(el.scrollHeight - el.scrollTop - el.clientHeight < 22)
          }}
        >
          {!!op.dropped && <p className="jr-dim">{t(activity, 'linesOmitted', { n: op.dropped })}</p>}
          {!lines.length && (
            <p className="jr-dim">
              {t(
                activity,
                live ? 'waitingOutput' : selected ? 'stepNoOutput' : 'noTerminalOutput',
              )}
            </p>
          )}
          <div key={step} className="jr-output-list">
            {lines.map((l) => (
              <Line key={l.seq} line={l} />
            ))}
            {live && (
              <div className="cli-live" aria-hidden="true">
                <i className="jr-caret" />
              </div>
            )}
          </div>
        </div>
        {!follow && (
          <button
            type="button"
            className="jr-jump"
            onClick={() => {
              setFollow(true)
              if (box.current) box.current.scrollTop = box.current.scrollHeight
            }}
          >
            <ArrowDown size={13} />
            {t(activity, 'jumpToLatest')}
          </button>
        )}
      </div>
    </section>
  )
})
