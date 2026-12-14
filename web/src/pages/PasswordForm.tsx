import { useState } from 'react'
import { Eye, EyeOff } from 'lucide-react'
import { Button, IconButton } from '../ui/controls'
import { api, errorText } from '../api'

export function PasswordForm({
  done,
  passwordSet,
  action = '保存密码',
}: {
  done: () => Promise<void>
  passwordSet: boolean
  action?: string
}) {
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
        <label htmlFor="new-password">{passwordSet ? '新访问密码' : '访问密码'}</label>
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
            placeholder="至少 8 个字符"
          />
          <IconButton
            label={show ? '隐藏密码' : '显示密码'}
            icon={show ? EyeOff : Eye}
            size={16}
            onClick={() => setShow(!show)}
          />
        </div>
      </div>
      <label className="field">
        确认密码
        <input
          value={confirm}
          type={show ? 'text' : 'password'}
          onChange={(e) => {
            setConfirm(e.target.value)
            setErr('')
          }}
          placeholder="再输入一次"
          autoComplete="new-password"
          className="input"
        />
      </label>
      {short || long || mismatch || err ? (
        <small className="danger-text" role="alert">
          {err || (short ? '密码至少需要 8 个字符' : long ? '密码最多 72 字节' : '两次密码不一致')}
        </small>
      ) : (
        passwordSet && <small className="muted">其他设备需要用新密码重新登录。</small>
      )}
      <div className="form-end">
        <Button type="submit" kind="primary" busy={busy} disabled={!canSave}>
          {action}
        </Button>
      </div>
    </form>
  )
}
