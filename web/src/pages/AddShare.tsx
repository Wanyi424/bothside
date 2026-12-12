import { AnimatePresence, motion } from 'motion/react'
import { useEffect, useState } from 'react'
import { api, errorText, type ShareCheck } from '../api'
import { sessionsData } from '../data'
import { baseName } from '../format'
import { OpPanel } from '../ops/OpPanel'
import { Button } from '../ui/Button'
import { Checkbox, TagInput } from '../ui/controls'
import { PathText } from '../ui/display'
import { IconChevronDown, IconCircleAlert, IconCircleCheck, IconSpinner, IconWarning } from '../ui/icons'
import { Modal } from '../ui/Overlay'
import { FolderPane } from './FolderPane'

// AddShare：两边的文件夹并排选，中间是这条线的名字。选好就自动检查，检查通过即可创建。
export function AddShare({ open, onClose, macHome }: { open: boolean; onClose: () => void; macHome?: string }) {
  const [round, setRound] = useState(0)
  const [running, setRunning] = useState(false)
  return (
    <Modal open={open} onClose={onClose} size="xl" title="添加共享" dismissable={!running}>
      {open && <Body key={round} onClose={onClose} onAgain={() => setRound(round + 1)} onRunning={setRunning} macHome={macHome} />}
    </Modal>
  )
}

function Body({ onClose, onAgain, onRunning, macHome }: { onClose: () => void; onAgain: () => void; onRunning: (v: boolean) => void; macHome?: string }) {
  const [winPath, setWinPath] = useState('')
  const [macPath, setMacPath] = useState('')
  const [name, setName] = useState('')
  const [nameEdited, setNameEdited] = useState(false)
  const [advanced, setAdvanced] = useState(false)
  const [ignoreVcs, setIgnoreVcs] = useState(false)
  const [ignores, setIgnores] = useState<string[]>([])
  const [check, setCheck] = useState<ShareCheck | null>(null)
  const [checking, setChecking] = useState(false)
  const [checkError, setCheckError] = useState('')
  const [acknowledged, setAcknowledged] = useState(false)
  const [opId, setOpId] = useState<string | null>(null)
  const [result, setResult] = useState<'succeeded' | 'failed' | null>(null)

  // 名称默认取 Windows 文件夹的名字，改过之后不再自动变。
  useEffect(() => {
    if (!nameEdited) setName(suggestName(baseName(winPath)))
  }, [winPath, nameEdited])

  const ready = winPath !== '' && macPath !== '' && name.trim() !== ''
  const request = { name: name.trim(), windowsPath: winPath, macPath, ignoreVcs, ignores }

  // 选好两边的文件夹和名称后，停顿半秒自动检查。
  useEffect(() => {
    setCheck(null)
    setCheckError('')
    setAcknowledged(false)
    if (!ready) return
    let cancelled = false
    const t = window.setTimeout(async () => {
      setChecking(true)
      try {
        const c = await api.preflight(request)
        if (!cancelled) setCheck(c)
      } catch (e) {
        if (!cancelled) setCheckError(errorText(e))
      } finally {
        if (!cancelled) setChecking(false)
      }
    }, 500)
    return () => {
      cancelled = true
      window.clearTimeout(t)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [winPath, macPath, name])

  const blocked = !!check && check.errors.length > 0
  const needsAck = !!check && check.errors.length === 0 && check.warnings.length > 0
  const canCreate = ready && !!check && !blocked && (!needsAck || acknowledged) && !checking

  const create = async () => {
    try {
      const { opId } = await api.createShare(request)
      setOpId(opId)
      onRunning(true)
    } catch (e) {
      setCheckError(errorText(e))
    }
  }

  // 创建过程直接显示在对话框里：用户留在"添加"这件事里，看到结果再决定下一步。
  if (opId) {
    return (
      <div className="add add--running">
        <div className={`add__link add__link--${result === 'failed' ? 'error' : result === 'succeeded' ? 'ok' : 'checking'}`}>
          <div className="add__end add__end--win">
            <PathText path={winPath} />
          </div>
          <div className="add__name">
            <span className="add__wire" />
            <span className="add__name-input add__name-input--static mono">{request.name}</span>
            <span className="add__wire" />
          </div>
          <div className="add__end add__end--mac">
            <PathText path={macPath} home={macHome} />
          </div>
        </div>
        <OpPanel
          opId={opId}
          hint="第一次连接 Mac 时，同步服务要先在 Mac 上安装一个小助手，可能需要几十秒"
          onDone={(op) => {
            onRunning(false)
            setResult(op.status === 'succeeded' ? 'succeeded' : 'failed')
            if (op.status === 'succeeded') void sessionsData.reload()
          }}
        />
        {result && (
          <div className="add__foot add__foot--end">
            {result === 'succeeded' ? (
              <>
                <Button variant="ghost" onClick={onAgain}>
                  再添加一个
                </Button>
                <Button variant="primary" onClick={onClose}>
                  完成
                </Button>
              </>
            ) : (
              <>
                <Button variant="ghost" onClick={onClose}>
                  关闭
                </Button>
                <Button
                  variant="primary"
                  onClick={() => {
                    setOpId(null)
                    setResult(null)
                  }}
                >
                  返回修改
                </Button>
              </>
            )}
          </div>
        )}
      </div>
    )
  }

  let state: 'idle' | 'checking' | 'ok' | 'warn' | 'error' = 'idle'
  if (ready) state = checking || (!check && !checkError) ? 'checking' : checkError || blocked ? 'error' : needsAck ? 'warn' : 'ok'

  return (
    <div className="add">
      <div className="add__panes">
        <FolderPane side="windows" value={winPath} onChange={setWinPath} />
        <FolderPane side="mac" value={macPath} onChange={setMacPath} />
      </div>

      <div className={`add__link add__link--${state}`}>
        <div className="add__end add__end--win">{winPath ? <PathText path={winPath} /> : <span className="muted">选择 Windows 文件夹</span>}</div>
        <div className="add__name">
          <span className="add__wire" />
          <input
            className="add__name-input mono"
            value={name}
            aria-label="共享名称"
            placeholder="名称"
            spellCheck={false}
            onChange={(e) => {
              setName(e.target.value)
              setNameEdited(true)
            }}
          />
          <span className="add__wire" />
        </div>
        <div className="add__end add__end--mac">{macPath ? <PathText path={macPath} home={macHome} /> : <span className="muted">选择 Mac 文件夹</span>}</div>
      </div>

      <div className="add__checks" aria-live="polite">
        <AnimatePresence mode="wait" initial={false}>
          <motion.div key={state + (checkError || '') + (check ? check.errors.join() + check.warnings.join() : '')} className="add__checks-inner" {...fade}>
            {state === 'idle' && <p className="add__check add__check--idle">名称只能用字母、数字和短横线，并以字母开头</p>}
            {state === 'checking' && (
              <p className="add__check">
                <IconSpinner className="spin" size={14} />
                正在检查…
              </p>
            )}
            {state === 'ok' && (
              <p className="add__check add__check--ok">
                <IconCircleCheck size={15} />
                可以添加
              </p>
            )}
            {checkError && (
              <p className="add__check add__check--error">
                <IconCircleAlert size={15} />
                {checkError}
              </p>
            )}
            {check?.errors.map((e) => (
              <p key={e} className="add__check add__check--error">
                <IconCircleAlert size={15} />
                {e}
              </p>
            ))}
            {!blocked &&
              check?.warnings.map((w) => (
                <div key={w} className="add__check add__check--warn">
                  <IconWarning size={15} />
                  <span>{w}</span>
                  <Checkbox checked={acknowledged} onChange={setAcknowledged} label="知道了" />
                </div>
              ))}
          </motion.div>
        </AnimatePresence>
      </div>

      <div className="add__foot">
        <button type="button" className={`disclose ${advanced ? 'is-open' : ''}`} onClick={() => setAdvanced(!advanced)} aria-expanded={advanced}>
          <IconChevronDown size={15} />
          忽略规则
          {(ignores.length > 0 || ignoreVcs) && <span className="disclose__count">{ignores.length + (ignoreVcs ? 1 : 0)}</span>}
        </button>
        <div className="add__buttons">
          <Button variant="ghost" onClick={onClose}>
            取消
          </Button>
          <Button variant="primary" disabled={!canCreate} onClick={create}>
            创建共享
          </Button>
        </div>
      </div>
      <AnimatePresence initial={false}>
        {advanced && (
          <motion.div className="add__advanced" initial={{ height: 0, opacity: 0 }} animate={{ height: 'auto', opacity: 1 }} exit={{ height: 0, opacity: 0 }}>
            <div className="add__advanced-inner">
              <TagInput value={ignores} onChange={setIgnores} placeholder="不同步的文件或文件夹，比如 build、*.log，回车添加" />
              <Checkbox checked={ignoreVcs} onChange={setIgnoreVcs} label="忽略版本控制目录（.git 等）" description="两边的 .git 各自独立" />
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  )
}

const fade = {
  initial: { opacity: 0, y: 3 },
  animate: { opacity: 1, y: 0 },
  exit: { opacity: 0, transition: { duration: 0.08 } },
  transition: { duration: 0.16 },
} as const

// suggestName 把文件夹名变成可用的共享名称：只保留字母、数字和短横线，并以字母开头。
function suggestName(folder: string): string {
  return folder
    .trim()
    .replace(/[\s_.]+/g, '-')
    .replace(/[^\p{L}\p{N}-]/gu, '')
    .replace(/-+/g, '-')
    .replace(/^[^\p{L}]+/u, '')
    .replace(/-$/, '')
}
