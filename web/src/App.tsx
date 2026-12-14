import { MotionConfig } from 'motion/react'
import { useCallback, useEffect, useState } from 'react'
import { api, errorText, UNAUTHORIZED_EVENT, type SessionInfo } from './api'
import { connectLive, disconnectLive } from './live'
import { Login } from './pages/Login'
import { Setup } from './pages/Setup'
import { Desk } from './pages/Desk'
import { MarksProvider } from './pages/Marks'
import { Wordmark } from './pages/Header'
import { Activity } from './pages/Activity'
import { shareKey } from './status'
import { goTo, hasRoute, useRoute } from './route'
import { DataProvider, PanelProvider, useUI } from './panel'
import { Button } from './ui/controls'
import { PageScrollbar } from './ui/PageScrollbar'

export default function App() {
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
    return () => window.removeEventListener(UNAUTHORIZED_EVENT, onUnauthorized)
  }, [refresh])

  const authed = !!session?.authenticated && !error
  useEffect(() => {
    if (!authed) return
    connectLive()
    return disconnectLive
  }, [authed])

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
                  重试
                </Button>
              </>
            )}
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
  useEffect(() => {
    if (!session.setupDone && !hasRoute()) goTo({ page: 'setup' }, true)
  }, [])
  if (route.page === 'setup')
    return (
      <>
        <Setup session={session} onChanged={refresh} />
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
