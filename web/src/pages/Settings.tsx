import { AnimatePresence, motion } from 'motion/react'
import { useEffect, useState, type ReactNode } from 'react'
import { api, type RemoteAccess, type SessionInfo, type Settings as SettingsData } from '../api'
import { settingsData, useSettings } from '../data'
import { runOp } from '../ops/activity'
import { setTheme, useTheme, type ThemePref } from '../theme'
import { Button } from '../ui/Button'
import { Input, Segmented, Switch } from '../ui/controls'
import { Copyable, Skeleton } from '../ui/display'
import { IconFolderOpen } from '../ui/icons'
import { toast } from '../ui/Toast'
import { PasswordForm } from './PasswordForm'

// 设置页：分组的设置项，左边是名称，右边是控件。两台电脑的连接信息在"连接"页。
export function Settings({ session, onChanged }: { session: SessionInfo; onChanged: () => Promise<void> }) {
  const { data } = useSettings()
  const [editingPw, setEditingPw] = useState(false)
  useEffect(() => {
    void settingsData.reload()
  }, [])

  return (
    <div className="settings">
      <Group title="外观">
        <ThemeTiles />
      </Group>

      <Group title="访问">
        <Item
          label="访问密码"
          note="从 Mac 打开控制面板时使用"
          control={
            editingPw ? (
              <Button size="sm" variant="ghost" onClick={() => setEditingPw(false)}>
                取消
              </Button>
            ) : (
              <Button size="sm" onClick={() => setEditingPw(true)}>
                {session.passwordSet ? '修改' : '设置'}
              </Button>
            )
          }
        >
          <AnimatePresence initial={false}>
            {editingPw && (
              <motion.div key="pw" className="item__expand" {...expand}>
                <div className="item__expand-inner">
                  <PasswordForm
                    passwordSet={session.passwordSet}
                    onSaved={async () => {
                      toast.success('访问密码已保存')
                      setEditingPw(false)
                      await onChanged()
                    }}
                  />
                </div>
              </motion.div>
            )}
          </AnimatePresence>
        </Item>
        <Item label="从 Mac 打开" control={session.remoteAccess && <Remote status={session.remoteAccess} />} />
      </Group>

      {!data ? (
        <Skeleton lines={4} />
      ) : (
        <>
          <Group title="启动">
            <Item
              label="开机自启"
              note="出门只带 Mac 时，需要 bothside 在这台 Windows 上运行"
              control={
                <Switch
                  label="开机自启"
                  checked={data.autostart}
                  onChange={async (v) => {
                    try {
                      await api.setAutostart(v)
                      toast.success(v ? '已开启开机自启' : '已关闭开机自启')
                    } catch (e) {
                      toast.error((e as Error).message)
                    }
                    await settingsData.reload()
                  }}
                />
              }
            />
          </Group>

          <Group title="高级">
            <ShellItem data={data} remote={session.remote} />
            <PortItem data={data} />
          </Group>

          <Group title="文件">
            <Item label="配置文件" control={<Copyable text={data.configFile} size="sm" />} />
            <Item
              label="日志"
              control={
                <span className="item__pair">
                  <Copyable text={data.logDir} size="sm" />
                  {!session.remote && <Button size="sm" variant="ghost" icon={<IconFolderOpen size={14} />} tip="打开日志文件夹" onClick={() => api.openLogs()} />}
                </span>
              }
            />
          </Group>

          <footer className="about">
            <span className="about__name">bothside</span>
            <span className="mono">v{session.version}</span>
            {data.exePath && <span className="mono about__path">{data.exePath}</span>}
          </footer>
        </>
      )}
    </div>
  )
}

// 展开和收起用同一套动画：高度和透明度一起变，下面的内容跟着平滑移动。
const expand = {
  initial: { height: 0, opacity: 0 },
  animate: { height: 'auto', opacity: 1 },
  exit: { height: 0, opacity: 0 },
  transition: { height: { type: 'spring', stiffness: 420, damping: 40 }, opacity: { duration: 0.18 } },
} as const

function Group({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="group">
      <h2 className="group__title">{title}</h2>
      <div className="group__body">{children}</div>
    </section>
  )
}

function Item({ label, note, control, children }: { label: string; note?: string; control?: ReactNode; children?: ReactNode }) {
  return (
    <div className="item">
      <div className="item__row">
        <div className="item__text">
          <span className="item__label">{label}</span>
          {note && <span className="item__note">{note}</span>}
        </div>
        {control && <div className="item__control">{control}</div>}
      </div>
      {children}
    </div>
  )
}

const themes: { value: ThemePref; label: string }[] = [
  { value: 'system', label: '跟随系统' },
  { value: 'light', label: '浅色' },
  { value: 'dark', label: '深色' },
]

// ThemeTiles：三张缩略图，直接看到每种外观的样子。
function ThemeTiles() {
  const theme = useTheme()
  return (
    <div className="themes" role="radiogroup" aria-label="外观">
      {themes.map((t) => (
        <button key={t.value} type="button" role="radio" aria-checked={theme === t.value} className={`theme-tile ${theme === t.value ? 'is-active' : ''}`} onClick={() => setTheme(t.value)}>
          <span className={`theme-tile__art theme-tile__art--${t.value}`} aria-hidden="true">
            <span className="mini mini--light">
              <i className="mini__bar" />
              <i className="mini__node" />
              <i className="mini__lane" />
              <i className="mini__lane" />
            </span>
            {t.value !== 'light' && (
              <span className="mini mini--dark">
                <i className="mini__bar" />
                <i className="mini__node" />
                <i className="mini__lane" />
                <i className="mini__lane" />
              </span>
            )}
          </span>
          <span className="theme-tile__label">{t.label}</span>
        </button>
      ))}
    </div>
  )
}

function Remote({ status }: { status: RemoteAccess }) {
  switch (status.state) {
    case 'disabled':
      return <span className="muted">设置访问密码后开启</span>
    case 'waiting':
      return <span className="muted">等待 Tailscale 连接…</span>
    case 'error':
      return <span className="error-text">开启失败：{status.error}</span>
    case 'listening':
      return <Copyable text={status.url ?? ''} size="sm" />
  }
}

function ShellItem({ data, remote }: { data: SettingsData; remote: boolean }) {
  const current = data.defaultShell === 'powershell' ? 'powershell' : 'cmd'
  const [value, setValue] = useState<'cmd' | 'powershell'>(current)
  useEffect(() => setValue(current), [current])
  return (
    <Item
      label="Mac 登录后的命令行"
      note={remote ? '要在 Windows 本机上修改' : value !== current ? '保存时会弹出管理员确认框' : undefined}
      control={
        <span className="item__pair">
          <Segmented
            value={value}
            disabled={remote}
            onChange={setValue}
            options={[
              { value: 'cmd', label: 'CMD' },
              { value: 'powershell', label: 'PowerShell' },
            ]}
          />
          {value !== current && (
            <Button
              size="sm"
              variant="primary"
              onClick={() =>
                runOp(() => api.setDefaultShell(value), {
                  title: `Mac 登录后使用 ${value === 'cmd' ? 'CMD' : 'PowerShell'}`,
                  done: '已修改 Mac 登录后的命令行',
                  onSuccess: () => void settingsData.reload(),
                })
              }
            >
              保存
            </Button>
          )}
        </span>
      }
    />
  )
}

function PortItem({ data }: { data: SettingsData }) {
  const [port, setPort] = useState(String(data.port))
  const pending = data.port !== data.runningPort
  const changed = port !== String(data.port) && port !== ''
  return (
    <Item
      label="控制面板端口"
      note={pending ? `已改为 ${data.port}，重新打开 bothside 后生效` : changed ? '保存后要重新打开 bothside 才生效' : undefined}
      control={
        <span className="item__pair">
          <Input className="input--port" mono inputMode="numeric" value={port} onChange={(e) => setPort(e.target.value.replace(/\D/g, ''))} />
          {changed && (
            <Button
              size="sm"
              variant="primary"
              onClick={async () => {
                await api.setPort(Number(port))
                toast.success(`端口已改为 ${port}，重新打开 bothside 后生效`)
                await settingsData.reload()
              }}
            >
              保存
            </Button>
          )}
        </span>
      }
    />
  )
}
