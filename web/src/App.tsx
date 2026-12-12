import { MotionConfig } from 'motion/react'
import { useCallback, useEffect, useState } from 'react'
import { api, errorText, UNAUTHORIZED_EVENT, type SessionInfo } from './api'
import { connectLive, disconnectLive } from './live'
import { ActivitySheet } from './ops/activity'
import { Login } from './pages/Login'
import { Setup } from './pages/Setup'
import { goTo, hasRoute, useRoute } from './route'
import { Frame } from './shell/Frame'
import { Button } from './ui/Button'
import { ConfirmHost } from './ui/confirm'
import { Logo } from './ui/display'
import { PageScrollbar } from './ui/PageScrollbar'
import { Toaster } from './ui/Toast'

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
    // 远程登录失效（比如密码在别处被修改）时，重新读取状态，回到登录页。
    const onUnauthorized = () => void refresh()
    window.addEventListener(UNAUTHORIZED_EVENT, onUnauthorized)
    return () => window.removeEventListener(UNAUTHORIZED_EVENT, onUnauthorized)
  }, [refresh])

  const authed = !!session?.authenticated
  useEffect(() => {
    if (!authed) return
    connectLive()
    return disconnectLive
  }, [authed])

  let content
  if (error) {
    content = (
      <div className="splash">
        <Logo size={44} linked={false} />
        <h1>连不上 bothside</h1>
        <p>{error}</p>
        <Button variant="primary" onClick={refresh}>
          重试
        </Button>
      </div>
    )
  } else if (!session) {
    content = (
      <div className="splash splash--quiet">
        <Logo size={44} />
      </div>
    )
  } else if (!session.authenticated) {
    content = <Login session={session} onLoggedIn={refresh} />
  } else {
    content = <Main session={session} onChanged={refresh} />
  }

  return (
    <MotionConfig reducedMotion="user">
      {content}
      {authed && <ActivitySheet />}
      <ConfirmHost />
      <Toaster />
      <PageScrollbar />
    </MotionConfig>
  )
}

function Main({ session, onChanged }: { session: SessionInfo; onChanged: () => Promise<void> }) {
  const route = useRoute()
  // 还没完成初始设置时，打开控制面板直接进入设置向导（只在第一次打开时判断）。
  useEffect(() => {
    if (!session.setupDone && !hasRoute()) goTo({ page: 'setup' }, true)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])
  if (route.page === 'setup') return <Setup session={session} onChanged={onChanged} />
  return <Frame session={session} route={route} onChanged={onChanged} />
}
