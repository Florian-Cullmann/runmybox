import { useContext, useEffect, useRef, useState, type FormEvent } from 'react'
import { SessionToken } from '../../desktop/SessionToken'
import { Language } from '../../i18n'
import { AccessError, request, type Directory, type Folder, type Review } from './access'
import { messages } from './messages'
import { Impact, Person, SymbolIcon } from './components'
import styles from './Window.module.css'

export default function AccessWindow() {
  const token = useContext(SessionToken)
  const t = messages.get(useContext(Language))
  const [data, setData] = useState<Directory>()
  const [page, setPage] = useState('folders')
  const [members, setMembers] = useState<string[]>([])
  const [review, setReview] = useState<Review>()
  const [note, setNote] = useState<{ id: string, text: string }>()
  const [status, setStatus] = useState<'saved' | 'cancelled'>()
  const [error, setError] = useState<AccessError['key']>()
  const [busy, setBusy] = useState(false)
  const operation = useRef<AbortController | null>(null)

  function open(next: string, directory = data) {
    setPage(next)
    setMembers(directory?.groups?.find(g => g.folder.id === next)?.members ?? [])
    setReview(undefined)
    setNote(undefined)
    setStatus(undefined)
    setError(undefined)
  }

  async function run<T>(path: string, accept: (result: T) => void, input?: object) {
    if (!token) return
    operation.current?.abort()
    const controller = new AbortController()
    operation.current = controller
    setBusy(true)
    setStatus(undefined)
    setError(undefined)
    try {
      const result = await request<T>(token, path, controller.signal, input)
      if (!controller.signal.aborted) accept(result)
    } catch (reason) {
      if (controller.signal.aborted) return
      const message = reason instanceof AccessError ? reason.key : 'unavailable'
      setError(message)
      // Never replay an uncertain write. Require fresh policy before another review.
      if (message !== 'invalid' && message !== 'taken') {
        setReview(undefined)
        setData(undefined)
        setNote(undefined)
      }
    } finally {
      if (!controller.signal.aborted) setBusy(false)
    }
  }

  function load() {
    void run<Directory>('', result => {
      setData(result)
      const current = page === 'users' || page === 'folders' || result.groups?.some(g => g.folder.id === page)
      open(data && current ? page : result.groups?.[0]?.folder.id ?? 'folders', result)
    })
  }

  useEffect(() => {
    load()
    return () => operation.current?.abort()
  }, [token])

  function submitNew(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const input = Object.fromEntries(new FormData(event.currentTarget))
    const user = page === 'new-user'
    void run<Directory>(user ? '/users' : '/groups', result => {
      setData(result)
      open(user ? 'users' : result.groups!.at(-1)!.folder.id, result)
      setStatus('saved')
    }, input)
  }

  function decide(confirm: boolean) {
    void run<Directory & { signedOut?: boolean }>(confirm ? '/confirm' : '/cancel', result => {
      if (result.signedOut) {
        location.replace('/login')
        return
      }
      setData(result)
      open(page, result)
      setStatus(confirm ? 'saved' : 'cancelled')
    }, { token: review?.token })
  }

  function read(folder: Folder) {
    setNote(undefined)
    void run<{ text: string }>('/folders/' + folder.id, result => setNote({ id: folder.id, text: result.text }))
  }

  function preview(change: object) {
    void run<Review>('/review', setReview, { ...change, revision: data?.revision })
  }

  const group = data?.groups?.find(g => g.folder.id === page)
  const changed = group && (members.length !== group.members.length || group.members.some(name => !members.includes(name)))
  const userForm = page === 'new-user'
  const creating = userForm || page === 'new-group'

  return (
    <div className={styles.app} aria-busy={busy}>
      <div className={styles.layout}>
        {data?.users && <>
          <select className={styles.picker} aria-label={t.name} disabled={busy || !!review}
            value={userForm ? 'users' : page} onChange={event => open(event.target.value)}>
            <option value="users">{t.users}</option>
            <optgroup label={t.groups}>
              {data.groups?.map(g => <option key={g.folder.id} value={g.folder.id}>{g.folder.name}</option>)}
            </optgroup>
            <option value="new-group">{t.newGroup}</option>
            <option value="folders">{t.myFolders}</option>
          </select>
          <aside className={styles.sidebar}>
            <div className={styles.section}>{t.accounts}</div>
            <button aria-current={page === 'users' || userForm} disabled={busy || !!review} onClick={() => open('users')}>
              <SymbolIcon name="users" />{t.users}
            </button>
            <div className={styles.section}>{t.groups}</div>
            {data.groups?.map(g => (
              <button key={g.folder.id} disabled={busy || !!review} aria-current={g.folder.id === page}
                onClick={() => open(g.folder.id)}>
                <SymbolIcon name="folder" />{g.folder.name}
              </button>
            ))}
            <button disabled={busy || !!review} aria-current={page === 'new-group'} onClick={() => open('new-group')}>
              <SymbolIcon name="plus" />{t.newGroup}
            </button>
            <div className={styles.section}>{t.personal}</div>
            <button disabled={busy || !!review} aria-current={page === 'folders'} onClick={() => open('folders')}>
              <SymbolIcon name="home" />{t.myFolders}
            </button>
          </aside>
        </>}
        <div className={styles.main}>
          {!data ? (
            <div className={styles.message}>
              {error ? <><p role="alert">{t[error]}</p><button disabled={busy} onClick={load}>{t.refresh}</button></>
                : <p role="status">{t.loading}</p>}
            </div>
          ) : review ? <Impact review={review} decide={decide} busy={busy} /> : creating ? (
            <form key={page} className={styles.creation} onSubmit={submitNew}>
              <h3>{userForm ? t.newUser : t.newGroup}</h3>
              <label>{userForm ? t.username : t.groupName}
                <input autoFocus required name="name" autoComplete="off" maxLength={userForm ? 32 : 48}
                  pattern={userForm ? '[a-z][a-z0-9_\\-]{0,31}' : undefined} />
              </label>
              <p>{userForm ? t.usernameHint : t.groupHint}</p>
              {userForm && <>
                <label>{t.password}
                  <input required name="password" type="password" autoComplete="new-password" minLength={15} maxLength={512} />
                </label>
                <p>{t.passwordHint}</p>
              </>}
              {error && <p role="alert">{t[error]}</p>}
              <div className={styles.actions}>
                <button type="button" disabled={busy} onClick={() => open(userForm ? 'users' : 'folders')}>{t.cancel}</button>
                <button className={styles.primary} disabled={busy} type="submit">{t.create}</button>
              </div>
            </form>
          ) : (
            <>
              <div className={styles.heading}>
                <div>
                  <h3>{group?.folder.name ?? (page === 'users' ? t.users : t.myFolders)}</h3>
                  <p>{group ? t.sharedHint : page === 'users' ? t.accounts : data.user}</p>
                </div>
                {page === 'users' && <button className={styles.primary} disabled={busy} onClick={() => open('new-user')}>
                  <SymbolIcon name="plus" />{t.newUser}
                </button>}
                <button className={styles.refresh} title={t.refresh} aria-label={t.refresh} disabled={busy} onClick={load}>
                  <SymbolIcon name="refresh" />
                </button>
              </div>
              <div key={page} className={styles.list}>
                {page === 'folders' ? data.folders.map(f => (
                  <div key={f.id}>
                    <div className={styles.row}>
                      <SymbolIcon name={f.private ? 'lock' : 'folder'} />
                      <div className={styles.details}>
                        <strong>{f.name}</strong><small>{f.private ? t.private : t.viaGroup}</small>
                      </div>
                      <button disabled={busy} aria-label={t.read + ' · ' + f.name} onClick={() => read(f)}>{t.read}</button>
                    </div>
                    {note?.id === f.id && <div role="status" className={styles.note}>
                      <strong>{t.note}</strong><p>{note.text}</p>
                    </div>}
                  </div>
                )) : data.users?.map(user => {
                  const selected = members.includes(user.name)
                  const original = group?.members.includes(user.name)
                  const role = user.admin ? t.admin : t.user
                  const grants = group ? [] : data.groups?.filter(g => g.members.includes(user.name)).map(g => g.folder.name)
                  return (
                    <div className={styles.row} key={user.name}>
                      <Person name={user.name} detail={[role, ...(grants ?? [])].join(' · ')} />
                      {!group ? !user.admin && <button disabled={busy}
                        aria-label={(user.active ? t.disable : t.enable) + ' · ' + user.name}
                        onClick={() => preview({ action: user.active ? 'disable' : 'enable', user: user.name })}>
                        {user.active ? t.disable : t.enable}
                      </button> : user.active && <>
                        <span className={styles.tag} data-kind={selected === original ? 'same' : selected ? 'gain' : 'lose'}>
                          {selected === original ? selected ? t.member : t.noAccess : selected ? t.gain : t.lose}
                        </span>
                        <input type="checkbox" checked={selected} aria-label={user.name} disabled={busy}
                          onChange={() => {
                            setStatus(undefined)
                            setMembers(selected ? members.filter(n => n !== user.name) : [...members, user.name])
                          }} />
                      </>}
                      {!user.active && <span className={styles.tag}>{t.inactive}</span>}
                    </div>
                  )
                })}
              </div>
              <div className={styles.actions}>
                {status ? <span role="status">{t[status]}</span> : group &&
                  <span>{t.members} · {members.length}</span>}
                {group && <button disabled={busy || !changed} className={styles.primary}
                  onClick={() => preview({ action: 'membership', group: group.folder.id, members })}>{t.review}</button>}
              </div>
            </>
          )}
        </div>
      </div>
    </div>
  )
}
