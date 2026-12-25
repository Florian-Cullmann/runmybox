import { createContext, useCallback, useLayoutEffect, useState } from 'react'

export const PhoneView = createContext(false)

// Orientation changes can swap the short edge without leaving phone mode.
function matches(pointer: MediaQueryList) {
  return pointer.matches && window.innerWidth <= 960 && Math.min(window.innerWidth, window.innerHeight) <= 600
}

export function usePhoneView() {
  const [pointer] = useState(() => window.matchMedia('(pointer: coarse)'))
  const [phone, setPhone] = useState(() => matches(pointer))
  const [switching, setSwitching] = useState(false)
  const showApps = useCallback(() => setSwitching(true), [])

  useLayoutEffect(() => {
    function change() {
      const next = matches(pointer)
      setPhone(next)
      if (!next) setSwitching(false)
    }
    pointer.addEventListener('change', change)
    window.addEventListener('resize', change)
    return () => {
      pointer.removeEventListener('change', change)
      window.removeEventListener('resize', change)
    }
  }, [pointer])

  return { phone, switching, showApps, resume: () => setSwitching(false) }
}
