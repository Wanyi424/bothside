import { AnimatePresence, motion } from 'motion/react'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { api, type SessionInfo, type SessionSide, type SessionView } from '../api'
import { sessionsData, useSessions, useSettings } from '../data'
import { formatCount, formatSize, formatTime } from '../format'
import { runOp } from '../ops/activity'
import { goTo, href } from '../route'
import { Button, LinkButton } from '../ui/Button'
import { Checkbox, TagInput } from '../ui/controls'
import { Callout, Copyable, splitPath, Skeleton, writeClipboard } from '../ui/display'
import { IconBack, IconCheck, IconCircleAlert, IconCopy, IconFolderOpen, IconMac, IconPause, IconPlay, IconRadar, IconRefresh, IconRetry, IconSync, IconTrash, IconWarning, IconWindows } from '../ui/icons'
import { Menu, type MenuItem } from '../ui/Menu'
import { conflictCount, displayName, shareActions, stagingPercent, stateLabel, stateTone } from './shareUi'

export function ShareDetail({ id, session }: { id: string; session: SessionInfo }) {
  const { data, loading } = useSessions()
  const lastName = useRef<string | null>(null)
  const v = data?.find((s) => s.id === id) ?? null
  if (v) lastName.current = v.name

  // 接管、修改忽略规则会重建会话，编号随之改变：按名称找到新的会话，换到它的页面。
  useEffect(() => {
    if (!data || v || !lastName.current) return
    const renamed = data.find((s) => s.name === lastName.current)
    if (renamed) goTo({ page: 'share', id: renamed.id }, true)
  }, [data, v])

  if (!v) {
    const waiting = loading || (data && lastName.current && data.some((s) => s.name === lastName.current))
    return (
      <div className="detail">
        <Back />
        {waiting ? (
          <div className="detail__placeholder">
            <Skeleton lines={3} />
          </div>
        ) : (
          <div className="gone">
            <p>这个共享已经不在了</p>
            <LinkButton href={href({ page: 'sync' })}>回到同步</LinkButton>
          </div>
        )}
      </div>
    )
  }
  return <Detail v={v} local={!session.remote} />
}

function Back() {
  return (
    <a className="back" href={href({ page: 'sync' })}>
      <IconBack size={15} />
      同步
    </a>
  )
}

function Detail({ v, local }: { v: SessionView; local: boolean }) {
  const settings = useSettings()
  const macHome = settings.data?.mac.user ? `/Users/${settings.data.mac.user}` : undefined
  const tone = stateTone(v)
  const pct = stagingPercent(v)
  const conflicts = conflictCount(v)
  const problems = v.problems.length + v.excludedProblems

  const menu: MenuItem[] = []
  if (local && !v.missing) menu.push({ label: '在资源管理器中打开', icon: <IconFolderOpen size={15} />, onSelect: () => void shareActions.openWindows(v) })
  if (!v.managed && v.adoptable) menu.push({ label: '接管', icon: <IconRefresh size={15} />, onSelect: () => void shareActions.adopt(v) })
  if (menu.length) menu.push('divider')
  menu.push(
    v.missing
      ? { label: '移除记录', icon: <IconTrash size={15} />, danger: true, onSelect: () => void shareActions.removeMissing(v) }
      : { label: '删除共享', icon: <IconTrash size={15} />, danger: true, onSelect: () => void shareActions.remove(v) },
  )

  // 只有需要用户留意的状态才显示说明（"正在监听两边的变化"这类正常状态不打扰）。
  const needsNote = v.state === 'halted' || v.state === 'connecting' || v.state === 'disconnected' || v.missing || !!v.lastError
  const busy = v.state === 'syncing' || v.state === 'connecting'

  return (
    <div className="detail">
      <div className="detail__top">
        <Back />
        <Menu items={menu} />
      </div>

      <header className="detail__head">
        <h1 className="detail__title">{displayName(v)}</h1>
        {!v.managed && <span className="pill">手动创建</span>}
      </header>

      <section className={`span span--${tone} ${v.state === 'syncing' ? 'span--flowing' : ''} ${busy ? 'span--busy' : ''} ${v.state === 'connecting' || v.state === 'disconnected' ? 'span--mac-down' : ''}`}>
        <SideBlock side="windows" data={v.alpha} missing={v.missing} />
        <div className="span__center">
          <div className="span__axis">
            <span className="span__wire span__wire--l" />
            <motion.div className={`span__node span__node--${tone}`} initial={{ scale: 0.85, opacity: 0 }} animate={{ scale: 1, opacity: 1 }} transition={{ type: 'spring', stiffness: 300, damping: 22 }}>
              <span className="span__ring" />
              <span className="span__icon">{stateIcon[tone]}</span>
            </motion.div>
            <span className="span__wire span__wire--r" />
          </div>
          <span className={`span__label span__label--${tone}`}>{stateLabel(v)}</span>
          {pct !== null && (
            <span className="span__progress">
              <motion.span animate={{ width: `${pct}%` }} />
            </span>
          )}
          <div className="span__actions">
            {v.missing ? (
              <Button variant="primary" icon={<IconRetry size={15} />} onClick={() => shareActions.recreate(v)}>
                重新创建
              </Button>
            ) : v.paused ? (
              <Button variant="primary" icon={<IconPlay size={15} />} onClick={() => shareActions.resume(v)}>
                恢复同步
              </Button>
            ) : (
              <>
                <Button size="sm" icon={<IconRefresh size={14} />} onClick={() => shareActions.flush(v)} tip="让两边马上检查一次变化（平时会自动同步）">
                  立即同步
                </Button>
                <Button size="sm" icon={<IconPause size={14} />} onClick={() => shareActions.pause(v)}>
                  暂停
                </Button>
              </>
            )}
          </div>
        </div>
        <SideBlock side="mac" data={v.beta} missing={v.missing} home={macHome} />
      </section>

      {needsNote && (v.stateHint || v.lastError) && (
        <Callout tone={v.state === 'halted' || v.lastError ? 'error' : 'warn'} title={v.stateHint || '同步出错'}>
          {v.lastError && <span className="mono small">{v.lastError}</span>}
        </Callout>
      )}

      {!v.managed && !v.missing && (
        <Callout
          tone="info"
          title={v.adoptable ? '这是手动创建的同步会话，接管后才能修改它的设置' : `这是手动创建的同步会话，暂时不能接管：${v.adoptBlock}`}
          actions={
            v.adoptable && (
              <Button size="sm" variant="primary" onClick={() => shareActions.adopt(v)}>
                接管
              </Button>
            )
          }
        />
      )}

      <div className="detail__grid">
        {conflicts > 0 && (
          <Section title="冲突" count={conflicts} tone="warn" wide>
            <p className="section__lead">两边都改了这些文件，bothside 没有覆盖任何一边。把要保留的内容复制到另一边，两边一致后冲突会自动消失。</p>
            <ul className="rows">
              {v.conflicts.map((c) => (
                <li key={c.path} className="row">
                  <span className="mono row__main">{c.path || '（共享根目录）'}</span>
                  <span className="row__side">
                    {c.changes.map((ch, i) => (
                      <span key={i} className="pill">
                        {ch.side} · {ch.text}
                      </span>
                    ))}
                  </span>
                </li>
              ))}
            </ul>
            {v.excludedConflicts > 0 && <p className="muted small">还有 {v.excludedConflicts} 个没有列出</p>}
          </Section>
        )}

        {problems > 0 && (
          <Section title="无法同步的文件" count={problems} tone="warn" wide>
            <ul className="rows">
              {v.problems.map((p, i) => (
                <li key={i} className="row row--stack">
                  <span className="row__main">
                    <span className="pill">
                      {p.side} · {p.stage}
                    </span>
                    <span className="mono">{p.path}</span>
                  </span>
                  <span className="muted small">{p.error}</span>
                </li>
              ))}
            </ul>
          </Section>
        )}

        <Section title="忽略规则">
          <IgnoreEditor v={v} />
        </Section>

        <Section title="会话">
          <dl className="facts">
            <dt>同步方式</dt>
            <dd>{v.modeText}</dd>
            <dt>创建于</dt>
            <dd>{v.createdAt ? formatTime(v.createdAt) : '—'}</dd>
            <dt>编号</dt>
            <dd>{v.id ? <Copyable text={v.id} size="sm" /> : '—'}</dd>
            <dt>Mutagen</dt>
            <dd className="mono small">{v.rawStatus || '—'}</dd>
          </dl>
        </Section>
      </div>
    </div>
  )
}

function SideBlock({ side, data, missing, home }: { side: 'windows' | 'mac'; data: SessionSide; missing: boolean; home?: string }) {
  let shown = data.path
  if (home && (shown === home || shown.startsWith(home + '/'))) shown = '~' + shown.slice(home.length)
  const { parent, leaf } = splitPath(shown)
  return (
    <motion.div className={`side side--${side}`} initial={{ opacity: 0, x: side === 'windows' ? -12 : 12 }} animate={{ opacity: 1, x: 0 }} transition={{ duration: 0.35, ease: [0.2, 0.7, 0.2, 1] }}>
      <span className="side__os">
        {side === 'windows' ? <IconWindows size={14} /> : <IconMac size={14} />}
        {side === 'windows' ? 'Windows' : 'Mac'}
        {!missing && <span className={`side__conn ${data.connected ? 'is-on' : ''}`}>{data.connected ? '已连接' : '未连接'}</span>}
      </span>
      <span className="side__path">
        <span className="side__path-text mono" title={data.path}>
          <span className="side__parent">{parent}</span>
          <span className="side__leaf">{leaf}</span>
        </span>
        <CopyButton text={data.path} />
      </span>
      {!missing && (
        <span className="side__stats">
          {data.scanned ? (
            <>
              <Stat n={formatCount(data.files)} unit="个文件" />
              <Stat n={formatCount(data.directories)} unit="个文件夹" />
              <Stat n={formatSize(data.totalSize)} />
            </>
          ) : (
            <span className="muted">{data.connected ? '正在扫描…' : '未连接'}</span>
          )}
        </span>
      )}
      {data.staging && (
        <span className="side__staging">
          正在接收 {formatCount(data.staging.receivedFiles)} / {formatCount(data.staging.expectedFiles)}
        </span>
      )}
    </motion.div>
  )
}

const stateIcon: Record<string, ReactNode> = {
  ok: <IconCheck size={26} strokeWidth={2.5} />,
  sync: <IconSync size={24} strokeWidth={2.2} />,
  wait: <IconRadar size={24} strokeWidth={2.2} />,
  warn: <IconWarning size={24} strokeWidth={2.2} />,
  error: <IconCircleAlert size={24} strokeWidth={2.2} />,
  muted: <IconPause size={24} strokeWidth={2.2} />,
}

// CopyButton 是只有图标的"复制"按钮，复制后短暂显示对勾。
function CopyButton({ text }: { text: string }) {
  const [done, setDone] = useState(false)
  return (
    <button
      type="button"
      className={`copy-btn ${done ? 'is-done' : ''}`}
      aria-label="复制完整路径"
      data-tip={done ? '已复制' : '复制完整路径'}
      onClick={async () => {
        await writeClipboard(text)
        setDone(true)
        window.setTimeout(() => setDone(false), 1400)
      }}
    >
      {done ? <IconCheck size={14} strokeWidth={2.5} /> : <IconCopy size={14} />}
    </button>
  )
}

function Stat({ n, unit }: { n: string; unit?: string }) {
  return (
    <span className="stat">
      <b>{n}</b>
      {unit && <span>{unit}</span>}
    </span>
  )
}

function Section({ title, count, tone, wide, children }: { title: string; count?: number; tone?: 'warn'; wide?: boolean; children: ReactNode }) {
  return (
    <motion.section className={`section ${tone ? `section--${tone}` : ''} ${wide ? 'section--wide' : ''}`} initial={{ opacity: 0, y: 10 }} animate={{ opacity: 1, y: 0 }} transition={{ delay: 0.12 }}>
      <h2 className="section__title">
        {title}
        {count !== undefined && <span className="section__count">{count}</span>}
      </h2>
      {children}
    </motion.section>
  )
}

function IgnoreEditor({ v }: { v: SessionView }) {
  const [ignores, setIgnores] = useState(v.ignores)
  const [ignoreVcs, setIgnoreVcs] = useState(v.ignoreVcs)
  useEffect(() => {
    setIgnores(v.ignores)
    setIgnoreVcs(v.ignoreVcs)
  }, [v.id, v.ignores, v.ignoreVcs])
  const dirty = ignoreVcs !== v.ignoreVcs || ignores.join('\n') !== v.ignores.join('\n')

  if (!v.managed || v.missing) {
    return v.ignores.length === 0 ? (
      <p className="muted">没有忽略规则；版本控制目录（.git）：{v.ignoreVcsText}</p>
    ) : (
      <div className="tags tags--readonly">
        {v.ignores.map((t) => (
          <span key={t} className="tag mono">
            {t}
          </span>
        ))}
      </div>
    )
  }
  return (
    <div className="ignore">
      <TagInput value={ignores} onChange={setIgnores} placeholder="不同步的文件或文件夹，比如 build、*.log" />
      <Checkbox checked={ignoreVcs} onChange={setIgnoreVcs} label="忽略版本控制目录（.git 等）" />
      <AnimatePresence initial={false}>
      {dirty && (
        <motion.div key="save" className="ignore__save" initial={{ height: 0, opacity: 0 }} animate={{ height: 'auto', opacity: 1 }} exit={{ height: 0, opacity: 0 }} transition={{ height: { type: 'spring', stiffness: 420, damping: 40 }, opacity: { duration: 0.15 } }}>
          <div className="ignore__save-inner">
          <span className="muted small">保存时会重建同步会话，几秒钟</span>
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              setIgnores(v.ignores)
              setIgnoreVcs(v.ignoreVcs)
            }}
          >
            撤销
          </Button>
          <Button
            variant="primary"
            size="sm"
            onClick={() =>
              runOp(() => api.updateIgnores(v.id, ignoreVcs, ignores), {
                title: `修改「${displayName(v)}」的忽略规则`,
                done: '忽略规则已生效',
                onSuccess: () => void sessionsData.reload(),
              })
            }
          >
            保存
          </Button>
          </div>
        </motion.div>
      )}
      </AnimatePresence>
    </div>
  )
}
