import { useState } from 'react'
import { AnimatePresence, motion } from 'motion/react'
import {
  ArrowRight,
  ChevronRight,
  Clock3,
  FileArchive,
  FileCode2,
  FileImage,
  FileSpreadsheet,
  FileText,
  PenTool,
  LoaderCircle,
} from 'lucide-react'
import type { SessionView } from '../api'
import { baseName, formatAgo, formatSize, formatTime } from '../format'
import { useNow } from '../hooks'
import { direction, fullPath, percentage, sameFile, type FileEvent } from '../transfers'
import { Copy, Dialog, Platform } from '../ui/controls'
import { useT } from '../i18n'
import { activity } from '../i18n/activity'
import { glide, spring } from './art'

export function FileMark({ path }: { path: string }) {
  const ext = path.slice(path.lastIndexOf('.') + 1).toLowerCase()
  const kind =
    ext === 'fig'
      ? 'fig'
      : ext === 'xlsx'
        ? 'sheet'
        : ext === 'zip'
          ? 'pack'
          : ['tsx', 'css', 'go', 'json', 'ts'].includes(ext || '')
            ? 'code'
            : ['png', 'jpg', 'jpeg', 'svg', 'webp', 'raw'].includes(ext || '')
              ? 'image'
              : 'doc'
  const Mark = {
    fig: PenTool,
    code: FileCode2,
    sheet: FileSpreadsheet,
    pack: FileArchive,
    image: FileImage,
    doc: FileText,
  }[kind]
  return (
    <span className={'file-glyph ' + kind}>
      <Mark size={17} />
    </span>
  )
}

export function FilePaths({ v, path }: { v: SessionView; path: string }) {
  const t = useT()
  return (
    <>
      {[v.alpha, v.beta].map((side, i) => {
        const full = fullPath(side.path, path)
        return (
          <div className="file-location" key={i}>
            <Platform side={side.os} />
            <code>{full}</code>
            <Copy value={full} label={t(activity, 'copyPath', { name: side.label })} />
          </div>
        )
      })}
    </>
  )
}

export const isCurrent = (v: SessionView, f: FileEvent) => v[f.receiver].staging?.path === f.path
export const fileKey = (f: FileEvent) => f.receiver + ':' + f.path
export function sizeText(f: FileEvent, live: boolean) {
  if (!f.expectedSize) return f.receivedSize ? formatSize(f.receivedSize) : '—'
  return (live ? formatSize(f.receivedSize) + ' / ' : '') + formatSize(f.expectedSize)
}

function FileInfo({ v, file, close }: { v: SessionView; file: FileEvent; close: () => void }) {
  const t = useT()
  const live = isCurrent(v, file)
  const { from, to } = direction(v, file.receiver)
  return (
    <Dialog
      title={
        <>
          <FileMark path={file.path} />
          <span>{baseName(file.path)}</span>
        </>
      }
      onClose={close}
      className="file-sheet"
    >
      <div className="dialog-body">
        <div className="file-summary">
          <span>
            {live ? <LoaderCircle className="spin" size={15} /> : <Clock3 size={15} />}
            {live ? t(activity, 'receiving') : formatTime(file.seen)}
          </span>
          <span>
            {from.label} <ArrowRight size={14} /> {to.label}
          </span>
          <span>{sizeText(file, live)}</span>
        </div>
        <FilePaths v={v} path={file.path} />
      </div>
    </Dialog>
  )
}

export function Recent({ v, rows, more }: { v: SessionView; rows: FileEvent[]; more: boolean }) {
  const t = useT()
  const [file, setFile] = useState<FileEvent | null>(null)
  const [held, hold] = useState<FileEvent[] | null>(null)
  const now = useNow(!!rows.length, 5000)
  const visible = held ?? rows
  if (!visible.length)
    return (
      <div className="empty-feed">
        <Clock3 size={20} />
        <span>{t(activity, 'noTransfers')}</span>
      </div>
    )
  return (
    <div
      className="recent"
      onMouseEnter={() => hold(rows)}
      onMouseLeave={() => hold(null)}
      onFocus={() => hold(rows)}
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget)) hold(null)
      }}
    >
      <AnimatePresence initial={false} mode="popLayout">
        {(more ? visible : visible.slice(0, 4)).map((item) => {
          const f = held ? (rows.find((r) => sameFile(r, item)) ?? item) : item
          const { from, to } = direction(v, f.receiver)
          const live = isCurrent(v, f)
          return (
            <motion.button
              layout="position"
              transition={{ layout: spring, opacity: { duration: 0.2 }, y: glide }}
              type="button"
              className={'file-line ' + (live ? 'latest' : '')}
              key={fileKey(f)}
              initial={{ opacity: 0, y: -12 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, y: 8 }}
              onClick={() => setFile(f)}
            >
              <FileMark path={f.path} />
              <span className="file-title ellipsis" title={f.path}>
                {baseName(f.path)}
              </span>
              <span className="file-direction" aria-label={t(activity, 'fromTo', { from: from.label, to: to.label })}>
                <Platform size={13} side={from.os} />
                <ArrowRight size={13} />
                <Platform size={13} side={to.os} />
              </span>
              <span className="file-size">{sizeText(f, false)}</span>
              <time title={live ? sizeText(f, true) : formatTime(f.seen)}>
                {live
                  ? f.expectedSize
                    ? percentage(f.receivedSize, f.expectedSize) + '%'
                    : t(activity, 'receivingShort')
                  : formatAgo(f.seen, now)}
              </time>
              <ChevronRight size={14} />
            </motion.button>
          )
        })}
      </AnimatePresence>
      {file && (
        <FileInfo
          v={v}
          file={rows.find((r) => sameFile(r, file)) ?? file}
          close={() => {
            setFile(null)
            hold(null)
          }}
        />
      )}
    </div>
  )
}
