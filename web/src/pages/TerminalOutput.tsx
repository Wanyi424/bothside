import { memo, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { ArrowDown, ClipboardCheck, Copy, Maximize2, Minimize2, Terminal, X } from 'lucide-react'
import { IconButton, copyText } from '../ui/controls'
import { formatClock, formatTime } from '../format'
import type { OpLine, OpSnapshot } from '../api'
import { label, logText, stepOf } from './tasks'

const Line = memo(function Line({ line }: { line: OpLine }) {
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
    const prefix = [op.title, formatTime(op.startedAt), label[op.status], selected?.title].filter(Boolean).join(' · ')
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
  const text = copied === 'yes' ? '已复制' : copied === 'error' ? '请手动复制' : selected ? '复制这一步' : '复制全部'
  return (
    <section className="jr-terminal dark-theme" data-large={large} aria-label="终端输出">
      <div className="jr-terminal-top">
        <Terminal size={17} className="cli-sign" />
        <strong>终端</strong>
        {live && <i className="terminal-live" title="正在接收输出" aria-label="实时输出" />}
        {selected ? (
          <button
            type="button"
            className="jr-step-remove"
            onClick={reset}
            title="查看全部输出"
            aria-label={'已筛选 ' + selected.title + '，点击查看全部输出'}
          >
            <span className="ellipsis">{selected.title}</span>
            <X size={13} />
          </button>
        ) : (
          <small className="jr-lines-total">{lines.length} 条</small>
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
            label={large ? '返回步骤' : '放大输出'}
            size={15}
            icon={large ? Minimize2 : Maximize2}
            onClick={expand}
          />
        )}
      </div>
      <div className="jr-output-wrap">
        <div
          className="jr-output"
          aria-label="操作输出"
          tabIndex={0}
          ref={box}
          onScroll={(e) => {
            const el = e.currentTarget
            setFollow(el.scrollHeight - el.scrollTop - el.clientHeight < 22)
          }}
        >
          {!!op.dropped && <p className="jr-dim">更早的 {op.dropped} 行已省略</p>}
          {!lines.length && (
            <p className="jr-dim">{live ? '等待新输出…' : selected ? '这一步没有单独输出' : '没有终端输出'}</p>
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
            跳到最新
          </button>
        )}
      </div>
    </section>
  )
})
