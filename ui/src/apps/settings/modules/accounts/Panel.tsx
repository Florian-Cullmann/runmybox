import { useContext, useEffect, useRef, useState, type FormEvent } from 'react'
import { SessionToken } from '../../../../desktop/SessionToken'
import { Language } from '../../../../i18n'
import { Layout, Glyph, type Navigation, type Destination } from '../../Layout'
import { AccessError, request, type Directory, type Folder, type Review } from './access'
import { messages } from './messages'
import { Impact, Person, SymbolIcon } from './components'
import styles from './Panel.module.css'

const pages = [
  { id: 'users', title: 'users', hint: 'usersHint', terms: ['newUser', 'disable', 'enable'],
    icon: 'M12 12a4.5 4.5 0 1 0 0-9 4.5 4.5 0 1 0 0 9M4 21a8 6 0 0 1 16 0Z' },
  { id: 'groups', title: 'groups', hint: 'groupsHint', terms: ['newGroup', 'members'],
    icon: 'M15 20v-1a6 5 0 0 0-12 0v1a1 1 0 0 0 1 1h10a1 1 0 0 0 1-1ZM9 4a3.5 3.5 0 1 0 .1 0M16 5a3 3 0 0 1 0 6m1 3q5 1 5 6h-3' },
  { id: 'folders', title: 'myFolders', hint: 'foldersHint', terms: ['private', 'read'],
    icon: 'M2 7V5a1 1 0 0 1 1-1h6l3 3h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2ZM2 9h20' },
] as const

export default function Accounts(navigation: Navigation) {
  const token = useContext(SessionToken)
  const language = useContext(Language)
  const t = messages.get(language)
  const [data, setData] = useState<Directory>()
  const [page, setPage] = useState('overview')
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
      const current = page === 'folders' || page === 'users' || page === 'groups' || result.groups?.some(g => g.folder.id === page)
      open(!result.users ? 'folders' : current ? page : 'overview', result)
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

  const section = userForm ? 'users' : group || creating ? 'groups' : page
  const heading = group?.folder.name ?? (page === 'overview' ? t.name : page === 'users' ? t.users : page === 'groups' ? t.groups : t.myFolders)
  const links = pages
    .filter(item => data && (data.users || item.id === 'folders'))
    .map(item => ({
      ...item,
      title: lang => messages.get(lang)[item.title],
      keywords: lang => [item.hint, ...item.terms].map(key => messages.get(lang)[key]).join(' '),
      open: () => open(item.id),
      current: section === item.id,
    } satisfies Destination))

  return (
    <Layout {...navigation} links={links} locked={busy || !!review || !data}
      overview={() => open(data?.users ? 'overview' : 'folders')}>
      <div className={styles.main} aria-busy={busy}>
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
              <button type="button" disabled={busy} onClick={() => open(section)}>{t.cancel}</button>
              <button className={styles.primary} disabled={busy} type="submit">{t.create}</button>
            </div>
          </form>
        ) : (
          <>
            <div className={styles.heading}>
              <div>
                {group && <button className={styles.back} disabled={busy} onClick={() => open('groups')}>
                  <Glyph path="m14 6-6 6 6 6" />{t.groups}
                </button>}
                <h3>{heading}</h3>
                {group && <p>{t.sharedHint}</p>}
              </div>
              {(page === 'users' || page === 'groups') &&
                <button className={styles.primary} disabled={busy} onClick={() => open(page === 'users' ? 'new-user' : 'new-group')}>
                  <SymbolIcon name="plus" />{page === 'users' ? t.newUser : t.newGroup}
                </button>}
              <button className={styles.refresh} title={t.refresh} aria-label={t.refresh} disabled={busy} onClick={load}>
                <SymbolIcon name="refresh" />
              </button>
            </div>
            <div key={page} className={styles.list}>
              {page === 'overview' ? links.map(item => (
                <div key={item.id}>
                  {item.id === 'folders' && <h4>{t.personal}</h4>}
                  <button className={styles.tile} data-page={item.id} aria-label={item.title(language)}
                    disabled={busy} onClick={item.open}>
                    <span className={styles.emblem}><Glyph path={item.icon} /></span>
                    <span className={styles.details}>
                      <strong>{item.title(language)}</strong><small>{t[item.hint]}</small>
                    </span>
                    <span className={styles.count}>{data[item.id]?.length}</span>
                    <Glyph path="m9 6 6 6-6 6" />
                  </button>
                </div>
              )) : page === 'groups' ? data.groups?.map(({ folder, members }) => (
                <button key={folder.id} className={styles.tile} disabled={busy}
                  aria-label={folder.name} onClick={() => open(folder.id)}>
                  <SymbolIcon name="folder" />
                  <span className={styles.details}>
                    <strong>{folder.name}</strong><small>{t.members} · {members.length}</small>
                  </span>
                  <Glyph path="m9 6 6 6-6 6" />
                </button>
              )) : page === 'folders' ? data.folders.map(f => (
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
    </Layout>
  )
}
