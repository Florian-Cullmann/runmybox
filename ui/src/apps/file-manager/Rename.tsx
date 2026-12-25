import { useContext, useId, useLayoutEffect, useRef, useState } from 'react'
import { Language } from '../../i18n'
import { FileIcon } from './Icon'
import { messages } from './messages'
import { problem, renameFile, type FileProblem } from './server'
import type { Entry } from './workspace'
import styles from './Window.module.css'

interface RenameProps {
  item: Entry
  token: string
  finish(result?: FileProblem | 'renamed'): void
}

export function Rename({ item, token, finish }: RenameProps) {
  const t = messages.get(useContext(Language))
  const [name, setName] = useState(item.name)
  const [saving, setSaving] = useState(false)
  const [invalid, setInvalid] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  const title = useId()
  const hint = useId()

  useLayoutEffect(() => {
    input.current?.focus()
    const dot = item.name.lastIndexOf('.')
    input.current?.setSelectionRange(0, dot > 0 ? dot : item.name.length)
  }, [item])

  return <div className={styles.overlay}>
    <form className={styles.rename} role="dialog" aria-labelledby={title}
      onKeyDown={event => {
        if (event.key === 'Escape' && !saving) {
          event.preventDefault()
          finish()
        }
      }}
      onSubmit={async event => {
        event.preventDefault()
        if (saving || name === item.name) return
        if (!/^[a-zA-Z0-9_][a-zA-Z0-9_. -]{0,119}$/.test(name) || /[. ]$/.test(name)) {
          setInvalid(true)
          input.current?.focus()
          return
        }
        setSaving(true)
        try {
          await renameFile(item, name, token)
          finish('renamed')
        } catch (error) {
          finish(problem(error))
        }
      }}>
      <h3 id={title}><FileIcon item={item} />{t.renameFile}</h3>
      <input ref={input} type="text" aria-label={t.newName} value={name} disabled={saving}
        autoCapitalize="none" autoCorrect="off" spellCheck={false}
        aria-invalid={invalid} aria-describedby={invalid ? hint : undefined}
        onChange={event => { setName(event.target.value); setInvalid(false) }} />
      {invalid && <p id={hint} role="alert">{t.invalid}</p>}
      <div>
        <button type="button" disabled={saving} onClick={() => finish()}>{t.cancel}</button>
        <button type="submit" disabled={saving || !name || name === item.name}>{t.rename}</button>
      </div>
    </form>
  </div>
}
