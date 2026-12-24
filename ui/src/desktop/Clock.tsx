import { useEffect, useState } from 'react'

export function Clock({ language, showDate }: { language: string, showDate?: boolean }) {
  const [now, setNow] = useState(() => new Date())
  useEffect(() => {
    const timer = window.setTimeout(() => setNow(new Date()), 60000 - Date.now() % 60000)
    return () => window.clearTimeout(timer)
  }, [now])
  return (
    <time dateTime={now.toISOString()} title={now.toLocaleDateString(language, { dateStyle: 'full' })}>
      {showDate && <span>{now.toLocaleDateString(language, { weekday: 'long', month: 'long', day: 'numeric' })}</span>}
      {now.toLocaleTimeString(language, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })}
    </time>
  )
}
