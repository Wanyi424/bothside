import { useMemo, useState, type CSSProperties, type PointerEvent } from 'react'
import { AnimatePresence, motion } from 'motion/react'
import type { SessionView } from '../api'
import { conflictCount, problemCount, shareStatus } from '../status'
import { baseName } from '../format'
import { batches, progress } from '../transfers'
import { useUI } from '../panel'
import { shareKey } from '../status'
import { useT } from '../i18n'
import { connections } from '../i18n/connections'
import { Reels, glide } from './art'

const indices = Array.from({ length: 256 }, (_, i) => i)
const pauseMask = (x: number, y: number) =>
  (x >= 12 && x < 15 && y > 0 && y < 7) || (x >= 17 && x < 20 && y > 0 && y < 7)
function raster(x: number, y: number, type: string) {
  if (type === 'paused') return pauseMask(x, y)
  if (type === 'warning' || type === 'error') {
    const offset = Math.abs(x - 15.5)
    return (
      Math.abs(offset - (3.5 - Math.abs(y - 3.5) + 2.6)) < 1.15 ||
      Math.abs(offset - (3.5 - Math.abs(y - 3.5) + 8.1)) < 1.1
    )
  }
  if (type === 'pending') return (y === 3 || y === 4) && Math.abs(x - 15.5) > 2
  if (type === 'active') return true
  const left = x >= 11 && x <= 15 && Math.abs(y - (x - 9.5)) < 1
  const right = x >= 15 && x <= 21 && Math.abs(y - (20.5 - x)) < 1
  return left || right || ((x < 7 || x > 24) && (y === 3 || y === 4))
}

// 256 个光点按批次比例点亮。悬停显示当前路径，点击查看真实传输详情。
function Pixels({ v, received, total }: { v: SessionView; received: number; total: number }) {
  const { openActivity } = useUI()
  const t = useT()
  const [focus, setFocus] = useState<number | null>(null)
  const count = Math.min(256, Math.floor((received * 256) / total))
  const current = batches(v).find((b) => b.path)
  const hover = (e: PointerEvent<HTMLButtonElement>) => {
    if (e.pointerType === 'touch') return
    const b = e.currentTarget.getBoundingClientRect()
    const x = Math.min(31, Math.max(0, Math.floor(((e.clientX - b.x) / b.width) * 32)))
    const y = Math.min(7, Math.max(0, Math.floor(((e.clientY - b.y) / b.height) * 8)))
    setFocus(x * 8 + y)
  }
  const x = focus === null ? 0 : Math.floor(focus / 8),
    y = focus === null ? 0 : focus % 8
  return (
    <div className="grid-tool">
      <button
        type="button"
        className="matrix pixel-input"
        aria-label={t(connections, 'viewTransfers', { a: received, b: total, n: total })}
        onPointerMove={hover}
        onFocus={(e) => {
          if (e.target.matches(':focus-visible')) setFocus(Math.min(255, count))
        }}
        onBlur={() => setFocus(null)}
        onPointerLeave={() => setFocus(null)}
        onKeyDown={(e) => {
          if (e.key === 'Escape') setFocus(null)
        }}
        onClick={() => {
          setFocus(null)
          openActivity('share:' + shareKey(v))
        }}
      >
        {indices.map((i) => {
          const dist = focus !== null ? Math.hypot(x - Math.floor(i / 8), y - (i % 8)) : 10
          return (
            <span
              key={i}
              data-on={i < count}
              data-now={!v.paused && i === count}
              data-over={i === focus}
              data-near={dist < 1.55}
              aria-hidden="true"
            />
          )
        })}
      </button>
      <AnimatePresence>
        {focus !== null && (
          <motion.div
            key="peek"
            className="pixel-tip"
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.16 }}
            exit={{ opacity: 0, y: 4 }}
            style={{ left: Math.min(75, Math.max(25, ((x + 0.5) / 32) * 100)) + '%' }}
          >
            <b className="ellipsis">{current?.path ? baseName(current.path) : t(connections, 'transferProgress')}</b>
            <small>
              {received} / {total} · {t(connections, 'viewTransfersLabel')}
            </small>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  )
}

export function Matrix({ v }: { v: SessionView }) {
  const t = useT()
  const state = shareStatus(v)
  const c = conflictCount(v) + problemCount(v)
  const total = progress(v)
  const percent = total?.percent ?? null
  const tile = state.kind
  const metric = percent !== null ? percent : c || null
  const mode = percent !== null ? 'transfer' : c ? 'issue' : tile
  const words = t(
    connections,
    tile === 'paused'
      ? 'paused'
      : tile === 'ok'
        ? 'synced'
        : tile === 'active'
          ? 'syncing'
          : tile === 'pending'
            ? v.rawStatus === 'daemon-stopped'
              ? 'serviceStopped'
              : v.state === 'disconnected'
                ? 'notConnected'
                : v.state === 'unknown'
                  ? 'unknownState'
                  : 'connecting'
            : v.missing
              ? 'needsRebuild'
              : 'interrupted',
  )
  const rasterDots = useMemo(
    () =>
      indices.map((i) => (
        <span
          key={i}
          data-on={raster(Math.floor(i / 8), i % 8, tile)}
          aria-hidden="true"
          style={{ '--phase': Math.abs(Math.floor(i / 8) - 15.5) * 0.036 + 's' } as CSSProperties}
        />
      )),
    [tile],
  )
  return (
    <div className={'readout ' + mode + (v.paused ? ' is-paused' : '')}>
      <div className="large-reading" data-wide={c > 999}>
        <AnimatePresence initial={false} mode="popLayout">
          <motion.div
            key={mode}
            className="reading-line"
            initial={{ opacity: 0, y: 22, filter: 'blur(6px)' }}
            animate={{ opacity: 1, y: 0, filter: 'blur(0px)' }}
            exit={{ opacity: 0, y: -18, filter: 'blur(4px)' }}
            transition={{ ...glide, duration: 0.36 }}
          >
            {metric !== null ? (
              <>
                <Reels value={metric} />
                <span className={mode === 'issue' ? 'unit issue-unit' : 'unit'}>
                  {mode === 'issue'
                    ? t(
                        connections,
                        conflictCount(v) && problemCount(v)
                          ? 'needsAttention'
                          : conflictCount(v)
                            ? 'conflictUnit'
                            : 'problemUnit',
                        { n: metric },
                      )
                    : '%'}
                </span>
              </>
            ) : (
              <span className="reading-label">{words}</span>
            )}
          </motion.div>
        </AnimatePresence>
      </div>
      {total ? (
        <Pixels v={v} received={total.received} total={total.total} />
      ) : (
        <div className={'matrix pixel-symbol ' + tile} aria-hidden="true">
          {rasterDots}
        </div>
      )}
    </div>
  )
}
