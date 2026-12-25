import { createContext, useContext } from 'react'

export const wallpapers = ['lake', 'tide', 'dusk', 'iris'] as const
export type Wallpaper = typeof wallpapers[number]

export interface DesktopPreferences {
  wallpaper?: Wallpaper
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
