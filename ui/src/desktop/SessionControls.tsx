import { useContext } from 'react'
import { Language } from '../i18n'
import { messages } from './messages'
import { SessionLock } from './SessionToken'

interface SessionControlsProps {
  account?: { user: string, signOut(): void }
  className?: string
}

export function SessionControls({ account, className }: SessionControlsProps) {
  const strings = messages.get(useContext(Language))
  const lock = useContext(SessionLock)
  return (
    <>
      {lock && <button className={className} type="button" aria-label={strings.lock} title={strings.lock}
        onClick={() => { if (window.confirm(strings.confirmLock)) lock() }}>
        <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor"
          strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
          <rect x="4.5" y="10" width="15" height="11" rx="3" />
          <path d="M7.5 10V7a4.5 4.5 0 0 1 9 0v3M12 14.5v2" />
        </svg>
      </button>}
      {account && <button className={className} type="button" aria-label={strings.signOut}
        title={`${account.user} · ${strings.signOut}`}
        onClick={() => { if (window.confirm(strings.confirmSignOut)) account.signOut() }}>
        <span>{account.user}</span>
        <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor"
          strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
          <path d="M10 4H4v16h6M10 12h11m-5-5 5 5-5 5" />
        </svg>
      </button>}
    </>
  )
}
