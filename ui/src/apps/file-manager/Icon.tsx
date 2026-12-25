import folder from './folder.svg'
import type { Entry } from './workspace'

const paths = {
  refresh: 'M20 5v6h-6m6-1a8 8 0 1 0-1 7',
  link: 'M10 13a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-2 2m3 6a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7l2-2',
  archive: 'M3 4h18v5H3zM5 9v11h14V9M10 13h4',
  extract: 'M3 14v6h18v-6M12 3v12m-5-5 5 5 5-5',
  undo: 'M9 4 3 10l6 6M3 10h11a6 6 0 0 1 6 6v3',
  trash: 'M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7',
  rename: 'M14 5l5 5M3 21l5-1 13-13a2 2 0 0 0 0-3l-1-1a2 2 0 0 0-3 0L4 16ZM4 16l4 4',
  open: 'M12 5H4v15h16v-8M14 3h7v7M21 3 10 14',
  copy: 'M9 8h11v13H9zM15 5V3H4v13h2',
  cut: 'M9 6a3 3 0 1 1-6 0 3 3 0 1 1 6 0Zm0 12a3 3 0 1 1-6 0 3 3 0 1 1 6 0ZM8 8l12 12M8 16 20 4',
  paste: 'M8 5H5v16h14V5h-3M8 3h8v4H8zM9 12h6m-6 4h6',
  select: 'M3 9V3h6m6 0h6v6m0 6v6h-6m-6 0H3v-6m5-3 3 3 6-7',
  back: 'M20 12H4m7-7-7 7 7 7',
  forward: 'M4 12h16m-7-7 7 7-7 7',
  up: 'M12 20V4m-7 7 7-7 7 7',
  chevron: 'm9 6 6 6-6 6',
  plus: 'M12 4v16M4 12h16',
  close: 'M6 6l12 12M6 18 18 6',
  split: 'M3 4h18v16H3zM12 4v16',
  preview: 'M3 4h18v16H3zM15 4v16m2-12h2m-2 4h2',
  expand: 'M4 10V4h6m4 0h6v6m0 4v6h-6m-4 0H4v-6',
  reduce: 'M4 10h6V4m4 0v6h6m0 4h-6v6m-4 0v-6H4',
  search: 'M17 10a7 7 0 1 1-14 0 7 7 0 1 1 14 0Zm-2 5 6 6',
  drive: 'M3 9h18v5H3zM3 14v5h18v-5M3 9l2-5h14l2 5M6 11.5h1M6 16.5h1',
  lock: 'M5 10h14v11H5zM8 10V7a4 4 0 0 1 8 0v3M12 14v3',
  file: 'M5 3h9l5 5v13H5zM14 3v6h5M8 13h8m-8 4h6',
  image: 'M3 4h18v16H3zM3 17l5-5 4 4 4-6 5 7M10 9a1.5 1.5 0 1 1-3 0 1.5 1.5 0 1 1 3 0Z',
  video: 'M3 4h18v16H3zM10 8l6 4-6 4z',
  audio: 'M4 10v4m4-8v12m4-15v18m4-14v10m4-7v4',
  sheet: 'M4 3h16v18H4zM4 9h16M4 15h16M10 9v12',
  sidebar: 'M3 4h18v16H3zM9 4v16',
}

export function Icon({ name, size = 16 }: { name: keyof typeof paths, size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" stroke="currentColor" strokeWidth="1.7"
      fill="none" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d={paths[name]} />
    </svg>
  )
}

export function FileIcon({ item }: { item: Entry }) {
  if (item.denied) return <Icon name="lock" />
  if (!item.parent || item.server && item.parent === 'home') return <Icon name="drive" />
  if (item.kind === 'folder') return <img src={folder} width="18" height="18" alt="" draggable={false} />
  if (item.image) return <img src={item.image} width="18" height="14" alt="" draggable={false} />
  if (item.kind === 'image' || item.kind === 'video' || item.kind === 'audio') {
    return <span style={{ color: 'var(--accent)' }}><Icon name={item.kind} /></span>
  }
  if (item.kind === 'pdf') return <span style={{ color: 'var(--danger)' }}><Icon name="file" /></span>
  if (item.kind === 'csv') return <span style={{ color: 'var(--success)' }}><Icon name="sheet" /></span>
  return <Icon name="file" />
}
