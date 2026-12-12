import { motion } from 'motion/react'
import { useState } from 'react'
import { api, errorText, type SessionInfo } from '../api'
import { ThemeToggle } from '../ui/ThemeToggle'
import { Button } from '../ui/Button'
import { IconArrowRight, IconLock } from '../ui/icons'

// 从 Mac 打开控制面板时的登录页。背景是标志里的两个圆，慢慢靠拢又分开。
export function Login({ session, onLoggedIn }: { session: SessionInfo; onLoggedIn: () => Promise<void> }) {
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [shake, setShake] = useState(0)

  const submit = async () => {
    if (!password) return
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
        <ThemeToggle />
      </div>
      <div className="login__orbs" aria-hidden="true">
        <span className="login__orb login__orb--a" />
        <span className="login__orb login__orb--b" />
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
        <h1 className="login__title">bothside</h1>
        {session.passwordSet ? (
          <>
            <motion.div key={shake} className={`login__field ${error ? 'is-error' : ''}`} animate={shake ? { x: [0, -10, 9, -6, 4, 0] } : {}} transition={{ duration: 0.4 }}>
              <IconLock size={16} />
              <input type="password" autoFocus autoComplete="current-password" placeholder="访问密码" value={password} onChange={(e) => setPassword(e.target.value)} aria-label="访问密码" />
              <Button type="submit" variant="primary" icon={<IconArrowRight size={17} />} busy={busy} disabled={!password} tip="登录" />
            </motion.div>
            <p className={`login__note ${error ? 'is-error' : ''}`}>{error || '登录后 30 天内这台设备不用再输入'}</p>
          </>
        ) : (
          <p className="login__note">请先在 Windows 上打开 bothside，设置访问密码</p>
        )}
      </motion.form>
    </div>
  )
}
