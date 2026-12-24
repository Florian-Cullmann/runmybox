import { useContext, useEffect, useRef, useState } from 'react'
import type { AppWindowProps } from '../../desktop/app'
import { asText, useTransfer } from '../../desktop/transfer'
import { Language } from '../../i18n'
import { messages } from './messages'
import styles from './Window.module.css'

export default function Notes({ initialState, services, focused }: AppWindowProps) {
  const strings = messages.get(useContext(Language))
  const [text, setText] = useState(() =>
    initialState?.version === 1 && typeof initialState.data === 'string' ? initialState.data : '',
  )
  const pasted = asText(useTransfer().clipboard)
  const editor = useRef<HTMLTextAreaElement>(null)

  useEffect(() => {
    // Only take focus from the frame, never from a title bar control.
    if (focused && document.activeElement?.contains(editor.current)) editor.current?.focus()
  }, [focused])

  useEffect(() => {
    services.setMenu([{
      id: 'select-all',
      label: strings.selectAll,
      run() {
        editor.current?.focus()
        editor.current?.select()
      },
    }, {
      id: 'paste-files',
      label: strings.pasteFiles,
      disabled: !pasted,
      run() {
        const input = editor.current
        if (!input || !pasted) return
        input.setRangeText(pasted, input.selectionStart, input.selectionEnd, 'end')
        setText(input.value)
        services.publishState({ version: 1, data: input.value })
        input.focus()
      },
    }])
    return () => services.setMenu([])
  }, [services, strings.selectAll, strings.pasteFiles, pasted])

  useEffect(() => services.onBeforeClose(() =>
    !editor.current?.value || window.confirm(strings.discard),
  ), [services, strings.discard])

  return (
    <div className={styles.note}>
      <textarea
        ref={editor}
        aria-label={strings.label}
        placeholder={strings.placeholder}
        value={text}
        onChange={event => {
          const value = event.target.value
          setText(value)
          services.publishState({ version: 1, data: value })
        }}
      />
      <footer>
        <span>{strings.temporary}</span>
        <span>{strings.characters} · {text.length}</span>
      </footer>
    </div>
  )
}
