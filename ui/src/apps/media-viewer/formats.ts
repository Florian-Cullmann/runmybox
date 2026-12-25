const jpeg = { kind: 'image', type: 'image/jpeg' } as const
const formats = {
  jpg: jpeg,
  jpeg,
  png: { kind: 'image', type: 'image/png' },
  webp: { kind: 'image', type: 'image/webp' },
  mp3: { kind: 'audio', type: 'audio/mpeg' },
  wav: { kind: 'audio', type: 'audio/wav' },
  mp4: { kind: 'video', type: 'video/mp4' },
} as const

type Format = typeof formats[keyof typeof formats]

export function mediaFormat(name: string): Format | undefined {
  const suffix = /\.([a-z0-9]+)$/i.exec(name)?.[1].toLowerCase()
  if (suffix && Object.hasOwn(formats, suffix)) return formats[suffix as keyof typeof formats]
}

// Reject mismatched containers before creating a URL. The native decoder
// checks the complete image or media stream and reports unsupported codecs.
export function matchesFormat(buffer: ArrayBuffer, type: Format['type']) {
  const bytes = new Uint8Array(buffer)
  const header = String.fromCharCode(...bytes.subarray(0, 12))
  switch (type) {
    case 'image/png': return header.startsWith('\x89PNG\r\n\x1a\n')
    case 'image/jpeg': return header.startsWith('\xff\xd8\xff')
    case 'image/webp': return header.startsWith('RIFF') && header.endsWith('WEBP')
    case 'audio/mpeg': return header.startsWith('ID3') || bytes[0] === 0xff && (bytes[1] & 0xe6) === 0xe2
    case 'video/mp4': return header.slice(4, 8) === 'ftyp'
    case 'audio/wav': {
      if (!header.startsWith('RIFF') || !header.endsWith('WAVE')) return false
      const view = new DataView(buffer)
      for (let offset = 12; offset + 8 <= bytes.length;) {
        const size = view.getUint32(offset + 4, true)
        if (offset + 8 + size > bytes.length) return false
        if (view.getUint32(offset) === 0x666d7420) { // "fmt "
          return size >= 16 && view.getUint16(offset + 8, true) === 1
        }
        offset += 8 + size + size % 2
      }
      return false
    }
  }
}
