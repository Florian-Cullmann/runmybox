import { useContext } from 'react'
import { StartMenu } from './StartMenu'
import { Language } from '../i18n'
import { Clock } from './Clock'
import { AppSearch } from './AppSearch'
import { messages } from './messages'
import { TaskList, type TaskListProps } from './TaskList'
import { NotificationCenter, type NotificationCenterProps } from './NotificationCenter'
import { SessionLock } from './SessionToken'
import styles from './Taskbar.module.css'

interface TaskbarProps extends TaskListProps {
  account?: { user: string, signOut(): void }
  notifications: NotificationCenterProps
  setLanguage(language: string): void
}

export function Taskbar({ account, notifications, apps, windows, focusedId, launch, activate, setLanguage }: TaskbarProps) {
  const language = useContext(Language)
  const strings = messages.get(language)
  const lock = useContext(SessionLock)

  return (
    <nav className={styles.bar} aria-label={strings.taskbar}>
      <StartMenu apps={apps} launch={launch} />
      <div className={styles.center}>
        <AppSearch apps={apps} launch={launch} />
        <TaskList apps={apps} windows={windows} focusedId={focusedId} launch={launch} activate={activate} />
      </div>
      <div className={styles.tray}>
        <NotificationCenter {...notifications} />
        {!account && <div className={styles.status} title={strings.preview}><span>{strings.preview}</span></div>}
        <label className={styles.language} title={strings.language}>
          <svg width="18" height="18" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.4" aria-hidden="true">
            <circle cx="10" cy="10" r="8" />
            <ellipse cx="10" cy="10" rx="3.5" ry="8" />
            <path d="M2 10h16" />
          </svg>
          <span aria-hidden="true">{language}</span>
          <select aria-label={strings.language} value={language} onChange={event => setLanguage(event.target.value)}>
            {messages.languages.map(tag => (
              <option key={tag} lang={tag} value={tag}>{messages.get(tag).languageName}</option>
            ))}
          </select>
        </label>
        <Clock language={language} />
        {lock && <button className={styles.account} type="button" aria-label={strings.lock} title={strings.lock}
          onClick={() => { if (window.confirm(strings.confirmLock)) lock() }}>
          <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor"
            strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
            <rect x="4.5" y="10" width="15" height="11" rx="3" />
            <path d="M7.5 10V7a4.5 4.5 0 0 1 9 0v3M12 14.5v2" />
          </svg>
        </button>}
        {account && <button className={styles.account} type="button" aria-label={strings.signOut}
          title={`${account.user} · ${strings.signOut}`}
          onClick={() => { if (window.confirm(strings.confirmSignOut)) account.signOut() }}>
          <span>{account.user}</span>
          <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor"
            strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
            <path d="M10 4H4v16h6M10 12h11m-5-5 5 5-5 5" />
          </svg>
        </button>}
      </div>
    </nav>
  )
}
