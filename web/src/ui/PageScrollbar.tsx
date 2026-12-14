import { useEffect, useRef, useState } from 'react'

// PageScrollbar 是整个页面的滚动条。浏览器自带的滚动条占宽度：内容一会儿高于窗口、一会儿不够高时，
// 它出现又消失，整页宽度跟着变，看起来在抖。这里把自带的藏起来（见 base.css），换成浮在页面右边缘、
// 不占宽度的细滚动条：平时隐藏，滚动或鼠标移到右边缘时出现；可以拖动，点轨道翻一页。
const MIN_THUMB = 36
const HIDE_AFTER = 900

export function PageScrollbar() {
  const [m, setM] = useState({ visible: false, top: 0, height: 0 })
  const [active, setActive] = useState(false) // 正在滚动或悬停，显示出来
  const [dragging, setDragging] = useState(false)
  const track = useRef<HTMLDivElement>(null)
  const hideTimer = useRef<number | undefined>(undefined)
  const hovering = useRef(false)

  useEffect(() => {
    const measure = () => {
      const doc = document.documentElement
      const view = window.innerHeight
      const total = doc.scrollHeight
      const trackH = track.current?.clientHeight ?? view
      if (total <= view + 1) {
        setM((p) => (p.visible ? { visible: false, top: 0, height: 0 } : p))
        return
      }
      const height = Math.max(MIN_THUMB, (view / total) * trackH)
      const top = (window.scrollY / (total - view)) * (trackH - height)
      setM({ visible: true, top, height })
    }
    const onScroll = () => {
      measure()
      setActive(true)
      window.clearTimeout(hideTimer.current)
      hideTimer.current = window.setTimeout(() => {
        if (!hovering.current) setActive(false)
      }, HIDE_AFTER)
    }
    measure()
    const ro = new ResizeObserver(measure)
    ro.observe(document.documentElement)
    const root = document.getElementById('root')
    if (root) ro.observe(root)
    window.addEventListener('scroll', onScroll, { passive: true })
    window.addEventListener('resize', measure)
    return () => {
      ro.disconnect()
      window.removeEventListener('scroll', onScroll)
      window.removeEventListener('resize', measure)
      window.clearTimeout(hideTimer.current)
    }
  }, [])

  // 拖动滑块：按滑块移动的距离换算成页面滚动距离。
  const startDrag = (e: React.PointerEvent<HTMLDivElement>) => {
    e.preventDefault()
    e.stopPropagation()
    const startY = e.clientY
    const startScroll = window.scrollY
    const doc = document.documentElement
    const trackH = track.current?.clientHeight ?? window.innerHeight
    const ratio = (doc.scrollHeight - window.innerHeight) / Math.max(1, trackH - m.height)
    setDragging(true)
    const move = (ev: PointerEvent) => window.scrollTo({ top: startScroll + (ev.clientY - startY) * ratio })
    const up = () => {
      setDragging(false)
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
      window.removeEventListener('pointercancel', up)
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
    window.addEventListener('pointercancel', up)
  }

  // 点轨道空白处：朝那个方向翻一页。
  const pageJump = (e: React.MouseEvent<HTMLDivElement>) => {
    const rect = e.currentTarget.getBoundingClientRect()
    const y = e.clientY - rect.top
    const dir = y < m.top ? -1 : 1
    window.scrollBy({
      top: dir * window.innerHeight * 0.9,
      behavior: matchMedia('(prefers-reduced-motion:reduce)').matches ? 'instant' : 'smooth',
    })
  }

  if (!m.visible) return null
  return (
    <div
      ref={track}
      className={`page-scrollbar ${active || dragging ? 'is-active' : ''} ${dragging ? 'is-dragging' : ''}`}
      aria-hidden="true"
      onMouseEnter={() => {
        hovering.current = true
        setActive(true)
      }}
      onMouseLeave={() => {
        hovering.current = false
        if (!dragging) setActive(false)
      }}
      onMouseDown={pageJump}
    >
      <div
        className="page-scrollbar__thumb"
        style={{ height: m.height, transform: `translateY(${m.top}px)` }}
        onPointerDown={startDrag}
        onMouseDown={(e) => e.stopPropagation()}
      />
    </div>
  )
}
