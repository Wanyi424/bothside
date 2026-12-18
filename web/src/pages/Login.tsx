import { motion } from 'motion/react'
import { useState } from 'react'
import { api, ApiError, errorText, type SessionInfo } from '../api'
import { ThemeButton, LocaleButton, Bridge } from './Header'
import { Button, Platform } from '../ui/controls'
import { ArrowRight, LockKeyhole } from 'lucide-react'
import { useT } from '../i18n'
import { settings } from '../i18n/settings'

export function Login({ session, onLoggedIn }: { session: SessionInfo; onLoggedIn: () => Promise<void> }) {
  const t = useT()
  const [password, setPassword] = useState('')
  const [failure, setFailure] = useState<unknown>(null)
  const error = failure instanceof ApiError && failure.status === 401
    ? t(settings, 'incorrectPassword')
    : failure ? errorText(failure) : ''
  const [busy, setBusy] = useState(false)
  const [shake, setShake] = useState(0)

  const submit = async () => {
    if (!password || busy) return
    setBusy(true)
    setFailure(null)
    try {
      await api.login(password)
      await onLoggedIn()
    } catch (e) {
      setFailure(e)
      setShake((n) => n + 1)
      setBusy(false)
    }
  }

  return (
    <div className="login">
      <div className="login__theme">
        <ThemeButton />
        <LocaleButton />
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
                placeholder={t(settings, 'accessPassword')}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                aria-label={t(settings, 'accessPassword')}
              />
              <Button
                type="submit"
                kind="primary"
                icon={ArrowRight}
                busy={busy}
                disabled={!password}
                aria-label={t(settings, 'signIn')}
              />
            </motion.div>
            <p className={`login__note ${error ? 'is-error' : ''}`}>
              {error || t(settings, 'loginNote')}
            </p>
          </>
        ) : (
          <p className="login__note">{t(settings, 'setPasswordFirst')}</p>
        )}
      </motion.form>
    </div>
  )
}
