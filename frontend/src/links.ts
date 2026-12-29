import type { Kind } from './backend/types'

const EXTENSIONS: Record<Exclude<Kind, 'other'>, string> = {
  video: 'mp4 mkv webm mov avi m4v mpg mpeg ts',
  audio: 'mp3 flac wav m4a ogg opus aac wma',
  image: 'jpg jpeg png gif webp avif svg heic tif tiff bmp psd',
  document: 'pdf doc docx xls xlsx ppt pptx txt md csv epub rtf odt ods json xml',
  archive: 'zip rar 7z tar gz xz bz2 zst tgz iso img',
  program: 'exe msi msix apk dmg pkg deb rpm appimage jar',
}

const KIND_OF = new Map<string, Kind>(
  Object.entries(EXTENSIONS).flatMap(([kind, list]) =>
    list.split(' ').map((extension) => [extension, kind as Kind] as const),
  ),
)

export function kindOf(name: string): Kind {
  return KIND_OF.get(name.split('.').at(-1)!.toLowerCase()) ?? 'other'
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
