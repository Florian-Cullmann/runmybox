import { useEffect, useRef, useState, type FormEvent } from 'react'
import logo from '../brand/runmybox-on-light.svg'
import { messages as desktop } from '../desktop/messages'
import { messages } from './messages'
import styles from './Guest.module.css'

// Consume the fragment before React renders, including under StrictMode.
// Reloading the cleaned URL requires reopening the original link.
export function takeGuestLink() {
  const match = /^#(read|upload)\.([A-Z2-7]{26,128})$/.exec(location.hash)
  history.replaceState(null, '', '/guest')
  return match ? { mode: match[1], secret: match[2] } : undefined
}

type Result = 'downloaded' | 'uploaded' | 'refused' | 'uploadRefused' | 'badFile' | 'unknown'

async function encode(file: File) {
  const bytes = new Uint8Array(await file.arrayBuffer())
  let binary = ''
  for (let offset = 0; offset < bytes.length; offset += 16384) {
    binary += String.fromCharCode(...bytes.subarray(offset, offset + 16384))
  }
  return btoa(binary)
}

async function download(response: Response) {
  const anchor = document.createElement('a')
  anchor.download = response.headers.get('Content-Disposition')?.match(/filename="([A-Za-z0-9_. -]+)"/)?.[1] ?? 'Download'
  anchor.href = URL.createObjectURL(await response.blob())
  anchor.click()
  window.setTimeout(() => URL.revokeObjectURL(anchor.href), 30000)
}

export function Guest({ link }: { link: ReturnType<typeof takeGuestLink> }) {
  const [language, setLanguage] = useState('en')
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<Result>()
  const password = useRef<HTMLInputElement>(null)
  const file = useRef<HTMLInputElement>(null)
  const upload = link?.mode === 'upload'
  const t = messages.get(language)
  const success = result === 'uploaded' || result === 'downloaded'

  useEffect(() => {
    document.documentElement.lang = language
    document.title = t.link + ' · RunMyBox'
  }, [language, t])

  useEffect(() => {
    // Following another link in this tab must never reuse the previous grant.
    const reload = () => location.reload()
    const clear = () => { if (password.current) password.current.value = '' }
    const restore = (event: PageTransitionEvent) => { if (event.persisted) reload() }
    window.addEventListener('hashchange', reload)
    window.addEventListener('pagehide', clear)
    window.addEventListener('pageshow', restore)
    return () => {
      window.removeEventListener('hashchange', reload)
      window.removeEventListener('pagehide', clear)
      window.removeEventListener('pageshow', restore)
    }
  }, [])

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy || !link || !password.current) return
    const selected = file.current?.files?.[0]
    if (upload && (!selected || selected.size > 1024 * 1024)) {
      setResult('badFile')
      return
    }
    const credentials = { secret: link.secret, password: password.current.value }
    password.current.value = ''
    setBusy(true)
    setResult(undefined)
    try {
      const body = upload && selected ? { ...credentials, name: selected.name, content: await encode(selected) } : credentials
      const response = await fetch('/api/v1/guest/' + link.mode, {
        method: 'POST', credentials: 'omit', cache: 'no-store', redirect: 'error',
        headers: { 'X-CSRF-Token': 'guest', 'Content-Type': 'application/json' },
        body: JSON.stringify(body), signal: AbortSignal.timeout(15000),
      })
      if (!response.ok) {
        setResult(upload ? response.status === 400 ? 'badFile' : 'uploadRefused' : 'refused')
      } else if (upload) {
        file.current!.value = ''
        setResult('uploaded')
      } else {
        await download(response)
        setResult('downloaded')
      }
    } catch {
      setResult('unknown')
    } finally {
      setBusy(false)
    }
  }

  return <main className={styles.screen} lang={language}>
    <section>
      <header>
        <img src={logo} width="135" height="25" alt="RunMyBox" />
        <select aria-label={desktop.get(language).language} value={language}
          onChange={event => setLanguage(event.target.value)}>
          {desktop.languages.map(tag => <option key={tag} lang={tag} value={tag}>{desktop.get(tag).languageName}</option>)}
        </select>
      </header>
      <h1>{link ? upload ? t.send : t.download : t.link}</h1>
      {link ? <form onSubmit={submit}>
        <label>{t.password}
          <input type="password" autoComplete="off" ref={password} required maxLength={512} disabled={busy} />
        </label>
        {upload && <label>{t.file}
          <input type="file" ref={file} required disabled={busy} />
          <small>{t.fileHint}</small>
        </label>}
        <button disabled={busy}>{upload ? t.send : t.download}</button>
        {result && <p role={success ? 'status' : 'alert'}>{t[result]}</p>}
      </form> : <p role="alert">{t.unavailable}</p>}
    </section>
  </main>
}
