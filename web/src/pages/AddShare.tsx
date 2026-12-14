import { useEffect, useMemo, useRef, useState } from 'react'
import { AnimatePresence, motion } from 'motion/react'
import {
  ArrowRight,
  ArrowLeftRight,
  Check,
  CircleAlert,
  CircleCheck,
  LoaderCircle,
  RotateCcw,
  SlidersHorizontal,
} from 'lucide-react'
import type { CreateShareRequest, ShareCheck } from '../api'
import { errorText, useData, useUI } from '../panel'
import { api, type Side } from '../api'
import { useOp } from '../ops/useOp'
import { baseName } from '../format'
import { Button, Dialog, IconButton, Platform } from '../ui/controls'
import { RuleFields, type Rules } from '../ui/Rules'
import { association, useExplorer } from './useExplorer'
import { DirectoryPicker, LocationPair } from './DirectoryPicker'
import { Duration, JobView } from './JobView'
import { glide } from './art'

function suggestName(path: string) {
  return baseName(path)
    .trim()
    .replace(/[\s_.]+/g, '-')
    .replace(/[^\p{L}\p{N}-]/gu, '')
    .replace(/-+/g, '-')
    .replace(/^[^\p{L}]+/u, '')
    .replace(/-$/, '')
}

type Props = { onClose: () => void; onCreated: (name: string) => void }
export function AddShare(props: Props) {
  const [round, restart] = useState(0)
  return <CreateForm key={round} {...props} onAgain={() => restart((n) => n + 1)} />
}

function CreateForm({ onClose, onCreated, onAgain }: Props & { onAgain: () => void }) {
  const { run } = useUI()
  const { shares, ops } = useData()
  const win = useExplorer('windows')
  const mac = useExplorer('mac')
  const [side, setSide] = useState<Side>('windows')
  const [nameOverride, setName] = useState<string | null>(null)
  const [rules, setRules] = useState<Rules>({ ignores: [], ignoreVcs: false })
  const [draft, editRules] = useState<Rules | null>(null)
  const [job, setJob] = useState('')
  const [starting, setStarting] = useState(false)
  const [serverError, setServerError] = useState('')
  const [retry, refresh] = useState(0)
  const [result, setResult] = useState<{ for: CreateShareRequest; check: ShareCheck } | null>(null)
  const [consent, accept] = useState<CreateShareRequest | null>(null)
  const done = useRef('')
  const nameField = useRef<HTMLInputElement>(null)
  const suggested = suggestName(win.picked || mac.picked)
  const name = nameOverride ?? suggested
  const request = useMemo<CreateShareRequest>(
    () => ({
      name: name.trim(),
      windowsPath: win.picked,
      macPath: mac.picked,
      ...rules,
    }),
    [win.picked, mac.picked, name, rules],
  )
  const { op, error: readError } = useOp(job)
  const summary = ops.find((o) => o.id === job)
  const statusOfJob = op?.status === 'running' && summary ? summary.status : (op?.status ?? summary?.status)
  const finished = statusOfJob === 'succeeded'
  const failed = statusOfJob === 'failed' || statusOfJob === 'canceled'
  const running = starting || (!!job && !failed && !finished)
  const editing = win.inEditor || mac.inEditor
  const both = !!(win.picked && mac.picked)
  const reading = win.busy || mac.busy
  const clashWin = association(win.picked, 'windows', shares)
  const clashMac = association(mac.picked, 'mac', shares)
  const clash = clashWin || clashMac
  const check = result?.for === request ? result.check : null
  const needsCheck = both && !clash && !!request.name && !job
  const checking = !!(needsCheck && !check && !serverError)
  const warning = check?.warnings.join(' ')
  const invalid = check?.errors.join(' ')
  const accepted = consent === request
  const canCreate = !!(
    needsCheck &&
    check &&
    !invalid &&
    !serverError &&
    !reading &&
    !editing &&
    !running &&
    (!warning || accepted)
  )
  const other = side === 'windows' ? mac : win
  const current = side === 'windows' ? win : mac
  const mobileNext = !!current.picked && !other.picked && !clash && !editing
  const count = rules.ignores.length + Number(rules.ignoreVcs)
  const step = job ? 'progress' : draft ? 'rules' : 'choose'
  const activate = (s: Side) => {
    if (side !== s && window.matchMedia('(max-width:720px)').matches) {
      const outgoing = side === 'windows' ? win : mac
      if (outgoing.inEditor) outgoing.cancel()
    }
    setSide(s)
  }

  useEffect(() => {
    setServerError('')
    if (!needsCheck) return
    const controller = new AbortController()
    const timer = window.setTimeout(async () => {
      try {
        const response = await api.preflight(request, controller.signal)
        if (!controller.signal.aborted) setResult({ for: request, check: response })
      } catch (error) {
        if (!controller.signal.aborted) setServerError(errorText(error))
      }
    }, 215)
    return () => {
      controller.abort()
      window.clearTimeout(timer)
    }
  }, [request, needsCheck, retry])
  useEffect(() => {
    if (finished && job !== done.current) {
      done.current = job
      onCreated(request.name)
    }
  }, [finished, job, request.name, onCreated])

  const create = async () => {
    if (!canCreate) return
    setStarting(true)
    try {
      setJob(
        await run(() => api.createShare(request), {
          kind: 'share',
          shareName: request.name,
          title: '添加共享「' + request.name + '」',
          quiet: true,
        }),
      )
    } catch (e) {
      setServerError(errorText(e))
    } finally {
      setStarting(false)
    }
  }
  const openRules = () => {
    editRules(rules)
  }
  const finishRules = (save: boolean) => {
    if (save && draft) setRules(draft)
    editRules(null)
    window.requestAnimationFrame(() =>
      document.querySelector<HTMLButtonElement>('.pick-rule-trigger')?.focus({ preventScroll: true }),
    )
  }
  const rulesPage = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (step === 'rules') rulesPage.current?.querySelector('input')?.focus({ preventScroll: true })
  }, [step])
  const title =
    step === 'rules' ? '忽略规则' : !job ? '添加共享' : finished ? '共享已创建' : failed ? '创建失败' : '正在创建共享'
  const returning = () => {
    setJob('')
    setResult(null)
    accept(null)
    refresh((n) => n + 1)
  }
  const needName = both && !clash && !request.name
  const nameError = invalid || (needName ? '请填写共享名称' : '')
  const status = step !== 'choose' ? '' : serverError ? 'error' : nameError ? 'name' : warning ? 'warn' : ''
  return (
    <Dialog
      title={
        <>
          {finished && <CircleCheck size={22} className="completed-icon" />}
          {title}
        </>
      }
      onClose={onClose}
      onBack={draft ? () => finishRules(false) : undefined}
      locked={starting}
      variant="wide"
      className={'composer view-' + step}
      actions={
        op ? (
          <span className="compose-time">
            {running ? '已用' : '用时'} <Duration begin={op.startedAt} end={op.finishedAt} />
          </span>
        ) : step === 'choose' ? (
          <button type="button" className="pick-rule-trigger" onClick={openRules} disabled={running}>
            <SlidersHorizontal size={15} />
            忽略规则{count > 0 && <b>{count}</b>}
          </button>
        ) : undefined
      }
    >
      <div className="composer-stage">
        <AnimatePresence initial={false} mode="sync">
          {step === 'choose' && (
            <motion.div
              key="explorer"
              className="composer-page"
              initial={{ opacity: 0, x: -15 }}
              animate={{ opacity: 1, x: 0 }}
              exit={{ opacity: 0, x: -12, pointerEvents: 'none', transition: { duration: 0.12 } }}
              transition={{ ...glide, duration: 0.29 }}
            >
              <LocationPair
                win={win}
                mac={mac}
                side={side}
                setSide={activate}
                ready={!!check && !invalid && !clash && !editing && (!warning || accepted)}
                working={checking}
              />
              <div className="twin-browser">
                <DirectoryPicker
                  model={win}
                  other={mac}
                  active={side === 'windows'}
                  activate={() => activate('windows')}
                />
                <DirectoryPicker model={mac} other={win} active={side === 'mac'} activate={() => activate('mac')} />
              </div>
              <div className="join-detail" data-visible={!!status}>
                <div>
                  <div className="join-detail-inner" aria-live="polite">
                    {status === 'error' && (
                      <div className="pick-error">
                        <CircleAlert size={16} />
                        {serverError}
                        <button
                          onClick={() => {
                            setResult(null)
                            refresh((v) => v + 1)
                          }}
                        >
                          重新检查
                        </button>
                      </div>
                    )}
                    {status === 'name' && (
                      <div className="pick-error">
                        <CircleAlert size={16} />
                        {nameError}
                      </div>
                    )}
                    {status === 'warn' && (
                      <label className="merge-consent">
                        <input
                          type="checkbox"
                          checked={accepted}
                          onChange={(e) => accept(e.target.checked ? request : null)}
                        />
                        <span>
                          <b>确认合并两端文件</b>　{warning}
                        </span>
                      </label>
                    )}
                  </div>
                </div>
              </div>
              <div className="compose-bottom">
                <div className="share-name">
                  <label htmlFor="new-share-name">共享名称</label>
                  <div className="pick-name-field" data-error={!!nameError}>
                    <input
                      id="new-share-name"
                      ref={nameField}
                      spellCheck={false}
                      autoComplete="off"
                      placeholder="随所选文件夹自动填写"
                      value={name}
                      onChange={(e) => setName(e.target.value)}
                      aria-invalid={!!nameError}
                      onKeyDown={(e) => {
                        if (e.nativeEvent.isComposing) return
                        if (e.key === 'Escape' && nameOverride !== null) {
                          e.preventDefault()
                          e.stopPropagation()
                          setName(null)
                        }
                        if (e.key === 'Enter' && canCreate) {
                          e.preventDefault()
                          void create()
                        }
                      }}
                    />
                    {nameOverride !== null && (
                      <IconButton
                        label="恢复自动命名"
                        size={15}
                        icon={RotateCcw}
                        onClick={() => {
                          setName(null)
                          nameField.current?.focus()
                        }}
                      />
                    )}
                  </div>
                </div>
                <div className="compose-actions" data-next={mobileNext}>
                  <Button kind="ghost" onClick={onClose}>
                    取消
                  </Button>
                  {mobileNext && (
                    <Button className="next-side" kind="primary" onClick={() => activate(other.side)}>
                      选择 {other.label} 文件夹
                      <ArrowRight size={15} />
                    </Button>
                  )}
                  <Button kind="primary" className="submit-pair" disabled={!canCreate} busy={running} onClick={create}>
                    {checking ? (
                      <>
                        <LoaderCircle className="spin" size={15} />
                        检查中
                      </>
                    ) : (
                      <>
                        创建共享
                        <ArrowRight size={16} />
                      </>
                    )}
                  </Button>
                </div>
              </div>
            </motion.div>
          )}
          {step === 'rules' && draft && (
            <motion.div
              className="rules-page"
              key="rules"
              initial={{ opacity: 0, x: 22 }}
              animate={{ opacity: 1, x: 0 }}
              exit={{ opacity: 0, x: 17, pointerEvents: 'none', transition: { duration: 0.14 } }}
              transition={glide}
            >
              <div className="rules-inner" ref={rulesPage}>
                <RuleFields value={draft} onChange={editRules} />
              </div>
              <div className="dialog-foot">
                <Button kind="ghost" onClick={() => finishRules(false)}>
                  取消
                </Button>
                <Button kind="primary" icon={Check} onClick={() => finishRules(true)}>
                  完成
                </Button>
              </div>
            </motion.div>
          )}
          {step === 'progress' && (
            <motion.div
              className="progress-page"
              key="result"
              initial={{ opacity: 0, y: 14 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, y: 10, pointerEvents: 'none' }}
              transition={{ ...glide, delay: 0.08 }}
            >
              <div className="dialog-body">
                <div className="joined-folders">
                  <b>{request.name}</b>
                  <ArrowLeftRight size={18} />
                  <Platform side="windows" />
                  <code>{request.windowsPath}</code>
                  <Platform side="mac" />
                  <code>{request.macPath}</code>
                </div>
                {op ? (
                  <JobView op={op} />
                ) : (
                  <p className={readError ? 'error-line' : 'muted'}>
                    {readError || summary?.error || '正在读取执行过程'}
                  </p>
                )}
              </div>
              <div className="dialog-foot">
                {finished ? (
                  <>
                    <Button kind="ghost" onClick={onAgain}>
                      再添加一个
                    </Button>
                    <Button kind="primary" onClick={onClose}>
                      完成
                    </Button>
                  </>
                ) : failed ? (
                  <>
                    <Button kind="ghost" onClick={onClose}>
                      关闭
                    </Button>
                    <Button kind="primary" onClick={returning}>
                      返回修改
                    </Button>
                  </>
                ) : (
                  <Button onClick={onClose}>在后台继续</Button>
                )}
              </div>
            </motion.div>
          )}
        </AnimatePresence>
      </div>
    </Dialog>
  )
}
