import { createContext, type ComponentType } from 'react'

export interface AppManifest {
  appId: string
  nameKey: string
  englishName: string
  localizedName?(language: string): string
  icon: string
  requiresSession?: boolean
  fromText?(text: string): WindowSnapshot
  /** Opt in to account recovery. Return only safe, supported context, never drafts or credentials. */
  recover?(snapshot: WindowSnapshot): WindowSnapshot | undefined
  initialSize?: { width: number, height: number }
  load(): Promise<{ default: ComponentType<AppWindowProps> }>
}

type Json = string | number | boolean | null | Json[] | { [key: string]: Json }

export interface WindowSnapshot {
  version: number
  data: Json
}

/** Open a fresh instance of the same module. Only the desktop chooses the app and window ID. */
export const OpenSibling = createContext<((initial: WindowSnapshot) => void) | undefined>(undefined)

export interface MenuAction {
  id: string
  label: string
  disabled?: boolean
  run(): void
}

/** Bound to the calling window. Apps never supply a target window ID. */
export interface WindowServices {
  setTitle(title: string): void
  requestFocus(): void
  requestClose(): void
  onBeforeClose(allow: () => boolean): () => void
  setMenu(actions: readonly MenuAction[]): void
  publishState(snapshot: WindowSnapshot): void
}

export interface AppWindowProps {
  windowId: string
  focused: boolean
  initialState?: WindowSnapshot
  services: WindowServices
}
