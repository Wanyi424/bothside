import { define } from '../i18n'

// 多个页面共用的文案。只属于某个页面的文案放在各自的文件里。
export const common = define({
  cancel: ['取消', 'Cancel'],
  view: ['查看', 'View'],
  closeNotice: ['关闭提示', 'Dismiss'],
  retry: ['重试', 'Retry'],
  close: ['关闭', 'Close'],
  save: ['保存', 'Save'],
  confirm: ['确认', 'Confirm'],
  back: ['返回', 'Back'],
  copy: ['复制', 'Copy'],
  copied: ['已复制', 'Copied'],
  edit: ['编辑', 'Edit'],
  remove: ['移除', 'Remove'],
  delete: ['删除', 'Delete'],
  done: ['已完成', 'Done'],
  opDone: ['{title}已完成', '{title} · Completed'],
  opFailed: ['{title}未完成', '{title} · Failed'],
  panelExited: ['面板已退出', 'bothside has closed'],
  keepRunning: ['后台同步设置已保留', 'Your background sync settings are unchanged'],
  stopRequested: ['已请求停止同步服务', 'bothside sent a request to stop the sync service'],
  restartPanel: ['，请启动 bothside 重新打开面板。', '. Restart bothside to reopen the panel.'],
  cannotConnect: ['无法连接 bothside，请确认它正在运行', 'Cannot connect to bothside. Make sure it’s running.'],
  requestFailed: ['请求失败（{status}）', 'Request failed ({status})'],
})
