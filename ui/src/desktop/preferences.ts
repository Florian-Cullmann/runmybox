import { createContext, useContext } from 'react'

export const wallpapers = ['lake', 'tide', 'dusk', 'iris'] as const
export type Wallpaper = typeof wallpapers[number]
export const themes = ['light', 'dark'] as const
export type Theme = typeof themes[number]

export interface DesktopPreferences {
  wallpaper?: Wallpaper
  theme?: Theme
}

export const Preferences = createContext<{
  preferences: DesktopPreferences
  updatePreferences(patch: Partial<DesktopPreferences>): void
}>({ preferences: {}, updatePreferences() {} })

export function useDesktopPreferences() {
  return useContext(Preferences)
}

export function wallpaperName(choice?: Wallpaper) {
  return choice && wallpapers.includes(choice) ? choice : 'lake'
}

export function themeName(choice?: Theme) {
  return choice === 'dark' ? 'dark' : 'light'
}
