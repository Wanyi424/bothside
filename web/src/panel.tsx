import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { CircleCheck, CircleAlert, X } from 'lucide-react'
import { Button, Dialog, IconButton } from './ui/controls'
import { type OpSummary, type Started, type SessionInfo } from './api'
import { useSessions, useSettings, useOverview, sessionsData, settingsData, overviewData } from './data'
import { visibleDevices } from './endpoints'
import { noteOpStarted, onOpFinished, useLive } from './live'
import { useTheme, useResolvedTheme, setTheme, type ThemePref } from './theme'
import { useT } from './i18n'
import { common } from './i18n/common'
export { errorText } from './api'
export type Theme = ThemePref

function usePanelData(session: SessionInfo, refresh: () => Promise<void>) {
  const sessions = useSessions()
  const settings = useSettings()
  const resolved = useMemo(
    () => settings.data && { ...settings.data, devices: visibleDevices(settings.data.devices, sessions.data ?? []) },
    [settings.data, sessions.data],
  )
  const overview = useOverview()
  const { ops } = useLive()
  const testing = !!overview.data?.checking || !!ops?.some((op) => op.kind === 'check' && op.status === 'running')
  const disconnected = !!sessions.error || !!sessions.summary?.disconnected
  useEffect(() => {
    // 仅在进入异常状态时补查，避免每次传输进度变化都触发 SSH。
    if (disconnected) void overviewData.reload(true)
  }, [disconnected])
  return {
    session,
    refresh,
    shares: sessions.data ?? [],
    files: sessions.files,
    syncError: sessions.error,
    loading: sessions.loading,
    settings: resolved,
    settingsError: settings.error,
    overview: overview.data,
    overviewError: overview.error,
    testing,
    summary: sessions.summary,
    ops: ops ?? [],
  }
}
const DataContext = createContext<ReturnType<typeof usePanelData> | null>(null)
export const useData = () => useContext(DataContext)!
export function DataProvider({
  session,
  refresh,
  children,
}: {
  session: SessionInfo
  refresh: () => Promise<void>
  children: ReactNode
}) {
  const data = usePanelData(session, refresh)
  return <DataContext.Provider value={data}>{children}</DataContext.Provider>
}

type RunOptions = {
  kind: 'share' | 'check' | 'settings' | 'daemon'
  title: string
  shareName?: string
  quiet?: boolean
  onFinish?: (op: OpSummary) => void
}
type Run = (start: () => Promise<Started>, options: RunOptions) => Promise<string>
export interface Confirmation {
  title: string
  body: ReactNode
  action: string
  danger?: boolean
}
type Notice = { message: string; error?: boolean; opId?: string }
type UI = {
  run: Run
  theme: Theme
  dark: boolean
  setTheme: (t: Theme) => void
  notify: (message: string, error?: boolean, opId?: string) => void
  confirm: (spec: Confirmation) => Promise<boolean>
  activity: string | null
  openActivity: (op?: string) => void
  closeActivity: () => void
}
const UiContext = createContext<UI | null>(null)
export const useUI = () => useContext(UiContext)!

export function PanelProvider({ children }: { children: ReactNode }) {
  const t = useT()
  const theme = useTheme()
  const dark = useResolvedTheme() === 'dark'
  const [notice, setNotice] = useState<Notice | null>(null)
  const [activity, setActivity] = useState<string | null>(null)
  const [prompt, setPrompt] = useState<(Confirmation & { finish: (ok: boolean) => void }) | null>(null)

  useEffect(() => {
    if (!notice) return
    const timer = window.setTimeout(() => setNotice(null), notice.error ? 5600 : 3000)
    return () => clearTimeout(timer)
  }, [notice])
  const notify = useCallback((message: string, error = false, opId?: string) => setNotice({ message, error, opId }), [])
  const confirm = useCallback(
    (spec: Confirmation) =>
      new Promise<boolean>((resolve) => {
        setPrompt({
          ...spec,
          finish: (ok) => {
            setPrompt(null)
            resolve(ok)
          },
        })
      }),
    [],
  )
  const closeActivity = useCallback(() => setActivity(null), [])
  const openActivity = useCallback((op = '') => setActivity(op), [])

  const waiting = useRef(new Map<string, () => void>())
  useEffect(
    () => () => {
      for (const stop of waiting.current.values()) stop()
      waiting.current.clear()
    },
    [],
  )

  // 只跟踪本页发起的任务。抽屉关闭后，结果仍由全局事件流送达。
  const run: Run = useCallback(
    async (start, opts) => {
      const { opId: id } = await start()
      noteOpStarted({
        id,
        kind: opts.kind,
        title: opts.title,
        shareName: opts.shareName,
        status: 'running',
        startedAt: new Date().toISOString(),
      })
      if (!opts.quiet) openActivity(id)
      const stop = onOpFinished(id, (op) => {
        waiting.current.delete(id)
        if (opts.kind !== 'settings') void sessionsData.reload()
        if (opts.kind === 'check' || opts.kind === 'settings') void settingsData.reload()
        if (opts.kind === 'daemon' || opts.kind === 'check') void overviewData.reload()
        opts.onFinish?.(op)
        if (!document.querySelector('.journal[open], .composer[open], .device-editor[open]')) {
          const failed = op.status !== 'succeeded'
          const message = t(common, failed ? 'opFailed' : 'opDone', { title: op.title })
          notify(failed && op.error ? op.error : message, failed, op.id)
        }
      })
      if (stop) waiting.current.set(id, stop)
      return id
    },
    [notify, openActivity, t],
  )
  return (
    <UiContext.Provider value={{ run, theme, dark, setTheme, notify, confirm, activity, openActivity, closeActivity }}>
      {children}
      {prompt && (
        <Dialog title={prompt.title} variant="confirm" onClose={() => prompt.finish(false)}>
          <div className="dialog-body confirm-body">{prompt.body}</div>
          <div className="dialog-foot">
            <Button data-initial-focus onClick={() => prompt.finish(false)}>
              {t(common, 'cancel')}
            </Button>
            <Button kind={prompt.danger ? 'danger' : 'primary'} onClick={() => prompt.finish(true)}>
              {prompt.action}
            </Button>
          </div>
        </Dialog>
      )}
      <Toast notice={notice} dismiss={() => setNotice(null)} />
    </UiContext.Provider>
  )
}

function Toast({ notice, dismiss }: { notice: Notice | null; dismiss: () => void }) {
  const { openActivity } = useUI()
  const t = useT()
  const ref = useCallback((node: HTMLDivElement | null) => {
    if (node && !node.matches(':popover-open')) node.showPopover()
  }, [])
  if (!notice) return null
  return (
    <div ref={ref} popover="manual" role="status" className="toast">
      {notice.error ? <CircleAlert size={18} className="danger-text" /> : <CircleCheck size={18} className="green" />}
      <span>{notice.message}</span>
      {notice.opId && (
        <Button
          small
          kind="text"
          onClick={() => {
            openActivity(notice.opId)
            dismiss()
          }}
        >
          {t(common, 'view')}
        </Button>
      )}
      <IconButton label={t(common, 'closeNotice')} icon={X} size={15} onClick={dismiss} />
    </div>
  )
}
