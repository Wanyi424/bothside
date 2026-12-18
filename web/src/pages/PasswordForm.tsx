import { useState } from 'react'
import { Eye, EyeOff } from 'lucide-react'
import { Button, IconButton } from '../ui/controls'
import { api, errorText } from '../api'
import { useT } from '../i18n'
import { settings } from '../i18n/settings'

export function PasswordForm({ done, passwordSet, action }: { done: () => Promise<void>; passwordSet: boolean; action?: string }) {
  const t = useT()
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [show, setShow] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const short = !!password && [...password].length < 8
  const long = new TextEncoder().encode(password).length > 72
  const mismatch = !!confirm && password !== confirm
  const canSave = !!password && !!confirm && !short && !long && !mismatch
  const save = async () => {
    if (!canSave || busy) return
    setBusy(true)
    try {
      await api.setPassword(password)
      setPassword('')
      setConfirm('')
      await done()
    } catch (e) {
      setErr(errorText(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <form
      className="password-form"
      onSubmit={(e) => {
        e.preventDefault()
        void save()
      }}
    >
      <div className="field">
        <label htmlFor="new-password">{t(settings, passwordSet ? 'newPassword' : 'accessPassword')}</label>
        <div className="password-field">
          <input
            id="new-password"
            data-initial-focus
            value={password}
            onChange={(e) => {
              setPassword(e.target.value)
              setErr('')
            }}
            type={show ? 'text' : 'password'}
            autoComplete="new-password"
            className="input"
            placeholder={t(settings, 'atLeast8')}
          />
          <IconButton
            label={t(settings, show ? 'hidePassword' : 'showPassword')}
            icon={show ? EyeOff : Eye}
            size={16}
            onClick={() => setShow(!show)}
          />
        </div>
      </div>
      <label className="field">
        {t(settings, 'confirmPassword')}
        <input
          value={confirm}
          type={show ? 'text' : 'password'}
          onChange={(e) => {
            setConfirm(e.target.value)
            setErr('')
          }}
          placeholder={t(settings, 'enterAgain')}
          autoComplete="new-password"
          className="input"
        />
      </label>
      {short || long || mismatch || err ? (
        <small className="danger-text" role="alert">
          {err ||
            (short
              ? t(settings, 'passwordShort')
              : long
                ? t(settings, 'passwordLong')
                : t(settings, 'passwordMismatch'))}
        </small>
      ) : (
        passwordSet && <small className="muted">{t(settings, 'reloginNote')}</small>
      )}
      <div className="form-end">
        <Button type="submit" kind="primary" busy={busy} disabled={!canSave}>
          {action ?? t(settings, 'savePassword')}
        </Button>
      </div>
    </form>
  )
}
