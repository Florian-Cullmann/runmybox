import { useContext } from 'react'
import { createMessages, Language } from '../../../i18n'
import { Icon } from '../Icon'
import type { ContentFilter } from '../workspace'
import english from './locales/en.json'
import styles from './ContentSearch.module.css'

export const searchMessages = createMessages(english, import.meta.glob('./locales/*.json', {
  eager: true, import: 'default',
}))

interface SearchProps {
  value?: ContentFilter
  change(value?: ContentFilter): void
}

export function ContentToggle({ value, change }: SearchProps) {
  const t = searchMessages.get(useContext(Language))
  return <button className={styles.toggle} aria-pressed={!!value} title={t.term} aria-label={t.term}
    onClick={() => change(value ? undefined : { term: '', format: '' })}>
    <Icon name="file" /><span>{t.contents}</span>
  </button>
}

export function ContentSearch({ value, change }: Required<SearchProps>) {
  const t = searchMessages.get(useContext(Language))
  return <div className={styles.filters} role="search" aria-label={t.term}>
    <label>
      <Icon name="search" />
      <input autoFocus type="search" autoComplete="off" maxLength={256} placeholder={t.term}
        aria-label={t.term} value={value.term} onChange={event => change({ ...value, term: event.target.value })} />
    </label>
    <select aria-label={t.format} value={value.format} onChange={event => change({ ...value, format: event.target.value })}>
      <option value="">{t.both}</option>
      <option value="txt">TXT</option>
      <option value="csv">CSV</option>
    </select>
  </div>
}
