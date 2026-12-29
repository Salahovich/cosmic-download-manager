import type { Kind } from './backend/types'

export type Tone = keyof typeof TONES

/** The colour of the page. White text is readable on all of them. */
export const TONES = {
  violet: '#6d42e8',
  pink: '#d62472',
  teal: '#0b8079',
  slate: '#56607a',
  red: '#d92d2a',
  blue: '#2463d8',
  green: '#157f45',
  orange: '#c94a16',
  amber: '#9c6508',
  indigo: '#4549c9',
  cyan: '#0c7596',
  ink: '#3d4560',
}

export interface FileType {
  /** A name in FileIcon.tsx, or one in brandGlyphs.json. */
  glyph: string
  tone: Tone
  /** The extension as the icon shows it. */
  label?: string
}

// Each line: glyph, colour, then the extensions that share them.
// Brand glyphs come from scripts/brand-glyphs.mjs.
const TABLE = `
play | violet | mp4 mkv webm mov avi m4v mpg mpeg ts flv wmv 3gp 3g2 ogv vob mts m2ts f4v asf rmvb
captions | slate | srt vtt ass ssa
music | pink | mp3 flac wav m4a ogg opus aac wma aiff aif alac ape mka amr mid midi weba
headphones | pink | m4b aax
list | pink | m3u m3u8 pls
image | teal | jpg jpeg png gif webp avif heic heif tif tiff bmp ico jfif jxl tga icns
camera | teal | raw cr2 cr3 nef arw dng orf rw2 raf
pen | orange | svg ai eps cdr
layers | blue | psd psb xcf kra afphoto indd
figma | ink | fig
sketch | orange | sketch
text | red | pdf ps djvu xps
text | blue | doc docx docm dotx odt rtf pages wps
table | green | xls xlsx xlsm xlsb ods numbers csv tsv
slides | orange | ppt pptx pptm pps ppsx odp key
text | slate | txt log nfo tex
markdown | ink | md
book | cyan | epub mobi azw azw3 fb2 cbz cbr
mail | cyan | eml msg pst
calendar | cyan | ics
archive | amber | zip rar 7z tar gz xz bz2 zst tgz tbz2 txz lz lzma lz4 cab z arj
disc | indigo | iso img bin cue nrg mdf
drive | indigo | vhd vhdx vmdk vdi qcow2 ova ovf wim
window | blue | exe msi msix msixbundle appx appinstaller
android | green | apk apks xapk aab
apple | ink | dmg pkg ipa
package | orange | deb rpm appimage run
flatpak | ink | flatpak flatpakref
snapcraft | orange | snap
java | red | jar war
puzzle | indigo | crx xpi vsix
magnet | green | torrent
type | ink | ttf otf woff woff2 eot
box | cyan | stl obj fbx glb gltf step stp 3mf usdz
blender | orange | blend
box | red | dwg dxf
database | cyan | db sqlite sqlite3 sql mdb accdb parquet bak
braces | slate | json xml yaml yml toml ini cfg conf plist
globe | orange | html htm mhtml
code | indigo | css scss sass less vue jsx tsx c h cpp hpp cs java lua r dart
python | blue | py pyw whl
jupyter | orange | ipynb
javascript | amber | js mjs cjs
rust | orange | rs
go | cyan | go
php | indigo | php
ruby | red | rb gem
swift | orange | swift
kotlin | violet | kt
terminal | ink | sh bash zsh bat cmd ps1
gear | slate | dll sys so dat
lock | slate | pem crt cer p12 pfx gpg asc sig
`

const BY_EXTENSION = new Map<string, FileType>(
  TABLE.trim()
    .split('\n')
    .flatMap((line) => {
      const [glyph, tone, extensions] = line.split('|').map((cell) => cell.trim()) as [string, Tone, string]
      return extensions
        .split(' ')
        .map((extension) => [extension, { glyph, tone, label: extension.toUpperCase() }] as const)
    }),
)

/** For files whose extension says nothing. */
const BY_KIND: Record<Kind, FileType> = {
  video: { glyph: 'play', tone: 'violet' },
  audio: { glyph: 'music', tone: 'pink' },
  image: { glyph: 'image', tone: 'teal' },
  document: { glyph: 'text', tone: 'slate' },
  archive: { glyph: 'archive', tone: 'amber' },
  program: { glyph: 'window', tone: 'blue' },
  other: { glyph: 'file', tone: 'slate' },
}

export const FILE_TYPES: ReadonlyMap<string, FileType> = BY_EXTENSION

export function fileTypeOf(name: string, kind: Kind): FileType {
  const dot = name.lastIndexOf('.')
  return (dot > 0 && BY_EXTENSION.get(name.slice(dot + 1).toLowerCase())) || BY_KIND[kind]
}
