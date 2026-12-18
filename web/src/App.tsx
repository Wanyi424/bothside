import { MotionConfig } from 'motion/react'
import { lazy, Suspense, useCallback, useEffect, useState } from 'react'
import { api, errorText, EXIT_EVENT, UNAUTHORIZED_EVENT, type SessionInfo } from './api'
import { connectLive, disconnectLive, reconnectLive } from './live'
import { Login } from './pages/Login'

import { Desk } from './pages/Desk'
import { MarksProvider } from './pages/Marks'
import { Wordmark } from './pages/Header'
import { Activity } from './pages/Activity'
import { shareKey } from './status'
import { goTo, useRoute } from './route'
import { DataProvider, PanelProvider, useUI } from './panel'
import { Button } from './ui/controls'
import { PageScrollbar } from './ui/PageScrollbar'
import { useLocale, useT } from './i18n'
import { common } from './i18n/common'

const Setup = lazy(() => import('./pages/Setup').then((m) => ({ default: m.Setup })))

export default function App() {
  const t = useT()
  const locale = useLocale()
  const [afterExit, setExit] = useState<boolean | null>(null)
  const [session, setSession] = useState<SessionInfo | null>(null)
  const [error, setError] = useState('')
  const refresh = useCallback(async () => {
    try {
      setSession(await api.session())
      setError('')
    } catch (e) {
      setError(errorText(e))
    }
  }, [])
  useEffect(() => {
    void refresh()
    const onUnauthorized = () => void refresh()
    window.addEventListener(UNAUTHORIZED_EVENT, onUnauthorized)
    const exit = (event: Event) => setExit((event as CustomEvent<boolean>).detail)
    window.addEventListener(EXIT_EVENT, exit)
    return () => {
      window.removeEventListener(UNAUTHORIZED_EVENT, onUnauthorized)
      window.removeEventListener(EXIT_EVENT, exit)
    }
  }, [refresh])

  const authed = !!session?.authenticated && !error && afterExit === null
  useEffect(() => {
    if (!authed) return
    connectLive()
    return disconnectLive
  }, [authed])
  // 切换语言时重订阅，连接建立后会刷新当前页面的数据。
  useEffect(reconnectLive, [locale])

  return (
    <MotionConfig reducedMotion="user">
      <PanelProvider key={String(authed)}>
        {error || !session ? (
          <div className="splash">
            <Wordmark go={refresh} />
            {error && (
              <>
                <p role="alert">{error}</p>
                <Button kind="primary" onClick={refresh}>
                  {t(common, 'retry')}
                </Button>
              </>
            )}
          </div>
        ) : afterExit !== null ? (
          <div className="splash">
            <Wordmark />
            <h2>{t(common, 'panelExited')}</h2>
            <p className="muted">
              {t(common, afterExit ? 'keepRunning' : 'stopRequested') + t(common, 'restartPanel')}
            </p>
          </div>
        ) : !session.authenticated ? (
          <Login session={session} onLoggedIn={refresh} />
        ) : (
          <MarksProvider>
            <Main session={session} refresh={refresh} />
          </MarksProvider>
        )}
        <PageScrollbar />
      </PanelProvider>
    </MotionConfig>
  )
}

function Main({ session, refresh }: { session: SessionInfo; refresh: () => Promise<void> }) {
  const route = useRoute()
  const { activity } = useUI()
  if (route.page === 'setup' && !session.remote)
    return (
      <>
        <Suspense fallback={null}>
          <Setup session={session} onChanged={refresh} />
        </Suspense>
        {activity !== null && (
          <DataProvider session={session} refresh={refresh}>
            <Activity jump={(v) => goTo({ page: 'share', id: shareKey(v) })} />
          </DataProvider>
        )}
      </>
    )
  return (
    <DataProvider session={session} refresh={refresh}>
      <Desk route={route} />
    </DataProvider>
  )
}
