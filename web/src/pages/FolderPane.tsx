import { AnimatePresence, motion } from 'motion/react'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { api, errorText, type Listing } from '../api'
import { Button } from '../ui/Button'
import { Input } from '../ui/controls'
import { IconCheck, IconChevronRight, IconDrive, IconFolder, IconFolderPlus, IconHome, IconMac, IconRetry, IconSpinner, IconWindows, IconX } from '../ui/icons'

type Side = 'windows' | 'mac'

// FolderPane 逐级浏览一侧电脑上的文件夹。正在浏览的文件夹就是选中的文件夹。
// 浏览器拿不到本地文件夹的完整路径，所以由后台读出文件夹列表（见 docs/design.md 第 17.3 节）。
export function FolderPane({ side, value, onChange }: { side: Side; value: string; onChange: (path: string) => void }) {
  const [listing, setListing] = useState<Listing | null>(null)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)
  const [showHidden, setShowHidden] = useState(false)
  const [creating, setCreating] = useState(false)
  const home = useRef<string | null>(null)
  const seq = useRef(0)

  const open = async (path: string) => {
    const n = ++seq.current
    setLoading(true)
    setError('')
    try {
      const l = await api.listFolders(side, path)
      if (n !== seq.current) return
      if (home.current === null && side === 'mac' && path === '') home.current = l.path
      setListing(l)
      onChange(l.path)
    } catch (e) {
      if (n === seq.current) setError(errorText(e))
    } finally {
      if (n === seq.current) setLoading(false)
    }
  }

  useEffect(() => {
    void open(value)
    // 只在打开时读取一次，之后由用户点选。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const crumbs = listing ? breadcrumbs(side, listing.path, home.current) : []
  const folders = (listing?.folders ?? []).filter((f) => showHidden || !f.hidden)
  const hiddenCount = (listing?.folders ?? []).filter((f) => f.hidden).length
  const atRoot = side === 'windows' && listing?.path === ''

  return (
    <div className={`pane pane--${side}`}>
      <div className="pane__head">
        <span className="pane__os">
          {side === 'windows' ? <IconWindows size={15} /> : <IconMac size={15} />}
          {side === 'windows' ? 'Windows' : 'Mac'}
        </span>
        <nav className="crumbs" aria-label="路径">
          {crumbs.map((c, i) => (
            <span key={c.path + i} className="crumbs__item">
              {i > 0 && <IconChevronRight size={13} className="crumbs__sep" />}
              <button type="button" className={i === crumbs.length - 1 ? 'is-current' : ''} onClick={() => void open(c.path)}>
                {c.icon}
                {c.label}
              </button>
            </span>
          ))}
        </nav>
        {loading && <IconSpinner className="spin pane__loading" size={15} />}
      </div>

      <div className="pane__list" role="listbox">
        {error ? (
          <div className="pane__error">
            <p>{error}</p>
            <Button size="sm" icon={<IconRetry size={14} />} onClick={() => open(listing?.path ?? value)}>
              重试
            </Button>
          </div>
        ) : (
          <>
            {creating && listing && (
              <NewFolder
                side={side}
                parent={listing.path}
                onDone={(p) => {
                  setCreating(false)
                  if (p) void open(p)
                }}
              />
            )}
            <AnimatePresence mode="popLayout" initial={false}>
              <motion.div key={listing?.path ?? 'loading'} initial={{ opacity: 0, x: 10 }} animate={{ opacity: 1, x: 0 }} exit={{ opacity: 0, x: -10 }} transition={{ duration: 0.16 }}>
                {folders.map((f) => (
                  <button key={f.path} type="button" className={`pane__row ${f.hidden ? 'is-hidden' : ''}`} onClick={() => void open(f.path)}>
                    {atRoot ? <IconDrive size={16} /> : <IconFolder size={16} />}
                    <span className="pane__name">{f.name}</span>
                    <IconChevronRight size={14} className="pane__go" />
                  </button>
                ))}
                {listing && folders.length === 0 && !creating && <div className="pane__empty">{atRoot ? '没有找到磁盘' : '空文件夹'}</div>}
              </motion.div>
            </AnimatePresence>
          </>
        )}
      </div>

      <div className="pane__foot">
        {!atRoot && listing && !error && (
          <button type="button" className="text-btn" onClick={() => setCreating(true)}>
            <IconFolderPlus size={14} />
            新建文件夹
          </button>
        )}
        {hiddenCount > 0 && (
          <button type="button" className="text-btn text-btn--quiet" onClick={() => setShowHidden(!showHidden)}>
            {showHidden ? '隐藏' : '显示'} {hiddenCount} 个隐藏项
          </button>
        )}
      </div>
    </div>
  )
}

function NewFolder({ side, parent, onDone }: { side: Side; parent: string; onDone: (path: string | null) => void }) {
  const [name, setName] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const submit = async () => {
    if (!name.trim()) return
    setBusy(true)
    try {
      onDone((await api.makeFolder(side, parent, name.trim())).path)
    } catch (e) {
      setError(errorText(e))
      setBusy(false)
    }
  }
  return (
    <div className="pane__new">
      <IconFolderPlus size={16} />
      <Input
        autoFocus
        placeholder="新文件夹的名字"
        value={name}
        disabled={busy}
        onChange={(e) => {
          setName(e.target.value)
          setError('')
        }}
        onKeyDown={(e) => {
          if (e.key === 'Enter') void submit()
          if (e.key === 'Escape') onDone(null)
        }}
      />
      <button type="button" className="icon-btn" aria-label="创建" disabled={busy} onClick={() => void submit()}>
        {busy ? <IconSpinner className="spin" size={14} /> : <IconCheck size={14} />}
      </button>
      <button type="button" className="icon-btn" aria-label="取消" onClick={() => onDone(null)}>
        <IconX size={14} />
      </button>
      {error && <div className="pane__new-error">{error}</div>}
    </div>
  )
}

type Crumb = { label: string; path: string; icon?: ReactNode }

function breadcrumbs(side: Side, path: string, home: string | null): Crumb[] {
  if (side === 'windows') {
    const crumbs: Crumb[] = [{ label: '此电脑', path: '', icon: <IconDrive size={13} /> }]
    if (!path) return crumbs
    const parts = path.split('\\').filter(Boolean)
    parts.forEach((p, i) => {
      // 盘符要带反斜杠（D:\），其他各级用反斜杠连起来（D:\code\app）。
      crumbs.push({ label: p, path: i === 0 ? p + '\\' : parts.slice(0, i + 1).join('\\') })
    })
    return crumbs
  }
  // Mac：在用户文件夹里时从 ~ 开始显示，更短也更好认。
  if (home && (path === home || path.startsWith(home + '/'))) {
    const crumbs: Crumb[] = [{ label: '~', path: home, icon: <IconHome size={13} /> }]
    let acc = home
    for (const p of path.slice(home.length).split('/').filter(Boolean)) {
      acc += '/' + p
      crumbs.push({ label: p, path: acc })
    }
    return crumbs
  }
  const crumbs: Crumb[] = [{ label: '/', path: '/' }]
  let acc = ''
  for (const p of path.split('/').filter(Boolean)) {
    acc += '/' + p
    crumbs.push({ label: p, path: acc })
  }
  return crumbs
}
