import type { AppWindowProps } from '../../desktop/app'
import { recoverWeb } from './recovery'
import { WebWindow } from './Web'
import Store from './Window'

export default function App({ initialState, focused, services }: AppWindowProps) {
  const web = initialState && recoverWeb(initialState)
  return web ? <WebWindow id={web.data} focused={focused} services={services} /> : <Store />
}
