import { createContext, useContext, useState, type ReactNode } from 'react'
import { AnimatePresence, motion } from 'motion/react'
import { Check, WandSparkles } from 'lucide-react'
import type { SessionView } from '../api'
import { Button, Dialog } from '../ui/controls'
import { glide } from './art'
import { useStored } from '../hooks'
import { displayName, shareIdentity } from '../status'
import { useT } from '../i18n'
import { common } from '../i18n/common'
import { activity } from '../i18n/activity'

export const categories = {
  design: {
    hue: 'lime',
    match: /(?:^|[^a-z])(designs?|figma|sketch|artwork|assets|illustrations?)(?:[^a-z]|$)|设计|插画|素材/i,
  },
  docs: {
    hue: 'tangerine',
    match: /(?:^|[^a-z])(docs?|documents?|books?|notes?|writing|wiki|papers?)(?:[^a-z]|$)|文档|文稿|资料|笔记|书稿/i,
  },
  code: {
    hue: 'lilac',
    match:
      /(?:^|[^a-z])(codes?|programming|dev|src|git|github|repos?|source|scripts?)(?:[^a-z]|$)|代码|开发|源码|脚本/i,
  },
  photo: {
    hue: 'sea',
    match:
      /(?:^|[^a-z])(photos?|pictures?|images?|gallery|videos?|camera|dcim|shots?|films?)(?:[^a-z]|$)|照片|摄影|相册|图片|胶片|视频|影像/i,
  },
  archive: {
    hue: 'honey',
    match: /(?:^|[^a-z])(archives?|backups?|zips?|back-up)(?:[^a-z]|$)|备份|归档|存档|档案|压缩/i,
  },
  folder: { hue: 'plain', match: /$^/ },
}
export type Category = keyof typeof categories
type Choice = Category | 'auto'
const keys = Object.keys(categories) as Category[]
const names: Record<Category, keyof typeof activity> = {
  design: 'catDesign',
  docs: 'catDocs',
  code: 'catCode',
  photo: 'catPhoto',
  archive: 'catArchive',
  folder: 'catFolder',
}


// 只用应用可提供的名称与路径做建议。路径从末级向上找，名称和末级目录优先。
export function infer(v: SessionView): Category {
  const left = v.alpha.path.split(/[\\/]/).filter(Boolean).reverse()
  const right = v.beta.path.split(/[\\/]/).filter(Boolean).reverse()
  for (const part of [v.name, left[0], right[0], left[1], right[1]]) {
    if (!part) continue
    const match = keys.find((k) => k !== 'folder' && categories[k].match.test(part))
    if (match) return match
  }
  return 'folder'
}
type MarkPrefs = { kind: (v: SessionView) => Category; pick: (v: SessionView) => void }
const MarkContext = createContext<MarkPrefs>({ kind: infer, pick: () => {} })
export const useMarks = () => useContext(MarkContext)

export function MarksProvider({ children }: { children: ReactNode }) {
  const [choices, setChoices] = useStored<Record<string, Choice>>('directoryMarks', {})
  const [target, pick] = useState<SessionView | null>(null)
  function kind(v: SessionView) {
    const value = choices[shareIdentity(v)]
    return value && value !== 'auto' && keys.includes(value) ? value : infer(v)
  }
  return (
    <MarkContext.Provider value={{ kind, pick }}>
      {children}
      {target && (
        <Chooser
          v={target}
          current={choices[shareIdentity(target)] || 'auto'}
          close={() => pick(null)}
          save={(value) => {
            const next = { ...choices }
            if (value === 'auto') delete next[shareIdentity(target)]
            else next[shareIdentity(target)] = value
            setChoices(next)
            pick(null)
          }}
        />
      )}
    </MarkContext.Provider>
  )
}

// 标识仅表达文件夹用途。卡片、设置和活动列表使用同一份矢量图。
// 每个部件都围绕自己的轴心运动，目录大小和传输状态不会裁掉图形。
const frames: Record<Category, string> = {
  design: '0 0 160 160',
  docs: '0 0 184 126',
  code: '0 0 208 126',
  photo: '0 0 174 122',
  archive: '0 0 164 132',
  folder: '0 0 166 126',
}
const repeat = (n: number) => Array.from({ length: n }, (_, i) => i)
function Design() {
  return (
    <g transform="translate(80 80)">
      <g className="petal-ring">
        {repeat(12).map((i) => (
          <path key={i} transform={`rotate(${30 * i})`} d="M-12-36C-24-62-10-79 1-79C16-79 23-64 13-38Z" />
        ))}
      </g>
      <circle r="53" />
      <g transform="rotate(42)">
        <g className="pen-head">
          <path className="paper-cut" d="M0-49 30 4 20 25H-20L-30 4Z M-22 31H22V42H-22Z" />
          <path d="M-2.2-50H2.2V-5H-2.2Z" />
          <circle cy="-5" r="8" />
        </g>
      </g>
    </g>
  )
}
function Book() {
  return (
    <>
      {[0, 1].map((i) => (
        <g key={i} transform={i ? 'translate(184 0) scale(-1 1)' : undefined}>
          <g className="folios">
            <path d="M89 124C69 112 34 109 2 113V50C40 47 74 63 89 81Z" />
            <path className="sheet outer-leaf" d="M89 116Q60 97 10 97V32Q64 35 89 66Z" />
            <path className="sheet middle-leaf" d="M89 109Q69 90 23 81V16Q65 24 89 58Z" />
            <path className="sheet inner-leaf" d="M89 100Q73 79 43 68V2Q78 15 89 46Z" />
          </g>
        </g>
      ))}
    </>
  )
}
function Program() {
  return (
    <>
      <g className="syntax-left">
        <path d="M49 10 65 26 28 63 65 100 49 116 0 63Z" />
        <path d="M69 35 80 46 64 63 80 80 69 91 42 63Z" />
      </g>
      <path className="syntax-slash" d="M111 1H135L97 125H73Z" />
      <g className="syntax-right">
        <path d="M159 10 143 26 180 63 143 100 159 116 208 63Z" />
        <path d="M139 35 128 46 144 63 128 80 139 91 166 63Z" />
      </g>
    </>
  )
}
function Camera() {
  return (
    <>
      <path className="shutter-button" d="M16 9H43V32H16Z" />
      <path d="M10 21H48L59 2H111L123 21H164Q173 21 173 31V111Q173 120 164 120H10Q1 120 1 111V31Q1 21 10 21Z" />
      <rect className="paper-cut" x="138" y="33" width="22" height="9" rx="2" />
      <g transform="translate(83 67)">
        <circle r="46" className="paper-cut" />
        <circle r="40" />
        <g className="iris">
          <path className="paper-cut iris-hole" d="M-8-14H8L16 0 8 14H-8L-16 0Z" />
          {repeat(6).map((i) => (
            <path
              key={i}
              className="iris-ray"
              transform={`rotate(${i * 60})`}
              d="M-8-14H40"
              fill="none"
              strokeWidth="4.4"
            />
          ))}
        </g>
      </g>
      <circle cx="22" cy="43" r="5" className="paper-cut" />
    </>
  )
}
function Archive() {
  return (
    <g>
      <path d="M10 53 79 83V132L10 101Z M85 83 154 53V101L85 132Z" />
      <path className="paper-cut" d="M24 69 58 84V95L24 80Z M104 91 135 77V82L104 96Z M104 101 123 92V97L104 106Z" />
      <g className="box-top">
        <path d="M1 30 82 0 163 30 82 63Z" />
        <path d="M1 36 79 68V78L1 46Z M85 68 163 36V46L85 78Z" />
        <path className="paper-cut" d="M44 14 56 10 131 43 119 48Z" />
      </g>
    </g>
  )
}
function Folder() {
  return (
    <>
      <path d="M3 107V15Q3 8 11 8H67L84 24H145Q152 24 152 31V108Z" />
      <path className="sheet folder-paper" d="M19 30H137V106H19Z" />
      <path className="sheet folder-front" d="M3 120 16 50Q18 43 24 43H164L151 114Q150 120 143 120Z" />
      <path className="paper-cut" d="M33 62H78L76 72H31Z" />
    </>
  )
}
const icons = { design: Design, docs: Book, code: Program, photo: Camera, archive: Archive, folder: Folder }
export function Emblem({ type }: { type: Category }) {
  const Art = icons[type]
  return (
    <svg className="print" viewBox={frames[type]} aria-hidden="true" focusable="false">
      <Art />
    </svg>
  )
}

export function Cover({ v }: { v: SessionView }) {
  const t = useT()
  const { kind } = useMarks()
  const type = kind(v)
  const label = t(activity, names[type])
  return (
    <div className={'print-stage motif-' + type} title={label}>
      <Emblem type={type} />
      <span className="sr-only">{label}</span>
    </div>
  )
}
function Chooser({
  v,
  current,
  close,
  save,
}: {
  v: SessionView
  current: Choice
  close: () => void
  save: (t: Choice) => void
}) {
  const t = useT()
  const [value, set] = useState<Choice>(current)
  const predicted = infer(v)
  const kind = value === 'auto' ? predicted : value
  const { hue } = categories[kind]
  return (
    <Dialog title={t(activity, 'folderMark')} className="mark-dialog" onClose={close}>
      <div className="dialog-body">
        <div className={'preview-print ' + hue}>
          <div>
            <b className="ellipsis">{displayName(v)}</b>
            <span>{t(activity, names[kind])}</span>
          </div>
          <AnimatePresence mode="popLayout" initial={false}>
            <motion.div
              key={kind}
              className="preview-picture"
              initial={{ x: 45, opacity: 0, rotate: 14 }}
              animate={{ x: 0, opacity: 1, rotate: 0 }}
              exit={{ x: -22, opacity: 0 }}
              transition={glide}
            >
              <Emblem type={kind} />
            </motion.div>
          </AnimatePresence>
        </div>
        <div className="mark-options" role="group" aria-label={t(activity, 'chooseFolderPurpose')}>
          <button type="button" className="auto-mark" aria-pressed={value === 'auto'} onClick={() => set('auto')}>
            <WandSparkles size={16} />
            {t(activity, 'matchByName')}
            <span>{t(activity, names[predicted])}</span>
            {value === 'auto' && <Check size={16} />}
          </button>
          {keys.map((k) => (
            <button
              key={k}
              type="button"
              className={categories[k].hue}
              aria-pressed={value === k}
              onClick={() => set(k)}
            >
              <span className="mark-swatch">
                <Emblem type={k} />
              </span>
              {t(activity, names[k])}
            </button>
          ))}
        </div>
      </div>
      <div className="dialog-foot">
        <Button kind="ghost" onClick={close}>
          {t(common, 'cancel')}
        </Button>
        <Button kind="primary" disabled={current === value} onClick={() => save(value)}>
          {t(activity, 'apply')}
        </Button>
      </div>
    </Dialog>
  )
}
