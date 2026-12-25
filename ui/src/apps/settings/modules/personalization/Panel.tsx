import { useContext, useId } from 'react'
import { Language } from '../../../../i18n'
import { useDesktopPreferences, wallpaperName, wallpapers } from '../../../../desktop/preferences'
import backgrounds from '../../../../desktop/Wallpaper.module.css'
import { Layout, type Navigation } from '../../Layout'
import { messages } from './messages'
import styles from './Panel.module.css'

export default function Panel(props: Navigation) {
  const group = useId()
  const t = messages.get(useContext(Language))
  const { preferences, updatePreferences } = useDesktopPreferences()
  const current = wallpaperName(preferences.wallpaper)
  return (
    <Layout {...props} locked={false} links={[]} overview={() => {}}>
      <div className={styles.panel}>
        <h2>{t.category}</h2>
        <div className={styles.preview} aria-hidden="true">
          <div className={backgrounds.surface} data-wallpaper={current}>
            <span /><span /><span />
          </div>
        </div>
        <fieldset>
          <legend>{t.wallpaper}</legend>
          <div className={styles.gallery}>
            {wallpapers.map(choice => (
              <label key={choice}>
                <input type="radio" name={group} checked={current === choice}
                  onChange={() => updatePreferences({ wallpaper: choice })} />
                <span className={backgrounds.surface} data-wallpaper={choice} />
                {t[choice]}
              </label>
            ))}
          </div>
          <button type="button" disabled={current === 'lake'}
            onClick={() => updatePreferences({ wallpaper: 'lake' })}>{t.reset}</button>
        </fieldset>
      </div>
    </Layout>
  )
}
