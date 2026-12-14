import { useEffect, useState } from 'react'

// 页面地址用 # 后面的部分，比如 #/share/sync_xxx。刷新页面后仍停留在当前页。
export type Route =
  { page: 'sync' } | { page: 'share'; id: string } | { page: 'connection' } | { page: 'settings' } | { page: 'setup' }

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
  switch (parts[0]) {
    case 'share':
      return parts[1] ? { page: 'share', id: parts[1] } : { page: 'sync' }
    case 'connection':
      return { page: 'connection' }
    case 'settings':
      return { page: 'settings' }
    case 'setup':
      return { page: 'setup' }
    default:
      return { page: 'sync' }
  }
}

export function href(route: Route): string {
  switch (route.page) {
    case 'share':
      return `#/share/${encodeURIComponent(route.id)}`
    case 'sync':
      return '#/'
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
