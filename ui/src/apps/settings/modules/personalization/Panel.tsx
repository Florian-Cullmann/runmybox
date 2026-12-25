import { useContext, useId } from 'react'
import { Language } from '../../../../i18n'
import { themeName, themes, useDesktopPreferences, wallpaperName, wallpapers } from '../../../../desktop/preferences'
import backgrounds from '../../../../desktop/Wallpaper.module.css'
import { Glyph, Layout, type Navigation } from '../../Layout'
import { messages } from './messages'
import styles from './Panel.module.css'

const icons = {
  light: 'M17 12a5 5 0 1 1-10 0 5 5 0 0 1 10 0ZM12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5',
  dark: 'M21 13A9 9 0 1 1 11 3a7.5 7.5 0 0 0 10 10Z',
}

export default function Panel(props: Navigation) {
  const group = useId()
  const themeGroup = useId()
  const t = messages.get(useContext(Language))
  const { preferences, updatePreferences } = useDesktopPreferences()
  const current = wallpaperName(preferences.wallpaper)
  return (
    <Layout {...props} locked={false} links={[]} overview={() => {}}>
      <div className={styles.panel}>
        <h2>{t.category}</h2>
        <div className={styles.appearance}>
          <fieldset className={styles.theme}>
            <legend>{t.theme}</legend>
            {themes.map(choice => (
              <label key={choice}>
                <Glyph path={icons[choice]} />
                {t[choice]}
                <input type="radio" name={themeGroup} checked={themeName(preferences.theme) === choice}
                  onChange={() => updatePreferences({ theme: choice })} />
              </label>
            ))}
          </fieldset>
          <div className={styles.preview} aria-hidden="true">
            <div className={backgrounds.surface} data-wallpaper={current}>
              <span /><span /><span />
            </div>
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
