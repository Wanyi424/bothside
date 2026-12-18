import { useRef, useLayoutEffect, useEffect, useState } from 'react'
import { AnimatePresence, motion } from 'motion/react'
import { ArrowRight, ArrowLeft, Check, CircleCheck, KeyRound, Network, RefreshCw, ShieldCheck } from 'lucide-react'
import { api, type ConnectionInput, type Device, type HostCatalog } from '../api'
import { hostLabel } from '../endpoints'
import { HostIdentity } from './HostIdentity'
import { useData, useUI, errorText } from '../panel'
import { Button, Disclosure, IconButton, Platform, Segments, Switch } from '../ui/controls'
import { tr, useT } from '../i18n'
import { common } from '../i18n/common'
import { connections } from '../i18n/connections'
import { useOp } from '../ops/useOp'
import { Duration, JobView } from './JobView'
import { glide } from './art'

export function ConnectTailscale({ changed }: { changed?: () => void }) {
  const { run } = useUI()
  const t = useT()
  const [error, fail] = useState('')
  const [id, set] = useState('')
  const { op } = useOp(id)
  const connect = async () => {
    try {
      fail('')
      set(
        await run(api.connectTailnet, {
          kind: 'settings',
          title: t(connections, 'connectTail'),
          quiet: true,
          onFinish: (o) => {
            if (o.status === 'succeeded') changed?.()
            else fail(o.error || tr(connections, 'connectNotDone'))
          },
        }),
      )
    } catch (e) {
      fail(errorText(e))
    }
  }
  return (
    <div className="tail-connect">
      <Network size={26} />
      <p>{t(connections, 'tailIntro')}</p>
      {error && <p className="error-line">{error}</p>}
      <Button small icon={RefreshCw} busy={!!id && (!op || op.status === 'running')} onClick={connect}>
        {t(connections, 'connectAndCheck')}
      </Button>
    </div>
  )
}
const methods = [
  { key: 'ssh', text: 'methodSsh' },
  { key: 'manual', text: 'methodManual' },
  { key: 'tailscale', text: 'methodTailscale' },
  { key: 'docker', text: 'methodDocker' },
] as const
type Method = (typeof methods)[number]['key']
type Props = { edit?: Device; inline?: boolean; close: () => void; done: (device: Device) => void }

// 让调用页拥有外层 dialog。列表、诊断和新建同步都可以在原窗口中进入编辑器。
export function useDeviceEditor(active: boolean, { edit, inline, close, done }: Props) {
  const { settings, session } = useData()
  const { run } = useUI()
  const t = useT()
  const [method, pickMethod] = useState<Method>('ssh')
  // 同一次添加中保留各标签的选择和普通输入。切换主机或验证方式时清空密码。
  const drafts = useRef(new Map<Method, { choice?: Device; name: string; user: string; auto: boolean }>())
  const [catalog, load] = useState<Partial<HostCatalog>>({})
  const [reload, refresh] = useState(0)
  const [loading, setLoading] = useState(false)
  const [choice, select] = useState<Device>()
  const [name, setName] = useState(edit?.name || '')
  const [user, setUser] = useState('')
  const [host, setHost] = useState('')
  const [port, setPort] = useState('22')
  const [platform, platformChange] = useState<'mac' | 'linux'>('linux')
  const [auto, enableAuto] = useState(false)
  const [pass, setPass] = useState('')
  const [fingerprint, trust] = useState('')
  const [error, fail] = useState('')
  const [pending, busy] = useState(false)
  const [job, watch] = useState('')
  const { op, error: streamError } = useOp(job)
  const success = op?.status === 'succeeded'
  const running = pending || (!!job && !streamError && (!op || op.status === 'running'))
  const selected = edit ?? choice
  const manual = method === 'manual'
  const tail = method === 'tailscale'
  const list = manual ? [] : (catalog?.[method] ?? [])
  const data: ConnectionInput | undefined = manual
    ? {
        user: user.trim(),
        name: name.trim() || host.trim(),
        host: host.trim(),
        port: Number(port),
        os: platform,
        method: 'ssh',
        alias: '',
        authorize: auto,
      }
    : selected
      ? {
          id: edit?.id,
          name: name.trim() || selected.name,
          user: !edit && tail ? user.trim() : selected.user,
          os: selected.os,
          host: selected.host,
          method: selected.method,
          port: selected.port,
          alias: selected.alias,
          authorize: auto,
        }
      : undefined
  const access = !edit && (manual || (tail && !!choice))
  const duplicate =
    !!data &&
    settings?.devices.some((d) => !d.external && d.id !== data.id && d.name.toLowerCase() === data.name.toLowerCase())
  const badPort = manual && (!/^\d{1,5}$/.test(port) || Number(port) === 0 || Number(port) > 65535)
  const badHost = manual && host.trim() && !/^[a-zA-Z0-9][a-zA-Z0-9.-]*$/.test(host.trim())
  const badUser = access && user.trim() && /[\s\\/]/.test(user.trim())
  const invalid = duplicate
    ? t(connections, 'duplicateName')
    : badHost
      ? t(connections, 'badHost')
      : badPort
        ? t(connections, 'badPort')
        : badUser
          ? t(connections, 'badUser')
          : ''
  const disabled =
    !data ||
    running ||
    !!invalid ||
    !data.host ||
    !data.name ||
    (access && !data.user) ||
    (access && !fingerprint) ||
    session.remote ||
    (!manual && !edit && loading) ||
    (auto && !pass) ||
    (!!edit && !name.trim())
  useEffect(() => {
    if (!active || edit || manual || session.remote || (tail && !settings?.tailscale)) return
    const ctrl = new AbortController()
    setLoading(true)
    fail('')
    api
      .hostCatalog(method, ctrl.signal)
      .then((entries) => {
        if (ctrl.signal.aborted) return
        load((prev) => ({ ...prev, ...entries }))
        select((prev) => prev && entries[method]?.find((d) => d.id === prev.id))
      })
      .catch((e) => {
        if (!ctrl.signal.aborted) fail(errorText(e))
      })
      .finally(() => {
        if (!ctrl.signal.aborted) setLoading(false)
      })
    return () => ctrl.abort()
  }, [active, edit?.id, method, reload, settings?.tailscale, session.remote])

  const choose = (d?: Device) => {
    select(d)
    fail('')
    setPass('')
    trust('')
    setName('')
    setUser(d?.user ?? '')
    enableAuto(false)
  }
  function switchMethod(next: Method) {
    if (next === method) return
    drafts.current.set(method, { choice, name, user, auto })
    const draft = drafts.current.get(next)
    pickMethod(next)
    select(draft?.choice)
    setName(draft?.name ?? '')
    setUser(draft?.user ?? '')
    enableAuto(draft?.auto ?? false)
    trust('')
    fail('')
    setPass('')
  }
  useLayoutEffect(() => {
    if (!active) {
      watch('')
      setPass('')
      return
    }
    drafts.current.clear()
    pickMethod('ssh')
    choose()
    setHost('')
    setPort('22')
    platformChange('linux')
    if (edit) setName(edit.name)
    else load({})
  }, [active, edit?.id])
  const submit = async () => {
    if (!data || disabled) return
    busy(true)
    fail('')
    try {
      const payload = { ...data, fingerprint: access ? fingerprint : undefined, password: auto ? pass : undefined }
      setPass('')
      const opId = await run(() => api.saveDevice(payload), {
        kind: 'settings',
        title: t(connections, edit ? 'saveConnection' : 'addConnection'),
        quiet: true,
      })
      watch(opId)
    } catch (e) {
      fail(errorText(e))
    } finally {
      busy(false)
    }
  }
  const finish = () => {
    if (success && op.result) done(op.result as Device)
    else close()
  }
  const title = t(
    connections,
    success
      ? edit
        ? 'connectionUpdated'
        : 'connectionAdded'
      : job
        ? running
          ? 'testingConnection'
          : 'connectionFailed'
        : edit
          ? 'editConnection'
          : 'addConnection',
  )
  return {
    title: (
      <>
        {success && <CircleCheck className="completed-icon" size={20} />}
        {title}
      </>
    ),
    className: 'device-editor',
    locked: running,
    flow: 'editor',
    actions: op ? (
      <span className="compose-time">
        <Duration begin={op.startedAt} end={op.finishedAt} />
      </span>
    ) : undefined,
    onClose: success ? finish : close,
    children: (
      <>
        <div className="dialog-body">
          <AnimatePresence initial={false} mode="popLayout">
            {job ? (
              <motion.div
                key="job"
                initial={{ opacity: 0, x: 12 }}
                animate={{ opacity: 1, x: 0 }}
                exit={{ opacity: 0, x: 12 }}
                transition={glide}
              >
                <div className="editor-summary">
                  {data && <Platform side={data.os} size={19} />}
                  <b className="ellipsis">{data?.name}</b>
                </div>
                {op ? <JobView op={op} /> : streamError ? <p className="error-line">{streamError}</p> : null}
              </motion.div>
            ) : (
              <motion.div
                key="source"
                exit={{ opacity: 0, x: -8, transition: { duration: 0.14 } }}
                initial={{ opacity: 0, x: -8 }}
                animate={{ opacity: 1, x: 0 }}
                transition={glide}
              >
                {edit ? (
                  <div className="editor-summary">
                    <Platform side={edit.os} />
                    <code>{hostLabel(edit)}</code>
                  </div>
                ) : (
                  <Segments
                    label={t(connections, 'factMethod')}
                    value={method}
                    onChange={switchMethod}
                    options={methods.map((m) => ({ key: m.key, text: t(connections, m.text) }))}
                  />
                )}
                <AnimatePresence initial={false} mode="popLayout">
                  <motion.div
                    key={method}
                    initial={{ opacity: 0, y: 6 }}
                    animate={{ opacity: 1, y: 0 }}
                    exit={{ opacity: 0, y: -5, transition: { duration: 0.1 } }}
                    transition={{ ...glide, duration: 0.23 }}
                  >
                    {edit || manual ? (
                      <div className="host-form">
                        {manual && (
                          <>
                            <div className="host-grid">
                              <label className="field">
                                {t(connections, 'hostAddress')}
                                <input
                                  className="input"
                                  placeholder="192.168.1.20"
                                  value={host}
                                  autoComplete="off"
                                  onChange={(e) => {
                                    setHost(e.target.value)
                                    setPass('')
                                    trust('')
                                    fail('')
                                  }}
                                />
                              </label>
                              <label className="field">
                                {t(connections, 'port')}
                                <input
                                  className="input mono"
                                  aria-label={t(connections, 'sshPort')}
                                  value={port}
                                  inputMode="numeric"
                                  onChange={(e) => {
                                    setPort(e.target.value)
                                    setPass('')
                                    trust('')
                                  }}
                                />
                              </label>
                            </div>
                            <label className="field">
                              {t(connections, 'loginUser')}
                              <input
                                className="input"
                                value={user}
                                placeholder="ubuntu"
                                autoComplete="off"
                                onChange={(e) => {
                                  setPass('')
                                  setUser(e.target.value)
                                }}
                              />
                            </label>
                          </>
                        )}
                        <label className="field">
                          {t(connections, 'displayName')}
                          <input
                            className="input"
                            value={name}
                            maxLength={60}
                            autoComplete="off"
                            onChange={(e) => {
                              setName(e.target.value)
                              fail('')
                            }}
                            placeholder={host || t(connections, 'namePlaceholder')}
                          />
                        </label>
                        {manual && (
                          <>
                            <div className="host-control">
                              {t(connections, 'remoteSystem')}
                              <Segments
                                label={t(connections, 'remoteSystem')}
                                value={platform}
                                options={[
                                  { key: 'linux', text: 'Linux' },
                                  { key: 'mac', text: 'macOS' },
                                ]}
                                onChange={platformChange}
                              />
                            </div>
                            {host.trim() && !badHost && !badPort && (
                              <HostIdentity
                                key={host + ':' + port}
                                host={host.trim()}
                                port={Number(port)}
                                value={fingerprint}
                                accept={trust}
                              />
                            )}
                          </>
                        )}
                      </div>
                    ) : tail && !settings?.tailscale ? (
                      <ConnectTailscale changed={() => refresh((n) => n + 1)} />
                    ) : (
                      <>
                        <div className="host-caption">
                          <span>
                            {tail
                              ? t(connections, 'sameNetwork')
                              : method === 'docker'
                                ? t(connections, 'runningContainers')
                                : '~/.ssh/config'}
                          </span>
                          <div className="host-refresh">
                            <IconButton
                              label={t(connections, 'refreshDevices')}
                              icon={RefreshCw}
                              size={15}
                              disabled={loading || pending}
                              onClick={() => refresh((n) => n + 1)}
                            />
                          </div>
                        </div>
                        <div className="host-list" aria-busy={loading}>
                          {loading && !list.length && (
                            <div className="catalog-loading" role="status">
                              <span className="sr-only">{t(connections, 'loadingDevices')}</span>
                              {[0, 1, 2, 3].map((i) => (
                                <i key={i} />
                              ))}
                            </div>
                          )}
                          {!loading && !list.length && !error && (
                            <div className="empty-catalog">
                              {t(
                                connections,
                                method === 'docker'
                                  ? 'noContainers'
                                  : tail
                                    ? 'noTailDevices'
                                    : 'noSshAlias',
                              )}
                            </div>
                          )}
                          {list.map((d) => {
                            const saved = settings?.devices.some((c) => c.id === d.id)
                            return (
                              <button
                                key={d.id}
                                type="button"
                                disabled={saved || loading || !d.online}
                                onClick={() => {
                                  if (choice?.id !== d.id) choose(d)
                                }}
                                aria-pressed={choice?.id === d.id}
                              >
                                <Platform side={d.os} size={20} />
                                <span>
                                  <b className="ellipsis">{d.name}</b>
                                  <code className="ellipsis">{d.method === 'docker' ? d.host : hostLabel(d)}</code>
                                </span>
                                {saved ? (
                                  <small>{t(connections, 'alreadyAdded')}</small>
                                ) : (
                                  <>
                                    {!d.online && <small>{t(connections, 'offline')}</small>}
                                    <span className="pick-ring" aria-hidden="true">
                                      {choice?.id === d.id && <Check size={12} strokeWidth={3} />}
                                    </span>
                                  </>
                                )}
                              </button>
                            )
                          })}
                        </div>
                        {choice && tail && (
                          <label className="field host-user">
                            {t(connections, 'loginUser')}
                            <input
                              className="input"
                              value={user}
                              autoComplete="off"
                              onChange={(e) => {
                                setPass('')
                                setUser(e.target.value)
                              }}
                            />
                          </label>
                        )}
                      </>
                    )}
                    {access && (
                      <>
                        {tail && choice && (
                          <HostIdentity
                            key={choice.id}
                            host={choice.host}
                            port={choice.port}
                            value={fingerprint}
                            accept={trust}
                          />
                        )}
                        <div className="host-control">
                          <span>
                            <KeyRound size={16} />
                            {t(connections, 'autoSshKey')}
                          </span>
                          <Switch
                            value={auto}
                            onChange={(v) => {
                              setPass('')
                              enableAuto(v)
                            }}
                            label={t(connections, 'autoSshKey')}
                          />
                        </div>
                        <div className="reveal" data-open={auto} inert={!auto}>
                          <div>
                            <div className="host-key">
                              <label className="field">
                                {t(connections, 'remotePassword')}
                                <input
                                  type="password"
                                  className="input"
                                  autoComplete="new-password"
                                  placeholder={t(connections, 'passwordPlaceholder')}
                                  value={pass}
                                  onChange={(e) => setPass(e.target.value)}
                                />
                              </label>
                            </div>
                          </div>
                        </div>
                        <small className="muted">
                          {t(connections, auto ? 'autoKeyNote' : 'existingKeyNote')}
                        </small>
                        {data?.os === 'mac' && (
                          <Disclosure title={t(connections, 'macRemoteLogin')}>
                            <p>{t(connections, 'macRemoteLoginBody')}</p>
                          </Disclosure>
                        )}
                      </>
                    )}
                  </motion.div>
                </AnimatePresence>
                {(invalid || error) && (
                  <p role="alert" className="error-line">
                    {invalid || error}
                  </p>
                )}
              </motion.div>
            )}
          </AnimatePresence>
        </div>
        <div className="dialog-foot">
          {job ? (
            success ? (
              <Button kind="primary" onClick={finish}>
                {t(connections, inline ? 'useConnection' : 'finish')}
              </Button>
            ) : running ? (
              <span role="status" className="small muted">
                {t(connections, 'checkingEllipsis')}
              </span>
            ) : (
              <Button icon={ArrowLeft} onClick={() => watch('')}>
                {t(connections, 'backToEdit')}
              </Button>
            )
          ) : (
            <>
              <Button kind="ghost" onClick={close}>
                {t(common, 'cancel')}
              </Button>
              <Button kind="primary" disabled={disabled} onClick={submit} busy={pending}>
                {edit ? t(common, 'save') : t(connections, 'testAndAdd')}
                {!pending && <ArrowRight size={16} />}
              </Button>
            </>
          )}
        </div>
      </>
    ),
  }
}
export function ReverseAccess({ device }: { device: Device }) {
  const { session } = useData()
  const { run, notify, confirm } = useUI()
  const t = useT()
  const [busy, setBusy] = useState(false)
  const toggle = async (enabled: boolean) => {
    if (
      !(await confirm({
        title: enabled
          ? t(connections, 'allowReverseTitle', { name: device.name })
          : t(connections, 'stopCheckTitle'),
        body: enabled ? t(connections, 'allowReverseBody') : t(connections, 'stopCheckBody'),
        action: enabled ? t(connections, 'authorizeReverse') : t(connections, 'stopChecking'),
      }))
    )
      return
    setBusy(true)
    try {
      await run(() => api.reverse(device.id, enabled), {
        kind: 'settings',
        title: t(connections, 'configureReverse'),
        onFinish: () => setBusy(false),
      })
    } catch (e) {
      notify(errorText(e), true)
      setBusy(false)
    }
  }
  return (
    <div className="host-control reverse-access">
      <span>
        <ShieldCheck size={16} />
        {t(connections, 'macReverse')}
      </span>
      {device.reverse === 'failed' ? (
        <Button kind="text" small disabled={session.remote || busy || !device.online} onClick={() => toggle(true)}>
          {t(connections, 'fixAuthorization')}
        </Button>
      ) : (
        <Switch
          label={t(connections, 'macReverse')}
          disabled={session.remote || busy || !device.online}
          value={!!device.reverse}
          onChange={toggle}
        />
      )}
    </div>
  )
}
