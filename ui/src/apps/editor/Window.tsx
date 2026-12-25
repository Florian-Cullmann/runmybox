import { useCallback, useContext, useEffect, useState } from 'react'
import type { AppWindowProps } from '../../desktop/app'
import { SessionToken } from '../../desktop/SessionToken'
import { Language } from '../../i18n'
import { failure, listFiles, readDocument, type DocumentState, type Failure, type FileChoice } from './api'
import { Editor } from './Editor'
import { SharedEditor } from './SharedEditor'
import { messages } from './messages'
import { documentID } from './recovery'
import styles from './Window.module.css'

export default function Window({ initialState, services, focused }: AppWindowProps) {
  const token = useContext(SessionToken)
  const t = messages.get(useContext(Language))
  const [id, setID] = useState(documentID(initialState))
  function select(next?: string) {
    setID(next)
    services.publishState({ version: 1, data: next ?? null })
  }
  if (!token) return <p role="alert">{t.denied}</p>
  return <div className={styles.window}>
    {id ? <OpenDocument key={id} id={id} token={token} services={services} focused={focused} back={() => select()} />
      : <FilePicker token={token} select={select} />}
  </div>
}

function FilePicker({ token, select }: { token: string, select(id: string): void }) {
  const t = messages.get(useContext(Language))
  const [files, setFiles] = useState<FileChoice[]>()
  const [error, setError] = useState<Failure>()
  const [attempt, setAttempt] = useState(0)
  useEffect(() => {
    const { signal, abort } = lifetime()
    listFiles(token, signal).then(result => {
      if (!signal.aborted) setFiles(result)
    }, error => { if (!signal.aborted) setError(failure(error)) })
    return abort
  }, [token, attempt])
  return <>
    <h2>{t.open}</h2>
    {error ? <div role="alert">{t[error]} <button onClick={() => { setError(undefined); setAttempt(attempt + 1) }}>{t.retry}</button></div>
      : !files ? <p role="status">{t.loading}</p>
        : files.length ? <ul className={styles.files}>{files.map(file => <li key={file.id}>
          <button onClick={() => select(file.id)}>{file.path}</button>
        </li>)}</ul> : <p>{t.empty}</p>}
  </>
}

function OpenDocument({ id, token, services, focused, back }: {
  id: string, token: string, services: AppWindowProps['services'], focused: boolean, back(): void
}) {
  const t = messages.get(useContext(Language))
  const [initial, setInitial] = useState<DocumentState>()
  const [shared, setShared] = useState(false)
  const [error, setError] = useState<Failure>()
  const [attempt, setAttempt] = useState(0)
  useEffect(() => {
    if (shared) return
    const { signal, abort } = lifetime()
    readDocument(id, token, signal).then(result => {
      if (!signal.aborted) setInitial(result)
    }, error => { if (!signal.aborted) setError(failure(error)) })
    return abort
  }, [id, token, attempt, shared])
  const deny = useCallback(() => {
    setError('denied')
    setInitial(undefined)
  }, [])
  if (shared && !error) return <SharedEditor {...{ id, token, services, deny }} leave={() => setShared(false)} />
  return error || !initial ? <>
    <button className={styles.back} onClick={back}>{t.back}</button>
    {error ? <div role="alert">{t[error]} {error === 'unavailable' &&
      <button onClick={() => { setError(undefined); setAttempt(attempt + 1) }}>{t.retry}</button>}</div>
      : <p role="status">{t.loading}</p>}
  </> : <Editor {...{ id, token, initial, focused, services, back, deny }} join={() => {
    setInitial(undefined)
    setShared(true)
  }} />
}

function lifetime() {
  const controller = new AbortController()
  return { signal: controller.signal, abort: () => controller.abort() }
}
