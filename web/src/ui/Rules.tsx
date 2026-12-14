import { useState, type KeyboardEvent } from 'react'
import { X } from 'lucide-react'

export type Rules = { ignores: string[]; ignoreVcs: boolean }
export const cleanRuleList = (text: string) =>
  Array.from(
    new Set(
      text
        .split('\n')
        .map((s) => s.trim())
        .filter(Boolean),
    ),
  )

export function RuleFields({
  value,
  onChange,
  disabled = false,
}: {
  value: Rules
  onChange: (next: Rules) => void
  disabled?: boolean
}) {
  const [draft, setDraft] = useState('')
  const commit = (text = draft) => {
    const ignores = cleanRuleList([...value.ignores, text].join('\n'))
    setDraft('')
    if (ignores.length !== value.ignores.length) onChange({ ...value, ignores })
  }
  const remove = (index: number) => onChange({ ...value, ignores: value.ignores.filter((_, i) => i !== index) })
  const onKey = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.nativeEvent.isComposing) return
    if (event.key === 'Enter') {
      event.preventDefault()
      commit()
    }
    if (event.key === 'Backspace' && !draft && value.ignores.length) remove(value.ignores.length - 1)
    if (event.key === 'Escape' && draft) {
      event.stopPropagation()
      event.preventDefault()
      setDraft('')
    }
  }
  return (
    <div className="rule-fields">
      <div className="tag-field">
        {value.ignores.map((rule, i) => (
          <span className="rule-tag" key={rule}>
            <code>{rule}</code>
            <button type="button" disabled={disabled} onClick={() => remove(i)} aria-label={'移除规则 ' + rule}>
              <X size={13} />
            </button>
          </span>
        ))}
        <input
          type="text"
          disabled={disabled}
          spellCheck={false}
          aria-label="添加忽略规则"
          placeholder={value.ignores.length ? '回车添加' : '如 *.log，回车添加'}
          value={draft}
          onKeyDown={onKey}
          onChange={(e) => setDraft(e.target.value)}
          onBlur={() => commit()}
          onPaste={(e) => {
            const text = e.clipboardData.getData('text')
            if (text.includes('\n')) {
              e.preventDefault()
              commit(draft + text)
            }
          }}
        />
      </div>
      <label className="check">
        <input
          type="checkbox"
          disabled={disabled}
          checked={value.ignoreVcs}
          onChange={(e) => onChange({ ...value, ignoreVcs: e.target.checked })}
        />
        忽略版本控制目录（.git 等）
      </label>
    </div>
  )
}
