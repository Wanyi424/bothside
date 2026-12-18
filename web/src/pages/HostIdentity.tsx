import { useEffect, useRef, useState } from 'react'
import { KeyRound, RefreshCw } from 'lucide-react'
import { api, errorText } from '../api'
import { Button } from '../ui/controls'
import { useT } from '../i18n'
import { connections } from '../i18n/connections'

// 只在用户点读取后连接主机。地址或端口变化时父组件会更换 key 并清空已确认的指纹。
export function HostIdentity({
  host,
  port,
  value,
  accept,
}: {
  host: string
  port: number
  value: string
  accept: (v: string) => void
}) {
  const t = useT()
  const [fingerprint, setFingerprint] = useState('')
  const [pending, busy] = useState(false)
  const [error, setError] = useState('')
  const request = useRef<AbortController | null>(null)
  useEffect(() => () => request.current?.abort(), [])
  const read = async () => {
    const controller = new AbortController()
    request.current = controller
    busy(true)
    accept('')
    setError('')
    setFingerprint('')
    try {
      const result = await api.fingerprint(host, port, controller.signal)
      if (!controller.signal.aborted) setFingerprint(result.fingerprint)
    } catch (e) {
      if (!controller.signal.aborted) setError(errorText(e))
    } finally {
      busy(false)
    }
  }
  return (
    <div className="host-identity">
      <Button kind="text" icon={fingerprint ? RefreshCw : KeyRound} busy={pending} small onClick={read}>
        {t(connections, fingerprint ? 'readAgain' : 'readFingerprint')}
      </Button>
      {fingerprint && (
        <label className="host-trust">
          <input
            type="checkbox"
            checked={value === fingerprint}
            onChange={(e) => accept(e.target.checked ? fingerprint : '')}
          />
          <span>
            {t(connections, 'fingerprintVerified')}
            <code>{fingerprint}</code>
          </span>
        </label>
      )}
      {error && (
        <p className="error-line" role="alert">
          {error}
        </p>
      )}
    </div>
  )
}
