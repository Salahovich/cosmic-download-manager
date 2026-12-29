import type { Kind } from './backend/types'

export const EXTENSIONS: Record<Exclude<Kind, 'other'>, string> = {
  video: 'mp4 mkv webm mov avi m4v mpg mpeg ts flv wmv 3gp 3g2 ogv vob mts m2ts f4v asf rmvb',
  audio: 'mp3 flac wav m4a ogg opus aac wma aiff aif alac ape mka amr mid midi weba m4b aax m3u m3u8 pls',
  image: 'jpg jpeg png gif webp avif svg heic heif tif tiff bmp ico jfif jxl tga icns psd psb xcf kra ai eps cdr raw cr2 cr3 nef arw dng orf rw2 raf fig sketch indd',
  document: 'pdf doc docx docm odt rtf pages xls xlsx xlsm xlsb ods numbers csv tsv ppt pptx pptm pps ppsx odp key txt md log tex epub mobi azw azw3 fb2 cbz cbr djvu xps json xml yaml yml srt vtt ass eml ics',
  archive: 'zip rar 7z tar gz xz bz2 zst tgz tbz2 txz lz lzma lz4 cab arj iso img vhd vhdx vmdk qcow2 ova wim',
  program: 'exe msi msix msixbundle appx apk apks xapk aab ipa dmg pkg deb rpm appimage run flatpak snap jar crx xpi vsix bat cmd ps1 sh',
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

/** Finds the web links in pasted or dropped text, in order and without repeats. */
export function findLinks(text: string): string[] {
  const found = new Set<string>()
  for (const match of text.matchAll(/https?:\/\/[^\s<>"'`]+/gi)) {
    const link = trimLink(match[0])
    if (URL.canParse(link)) found.add(new URL(link).href)
  }
  return [...found]
}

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
  const { pathname, host } = new URL(url)
  const last = pathname.split('/').filter(Boolean).at(-1)
  if (!last) return `${host}.html`
  try {
    return decodeURIComponent(last)
  } catch {
    return last
  }
}
