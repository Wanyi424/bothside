import { motion } from 'motion/react'
import { useState } from 'react'
import { api, errorText, type SessionInfo } from '../api'
import { ThemeButton, Bridge } from './Header'
import { Button, Platform } from '../ui/controls'
import { ArrowRight, LockKeyhole } from 'lucide-react'

export function Login({ session, onLoggedIn }: { session: SessionInfo; onLoggedIn: () => Promise<void> }) {
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [shake, setShake] = useState(0)

  const submit = async () => {
    if (!password || busy) return
    setBusy(true)
    setError('')
    try {
      await api.login(password)
      await onLoggedIn()
    } catch (e) {
      setError(errorText(e))
      setShake((n) => n + 1)
      setBusy(false)
    }
  }

  return (
    <div className="login">
      <div className="login__theme">
        <ThemeButton />
      </div>
      <motion.form
        className="login__card"
        initial={{ opacity: 0, y: 20, scale: 0.98 }}
        animate={{ opacity: 1, y: 0, scale: 1 }}
        transition={{ type: 'spring', stiffness: 260, damping: 24 }}
        onSubmit={(e) => {
          e.preventDefault()
          void submit()
        }}
      >
        <div className="login-pair">
          <span>
            <Platform side="windows" size={26} />
          </span>
          <Bridge />
          <span>
            <Platform side="mac" size={28} />
          </span>
        </div>
        <h1 className="login__title">bothside</h1>
        {session.passwordSet ? (
          <>
            <motion.div
              className={`login__field ${error ? 'is-error' : ''}`}
              animate={shake ? { x: [0, -8, 7, -4, 2, 0] } : {}}
              transition={{ duration: 0.4 }}
            >
              <LockKeyhole size={16} />
              <input
                type="password"
                autoFocus
                autoComplete="current-password"
                placeholder="访问密码"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                aria-label="访问密码"
              />
              <Button
                type="submit"
                kind="primary"
                icon={ArrowRight}
                busy={busy}
                disabled={!password}
                aria-label="登录"
              />
            </motion.div>
            <p className={`login__note ${error ? 'is-error' : ''}`}>
              {error || '登录有效期为 30 天，服务重启后需重新登录'}
            </p>
          </>
        ) : (
          <p className="login__note">请先在 Windows 上打开 bothside，设置访问密码</p>
        )}
      </motion.form>
    </div>
  )
}
