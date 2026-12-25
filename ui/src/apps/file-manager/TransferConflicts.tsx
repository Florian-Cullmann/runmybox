import { useContext, useId, useLayoutEffect, useRef, useState } from 'react'
import { Language } from '../../i18n'
import { messages } from './messages'
import type { TransferChoice } from './server'
import styles from './Window.module.css'

interface TransferConflictsProps {
  names: string[]
  mode: 'copy' | 'move'
  busy: boolean
  cancel(): void
  submit(choices: ReadonlyMap<string, TransferChoice>): void
}

export function TransferConflicts({ names, mode, busy, cancel, submit }: TransferConflictsProps) {
  const t = messages.get(useContext(Language))
  const [choices, setChoices] = useState(new Map<string, TransferChoice>())
  const first = useRef<HTMLSelectElement>(null)
  const title = useId()
  useLayoutEffect(() => { first.current?.focus() }, [])

  return <div className={styles.overlay}>
    <form className={styles.rename} role="dialog" aria-labelledby={title} aria-busy={busy}
      onKeyDown={event => {
        if (event.key === 'Escape' && !busy) {
          event.preventDefault()
          cancel()
        }
      }}
      onSubmit={event => {
        event.preventDefault()
        if (!busy) submit(new Map(names.map(name => [name, choices.get(name) ?? 'keepBoth'])))
      }}>
      <h3 id={title}>{t.transferConflicts}</h3>
      <ul className={styles.conflicts}>
        {names.map((name, index) => <li key={name}>
          <label><span>{name}</span>
            <select ref={index === 0 ? first : undefined} value={choices.get(name) ?? 'keepBoth'} disabled={busy}
              onChange={event => setChoices(new Map(choices).set(name, event.target.value as TransferChoice))}>
              <option value="keepBoth">{t.keepBoth}</option>
              <option value="skip">{t.skipFile}</option>
            </select>
          </label>
        </li>)}
      </ul>
      <div>
        <button type="button" disabled={busy} onClick={cancel}>{t.cancel}</button>
        <button type="submit" disabled={busy}>{t[mode === 'copy' ? 'copyHere' : 'moveHere']}</button>
      </div>
    </form>
  </div>
}
