import { useEffect, useRef, useState } from 'react'
import { AnimatePresence, motion } from 'motion/react'
import { ArrowRight, ArrowUp, ArrowUpRight, ChevronDown, Pause, Play, Search, X } from 'lucide-react'
import type { SessionView } from '../api'
import { baseName, formatClock } from '../format'
import { displayName } from '../status'
import { direction, percentage, sameFile } from '../transfers'
import { IconButton, Platform } from '../ui/controls'
import { Reels, spring } from './art'
import { FileMark, FilePaths, fileKey, isCurrent, sizeText } from './FileFeed'
import { pct, type TransferGroup } from './tasks'
import { useShareActions } from './shareActions'
import { useT } from '../i18n'
import { settings } from '../i18n/settings'

export function Transfer({ v, batch, jump }: { v: SessionView; batch: TransferGroup; jump: () => void }) {
  const t = useT()
  const { stage, receiver, rows } = batch
  const { from, to } = direction(v, receiver)
  const { quick, busy } = useShareActions(v)
  const [searching, showSearch] = useState(false)
  const [query, setQuery] = useState('')
  const [active, choose] = useState('')
  const [held, freeze] = useState<typeof rows | null>(null)
  const scroll = useRef<HTMLDivElement>(null)
  const amount = stage ? pct(stage) : 0
  const follow = () => {
    freeze(null)
    choose('')
    if (scroll.current) scroll.current.scrollTop = 0
  }
  useEffect(follow, [query])
  const visible = held ?? rows
  const term = query.trim().toLowerCase()
  const matches = term ? visible.filter((r) => r.path.toLowerCase().includes(term)) : visible
  const fresh = held ? rows.reduce((n, r) => (held.some((h) => sameFile(r, h)) ? n : n + 1), 0) : 0
  return (
    <div className="jr-batch">
      <section className="jr-receipt jr-transfer" data-pause={v.paused}>
        <div className="jr-receipt-top">
          <span className="jr-transfer-dir">
            <Platform side={from.os} size={14} />
            {from.label}
            <ArrowRight size={15} />
            <Platform side={to.os} size={14} />
            {to.label}
          </span>
          {(stage || v.paused) && (
            <button
              type="button"
              className="jr-ink-button"
              disabled={busy}
              onClick={() => quick(v.paused ? 'resume' : 'pause')}
            >
              {v.paused ? <Play size={13} fill="currentColor" /> : <Pause size={13} fill="currentColor" />}
              {t(settings, v.paused ? 'resume' : 'pause')}
            </button>
          )}
        </div>
        <button type="button" title={t(settings, 'viewFolder')} className="jr-name" onClick={jump}>
          <span className="ellipsis">{displayName(v)}</span>
          <ArrowUpRight size={20} />
        </button>
        {stage && stage.expectedFiles > 0 ? (
          <>
            <div
              className="jr-ticks"
              role="progressbar"
              aria-label={t(settings, 'transferProgress')}
              aria-valuenow={amount}
              aria-valuemax={100}
              aria-valuemin={0}
            >
              {Array.from({ length: 64 }, (_, i) => (
                <i
                  key={i}
                  data-active={i < Math.floor((stage.receivedFiles * 64) / stage.expectedFiles)}
                  data-tip={i === Math.floor((stage.receivedFiles * 64) / stage.expectedFiles)}
                  style={{ animationDelay: i * 0.006 + 's' }}
                />
              ))}
            </div>
            <div className="jr-receipt-base">
              <span>
                {t(settings, 'received', { a: stage.receivedFiles, b: stage.expectedFiles, n: stage.expectedFiles })}
              </span>
              <b>
                <Reels value={amount} />%
              </b>
            </div>
          </>
        ) : (
          <p>{v.stateText}</p>
        )}
      </section>
      <div className="jr-file-tabs">
        {searching ? (
          <div className="jr-field jr-file-query">
            <Search size={16} />
            <input
              autoFocus
              aria-label={t(settings, 'filterFiles')}
              placeholder={t(settings, 'searchFilesHint')}
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Escape') {
                  e.preventDefault()
                  e.stopPropagation()
                  showSearch(false)
                  setQuery('')
                }
              }}
            />
            <IconButton
              icon={X}
              size={15}
              label={t(settings, 'clearFileSearch')}
              onClick={() => {
                setQuery('')
                showSearch(false)
              }}
            />
          </div>
        ) : (
          <>
            <strong>
              {t(settings, 'pageRecords')} <span>{rows.length}</span>
            </strong>
            <IconButton icon={Search} label={t(settings, 'searchFiles')} onClick={() => showSearch(true)} size={17} />
          </>
        )}
      </div>
      <div className="jr-queue-box">
        <div
          className="jr-queue"
          ref={scroll}
          aria-label={t(settings, 'pageRecordsAria')}
          onMouseEnter={() => freeze(rows)}
          onMouseLeave={() => {
            if (!active && !scroll.current?.scrollTop) freeze(null)
          }}
          onScroll={(e) => {
            if (e.currentTarget.scrollTop > 20 && !held) freeze(rows)
          }}
        >
          {!matches.length && (
            <div className="jr-empty">{query ? t(settings, 'noMatch') : t(settings, 'waitingPath')}</div>
          )}
          <AnimatePresence initial={false} mode="popLayout">
            {matches.map((item) => {
              const key = fileKey(item),
                open = active === key
              const f = held ? (rows.find((row) => sameFile(row, item)) ?? item) : item
              const live = isCurrent(v, f)
              const size = sizeText(f, live)
              return (
                <motion.div
                  key={key}
                  className="jr-file"
                  layout="position"
                  initial={{ opacity: 0, y: -10 }}
                  animate={{ opacity: 1, y: 0 }}
                  transition={{ opacity: { duration: 0.2 }, layout: spring, y: spring }}
                >
                  <button
                    type="button"
                    aria-expanded={open}
                    className="jr-entry"
                    onClick={() => {
                      choose(open ? '' : key)
                      if (!held) freeze(rows)
                      if (open && scroll.current?.scrollTop === 0) freeze(null)
                    }}
                  >
                    <FileMark path={f.path} />
                    <span className="ellipsis" title={f.path}>
                      {baseName(f.path)}
                    </span>
                    <small title={size}>{size}</small>
                    <time>
                      {live
                        ? f.expectedSize
                          ? percentage(f.receivedSize, f.expectedSize) + '%'
                          : t(settings, 'receiving')
                        : formatClock(f.seen)}
                    </time>
                    <ChevronDown size={14} />
                  </button>
                  <div className="reveal" data-open={open} inert={!open}>
                    <div>
                      <FilePaths v={v} path={f.path} />
                    </div>
                  </div>
                </motion.div>
              )
            })}
          </AnimatePresence>
        </div>
        {!!fresh && (
          <button type="button" className="jr-jump" onClick={follow}>
            <ArrowUp size={14} />
            {t(settings, 'newFiles', { n: fresh })}
          </button>
        )}
      </div>
    </div>
  )
}
