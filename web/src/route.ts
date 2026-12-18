import { useEffect, useState } from 'react'

// 页面地址用 # 后面的部分，比如 #/share/sync_xxx。刷新页面后仍停留在当前页。
export type Route =
  | { page: 'sync'; device?: string }
  | { page: 'share'; id: string; device?: string }
  | { page: 'connection'; id?: string }
  | { page: 'settings' }
  | { page: 'setup' }

export function parseRoute(hash: string): Route {
  const parts = hash
    .replace(/^#\/?/, '')
    .split('/')
    .map((part) => {
      try {
        return decodeURIComponent(part)
      } catch {
        return part
      }
    })
  const device = parts[0] === 'device' ? parts[1] : undefined
  if (device) parts.splice(0, 2)
  switch (parts[0]) {
    case 'share':
      return parts[1] ? { page: 'share', id: parts[1], device } : { page: 'sync', device }
    case 'connection':
      return { page: 'connection', id: parts[1] }
    case 'settings':
      return { page: 'settings' }
    case 'setup':
      return { page: 'setup' }
    default:
      return { page: 'sync', device }
  }
}

export function href(route: Route): string {
  const prefix = 'device' in route && route.device ? '#/device/' + encodeURIComponent(route.device) + '/' : '#/'
  switch (route.page) {
    case 'connection':
      return route.id ? '#/connection/' + encodeURIComponent(route.id) : '#/connection'
    case 'share':
      return prefix + 'share/' + encodeURIComponent(route.id)
    case 'sync':
      return prefix
    default:
      return `#/${route.page}`
  }
}

export function goTo(route: Route, replace = false) {
  if (replace) {
    window.history.replaceState(null, '', href(route))
    window.dispatchEvent(new HashChangeEvent('hashchange'))
  } else if (route.page === 'connection' || route.page === 'settings') {
    window.history.pushState({ fromDesk: true }, '', href(route))
    window.dispatchEvent(new HashChangeEvent('hashchange'))
  } else {
    window.location.hash = href(route)
  }
}

export function hasRoute(): boolean {
  return window.location.hash.replace(/^#\/?/, '') !== ''
}

export function useRoute(): Route {
  const [route, setRoute] = useState(() => parseRoute(window.location.hash))
  useEffect(() => {
    const onChange = () => {
      const next = parseRoute(window.location.hash)
      setRoute(next)
      if (next.page === 'setup' || !hasRoute()) window.scrollTo({ top: 0 })
    }
    window.addEventListener('hashchange', onChange)
    return () => window.removeEventListener('hashchange', onChange)
  }, [])
  return route
}
