import { useEffect, useMemo, useRef, useState } from 'react'
import { AnimatePresence, motion } from 'motion/react'
import {
  ArrowRight,
  ArrowLeftRight,
  ChevronDown,
  Check,
  CircleAlert,
  CircleCheck,
  LoaderCircle,
  RotateCcw,
  SlidersHorizontal,
} from 'lucide-react'
import type { CreateShareRequest, ShareCheck } from '../api'
import { errorText, useData, useUI } from '../panel'
import { api } from '../api'
import { useOp } from '../ops/useOp'
import { baseName } from '../format'
import { Button, Dialog, IconButton, Platform, Menu } from '../ui/controls'
import { RuleFields, type Rules } from '../ui/Rules'
import { association, useExplorer } from './useExplorer'
import type { Device, Mode } from '../api'
import { modes, local, oneWay } from '../endpoints'
import { useDeviceEditor } from './DeviceEditor'
import { DirectoryPicker, LocationPair, type Slot } from './DirectoryPicker'
import { Duration, JobView } from './JobView'
import { glide } from './art'
import { useT } from '../i18n'
import { common } from '../i18n/common'
import { syncs } from '../i18n/syncs'

function suggestName(path: string) {
  return baseName(path)
    .trim()
    .replace(/[\s_.]+/g, '-')
    .replace(/[^\p{L}\p{N}-]/gu, '')
    .replace(/-+/g, '-')
    .replace(/^[^\p{L}]+/u, '')
    .replace(/-$/, '')
}

type Props = { preset: string; onClose: () => void; onCreated: (name: string) => void }
export function AddShare(props: Props) {
  const [round, restart] = useState(0)
  return <CreateForm key={round} {...props} onAgain={() => restart((n) => n + 1)} />
}

function CreateForm({ preset, onClose, onCreated, onAgain }: Props & { onAgain: () => void }) {
  const t = useT()
  const { run } = useUI()
  const { shares, ops, settings } = useData()
  const devices = settings?.devices.filter((d) => !d.external) ?? [local]
  const machine = devices.find((d) => d.id === 'local') ?? local
  const [first, setFirst] = useState(machine)
  const [second, setSecond] = useState(
    () =>
      devices.find((d) => d.id === preset && d.online) ?? devices.find((d) => d.id !== 'local' && d.online) ?? machine,
  )
  const [flipped, flip] = useState(false)
  const firstTree = useExplorer(first)
  const secondTree = useExplorer(second)
  const [left, right] = flipped ? [secondTree, firstTree] : [firstTree, secondTree]
  const [mode, setMode] = useState<Mode>('two-way-safe')
  const [side, setSide] = useState<Slot>('alpha')
  const [adding, startConnection] = useState<Slot | null>(null)
  const onDevice = (slot: Slot, d?: Device) => {
    activate(slot)
    if (!d) {
      startConnection(slot)
      return
    }
    const change = (slot === 'alpha') === flipped ? setSecond : setFirst
    change(d)
  }
  const swap = () => {
    flip(!flipped)
    setSide(side === 'alpha' ? 'beta' : 'alpha')
  }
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
  const suggested = suggestName(left.picked || right.picked)
  const name = nameOverride ?? suggested
  const request = useMemo<CreateShareRequest>(
    () => ({
      name: name.trim(),
      alpha: { deviceId: left.device.id, path: left.picked },
      beta: { deviceId: right.device.id, path: right.picked },
      mode,
      ...rules,
    }),
    [left.device.id, left.picked, right.device.id, right.picked, mode, name, rules],
  )
  const { op, error: readError } = useOp(job)
  const summary = ops.find((o) => o.id === job)
  const statusOfJob = op?.status === 'running' && summary ? summary.status : (op?.status ?? summary?.status)
  const finished = statusOfJob === 'succeeded'
  const failed = statusOfJob === 'failed' || statusOfJob === 'canceled'
  const running = starting || (!!job && !failed && !finished)
  const editing = left.inEditor || right.inEditor
  const both = !!(left.picked && right.picked)
  const reading = left.busy || right.busy
  const clash = association(left.picked, left.device, shares) || association(right.picked, right.device, shares)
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
  const other = side === 'alpha' ? right : left
  const current = side === 'alpha' ? left : right
  const mobileNext = !!current.picked && !other.picked && !clash && !editing
  const count = rules.ignores.length + Number(rules.ignoreVcs)
  const step = job ? 'progress' : draft ? 'rules' : 'choose'
  const activate = (s: Slot) => {
    if (side !== s && window.matchMedia('(max-width:720px)').matches) {
      const outgoing = side === 'alpha' ? left : right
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
        await run(() => api.createShare(request, accepted), {
          kind: 'share',
          shareName: request.name,
          title: t(syncs, 'named', { text: t(syncs, 'newSync'), name: request.name }),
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
  const editorPage = useDeviceEditor(!!adding, {
    close: () => startConnection(null),
    done: (device) => {
      if (adding) onDevice(adding, device)
      startConnection(null)
    },
    inline: true,
  })
  if (adding) return <Dialog {...editorPage} onBack={editorPage.onClose} />
  const title = t(
    syncs,
    step === 'rules' ? 'ignoreRules' : !job ? 'newSync' : finished ? 'syncCreated' : failed ? 'createFailed' : 'creatingSync',
  )
  const returning = () => {
    setJob('')
    setResult(null)
    accept(null)
    refresh((n) => n + 1)
  }
  const needName = both && !clash && !request.name
  const nameError = invalid || (needName ? t(syncs, 'nameRequired') : '')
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
      flow="compose"
      direction={-1}
      actions={
        op ? (
          <span className="compose-time">
            {t(syncs, running ? 'elapsed' : 'took')} <Duration begin={op.startedAt} end={op.finishedAt} />
          </span>
        ) : step === 'choose' ? (
          <>
            <Menu
              label={t(syncs, 'syncMode', { mode: modes[mode]().title })}
              icon={ChevronDown}
              size={14}
              className="mode-trigger"
              popupClass="mode-menu"
              items={(Object.keys(modes) as Mode[]).map((key) => ({
                text: modes[key]().title,
                detail: modes[key]().detail,
                checked: mode === key,
                icon: oneWay(key) ? ArrowRight : ArrowLeftRight,
                onPick: () => setMode(key),
              }))}
            >
              <span>{modes[mode]().title}</span>
            </Menu>
            <button
              type="button"
              className="pick-rule-trigger"
              title={t(syncs, 'ignoreRules')}
              aria-label={t(syncs, 'ignoreRules')}
              onClick={openRules}
              disabled={running}
            >
              <SlidersHorizontal size={15} />
              <span>{t(syncs, 'ignoreRules')}</span>
              {count > 0 && <b>{count}</b>}
            </button>
          </>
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
                left={left}
                right={right}
                onDevice={onDevice}
                swap={swap}
                mode={mode}
                side={side}
                setSide={activate}
                ready={!!check && !invalid && !clash && !editing && (!warning || accepted)}
                working={checking}
              />
              <div className="twin-browser">
                <DirectoryPicker
                  key={flipped ? 'second' : 'first'}
                  model={left}
                  other={right}
                  active={side === 'alpha'}
                  activate={() => activate('alpha')}
                />
                <DirectoryPicker
                  key={flipped ? 'first' : 'second'}
                  model={right}
                  other={left}
                  active={side === 'beta'}
                  activate={() => activate('beta')}
                />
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
                          {t(syncs, 'checkAgain')}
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
                          <b>
                            {t(
                              syncs,
                              mode === 'one-way-replica'
                                ? 'confirmMirror'
                                : mode === 'two-way-resolved'
                                  ? 'confirmConflict'
                                  : 'confirmMerge',
                            )}
                          </b>
                          {warning}
                        </span>
                      </label>
                    )}
                  </div>
                </div>
              </div>
              <div className="compose-bottom">
                <div className="share-name">
                  <label htmlFor="new-share-name">{t(syncs, 'syncName')}</label>
                  <div className="pick-name-field" data-error={!!nameError}>
                    <input
                      id="new-share-name"
                      ref={nameField}
                      spellCheck={false}
                      autoComplete="off"
                      placeholder={t(syncs, 'namePlaceholder')}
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
                        label={t(syncs, 'restoreAutoName')}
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
                    {t(common, 'cancel')}
                  </Button>
                  {mobileNext && (
                    <Button
                      className="next-side"
                      kind="primary"
                      onClick={() => activate(side === 'alpha' ? 'beta' : 'alpha')}
                    >
                      {t(syncs, 'chooseSideFolder', { side: t(syncs, side === 'alpha' ? 'right' : 'left') })}
                      <ArrowRight size={15} />
                    </Button>
                  )}
                  <Button kind="primary" className="submit-pair" disabled={!canCreate} busy={running} onClick={create}>
                    {checking ? (
                      <>
                        <LoaderCircle className="spin" size={15} />
                        {t(syncs, 'checking')}
                      </>
                    ) : (
                      <>
                        {t(syncs, 'createSync')}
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
                  {t(common, 'cancel')}
                </Button>
                <Button kind="primary" icon={Check} onClick={() => finishRules(true)}>
                  {t(syncs, 'finish')}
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
                  {oneWay(mode) ? <ArrowRight size={18} /> : <ArrowLeftRight size={18} />}
                  <Platform side={left.side} />
                  <code>
                    {left.device.name} · {request.alpha.path}
                  </code>
                  <Platform side={right.side} />
                  <code>
                    {right.device.name} · {request.beta.path}
                  </code>
                </div>
                {op ? (
                  <JobView op={op} />
                ) : (
                  <p className={readError ? 'error-line' : 'muted'}>
                    {readError || summary?.error || t(syncs, 'readingProgress')}
                  </p>
                )}
              </div>
              <div className="dialog-foot">
                {finished ? (
                  <>
                    <Button kind="ghost" onClick={onAgain}>
                      {t(syncs, 'addAnother')}
                    </Button>
                    <Button kind="primary" onClick={onClose}>
                      {t(syncs, 'finish')}
                    </Button>
                  </>
                ) : failed ? (
                  <>
                    <Button kind="ghost" onClick={onClose}>
                      {t(common, 'close')}
                    </Button>
                    <Button kind="primary" onClick={returning}>
                      {t(syncs, 'backToEdit')}
                    </Button>
                  </>
                ) : (
                  <Button onClick={onClose}>{t(syncs, 'continueBackground')}</Button>
                )}
              </div>
            </motion.div>
          )}
        </AnimatePresence>
      </div>
    </Dialog>
  )
}
