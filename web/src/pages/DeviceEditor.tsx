import { useRef, useLayoutEffect, useEffect, useState } from 'react'
import { AnimatePresence, motion } from 'motion/react'
import { ArrowRight, ArrowLeft, Check, CircleCheck, KeyRound, Network, RefreshCw, ShieldCheck } from 'lucide-react'
import { api, type ConnectionInput, type Device, type HostCatalog } from '../api'
import { hostLabel } from '../endpoints'
import { HostIdentity } from './HostIdentity'
import { useData, useUI, errorText } from '../panel'
import { Button, Disclosure, IconButton, Platform, Segments, Switch } from '../ui/controls'
import { useOp } from '../ops/useOp'
import { Duration, JobView } from './JobView'
import { glide } from './art'

export function ConnectTailscale({ changed }: { changed?: () => void }) {
  const { run } = useUI()
  const [error, fail] = useState('')
  const [id, set] = useState('')
  const { op } = useOp(id)
  const connect = async () => {
    try {
      fail('')
      set(
        await run(api.connectTailnet, {
          kind: 'settings',
          title: '连接 Tailscale',
          quiet: true,
          onFinish: (o) => {
            if (o.status === 'succeeded') changed?.()
            else fail(o.error || '连接未完成')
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
      <p>需要登录时，将在本机浏览器打开 Tailscale。</p>
      {error && <p className="error-line">{error}</p>}
      <Button small icon={RefreshCw} busy={!!id && (!op || op.status === 'running')} onClick={connect}>
        连接并检测
      </Button>
    </div>
  )
}
const methods = [
  { key: 'ssh', text: '已有 SSH' },
  { key: 'manual', text: '手动填写' },
  { key: 'tailscale', text: 'Tailscale' },
  { key: 'docker', text: 'Docker' },
] as const
type Method = (typeof methods)[number]['key']
type Props = { edit?: Device; inline?: boolean; close: () => void; done: (device: Device) => void }

// 让调用页拥有外层 dialog。列表、诊断和新建同步都可以在原窗口中进入编辑器。
export function useDeviceEditor(active: boolean, { edit, inline, close, done }: Props) {
  const { settings, session } = useData()
  const { run } = useUI()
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
    ? '显示名称已存在。'
    : badHost
      ? '填写主机名或 IP 地址，不含 ssh 前缀。'
      : badPort
        ? '端口范围是 1 至 65535。'
        : badUser
          ? '请检查登录用户名。'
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
        title: edit ? '保存连接' : '添加连接',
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
  const title = success
    ? edit
      ? '连接已更新'
      : '连接已添加'
    : job
      ? running
        ? '正在测试连接'
        : '连接失败'
      : edit
        ? '编辑连接'
        : '添加连接'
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
                  <Segments label="连接方式" value={method} onChange={switchMethod} options={methods} />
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
                                主机地址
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
                                端口
                                <input
                                  className="input mono"
                                  aria-label="SSH 端口"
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
                              登录用户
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
                          显示名称
                          <input
                            className="input"
                            value={name}
                            maxLength={60}
                            autoComplete="off"
                            onChange={(e) => {
                              setName(e.target.value)
                              fail('')
                            }}
                            placeholder={host || '默认使用主机地址'}
                          />
                        </label>
                        {manual && (
                          <>
                            <div className="host-control">
                              远程系统
                              <Segments
                                label="远程系统"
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
                            {tail ? '同一网络的设备' : method === 'docker' ? '运行中的容器' : '~/.ssh/config'}
                          </span>
                          <div className="host-refresh">
                            <IconButton
                              label="刷新设备"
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
                              <span className="sr-only">正在读取设备</span>
                              {[0, 1, 2, 3].map((i) => (
                                <i key={i} />
                              ))}
                            </div>
                          )}
                          {!loading && !list.length && !error && (
                            <div className="empty-catalog">
                              {method === 'docker'
                                ? '没有运行中的容器'
                                : tail
                                  ? '没有可用的 Mac 或 Linux 设备'
                                  : '没有找到 SSH 别名，可切换到手动填写。'}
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
                                  <small>已添加</small>
                                ) : (
                                  <>
                                    {!d.online && <small>离线</small>}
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
                            登录用户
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
                            自动配置 SSH 密钥
                          </span>
                          <Switch
                            value={auto}
                            onChange={(v) => {
                              setPass('')
                              enableAuto(v)
                            }}
                            label="自动配置 SSH 密钥"
                          />
                        </div>
                        <div className="reveal" data-open={auto} inert={!auto}>
                          <div>
                            <div className="host-key">
                              <label className="field">
                                远程登录密码
                                <input
                                  type="password"
                                  className="input"
                                  autoComplete="new-password"
                                  placeholder="仅本次授权使用，不保存"
                                  value={pass}
                                  onChange={(e) => setPass(e.target.value)}
                                />
                              </label>
                            </div>
                          </div>
                        </div>
                        <small className="muted">
                          {auto
                            ? '在本机追加 SSH 别名，并将专用公钥写入远端的 authorized_keys。'
                            : '使用本机已有的 OpenSSH 密钥。'}
                        </small>
                        {data?.os === 'mac' && (
                          <Disclosure title="Mac 远程登录">
                            <p>在「系统设置 → 通用 → 共享」中开启远程登录，允许所选用户登录。</p>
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
                {inline ? '使用此连接' : '完成'}
              </Button>
            ) : running ? (
              <span role="status" className="small muted">
                正在检测…
              </span>
            ) : (
              <Button icon={ArrowLeft} onClick={() => watch('')}>
                返回修改
              </Button>
            )
          ) : (
            <>
              <Button kind="ghost" onClick={close}>
                取消
              </Button>
              <Button kind="primary" disabled={disabled} onClick={submit} busy={pending}>
                {edit ? '保存' : '测试并添加'}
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
  const [busy, setBusy] = useState(false)
  const toggle = async (enabled: boolean) => {
    if (
      !(await confirm({
        title: enabled ? '允许 ' + device.name + ' 登录 Windows？' : '停止检查回连状态？',
        body: enabled
          ? '将在 Mac 上准备专用密钥，并申请配置 Windows SSH 服务、登录授权和入站规则。'
          : '已有密钥及系统服务保留，文件同步继续运行。',
        action: enabled ? '授权回连' : '停止检查',
      }))
    )
      return
    setBusy(true)
    try {
      await run(() => api.reverse(device.id, enabled), {
        kind: 'settings',
        title: '配置回连',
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
        Mac 回连 Windows
      </span>
      {device.reverse === 'failed' ? (
        <Button kind="text" small disabled={session.remote || busy || !device.online} onClick={() => toggle(true)}>
          修复授权
        </Button>
      ) : (
        <Switch
          label="Mac 回连 Windows"
          disabled={session.remote || busy || !device.online}
          value={!!device.reverse}
          onChange={toggle}
        />
      )}
    </div>
  )
}
