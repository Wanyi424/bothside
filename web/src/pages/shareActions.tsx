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

export function useShareActions(v: SessionView) {
  const { notify, confirm, run } = useUI()
  const name = displayName(v)
  const [busy, setBusy] = useState(false)
  const quick = async (kind: 'pause' | 'resume' | 'flush') => {
    if (!v.id || busy) return
    if (
      kind === 'resume' &&
      v.state === 'halted' &&
      !(await confirm({
        title: '恢复「' + name + '」的同步？',
        action: '恢复同步',
        danger: true,
        body: (
          <>
            <p>{v.stateHint}</p>
            <p>请确认两边的文件都已检查并备份。恢复后，删除操作也可能同步到另一端。</p>
          </>
        ),
      }))
    )
      return
    setBusy(true)
    try {
      await api[kind](v.id)
      notify({ pause: '已暂停', resume: '已恢复', flush: '正在检查' }[kind] + '「' + name + '」')
      await sessionsData.reload()
    } catch (e) {
      notify(errorText(e), true)
    } finally {
      setBusy(false)
    }
  }
  const folder = async () => {
    try {
      await api.openWindowsFolder(v.alpha.label === 'Windows' ? v.alpha.path : v.beta.path)
    } catch (e) {
      notify(errorText(e), true)
    }
  }
  const back = () => {
    const route = parseRoute(location.hash)
    if (route.page === 'share' && route.id === shareKey(v)) goTo({ page: 'sync' }, true)
  }
  const remove = async () => {
    const text = v.missing ? '移除记录' : '移除共享'
    if (
      !(await confirm({
        title: text + '「' + name + '」？',
        action: text,
        danger: true,
        body: (
          <>
            <p>
              {v.missing ? '只移除配置中的共享记录，两边的文件都会保留。' : '只停止同步，两台电脑上的文件都会保留。'}
            </p>
            <div className="path-pair">
              <code>{v.alpha.path}</code>
              <code>{v.beta.path}</code>
            </div>
          </>
        ),
      }))
    )
      return
    try {
      if (v.missing) {
        await api.removeMissing(v.name)
        notify('已移除「' + name + '」的记录')
        back()
        await sessionsData.reload()
      } else {
        await run(() => api.deleteSession(v.id), {
          kind: 'share',
          shareName: v.name,
          title: '删除「' + name + '」',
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
        title: '接管「' + name + '」？',
        body: 'bothside 将沿用原设置重建同步会话。两边的文件都会保留。',
        action: '接管',
      }))
    )
      return
    try {
      await run(() => (v.missing ? api.recreate(v.name) : api.adopt(v.id)), {
        kind: 'share',
        shareName: v.name,
        title: (v.missing ? '重新创建' : '接管') + '「' + name + '」',
      })
    } catch (e) {
      notify(errorText(e), true)
    }
  }
  const primary = v.missing
    ? 'recreate'
    : v.paused || v.state === 'halted'
      ? 'resume'
      : v.state === 'syncing'
        ? 'pause'
        : 'flush'
  const label = { recreate: '重新创建', resume: '恢复同步', pause: '暂停同步', flush: '立即同步' }[primary]
  const act = () => (primary === 'recreate' ? repair() : quick(primary))
  return { quick, folder, remove, repair, busy, primary, label, act }
}
export type Actions = ReturnType<typeof useShareActions>

export function ShareMenu({ v, actions, onRules }: { v: SessionView; actions: Actions; onRules: () => void }) {
  const { quick, remove, repair, folder, busy } = actions
  const { session } = useData()
  const { openActivity } = useUI()
  const { pick } = useMarks()
  const items: MenuOption[] = []
  if (v.missing) items.push({ text: '重新创建', icon: RotateCw, onPick: repair })
  else {
    if (!v.paused && v.state !== 'halted')
      items.push({
        text: '立即同步',
        icon: RefreshCw,
        onPick: () => quick('flush'),
        disabled: busy || v.state === 'syncing',
      })
    items.push(
      v.paused || v.state === 'halted'
        ? { text: '恢复同步', icon: Play, onPick: () => quick('resume'), disabled: busy }
        : { text: '暂停同步', icon: Pause, onPick: () => quick('pause'), disabled: busy },
    )
    if (!v.managed && v.adoptable) items.push({ text: '接管共享', icon: UserRoundCheck, onPick: repair })
  }
  items.push({ text: '目录活动', icon: History, onPick: () => openActivity('share:' + shareKey(v)) })
  items.push({ text: '目录标识', icon: Shapes, onPick: () => pick(v) })
  if (v.managed && !v.missing) items.push({ text: '忽略规则', icon: ListFilter, onPick: onRules })
  if (!session.remote && !v.missing && [v.alpha, v.beta].some((s) => s.label === 'Windows'))
    items.push({
      text: '在资源管理器中打开',
      icon: FolderOpen,
      onPick: folder,
    })
  items.push({
    text: v.missing ? '移除记录' : '移除共享',
    icon: v.missing ? Trash2 : Unlink2,
    onPick: remove,
    divider: true,
    danger: true,
  })
  return <Menu label={displayName(v) + ' 的更多操作'} items={items} icon={Ellipsis} size={21} />
}
