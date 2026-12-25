import { useContext, useState } from 'react'
import type { AppWindowProps } from '../../desktop/app'
import { Language } from '../../i18n'
import { messages } from './messages'
import { address, examples, navigate, standalone } from './navigation'
import globe from './browser.svg'
import styles from './Window.module.css'

const paths = {
  back: 'M20 12H4m7-7-7 7 7 7',
  forward: 'M4 12h16m-7-7 7 7-7 7',
  reload: 'M20 11a8 8 0 1 0-2 7M20 4v7h-7',
  home: 'm3 11 9-8 9 8M5 10v11h5v-6h4v6h5V10',
  external: 'M13 4h7v7m0-7L10 14M9 5H4v15h15v-5',
}

function Icon({ name }: { name: keyof typeof paths }) {
  return (
    <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor"
      strokeLinecap="round" strokeLinejoin="round" strokeWidth="1.7" aria-hidden="true">
      <path d={paths[name]} />
    </svg>
  )
}

export function Page({ current, focused }: { current: string, focused: boolean }) {
  const strings = messages.get(useContext(Language))
  const standaloneOnly = import.meta.env.DEV && current === location.origin + standalone
  return (
    <>
      {!standaloneOnly && <iframe title={strings.requested} src={current}
        referrerPolicy="no-referrer" sandbox="" data-focused={focused} />}
      <div className={styles.fallback} data-blocked={standaloneOnly}>
        <span>{standaloneOnly ? strings.restricted : strings.hint}</span>
        <a href={current} target="_blank" rel="noopener noreferrer">{strings.external}<Icon name="external" /></a>
      </div>
    </>
  )
}

export default function Browser({ focused, initialState, services }: AppWindowProps) {
  const strings = messages.get(useContext(Language))
  const [history, setHistory] = useState(() => {
    const page = examples.find(item => item.key === initialState?.data)
    return { pages: [page ? new URL(page.path, location.origin).href : ''], position: 0 }
  })
  const [input, setInput] = useState(history.pages[0])
  const [invalid, setInvalid] = useState(false)
  const [revision, setRevision] = useState(0)
  const current = history.pages[history.position]

  function visit(target: string | number) {
    const next = navigate(history, target)
    const url = next.pages[next.position]
    const page = examples.find(item => new URL(item.path, location.origin).href === url)
    services.publishState({ version: 1, data: page?.key ?? null })
    setInput(url)
    setInvalid(false)
    setHistory(next)
    setRevision(value => value + 1)
  }

  return (
    <div className={styles.browser}>
      <form className={styles.toolbar} onSubmit={event => {
        event.preventDefault()
        const url = address(input, location.origin)
        if (url) visit(url)
        else setInvalid(true)
      }}>
        <button type="button" aria-label={strings.back} disabled={!history.position} onClick={() => visit(-1)}>
          <Icon name="back" />
        </button>
        <button type="button" aria-label={strings.forward} disabled={history.position === history.pages.length - 1}
          onClick={() => visit(1)}><Icon name="forward" /></button>
        <button type="button" aria-label={strings.reload} disabled={!current} onClick={() => visit(0)}>
          <Icon name="reload" />
        </button>
        <button type="button" aria-label={strings.home} disabled={!current} onClick={() => visit('')}>
          <Icon name="home" />
        </button>
        <input aria-label={strings.address} placeholder="https://" value={input} spellCheck={false}
          autoComplete="off" autoCapitalize="none" inputMode="url" aria-invalid={invalid}
          onChange={event => { setInput(event.target.value); setInvalid(false) }} />
        <button aria-label={strings.go} type="submit"><Icon name="forward" /></button>
      </form>
      {invalid && <div role="alert" className={styles.error}>{strings.invalid}</div>}
      {!current ? (
        <div className={styles.start}>
          <div>
            <img src={globe} alt="" width="44" height="44" />
            <h3>{strings.examples}</h3>
            {examples.map(example => (
              <button key={example.key} onClick={() => visit(new URL(example.path, location.origin).href)}>
                {strings[example.key]}<Icon name="forward" />
              </button>
            ))}
          </div>
        </div>
      ) : (
        <Page key={revision} current={current} focused={focused} />
      )}
    </div>
  )
}
