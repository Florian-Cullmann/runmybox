import { createContext } from 'react'

// Request token for trusted built-ins only. Never publish it in window state.
export const SessionToken = createContext<string | null>(null)
export const SessionUser = createContext<string | null>(null)
export const SessionLock = createContext<(() => void) | null>(null)
