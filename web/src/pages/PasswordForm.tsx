import { useState } from 'react'
import { api, errorText } from '../api'
import { Button } from '../ui/Button'
import { Input } from '../ui/controls'

const MIN = 8

// PasswordForm 设置或修改访问密码。设置向导和设置页共用。
export function PasswordForm({ passwordSet, onSaved, submitText }: { passwordSet: boolean; onSaved: () => Promise<void>; submitText?: string }) {
  const [password, setPassword] = useState('')
  const [again, setAgain] = useState('')
  const [error, setError] = useState('')
  const [show, setShow] = useState(false)
  const short = password !== '' && [...password].length < MIN
  const mismatch = again !== '' && password !== again
  const strength = Math.min(4, Math.floor([...password].length / 4))

  const submit = async () => {
    setError('')
    try {
      await api.setPassword(password)
      setPassword('')
      setAgain('')
      await onSaved()
    } catch (e) {
      setError(errorText(e))
    }
  }

  return (
    <form className="pw" onSubmit={(e) => e.preventDefault()}>
      <div className="pw__fields">
        <div className="pw__field">
          <Input type={show ? 'text' : 'password'} autoComplete="new-password" placeholder={passwordSet ? '新密码' : '访问密码'} value={password} onChange={(e) => setPassword(e.target.value)} />
          <span className={`pw__meter pw__meter--${short ? 0 : strength}`} aria-hidden="true">
            <i />
            <i />
            <i />
            <i />
          </span>
        </div>
        <Input type={show ? 'text' : 'password'} autoComplete="new-password" placeholder="再输入一次" value={again} onChange={(e) => setAgain(e.target.value)} />
      </div>
      <div className="pw__foot">
        <span className={`pw__msg ${error || short || mismatch ? 'is-error' : ''}`}>{error || (short ? `至少 ${MIN} 个字符` : mismatch ? '两次输入不一致' : passwordSet ? '修改后，其他设备需要用新密码重新登录' : `至少 ${MIN} 个字符`)}</span>
        <button type="button" className="text-btn text-btn--quiet" onClick={() => setShow(!show)}>
          {show ? '隐藏' : '显示'}
        </button>
        <Button type="submit" variant="primary" size="sm" disabled={!password || !again || short || mismatch} onClick={submit}>
          {submitText ?? (passwordSet ? '修改密码' : '保存')}
        </Button>
      </div>
    </form>
  )
}
