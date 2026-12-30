import type { Kind } from '../backend/types'

export const EXTENSIONS: Record<Exclude<Kind, 'other'>, string> = {
  video: 'mp4 mkv webm mov avi m4v mpg mpeg ts flv wmv 3gp 3g2 ogv vob mts m2ts f4v asf rmvb',
  audio: 'mp3 flac wav m4a ogg opus aac wma aiff aif alac ape mka amr mid midi weba m4b aax m3u m3u8 pls',
  image:
    'jpg jpeg png gif webp avif svg heic heif tif tiff bmp ico jfif jxl tga icns psd psb xcf kra ai eps cdr raw cr2 cr3 nef arw dng orf rw2 raf fig sketch indd',
  document:
    'pdf doc docx docm odt rtf pages xls xlsx xlsm xlsb ods numbers csv tsv ppt pptx pptm pps ppsx odp key txt md log tex epub mobi azw azw3 fb2 cbz cbr djvu xps json xml yaml yml srt vtt ass eml ics',
  archive:
    'zip rar 7z tar gz xz bz2 zst tgz tbz2 txz lz lzma lz4 cab arj iso img vhd vhdx vmdk qcow2 ova wim',
  program:
    'exe msi msix msixbundle appx apk apks xapk aab ipa dmg pkg deb rpm appimage run flatpak snap jar crx xpi vsix bat cmd ps1 sh',
}

const KIND_OF = new Map<string, Kind>(
  Object.entries(EXTENSIONS).flatMap(([kind, list]) =>
    list.split(' ').map((extension) => [extension, kind as Kind] as const),
  ),
)

export function kindOf(name: string): Kind {
  const dot = name.lastIndexOf('.')
  return (dot >= 0 && KIND_OF.get(name.slice(dot + 1).toLowerCase())) || 'other'
}

/** Finds the web and magnet links in pasted or dropped text, in order and without repeats. */
export function findLinks(text: string): string[] {
  const found = new Set<string>()
  for (const match of text.matchAll(/(?:https?:\/\/|magnet:\?)[^\s<>"'`]+/gi)) {
    const link = trimLink(match[0])
    if (isMagnet(link)) {
      if (hashOf(link)) found.add(link)
    } else if (URL.canParse(link)) found.add(new URL(link).href)
  }
  return [...found]
}

/** Whether a link names a torrent instead of a place on a website. */
export const isMagnet = (link: string): boolean => /^magnet:/i.test(link)

/** What names the torrent of a magnet link, so that two links to the same one can be compared. */
export const hashOf = (link: string): string | undefined =>
  /[?&]xt(?:\.\d+)?=urn:bt[im]h:([a-z0-9]{32,})/i.exec(link)?.[1]?.toLowerCase()

/** Whether two links lead to the same files. */
export const isSameLink = (one: string, other: string): boolean =>
  one === other || (isMagnet(one) && isMagnet(other) && hashOf(one) === hashOf(other))

/** Drops punctuation that belongs to the sentence around a link, not to the link. */
function trimLink(link: string): string {
  let trimmed = link.replace(/[.,;:!?]+$/, '')
  while (trimmed.endsWith(')') && count(trimmed, ')') > count(trimmed, '(')) {
    trimmed = trimmed.slice(0, -1)
  }
  return trimmed
}

const count = (text: string, character: string): number => text.split(character).length - 1

export function hostOf(url: string): string {
  return URL.canParse(url) ? new URL(url).host.replace(/^www\./, '') : url
}

export function nameFromLink(url: string): string {
  const { pathname, host, searchParams } = new URL(url)
  // The engine uses the same name until it knows what is in the torrent.
  if (isMagnet(url))
    return searchParams.get('dn')?.trim() || `Torrent ${hashOf(url)?.slice(0, 8) ?? ''}`.trim()
  const last = pathname.split('/').filter(Boolean).at(-1)
  if (!last) return `${host}.html`
  try {
    return decodeURIComponent(last)
  } catch {
    return last
  }
}

/** The archives that Cosmic can choose files from, and how people write them. */
const ARCHIVES: Record<string, string> = { zip: 'ZIP', '7z': '7z', rar: 'RAR', iso: 'ISO' }

/** The ending of such an archive, or undefined for anything else. */
export function archiveOf(name: string): string | undefined {
  const ending = name.slice(name.lastIndexOf('.') + 1).toLowerCase()
  return name.includes('.') && Object.hasOwn(ARCHIVES, ending) ? ending : undefined
}

export const archiveName = (ending = ''): string => ARCHIVES[ending] ?? 'ZIP'
