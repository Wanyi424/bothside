import { useEffect } from 'react'

// 只给当前滚动或悬停的区域绘制滑块。滚轮、触摸、键盘仍由原滚动容器处理。
const areas =
  '.dialog-body,.menu,.dir-scroll,.rules-inner,.jr-sidebar,.jr-content,.jr-output,.jr-queue,.connection-list,.connection-panel,.pile,.composer.dialog.wide'
const hitWidth = 14
const inset = 4

function bounds(el: HTMLElement) {
  if (el === document.documentElement) return { top: 0, right: innerWidth }
  const rect = el.getBoundingClientRect()
  return { top: rect.top + el.clientTop, right: rect.left + el.clientLeft + el.clientWidth }
}

function edgeTarget(e: PointerEvent) {
  if (e.pointerType === 'touch' || !(e.target instanceof Element)) return null
  let el = e.target.closest<HTMLElement>(areas)
  while (el) {
    const { right, top } = bounds(el)
    if (
      e.clientX >= right - hitWidth &&
      e.clientX <= right &&
      e.clientY >= top &&
      e.clientY < top + el.clientHeight &&
      el.scrollHeight > el.clientHeight &&
      /auto|scroll/.test(getComputedStyle(el).overflowY)
    )
      return el
    el = el.parentElement?.closest<HTMLElement>(areas) ?? null
  }
  const root = document.documentElement
  return e.clientX >= innerWidth - hitWidth &&
    root.scrollHeight > innerHeight &&
    !document.querySelector('dialog[open]')
    ? root
    : null
}

export function PageScrollbar() {
  useEffect(() => {
    const bar = document.createElement('div')
    bar.className = 'page-scrollbar'
    bar.setAttribute('aria-hidden', 'true')
    const thumb = document.createElement('div')
    thumb.className = 'page-scrollbar__thumb'
    bar.append(thumb)

    let area: HTMLElement | null = null
    let timer = 0
    let drag: { pointer: number; y: number; start: number; ratio: number } | null = null

    function hide() {
      if (!drag && !bar.classList.contains('is-hovered')) {
        bar.classList.remove('is-active')
        observer.disconnect()
        area = null
      }
    }
    function fadeLater() {
      clearTimeout(timer)
      timer = window.setTimeout(hide, 900)
    }
    function measure() {
      if (!area) return
      const range = area.scrollHeight - area.clientHeight
      const height = area.clientHeight - 2 * inset
      if (!area.isConnected || range <= 0 || height <= 0) {
        bar.classList.remove('is-hovered')
        hide()
        return
      }
      const { top, right } = bounds(area)
      // dialog 进场时会平移和缩放，按弹窗自身坐标定位，避免重复计算偏移。
      const dialog = bar.closest('dialog')
      const box = dialog?.getBoundingClientRect()
      const scale = dialog && box ? box.width / dialog.offsetWidth || 1 : 1
      const size = Math.min(height, Math.max(36, (height * area.clientHeight) / area.scrollHeight))
      const travel = height - size
      const offset = Math.max(0, Math.min(travel, (area.scrollTop * travel) / range))
      if (dialog && box) {
        const rect = area.getBoundingClientRect()
        bar.style.top =
          (rect.top - box.top) / scale + area.clientTop - dialog.clientTop + dialog.scrollTop + inset + 'px'
        bar.style.left =
          (rect.left - box.left) / scale + area.clientLeft + area.clientWidth - dialog.clientLeft - hitWidth + 'px'
      } else {
        bar.style.top = top + inset + 'px'
        bar.style.left = right - hitWidth + 'px'
      }
      bar.style.height = height + 'px'
      thumb.style.height = size + 'px'
      thumb.style.transform = 'translateY(' + offset + 'px)'
      return { range, travel: travel * scale, y: top + (inset + offset) * scale, size: size * scale }
    }
    const observer = new ResizeObserver(measure)
    function show(el: HTMLElement) {
      if (area !== el) {
        observer.disconnect()
        area = el
        // 原生 dialog 在顶层，滑块也必须在该层中。
        const parent = el.closest('dialog') ?? document.body
        if (bar.parentElement !== parent) parent.append(bar)
        bar.classList.toggle('dark-theme', el.matches('.jr-output'))
        bar.classList.remove('is-hovered')
        observer.observe(el)
        if (el === document.documentElement) observer.observe(document.body)
        else if (el.childElementCount === 1) observer.observe(el.firstElementChild!)
      }
      const metrics = measure()
      if (metrics) bar.classList.add('is-active')
      return metrics
    }
    function scroll(e: Event) {
      const el = e.target === document ? document.documentElement : e.target
      if (!(el instanceof HTMLElement) || (el !== document.documentElement && !el.matches(areas))) return
      if (drag && el !== area) return
      if (el.scrollHeight > el.clientHeight && show(el)) fadeLater()
    }
    function leave() {
      if (bar.classList.contains('is-hovered')) {
        bar.classList.remove('is-hovered')
        fadeLater()
      }
    }
    function move(e: PointerEvent) {
      if (drag && area) {
        if (drag.pointer === e.pointerId) area.scrollTop = drag.start + (e.clientY - drag.y) * drag.ratio
        return
      }
      const el = edgeTarget(e)
      if (!el) return leave()
      if (el === area && bar.classList.contains('is-hovered')) return
      if (show(el)) bar.classList.add('is-hovered')
    }
    function down(e: PointerEvent) {
      if (e.button !== 0 || drag) return
      const el = edgeTarget(e)
      if (!el) return
      const m = show(el)
      if (!m) return
      e.preventDefault()
      e.stopPropagation()
      bar.setPointerCapture(e.pointerId)
      if (e.clientY >= m.y && e.clientY <= m.y + m.size && m.travel > 0) {
        drag = { pointer: e.pointerId, y: e.clientY, start: el.scrollTop, ratio: m.range / m.travel }
        bar.classList.add('is-dragging')
      } else {
        el.scrollBy({
          top: (e.clientY < m.y ? -1 : 1) * el.clientHeight * 0.9,
          behavior: matchMedia('(prefers-reduced-motion:reduce)').matches ? 'instant' : 'smooth',
        })
      }
    }
    function end() {
      drag = null
      bar.classList.remove('is-dragging', 'is-hovered')
      fadeLater()
    }
    bar.addEventListener('lostpointercapture', end)
    document.addEventListener('scroll', scroll, true)
    document.addEventListener('pointermove', move, { passive: true })
    document.addEventListener('pointerdown', down, true)
    document.addEventListener('pointerleave', leave)
    window.addEventListener('resize', measure)
    return () => {
      clearTimeout(timer)
      observer.disconnect()
      bar.removeEventListener('lostpointercapture', end)
      bar.remove()
      document.removeEventListener('scroll', scroll, true)
      document.removeEventListener('pointermove', move)
      document.removeEventListener('pointerdown', down, true)
      document.removeEventListener('pointerleave', leave)
      window.removeEventListener('resize', measure)
    }
  }, [])
  return null
}
