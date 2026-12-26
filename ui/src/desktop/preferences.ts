import { createContext, useContext } from 'react'
import type { Position } from './widgets/placement'

export const wallpapers = ['lake', 'tide', 'dusk', 'iris'] as const
export type Wallpaper = typeof wallpapers[number]
export const themes = ['light', 'dark'] as const
export type Theme = typeof themes[number]

export interface ShortcutPosition {
  appId: string
  left: number
  top: number
}

export interface DesktopPreferences {
  webTabs?: string[]
  muteHealth?: boolean
  wallpaper?: Wallpaper
  theme?: Theme
  clock?: Position
  shortcuts?: ShortcutPosition[]
  pins?: string[]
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
