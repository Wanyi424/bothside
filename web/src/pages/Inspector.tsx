import { useEffect, useState, type ReactNode } from 'react'
import { motion, AnimatePresence, useIsPresent } from 'motion/react'
import {
  ArrowLeftRight,
  ArrowRight,
  Check,
  ChevronRight,
  CircleAlert,
  CircleCheck,
  Copy as CopyGlyph,
  FolderOpen,
  Pause,
  Play,
  RefreshCw,
  RotateCw,
  LoaderCircle,
} from 'lucide-react'
import { api, type SessionView, type SessionSide } from '../api'
import { useData, useUI, errorText } from '../panel'
import { conflictCount, problemCount, shortPath, stats, shareStatus, displayName, shortMode, shareKey } from '../status'
import { formatCount, formatTime } from '../format'
import { Button, Copy, Platform, copyText } from '../ui/controls'
import { RuleFields, type Rules } from '../ui/Rules'
import { useShareActions, ShareMenu, type Actions } from './shareActions'
import { glide, spring } from './art'
import { Matrix } from './Matrix'
import { fullPath, platform, progress, transferKey } from '../transfers'
import { FileMark, Recent } from './FileFeed'

function Volume({
  right = false,
  side,
  show,
  missing,
}: {
  right?: boolean
  missing: boolean
  side: SessionSide
  show?: () => void
}) {
  const { settings } = useData()
  const { notify } = useUI()
  const [copied, setCopied] = useState(false)
  useEffect(() => {
    if (!copied) return
    const timeout = window.setTimeout(() => setCopied(false), 1200)
    return () => clearTimeout(timeout)
  }, [copied])
  const copy = async () => {
    try {
      await copyText(side.path)
      setCopied(true)
    } catch (e) {
      notify(errorText(e), true)
    }
  }
  return (
    <div className={'volume ' + (right ? 'right' : 'left')}>
      <div className="os-label">
        <Platform side={platform(side.label)} size={side.label === 'Mac' ? 17 : 15} />
        {side.label}
        {show && (
          <button onClick={show} type="button" title="在资源管理器中打开" aria-label="在资源管理器中打开 Windows 目录">
            <FolderOpen size={15} />
          </button>
        )}
      </div>
      <div className="volume-facts">
        <button
          type="button"
          className="path-button"
          aria-label={side.path + '，复制路径'}
          onClick={copy}
          title={side.path}
        >
          <span>{shortPath(side.path, settings?.mac.user)}</span>
          <AnimatePresence mode="popLayout" initial={false}>
            <motion.i
              key={copied ? 'done' : 'copy'}
              initial={{ opacity: 0, y: 4, scale: 0.5 }}
              animate={{ opacity: 1, y: 0, scale: 1 }}
              exit={{ opacity: 0, y: -4, scale: 0.5 }}
            >
              {copied ? <Check size={15} /> : <CopyGlyph size={14} />}
            </motion.i>
          </AnimatePresence>
        </button>
        {!missing && <small>{stats(side)}</small>}
      </div>
    </div>
  )
}

function PairPaths({ v, actions }: { v: SessionView; actions: Actions }) {
  const { session } = useData()
  const show = (side: SessionSide) =>
    !session.remote && !v.missing && side.label === 'Windows' ? actions.folder : undefined
  const Icon = v.missing
    ? RotateCw
    : actions.primary === 'resume'
      ? Play
      : v.mode.startsWith('one-way')
        ? ArrowRight
        : ArrowLeftRight
  return (
    <div className="volumes">
      <Volume side={v.alpha} missing={v.missing} show={show(v.alpha)} />
      <Volume side={v.beta} missing={v.missing} right show={show(v.beta)} />
      <button
        type="button"
        className="conduit"
        data-live={v.state === 'syncing'}
        aria-label={actions.label}
        title={actions.label}
        onClick={actions.act}
        disabled={actions.busy}
      >
        <span className="link-track" />
        <span className="link-ink">
          <Icon size={19} />
        </span>
      </button>
    </div>
  )
}

function Conflicts({ v }: { v: SessionView }) {
  const [index, setIndex] = useState<number | null>(0)
  return (
    <div className="conflicts">
      {v.conflicts.map((c, i) => (
        <div className="conflict" key={c.path}>
          <button
            className="conflict-head"
            type="button"
            onClick={() => setIndex(index === i ? null : i)}
            aria-expanded={index === i}
          >
            <FileMark path={c.path} />
            <span className="ellipsis">{c.path}</span>
            <small>{index === i ? '' : c.changes.map((ch) => ch.side + ' ' + ch.text).join(' · ')}</small>
            <ChevronRight size={16} />
          </button>
          <div className="reveal" data-open={index === i} inert={index !== i}>
            <div>
              <div className="conflict-versions">
                {c.changes.map((ch, j) => {
                  const side = ch.side === v.alpha.label ? v.alpha : v.beta
                  const root = ch.path === '（整个共享目录）'
                  const path = root ? side.path : fullPath(side.path, ch.path)
                  return (
                    <div key={j}>
                      <Platform side={platform(side.label)} />
                      <span>
                        {ch.side} · {ch.text}
                        {ch.path !== c.path && <code>{ch.path}</code>}
                      </span>
                      {!ch.text.startsWith('删除') && <Copy label={'复制 ' + ch.side + ' 文件路径'} value={path} />}
                    </div>
                  )
                })}
              </div>
              <p>请先备份，再把要保留的版本放到两端的同一路径。内容一致后，冲突会自动消失。</p>
            </div>
          </div>
        </div>
      ))}
      {v.problems.map((p, i) => (
        <div className="problem" key={i}>
          <CircleAlert size={17} />
          <div>
            <b>
              {p.side} · {p.stage}
            </b>
            <code>{p.path}</code>
            <p>{p.error}</p>
          </div>
        </div>
      ))}
      {!!v.excludedConflicts && <p className="muted">另有 {v.excludedConflicts} 个冲突未列出</p>}
      {!!v.excludedProblems && <p className="muted">另有 {v.excludedProblems} 项异常未列出</p>}
    </div>
  )
}

function RulesTab({ v, rules, edit }: { v: SessionView; rules: Rules; edit: (r: Rules) => void }) {
  const { run, notify } = useUI()
  const changed = rules.ignoreVcs !== v.ignoreVcs || rules.ignores.join('\n') !== v.ignores.join('\n')
  const [busy, setBusy] = useState(false)
  const save = async () => {
    setBusy(true)
    try {
      await run(() => api.updateIgnores(v.id, rules.ignoreVcs, rules.ignores), {
        kind: 'share',
        shareName: v.name,
        title: '修改「' + displayName(v) + '」的忽略规则',
        onFinish: () => setBusy(false),
      })
    } catch (e) {
      notify(errorText(e), true)
      setBusy(false)
    }
  }
  if (!v.managed || v.missing)
    return (
      <div className="exclusions readonly-rules">
        <p>版本控制目录（.git 等） · {v.ignoreVcsText}</p>
        {v.ignores.map((rule) => (
          <code className="rule-tag" key={rule}>
            {rule}
          </code>
        ))}
      </div>
    )
  return (
    <div className="exclusions">
      <RuleFields value={rules} onChange={edit} disabled={busy} />
      <div className="rule-bottom">
        <small>{changed ? '保存时会短暂中断同步，重建会话。' : ''}</small>
        {changed && (
          <Button
            kind="ghost"
            disabled={busy}
            small
            onClick={() => edit({ ignoreVcs: v.ignoreVcs, ignores: v.ignores })}
          >
            撤销
          </Button>
        )}
        <Button kind="primary" small onClick={save} disabled={!changed} busy={busy}>
          保存
        </Button>
      </div>
    </div>
  )
}
function InfoTab({ v }: { v: SessionView }) {
  return (
    <dl className="facts metadata">
      <div>
        <dt>共享名称</dt>
        <dd>{displayName(v)}</dd>
      </div>
      <div>
        <dt>同步方式</dt>
        <dd>{v.modeText}</dd>
      </div>
      <div>
        <dt>创建时间</dt>
        <dd>{v.createdAt ? formatTime(v.createdAt) : '—'}</dd>
      </div>
      <div>
        <dt>会话编号</dt>
        <dd>
          {v.id ? (
            <Copy value={v.id}>
              <code>{v.id}</code>
            </Copy>
          ) : (
            '—'
          )}
        </dd>
      </div>
      <div>
        <dt>Mutagen</dt>
        <dd>
          <code>{v.rawStatus || '—'}</code>
        </dd>
      </div>
      {[v.alpha, v.beta].map((side, i) => (
        <div key={i}>
          <dt>{side.label}</dt>
          <dd>
            {v.missing ? '未运行' : side.connected ? '已连接' : '未连接'}
            {side.scanned && ' · ' + formatCount(side.directories) + ' 个文件夹 · ' + stats(side)}
          </dd>
        </div>
      ))}
    </dl>
  )
}

function TransferButton({ actions }: { actions: Actions }) {
  const action = actions.primary
  const [hover, setHover] = useState(false)
  const Icon = actions.busy
    ? LoaderCircle
    : action === 'recreate'
      ? RotateCw
      : action === 'resume'
        ? Play
        : action === 'pause'
          ? Pause
          : RefreshCw
  return (
    <motion.button
      type="button"
      className="transport"
      whileTap={{ scale: 0.94 }}
      onHoverStart={() => setHover(true)}
      onHoverEnd={() => setHover(false)}
      onClick={actions.act}
      disabled={actions.busy}
      animate={{ y: hover ? -2 : 0 }}
      transition={spring}
    >
      <AnimatePresence initial={false} mode="popLayout">
        <motion.span
          key={action}
          initial={{ opacity: 0, y: 14 }}
          animate={{ opacity: 1, y: 0 }}
          exit={{ opacity: 0, y: -14 }}
          transition={{ ...glide, duration: 0.32 }}
        >
          <Icon
            size={15}
            fill={action === 'pause' || action === 'resume' ? 'currentColor' : 'none'}
            className={actions.busy ? 'spin' : ''}
          />
          {action === 'pause' ? '暂停' : actions.label}
        </motion.span>
      </AnimatePresence>
    </motion.button>
  )
}

function Part({ children, order }: { children: ReactNode; order: number }) {
  return (
    <motion.div
      className="part"
      custom={order}
      variants={{
        enter: (i: number) => ({ opacity: 1, y: 0, transition: { ...glide, delay: 0.026 * i } }),
        leave: { opacity: 0, y: -7, transition: { duration: 0.145 } },
        start: { opacity: 0, y: 15 },
      }}
    >
      {children}
    </motion.div>
  )
}
export function Inspector({ v, draft, edit }: { v: SessionView; draft?: Rules; edit: (r: Rules) => void }) {
  const isPresent = useIsPresent()
  const [more, setMore] = useState(false)
  const issues = conflictCount(v) + problemCount(v)
  const { files } = useData()
  const stage = progress(v)
  const rows = files.get(transferKey(v)) ?? []
  const actions = useShareActions(v)
  const problemNote =
    v.missing || v.state === 'halted' || v.state === 'disconnected' || v.state === 'connecting' || !!v.lastError
  const tabs = [
    ...(issues ? [{ key: 'issues', title: '待处理', n: issues }] : []),
    { key: 'events', title: '文件动态' },
    { key: 'rules', title: '忽略规则', n: v.ignores.length + Number(v.ignoreVcs) },
    { key: 'info', title: '会话信息' },
  ]
  const [tab, setTab] = useState(tabs[0].key)
  const [direction, setDirection] = useState(1)
  const chosen = tabs.find((t) => t.key === tab) ?? tabs[0]
  const choose = (key: string) => {
    setDirection(tabs.findIndex((t) => t.key === key) > tabs.findIndex((t) => t.key === tab) ? 1 : -1)
    setTab(key)
  }
  const topStatus = stage
    ? '传输进度'
    : issues
      ? '需要处理'
      : v.state === 'syncing'
        ? v.stateHint || '正在检查'
        : shortMode(v)
  const status = shareStatus(v)
  return (
    <motion.section
      aria-label={displayName(v) + ' 详情'}
      className="inspector"
      inert={!isPresent}
      initial="start"
      animate="enter"
      exit="leave"
    >
      <Part order={0}>
        <div className="inspector-head">
          <div className="flag">
            {problemNote ? (
              <CircleAlert size={18} />
            ) : v.paused ? (
              <Pause fill="currentColor" size={15} />
            ) : issues ? (
              <CircleAlert size={18} />
            ) : status.kind === 'ok' ? (
              <CircleCheck size={19} />
            ) : (
              <span className="dancing-bars" aria-hidden="true">
                <i />
                <i />
                <i />
                <i />
                <i />
              </span>
            )}
            {topStatus}
          </div>
          {stage && (
            <div className="tally" aria-label={'已接收 ' + stage.received + ' 个文件，共 ' + stage.total + ' 个'}>
              <b>{formatCount(stage.received)}</b>
              <span>/</span>
              {formatCount(stage.total)}
              <span className="count-unit">个文件</span>
            </div>
          )}
          <div className="inspector-commands">
            <TransferButton actions={actions} />
            <ShareMenu v={v} actions={actions} onRules={() => choose('rules')} />
          </div>
        </div>
        <Matrix v={v} />
      </Part>
      <Part order={1}>
        <PairPaths v={v} actions={actions} />
      </Part>
      <Part order={2}>
        {problemNote && (v.stateHint || v.lastError) && (
          <div className="share-alert">
            {v.stateHint && <p>{v.stateHint}</p>}
            {v.lastError && <code>{v.lastError}</code>}
          </div>
        )}
        {!v.managed && !v.missing && (
          <div className="manual-note">
            <span>
              {v.adoptable
                ? '手动创建的会话，接管后可以修改忽略规则。'
                : '手动创建的会话 · ' + (v.adoptBlock || '仅可查看规则')}
            </span>
            {v.adoptable && (
              <Button small onClick={actions.repair}>
                接管
              </Button>
            )}
          </div>
        )}
        <nav className="under-tabs" aria-label="目录信息">
          {tabs.map((t) => (
            <button type="button" key={t.key} aria-pressed={t.key === chosen.key} onClick={() => choose(t.key)}>
              {t.title}
              {!!t.n && <small>{t.n}</small>}
              {chosen.key === t.key && (
                <motion.span className="tab-mark" layoutId={'tab-' + shareKey(v)} transition={spring} />
              )}
            </button>
          ))}
          {chosen.key === 'events' && rows.length > 4 && (
            <button className="more-changes" type="button" aria-expanded={more} onClick={() => setMore(!more)}>
              {more ? '收起' : '更多记录'}
              <ChevronRight size={14} />
            </button>
          )}
        </nav>
        <div className="ledger">
          <AnimatePresence mode="popLayout" initial={false} custom={direction}>
            <motion.div
              key={chosen.key}
              custom={direction}
              variants={{
                start: (d: number) => ({ x: d * 22, opacity: 0 }),
                entered: { x: 0, opacity: 1, transition: glide },
                out: (d: number) => ({ x: -d * 18, opacity: 0, transition: { duration: 0.16 } }),
              }}
              initial="start"
              animate="entered"
              exit="out"
            >
              {chosen.key === 'issues' && <Conflicts v={v} />}
              {chosen.key === 'events' && <Recent v={v} rows={rows} more={more} />}
              {chosen.key === 'rules' && (
                <RulesTab v={v} rules={draft ?? { ignores: v.ignores, ignoreVcs: v.ignoreVcs }} edit={edit} />
              )}
              {chosen.key === 'info' && <InfoTab v={v} />}
            </motion.div>
          </AnimatePresence>
        </div>
      </Part>
    </motion.section>
  )
}
