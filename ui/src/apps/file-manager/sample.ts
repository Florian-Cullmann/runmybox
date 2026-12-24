import lake from '../../desktop/lake.webp'
import { catalog, type Entry } from './workspace'

// Mirror docs/development/sample-workspace.md. Dates are fictional and stable.
const folders: Entry[] = [
  { id: 'home', name: 'Home', kind: 'folder', modified: '2026-03-01' },
  { id: 'docs', parent: 'home', name: 'Documents', kind: 'folder', modified: '2026-03-02' },
  { id: 'photos', parent: 'home', name: 'Photos', kind: 'folder', modified: '2026-03-05' },
  { id: 'trip', parent: 'home', name: 'Trip plans', kind: 'folder', modified: '2026-03-07' },
  { id: 'empty', parent: 'home', name: 'Empty', kind: 'folder', modified: '2026-03-06' },
  { id: 'team', name: 'Field team', kind: 'folder', modified: '2026-03-04' },
  { id: 'inbox', parent: 'team', name: 'Inbox', kind: 'folder', modified: '2026-03-04' },
  { id: 'transfers', parent: 'team', name: 'Transfers', kind: 'folder', modified: '2026-03-05' },
  { id: 'restricted', name: 'Restricted', kind: 'folder', denied: true, modified: '2026-03-03' },
]

function document(id: string, parent: string, name: string, body: string): Entry {
  const text = body + '\n'
  return {
    id, parent, name, text, kind: name.endsWith('.csv') ? 'csv' : 'text',
    modified: '2026-03-05', size: new TextEncoder().encode(text).length,
  }
}

export const sample = catalog([
  ...folders,
  document('notes', 'docs', 'Notes.txt', 'Meet at the pier at nine.'),
  document('log', 'docs', 'Field log.txt', 'The trail is clear.'),
  document('caption', 'photos', 'Caption.txt', 'Blue hour on the lake.'),
  document('route', 'trip', 'Route.txt', 'Follow the north shore.'),
  document('packing', 'home', 'Packing list.csv', 'Item,Quantity\nCamera,1\nBattery,2'),
  document('readme', 'home', 'Read me.txt', 'Field trip materials.'),
  document('map', 'inbox', 'Notes.txt', 'Bring a paper map.'),
  { id: 'lake', parent: 'photos', name: 'Lake.webp', kind: 'image', modified: '2026-03-02', size: 359714, image: lake },
  { id: 'sample', parent: 'transfers', name: 'Sample.bin', kind: 'binary', modified: '2026-03-06', size: 1048576 },
])
