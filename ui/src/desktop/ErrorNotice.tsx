import { useContext } from 'react'
import { Language } from '../i18n'
import { messages } from './messages'
import styles from './ErrorNotice.module.css'

// Only these identifiers can reach the disclosure, never an exception or response.
const codes = { accessDenied: 'ACCESS_DENIED', appFailed: 'APP_FAILED' }

export function ErrorNotice({ kind, simulated }: { kind: keyof typeof codes, simulated?: boolean }) {
  const strings = messages.get(useContext(Language))
  return (
    <div role="alert" className={styles.notice}>
      <p>{strings[kind]}</p>
      <div className={styles.info}>
        <details>
          <summary>{strings.details}</summary>
          <code>{codes[kind]}</code>
        </details>
        {simulated && <span>{strings.simulation}</span>}
      </div>
    </div>
  )
}
