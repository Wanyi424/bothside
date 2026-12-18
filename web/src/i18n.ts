import { useSyncExternalStore } from 'react'

// 界面语言：中文或英文。保存在浏览器里，并用 Cookie 告诉后台，后台据此给出同步状态、操作步骤等说明文字。
export type Locale = 'zh' | 'en'
// 每条文案是 [中文, 英文]。英文需要区分单复数时写成 "one | other"，按参数 n 选择。
export type Pair = readonly [zh: string, en: string]
export type Dict = Record<string, Pair>
export const define = <D extends Dict>(d: D): D => d

const KEY = 'bothside.locale'
const COOKIE = 'bothside_lang'

const listeners = new Set<() => void>()

function read(): Locale {
  try {
    const v = window.localStorage.getItem(KEY)
    if (v === 'zh' || v === 'en') return v
  } catch {
    // 浏览器不允许读取时按浏览器语言决定。
  }
  return navigator.language.toLowerCase().startsWith('en') ? 'en' : 'zh'
}

let locale = read()

function apply() {
  document.documentElement.lang = locale === 'en' ? 'en' : 'zh-CN'
  // 离线 HTML 直接从内存读取语言，只有服务端接口需要 Cookie。
  if (location.protocol !== 'file:' && !document.cookie.split('; ').includes(`${COOKIE}=${locale}`)) {
    document.cookie = `${COOKIE}=${locale}; path=/; max-age=31536000; samesite=strict`
  }
  listeners.forEach((l) => l())
}

apply()

export function getLocale(): Locale {
  return locale
}

export function setLocale(next: Locale) {
  if (next === locale) return
  locale = next
  try {
    window.localStorage.setItem(KEY, next)
  } catch {
    // 浏览器不允许保存时只在本次有效。
  }
  apply()
}

export function useLocale(): Locale {
  return useSyncExternalStore((l) => {
    listeners.add(l)
    return () => {
      listeners.delete(l)
    }
  }, () => locale)
}

type Args = Record<string, string | number>

function render(pair: Pair, args?: Args): string {
  let s = pair[locale === 'en' ? 1 : 0]
  if (locale === 'en') {
    const forms = s.split(' | ')
    if (forms.length === 2) s = forms[(args?.n ?? 1) === 1 ? 0 : 1]
  }
  return args ? s.replace(/\{(\w+)\}/g, (m, k) => (k in args ? String(args[k]) : m)) : s
}

// tr 按当前语言取词，用在组件之外（状态换算、格式化等）。组件里用 useT()，切换语言时会重新渲染。
export function tr<D extends Dict, K extends keyof D & string>(dict: D, key: K, args?: Args): string {
  return render(dict[key], args)
}

export type Translate = typeof tr

// useT 和 tr 相同，并且订阅语言变化。
export function useT(): Translate {
  useLocale()
  return tr
}
