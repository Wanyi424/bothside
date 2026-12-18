import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { motion } from 'motion/react'
import { Cable, ChevronLeft, ChevronRight, CircleAlert, LayoutGrid } from 'lucide-react'
import { inScope, local, osName, via } from '../endpoints'
import type { Device } from '../api'
import { useData } from '../panel'
import { goTo } from '../route'
import { IconButton, Platform } from '../ui/controls'
import { useT } from '../i18n'
import { connections } from '../i18n/connections'
import { spring } from './art'

type Props = { current: string; switchDevice: (id: string) => void }

function SelectDevice({
  device,
  current,
  total,
  select,
}: {
  device?: Device
  current: boolean
  total: number
  select: () => void
}) {
  const t = useT()
  const id = device?.id || ''
  const self = device?.method === 'local'
  const name = device ? (self ? t(connections, 'thisPcOnly') : device.name) : t(connections, 'allTasks')
  const fault =
    device && !device.online
      ? t(connections, 'offline')
      : device?.reverse === 'failed'
        ? t(connections, 'reverseError')
        : ''
  const status = !device
    ? t(connections, 'everyDevices')
    : self
      ? t(connections, 'thisPcFolders')
      : fault || (device.unchecked ? t(connections, 'notChecked') : t(connections, 'online'))
  const title = device
    ? [...new Set([device.name, via(device.method), osName[device.os], status])].join(' · ')
    : t(connections, 'allDevices')
  const taskCount = t(connections, 'taskCount', { n: total })
  return (
    <button
      type="button"
      className="switch-host"
      aria-pressed={current}
      data-scope={id}
      data-state={!device ? 'all' : self ? 'self' : fault ? 'error' : 'online'}
      title={title + ' · ' + taskCount}
      aria-label={t(connections, 'switchTo', { name, status, n: total })}
      onClick={select}
    >
      {current && <motion.span className="host-active" transition={spring} layoutId="host-active" initial={false} />}
      <span className="host-glyph">
        {device ? <Platform size={18} side={device.os} /> : <LayoutGrid size={17} />}
        {device && !self && !fault && <i className="host-online" data-unchecked={device.unchecked} aria-hidden />}
      </span>
      <b className="ellipsis">
        {device ? (
          name
        ) : (
          <>
            {t(connections, 'all')}
            <span className="wide-only">{t(connections, 'allRest')}</span>
          </>
        )}
      </b>
      {fault && (
        <span className="rail-fault">
          <CircleAlert size={13} />
          <span>{fault}</span>
        </span>
      )}
    </button>
  )
}

// 切换查看范围不会重写任何同步任务。详情、搜索和新建均跟随所选设备。
export function DeviceRail({ current, switchDevice }: Props) {
  const { settings, shares } = useData()
  const t = useT()
  const devices = settings?.devices || [local]
  const remotes = devices.filter((d) => d.method !== 'local')
  const choices: (Device | undefined)[] = remotes.length ? [undefined, ...remotes, local] : [local]
  const list = useRef<HTMLDivElement>(null)
  const [arrows, set] = useState({ back: false, next: false })
  const scroll = (delta: number) => {
    const node = list.current
    if (node)
      node.scrollBy({
        left: delta * Math.max(180, node.clientWidth * 0.75),
        behavior: matchMedia('(prefers-reduced-motion:reduce)').matches ? 'instant' : 'smooth',
      })
  }
  const reveal = (target?: HTMLElement) => {
    const node = list.current
    if (!node) return
    const active = target ?? node.querySelector<HTMLElement>('[aria-pressed=true]')
    if (!active) return
    const r = active.getBoundingClientRect(),
      box = node.getBoundingClientRect()
    const delta = r.left < box.left ? r.left - box.left - 4 : r.right > box.right ? r.right - box.right + 4 : 0
    if (delta)
      node.scrollBy({
        left: delta,
        behavior: matchMedia('(prefers-reduced-motion:reduce)').matches ? 'instant' : 'smooth',
      })
  }
  useLayoutEffect(() => {
    const node = list.current
    if (!node) return
    const update = () => {
      const back = node.scrollLeft > 2,
        next = node.scrollWidth - node.clientWidth - node.scrollLeft > 2
      set((old) => (old.back === back && old.next === next ? old : { back, next }))
    }
    const resize = new ResizeObserver(() => {
      update()
      reveal()
    })
    resize.observe(node)
    if (node.parentElement) resize.observe(node.parentElement)
    for (const child of node.children) resize.observe(child)
    node.addEventListener('scroll', update, { passive: true })
    update()
    return () => {
      resize.disconnect()
      node.removeEventListener('scroll', update)
    }
  }, [devices.length])
  useEffect(() => {
    reveal()
  }, [current, devices.length])
  const shift = (e: React.KeyboardEvent<HTMLDivElement>) => {
    if (!['ArrowRight', 'ArrowLeft', 'Home', 'End'].includes(e.key)) return
    e.preventDefault()
    e.stopPropagation()
    const buttons = [...e.currentTarget.querySelectorAll<HTMLButtonElement>('.switch-host')]
    if (!buttons.length) return
    const at = buttons.indexOf(e.target as HTMLButtonElement)
    const to =
      e.key === 'Home'
        ? 0
        : e.key === 'End'
          ? buttons.length - 1
          : (at + buttons.length + (e.key === 'ArrowLeft' ? -1 : 1)) % buttons.length
    buttons[to].focus({ preventScroll: true })
    buttons[to].click()
    reveal(buttons[to])
  }
  return (
    <nav className="device-rail" aria-label={t(connections, 'browseByDevice')} data-local={remotes.length === 0}>
      <div
        className="scope-track"
        data-short={choices.length <= 4}
        data-scroll={arrows.back || arrows.next}
        data-fault={remotes.some((d) => !d.online || d.reverse === 'failed')}
      >
        {(arrows.back || arrows.next) && (
          <IconButton
            disabled={!arrows.back}
            className="rail-nav rail-prev"
            icon={ChevronLeft}
            label={t(connections, 'scrollLeft')}
            size={16}
            onClick={() => scroll(-1)}
          />
        )}
        <div className="scope-list" ref={list} onKeyDown={shift} role="group" aria-label={t(connections, 'browseByDevice')}>
          {remotes.length === 0 ? (
            <button className="local-machine" onClick={() => goTo({ page: 'connection', id: 'local' })}>
              <Platform side="windows" size={17} />
              {devices[0]?.name || local.name}
              <ChevronRight size={14} />
            </button>
          ) : (
            choices.map((device) => (
              <SelectDevice
                key={device?.id || 'all'}
                device={device}
                total={shares.filter((t) => inScope(t, device?.id)).length}
                current={current === (device?.id || '')}
                select={() => switchDevice(device?.id || '')}
              />
            ))
          )}
        </div>
        {(arrows.back || arrows.next) && (
          <IconButton
            disabled={!arrows.next}
            className="rail-nav rail-next"
            icon={ChevronRight}
            label={t(connections, 'scrollRight')}
            size={16}
            onClick={() => scroll(1)}
          />
        )}
      </div>
      <button
        type="button"
        className="rail-manage"
        title={t(connections, 'manageConnections')}
        aria-label={t(connections, 'manageConnections')}
        onClick={() => goTo({ page: 'connection', id: 'all' })}
      >
        <Cable size={17} />
        <span className="long-action">{t(connections, 'manageConnections')}</span>
        <span className="short-action">{t(connections, 'manageShort')}</span>
      </button>
    </nav>
  )
}
