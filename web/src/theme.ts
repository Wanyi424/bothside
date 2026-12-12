import { useSyncExternalStore } from 'react'

// 外观：跟随系统、浅色、深色。保存在浏览器里，Windows 和 Mac 上可以各自选择。
// 页面打开前 index.html 里的小脚本已经按保存的选择设置好，避免先闪一下浅色。
export type ThemePref = 'system' | 'light' | 'dark'

const KEY = 'bothside.theme'
const media = window.matchMedia('(prefers-color-scheme: dark)')
const listeners = new Set<() => void>()

function read(): ThemePref {
  try {
    const v = window.localStorage.getItem(KEY)
    return v === 'light' || v === 'dark' ? v : 'system'
  } catch {
    return 'system'
  }
}

let pref = read()
let resolved: 'light' | 'dark' = 'light'

function apply() {
  resolved = pref === 'dark' || (pref === 'system' && media.matches) ? 'dark' : 'light'
  document.documentElement.dataset.theme = resolved
  listeners.forEach((l) => l())
}

apply()
// 跟随系统时，系统切换深浅色后页面立即跟着变。
media.addEventListener('change', apply)

export function setTheme(next: ThemePref) {
  pref = next
  try {
    if (next === 'system') window.localStorage.removeItem(KEY)
    else window.localStorage.setItem(KEY, next)
  } catch {
    // 浏览器不允许保存时只在本次有效。
  }
  // 切换时整页颜色平滑过渡（平时不加过渡，避免影响其他动画）。
  document.documentElement.classList.add('theme-fading')
  window.setTimeout(() => document.documentElement.classList.remove('theme-fading'), 400)
  apply()
}

const subscribe = (l: () => void) => {
  listeners.add(l)
  return () => listeners.delete(l)
}

export function useTheme(): ThemePref {
  return useSyncExternalStore(subscribe, () => pref)
}

export function useResolvedTheme(): 'light' | 'dark' {
  return useSyncExternalStore(subscribe, () => resolved)
}
