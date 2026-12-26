import { useContext, useEffect, useRef, useState } from 'react'
import { SessionToken } from '../../desktop/SessionToken'
import { Language } from '../../i18n'
import { messages } from './messages'
import { asText, request, type Command, type Failure, type Instance, type Review, type Service, type View } from './api'
import { Inspector, MappingForm, MappingSummary, type Inspection } from './Management'
import styles from './Window.module.css'

function useStrings() {
  return messages.get(useContext(Language))
}

function Version({ item }: { item: Instance }) {
  const t = useStrings()
  const { image, platform, environment } = item.definition.services.app
  return <>
    <dl>
      <dt>{t.source}</dt><dd>{t.operator}</dd>
      <dt>{t.imageID}</dt><dd><code>{image}</code></dd>
      <dt>{t.service}</dt><dd>app · {platform} · {item.id}</dd>
      <dt>{t.interval}</dt><dd>{environment ? environment.INTERVAL_SECONDS + ' s' : t.default}</dd>
      <dt>{t.owner}</dt><dd>{item.owner}</dd>
      <dt>{t.identity}</dt><dd>UID / GID {item.uid}</dd>
      <dt>{t.version}</dt><dd><code>{item.revision}</code></dd>
      <dt>{t.data}</dt><dd>{item.folder ? t.notes : t.none}</dd>
      <dt>{t.mappings}</dt><dd><MappingSummary mappings={item.mappings} /></dd>
    </dl>
    <p>{t.limits}</p>
  </>
}

function Approval({ review, run }: { review: Review, run(command: Command): void }) {
  const t = useStrings()
  const { action, principal, instance, token } = review
  return <section>
    <h3>{t.review} · {t[action]}</h3>
    {principal && <>
      <dl>
        <dt>{principal.group ? t.group : t.user}</dt><dd>{principal.name}</dd>
        {principal.group && <><dt>{t.members}</dt><dd>{principal.members.join(', ') || t.none}</dd></>}
        <dt>{t.effective} · {t.before}</dt><dd>{review.before?.join(', ') || t.none}</dd>
        <dt>{t.effective} · {t.after}</dt><dd>{review.after?.join(', ') || t.none}</dd>
      </dl>
      <p>{t.rights}</p>
      <p>{t.loss}</p>
    </>}
    {action === 'configure' && <>
      <p><strong>app · {instance.uid}</strong> · {instance.owner}</p>
      <dl>
        <dt>{t.before}</dt><dd><MappingSummary mappings={instance.mappings} /></dd>
        <dt>{t.after}</dt><dd><MappingSummary mappings={review.mappings} /></dd>
      </dl>
      <p className={styles.notice}>{t.retention} {t.networkEffect}</p>
      <details><summary>{t.details}</summary><Version item={instance} /></details>
    </>}
    {instance && action !== 'configure' && <>
      <p className={styles.notice}>{{
        install: t.staged, grant: t.grantEffect, revoke: t.revokeEffect,
        start: t.lifecycle, stop: t.stopEffect,
      }[action]}</p>
      <Version item={instance} />
      {(action === 'grant' || action === 'revoke') &&
        <p><strong>{t.after}</strong> · {action === 'grant' ? t.notes : t.none}</p>}
    </>}
    <div className={styles.row}>
      <button onClick={() => run({ action: 'cancel', token })}>{t.cancel}</button>
      <button className={styles.primary} onClick={() => run({ action: 'confirm', token })}>{t[action]}</button>
    </div>
  </section>
}

function Rights({ view, run }: { view: View, run(command: Command): void }) {
  const t = useStrings()
  return <section>
    <h3>{t.access}</h3>
    <p>{t.rights}</p>
    <p><strong>{t.effective}</strong> · {view.installers?.join(', ') || t.none}</p>
    {view.principals?.map(p => {
      const action = p.group ? p.granted ? 'removeGroup' : 'allowGroup' : p.granted ? 'removeUser' : 'allowUser'
      return <article key={String(p.group) + p.id} className={styles.row}>
        <div className={styles.grow}>
          <strong>{p.name}</strong> · {p.group ? t.group : t.user}
          {p.group && <p>{t.members} · {p.members.join(', ') || t.none}</p>}
        </div>
        <button onClick={() => run({ action, target: p.id })}>{t[action]}</button>
      </article>
    })}
  </section>
}

function Services({ view, run }: { view: View, run(command?: Command): void }) {
  const t = useStrings()
  return <section>
    <h3>{t.services}</h3>
    {!view.installer && <p role="status">{t.noAccess}</p>}
    {!view.instances.length && <p>{t.empty}</p>}
    {view.instances.length > 0 && <p>{t.lifecycle}</p>}
    {view.instances.map(item => {
      const { state, id: target } = item
      const revoke = !!item.folder || state === 'revoking'
      return <article key={target}>
        <div className={styles.row}>
          <strong className={styles.grow}>app · {item.uid}</strong>
          <strong className={state === 'running' ? styles.running : undefined}>{t[state]}</strong>
        </div>
        <p>{item.owner} · {t.data} · {item.folder ? t.notes : t.none}</p>
        <p><MappingSummary mappings={item.mappings} /></p>
        <details><summary>{t.details}</summary><Version item={item} /></details>
        {state === 'stopped' && view.admin && item.definition.services.app.image === view.sample &&
          <MappingForm key={item.mappings.volume + item.mappings.port} item={item} run={run} />}
        <div className={styles.row}>
          {state === 'stopped' && view.installer &&
            <button className={styles.primary} onClick={() => run({ action: 'start', target })}>{t.start}</button>}
          {state === 'running' && (view.admin || view.installer) &&
            <button className={styles.primary} onClick={() => run({ action: 'inspect', target })}>{t.diagnostics}</button>}
          {(state === 'running' || state === 'failed') &&
            <button onClick={() => run({ action: 'stop', target })}>{t.stop}</button>}
          {view.admin && (revoke || state === 'stopped') &&
            <button onClick={() => run({ action: revoke ? 'revoke' : 'grant', target, folder: 'field-notes' })}>
              {revoke ? t.revoke : t.grant}
            </button>}
        </div>
      </article>
    })}
  </section>
}

type Tab = 'services' | 'setup' | 'access'

export default function Containers() {
  const token = useContext(SessionToken)
  const t = useStrings()
  const [view, setView] = useState<View>()
  const [inspection, inspect] = useState<Inspection>()
  const selected = view?.instances.find(item => item.id === inspection?.target)
  const [review, setReview] = useState<Review>()
  const [tab, select] = useState<Tab>('services')
  const [app, setApp] = useState<Service>({ image: '', platform: 'linux/arm64' })
  const [text, setText] = useState<string>()
  const [error, setError] = useState<Failure>()
  const [busy, setBusy] = useState(true)
  const pending = useRef<AbortController | null>(null)
  const content = useRef<HTMLDivElement>(null)

  async function run(command?: Command) {
    pending.current?.abort()
    const controller = new AbortController()
    pending.current = controller
    setBusy(true)
    setError(undefined)
    const result = await request(token ?? '', command, controller.signal)
    if (controller.signal.aborted) return
    setBusy(false)
    if (result.diagnostics && command?.target) {
      inspect({ target: command.target, data: result.diagnostics })
    } else if (result.console && inspection && command?.operation && command.target === inspection.target) {
      inspect({ ...inspection, operation: command.operation, outcome: result.console })
    } else {
      inspect(undefined)
    }
    setReview(result.review)
    setError(result.error)
    if (result.definition) {
      // Only a server-validated definition may replace the guided form.
      setApp(result.definition.services.app)
      setText(undefined)
    }
    if (result.view) {
      const next = result.view
      setView(next)
      if (!view && next.installer && next.sample) {
        setApp({ image: next.sample, platform: 'linux/arm64' })
        if (!next.instances.length) select('setup')
      }
      if ((!next.installer && tab === 'setup') || (command?.action === 'confirm' && review?.instance)) select('services')
    } else if (result.error === 'denied' || result.error === 'disabled') {
      setView(undefined)
      select('services')
    }
    if (content.current && !result.console) content.current.scrollTop = 0
  }

  useEffect(() => {
    inspect(undefined)
    setReview(undefined)
    setView(undefined)
    void run()
    return () => pending.current?.abort()
  }, [token])

  return <div ref={content} className={styles.window} aria-busy={busy}>
    <fieldset disabled={busy}>
      {!review && !inspection && <div className={styles.toolbar}>
        {view && (['services', 'setup', 'access'] as const).map(key =>
          (key === 'services' || (key === 'setup' ? view.installer : view.admin)) &&
          <button key={key} aria-pressed={tab === key} onClick={() => { select(key); setError(undefined) }}>{t[key]}</button>)}
        <button className={styles.refresh} onClick={() => run()}>{t.refresh}</button>
      </div>}
      {error && <p role="alert" className={styles.error}>{t[error]}</p>}
      {busy && !view && <p role="status">{t.loading}</p>}
      {inspection && selected ? <Inspector item={selected} inspection={inspection} run={run} sample={view?.sample} />
        : review ? <Approval review={review} run={run} /> : view && <>
        {tab === 'services' && <Services view={view} run={run} />}
        {tab === 'access' && view.admin && <Rights view={view} run={run} />}
        {tab === 'setup' && view.installer && <section>
          <div className={styles.row}>
            <h3 className={styles.grow}>{t.setup}</h3>
            <div className={styles.switch}>
              <button aria-pressed={text === undefined} onClick={() => {
                if (text !== undefined) void run({ action: 'validate', definition: text })
              }}>{t.guided}</button>
              <button aria-pressed={text !== undefined} onClick={() => setText(text ?? asText(app))}>{t.text}</button>
            </div>
          </div>
          <p>{t.profile}</p>
          {text !== undefined
            ? <textarea aria-label={t.text} value={text} rows={12} maxLength={4096} autoCorrect="off" autoCapitalize="off"
                spellCheck={false} onChange={event => setText(event.target.value)} />
            : <div className={styles.fields}>
              <label>{t.image}
                <input value={app.image} spellCheck={false} autoCorrect="off" autoCapitalize="off" maxLength={255 + 72}
                  onChange={event => setApp({ ...app, image: event.target.value })} />
              </label>
              <div className={styles.row}>
                <span>{t.platform} · <code>{app.platform}</code></span>
                {app.image !== view.sample && <button onClick={() => setApp({ ...app, image: view.sample! })}>{t.sample}</button>}
              </div>
              <label>{t.interval}
                <select value={app.environment?.INTERVAL_SECONDS ?? ''} onChange={event => {
                  const value = event.target.value
                  setApp({ ...app, environment: value ? { INTERVAL_SECONDS: value } : undefined })
                }}>
                  <option value="">{t.default}</option>
                  {['1', '5', '10'].map(value => <option key={value} value={value}>{value} s</option>)}
                </select>
              </label>
            </div>}
          <p>{t.limits}</p>
          <button className={styles.primary} onClick={() => run({ action: 'install', definition: text ?? asText(app) })}>{t.inspect}</button>
        </section>}
      </>}
    </fieldset>
  </div>
}
