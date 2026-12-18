import { useEffect, useRef, useState } from 'react'
import type { Listing, SessionView } from '../api'
import type { Side, Device } from '../api'
import { pathKey, osName } from '../endpoints'
import { api, errorText } from '../api'
import { baseName } from '../format'
import { tr, useLocale } from '../i18n'
import { syncs } from '../i18n/syncs'

export type Crumb = { name: string; path: string }
export function trailFor(side: Side, path: string, home: string): Crumb[] {
  const win = side === 'windows'
  const sep = win ? '\\' : '/'
  const aliased = !win && side !== 'docker' && !!home && (path === home || path.startsWith(home + '/'))
  let cursor = win ? '' : aliased ? home : '/'
  const trail = [{ path: cursor, name: win ? tr(syncs, 'thisPcRoot') : aliased ? '~' : '/' }]
  for (const name of path.slice(cursor.length).split(sep).filter(Boolean)) {
    if (cursor && !cursor.endsWith(sep)) cursor += sep
    cursor += name
    if (win && /^[A-Z]:$/i.test(cursor)) cursor += '\\'
    trail.push({ name, path: cursor })
  }
  return trail
}

function cleanLocation(side: Side, raw: string, home: string) {
  const typed = raw.trim().replace(/^"(.*)"$/, '$1')
  if (!typed) throw Error(tr(syncs, 'pathRequired'))
  if (side === 'windows') {
    const path = typed.replaceAll('/', '\\').replace(/\\+$/, '')
    if (!/^[a-z]:(?:\\|$)/i.test(path)) throw Error(tr(syncs, 'driveLetter'))
    return path.length === 2 ? path + '\\' : path
  }
  const value = typed.replace(/^~(?=\/|$)/, home)
  if (!value.startsWith('/')) throw Error(tr(syncs, 'pathStart'))
  return value.replace(/\/+$/, '') || '/'
}

// 用绝对路径的目录边界区分 Work 与 Workspace，预检最终仍由数据源处理。
export function association(path: string, device: Device, shares: SessionView[]) {
  if (!path) return null
  const key = (raw: string) => pathKey(raw, device.os)
  const dir = key(path)
  let parent: string | undefined
  for (const v of shares)
    for (const target of [v.alpha, v.beta]) {
      if (target.deviceId !== device.id || !target.path) continue
      const known = key(target.path)
      if (known === dir)
        return { kind: 'synced' as const, label: tr(syncs, 'synced'), share: v.name, reason: tr(syncs, 'syncedIn', { name: v.name }) }
      if (dir.startsWith(known))
        return { kind: 'synced' as const, label: tr(syncs, 'synced'), share: v.name, reason: tr(syncs, 'insideSync', { name: v.name }) }
      if (known.startsWith(dir)) parent = v.name
    }
  if (parent)
    return {
      kind: 'parent' as const,
      label: tr(syncs, 'containsSyncLabel'),
      share: parent,
      reason: tr(syncs, 'containsSync', { name: parent }),
    }
  return null
}
type Edit = 'path' | 'mkdir' | 'filter' | ''
type Visit = { listing: Listing; branch: Listing[]; selected: string; direction: number; from: string; focus: boolean }
type Intent = 'open' | 'up' | 'start' | 'back' | 'forward'

export function useExplorer(device: Device) {
  useLocale()
  const side = device.os
  const root = ''
  const [visit, setVisit] = useState<Visit | null>(null)
  const [busy, setBusy] = useState(true)
  const [mode, setMode] = useState<Edit>('')
  const [draft, setDraft] = useState('')
  const [error, setError] = useState('')
  const [hidden, setHidden] = useState(false)
  const [folded, fold] = useState(false)
  const home = useRef('')
  const request = useRef<AbortController | null>(null)
  const locations = useRef<string[]>([])
  const position = useRef(-1)
  const current = visit?.listing.path ?? ''
  const picked = visit?.selected ?? ''
  const label = osName[side]
  const trail = trailFor(side, current, home.current)
  const list = visit?.listing
  const branch = visit?.branch ?? []
  const canParent = trail.length > 1 || !!list?.parent
  const inEditor = mode === 'path' || mode === 'mkdir'

  const cancel = () => {
    setMode('')
    setDraft('')
    setError('')
  }
  const edit = (next: Edit, initial = '') => {
    if (busy) return
    setError('')
    setMode(next)
    setDraft(initial)
  }
  const track = (path: string, intent: Intent) => {
    if (intent === 'back') {
      position.current--
      return
    }
    if (intent === 'forward') {
      position.current++
      return
    }
    if (locations.current[position.current] === path) return
    locations.current = locations.current.slice(0, position.current + 1)
    locations.current.push(path)
    position.current = locations.current.length - 1
  }

  // 当前列表和选中路径一起切换。加载失败时保留之前成功打开的目录。
  const visitPath = async (path: string, intent: Intent = 'open', focus = false, createName?: string) => {
    request.current?.abort()
    const controller = new AbortController()
    request.current = controller
    const { signal } = controller
    setBusy(true)
    setError('')
    try {
      const target = createName ? (await api.makeFolder(device.id, current, createName)).path : path
      const listing = await api.listFolders(device.id, target, signal)
      if (signal.aborted) return
      if (side !== 'windows' && intent === 'start') home.current = listing.path
      const next = listing.path
      const dir =
        intent === 'up' || intent === 'back' || (next.length < current.length && current.startsWith(next)) ? -1 : 1
      // 只展开已浏览过的分支。粘贴深层路径时直接显示目标，避免逐级发起远程请求。
      const parent = branch.findIndex((dir) => dir.path === listing.parent)
      const pathBefore = branch.slice(0, parent + 1)
      if (createName && parent >= 0) {
        const dir = pathBefore[parent]
        const folders = [
          ...dir.folders.filter((f) => f.path !== next),
          { name: createName, path: next, hidden: createName.startsWith('.') },
        ]
        pathBefore[parent] = { ...dir, folders }
      }
      if (
        pathBefore.some((dir, i) => dir.folders.some((f) => f.hidden && f.path === (pathBefore[i + 1] || listing).path))
      )
        setHidden(true)
      const browseRoot = next === home.current || next === root
      const selected = intent === 'start' || (browseRoot && intent !== 'open') ? '' : next
      track(next, intent)
      setVisit({ listing, branch: [...pathBefore, listing], selected, direction: dir, from: current, focus })
      fold(false)
      cancel()
    } catch (e) {
      if (!signal.aborted) setError(errorText(e))
    } finally {
      if (!signal.aborted) setBusy(false)
    }
  }
  useEffect(() => {
    setVisit(null)
    setHidden(false)
    fold(false)
    cancel()
    position.current = -1
    locations.current = []
    home.current = ''
    void visitPath(root, 'start')
    return () => request.current?.abort()
  }, [device.id, root])
  const up = (focus = false) => {
    if (canParent) void visitPath(list?.parent ?? trail[trail.length - 2]?.path ?? '', 'up', focus)
  }
  const history = (delta: -1 | 1, focus = false) => {
    const to = locations.current[position.current + delta]
    if (to !== undefined) void visitPath(to, delta < 0 ? 'back' : 'forward', focus)
  }
  const confirm = () => {
    if (busy) return
    if (mode === 'path') {
      try {
        void visitPath(cleanLocation(side, draft, home.current), 'open', true)
      } catch (e) {
        setError(errorText(e))
      }
    } else if (mode === 'mkdir' && draft.trim()) void visitPath(current, 'open', true, draft.trim())
  }
  const useCurrent = () => {
    if (!visit || !current) return
    setVisit({ ...visit, selected: current })
    cancel()
  }
  const childNames = (list?.folders ?? []).map((f) => f.name.toLowerCase())
  const mkdir = (other: string) => {
    const candidate = baseName(other)
    fold(false)
    edit('mkdir', childNames.includes(candidate.toLowerCase()) ? '' : candidate)
  }
  return {
    label,
    device,
    side,
    busy,
    visit,
    trail,
    branch,
    current,
    picked,
    mode,
    draft,
    error,
    hidden,
    folded,
    fold,
    canParent,
    inEditor,
    canBack: position.current > 0,
    canForward: position.current < locations.current.length - 1,
    hasHidden: branch.some((dir) => dir.folders.some((f) => f.hidden)),
    home: home.current,
    visitPath,
    up,
    history,
    cancel,
    edit,
    confirm,
    mkdir,
    useCurrent,
    change: (value: string) => {
      setDraft(value)
      setError('')
    },
    showHidden: () => setHidden((v) => !v),
    reset: () => visitPath(root, 'start'),
    dismissError: () => setError(''),
  }
}

export type Explorer = ReturnType<typeof useExplorer>
