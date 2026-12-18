import { useState } from 'react'
import {
  Shapes,
  History,
  Ellipsis,
  FolderOpen,
  ListFilter,
  Pause,
  Play,
  RefreshCw,
  RotateCw,
  Trash2,
  Unlink2,
  UserRoundCheck,
} from 'lucide-react'
import { api, errorText, type SessionView } from '../api'
import { sessionsData } from '../data'
import { useData, useUI } from '../panel'
import { goTo, parseRoute } from '../route'
import { displayName, shareKey } from '../status'
import { Menu, type MenuOption } from '../ui/controls'
import { useMarks } from './Marks'
import { useT } from '../i18n'
import { syncs } from '../i18n/syncs'

export function useShareActions(v: SessionView) {
  const t = useT()
  const { notify, confirm, run } = useUI()
  const { settings, overview, session } = useData()
  const stopped = overview?.syncService.state === 'error'
  const offline = settings?.devices.find((d) => !d.online && [v.alpha.deviceId, v.beta.deviceId].includes(d.id))
  const name = displayName(v)
  const [busy, setBusy] = useState(false)
  const quick = async (kind: 'pause' | 'resume' | 'flush') => {
    if (!v.id || busy) return
    if (
      kind === 'resume' &&
      v.state === 'halted' &&
      !(await confirm({
        title: t(syncs, 'resumeTitle', { name }),
        action: t(syncs, 'resumeSync'),
        danger: true,
        body: (
          <>
            <p>{v.stateHint}</p>
            <p>{t(syncs, 'resumeBody')}</p>
          </>
        ),
      }))
    )
      return
    setBusy(true)
    try {
      if (kind === 'flush' && settings?.waitForSync) {
        await run(() => api.waitForSync(v.id), {
          kind: 'share',
          title: t(syncs, 'named', { text: t(syncs, 'syncAndWait'), name }),
          shareName: v.name,
        })
        return
      }
      await api[kind](v.id)
      notify(t(syncs, 'named', { text: t(syncs, kind === 'pause' ? 'paused' : kind === 'resume' ? 'resumed' : 'checkingState'), name }))
      await sessionsData.reload()
    } catch (e) {
      notify(errorText(e), true)
    } finally {
      setBusy(false)
    }
  }
  const folder = async (path?: string) => {
    try {
      await api.openWindowsFolder(path ?? (v.alpha.os === 'windows' ? v.alpha.path : v.beta.path))
    } catch (e) {
      notify(errorText(e), true)
    }
  }
  const back = () => {
    const route = parseRoute(location.hash)
    if (route.page === 'share' && route.id === shareKey(v)) goTo({ page: 'sync', device: route.device }, true)
  }
  const remove = async () => {
    const text = t(syncs, v.missing ? 'removeRecord' : 'removeSync')
    if (
      !(await confirm({
        title: t(syncs, 'namedQuestion', { text, name }),
        action: text,
        danger: true,
        body: (
          <>
            <p>{t(syncs, v.missing ? 'removeRecordBody' : 'removeSyncBody')}</p>
            {!v.managed && <p>{t(syncs, 'endsMutagen')}</p>}
            <div className="path-pair">
              <code>
                {v.alpha.label} · {v.alpha.path}
              </code>
              <code>
                {v.beta.label} · {v.beta.path}
              </code>
            </div>
          </>
        ),
      }))
    )
      return
    try {
      if (v.missing) {
        await api.removeMissing(v.name)
        notify(t(syncs, 'removedRecord', { name }))
        back()
        await sessionsData.reload()
      } else {
        await run(() => api.deleteSession(v.id), {
          kind: 'share',
          shareName: v.name,
          title: t(syncs, 'named', { text: t(syncs, 'removeSync'), name }),
          onFinish: (op) => {
            if (op.status === 'succeeded') back()
          },
        })
      }
    } catch (e) {
      notify(errorText(e), true)
    }
  }
  const repair = async () => {
    if (
      !v.missing &&
      !(await confirm({
        title: t(syncs, 'takeOverTitle', { name }),
        body: t(syncs, 'takeOverBody'),
        action: t(syncs, 'takeOver'),
      }))
    )
      return
    try {
      await run(() => (v.missing ? api.recreate(v.name) : api.adopt(v.id)), {
        kind: 'share',
        shareName: v.name,
        title: t(syncs, 'named', { text: t(syncs, v.missing ? 'recreate' : 'takeOver'), name }),
      })
    } catch (e) {
      notify(errorText(e), true)
    }
  }
  const primary = stopped
    ? 'start'
    : offline
      ? 'connect'
      : v.missing
        ? 'recreate'
        : v.paused || v.state === 'halted'
          ? 'resume'
          : v.state === 'syncing'
            ? 'pause'
            : 'flush'
  const labelKeys = {
    start: 'startService',
    connect: 'checkConnection',
    recreate: 'recreate',
    resume: 'resumeSync',
    pause: 'pauseSync',
    flush: settings?.waitForSync ? 'syncAndWait' : 'syncNow',
  } as const
  const label = t(syncs, labelKeys[primary])
  const act = () => {
    if (primary === 'start')
      return run(api.startDaemon, { kind: 'daemon', title: t(syncs, 'startServiceOp') }).catch((e) =>
        notify(errorText(e), true),
      )
    if (primary === 'connect') return goTo({ page: 'connection', id: offline?.id })
    return primary === 'recreate' ? repair() : quick(primary)
  }
  const readOnly = session.remote && (stopped || !!v.alpha.external || !!v.beta.external)
  return { quick, folder, remove, repair, busy, primary, label, act, readOnly }
}
export type Actions = ReturnType<typeof useShareActions>

export function ShareMenu({ v, actions, onRules }: { v: SessionView; actions: Actions; onRules: () => void }) {
  const t = useT()
  const { quick, remove, repair, folder, busy } = actions
  const { session, settings, overview } = useData()
  const stopped = overview?.syncService.state !== 'ok'
  const { openActivity } = useUI()
  const { pick } = useMarks()
  const items: MenuOption[] = []
  if (actions.readOnly)
    return (
      <Menu
        label={t(syncs, 'moreActions', { name: displayName(v) })}
        icon={Ellipsis}
        items={[{ text: t(syncs, 'folderActivity'), icon: History, onPick: () => openActivity('share:' + shareKey(v)) }]}
      />
    )
  if (stopped) items.push({ text: t(syncs, 'startServiceOp'), icon: Play, onPick: actions.act })
  else if (v.missing) items.push({ text: t(syncs, 'recreate'), icon: RotateCw, onPick: repair })
  else {
    if (!v.paused && v.state !== 'halted')
      items.push({
        text: t(syncs, settings?.waitForSync ? 'syncAndWait' : 'syncNow'),
        icon: RefreshCw,
        onPick: () => quick('flush'),
        disabled: busy || v.state === 'syncing' || v.state === 'disconnected',
      })
    items.push(
      v.paused || v.state === 'halted'
        ? { text: t(syncs, 'resumeSync'), icon: Play, onPick: () => quick('resume'), disabled: busy }
        : { text: t(syncs, 'pauseSync'), icon: Pause, onPick: () => quick('pause'), disabled: busy },
    )
    if (!v.managed && v.adoptable) items.push({ text: t(syncs, 'takeOverSession'), icon: UserRoundCheck, onPick: repair })
  }
  items.push({ text: t(syncs, 'folderActivity'), icon: History, onPick: () => openActivity('share:' + shareKey(v)) })
  items.push({ text: t(syncs, 'folderMarks'), icon: Shapes, onPick: () => pick(v) })
  if (v.managed && !v.missing) items.push({ text: t(syncs, 'ignoreRules'), icon: ListFilter, onPick: onRules })
  if (!session.remote && !v.missing) {
    const locals = [v.alpha, v.beta].filter((ep) => ep.os === 'windows')
    locals.forEach((ep, i) =>
      items.push({
        text:
          locals.length === 1
            ? t(syncs, 'openInExplorer')
            : t(syncs, 'openSideFolder', { side: t(syncs, i ? 'right' : 'left') }),
        icon: FolderOpen,
        onPick: () => folder(ep.path),
      }),
    )
  }
  items.push({
    disabled: stopped,
    text: t(syncs, v.missing ? 'removeRecord' : 'removeSync'),
    icon: v.missing ? Trash2 : Unlink2,
    onPick: remove,
    divider: true,
    danger: true,
  })
  return <Menu label={t(syncs, 'moreActions', { name: displayName(v) })} items={items} icon={Ellipsis} size={21} />
}
