import {
  Archive,
  BookOpen,
  Box,
  Braces,
  Calendar,
  Camera,
  Captions,
  CodeXml,
  Cog,
  Database,
  Disc3,
  File,
  Globe,
  HardDrive,
  Headphones,
  Image,
  Layers,
  ListMusic,
  Lock,
  type LucideIcon,
  Magnet,
  Mail,
  Music,
  AppWindow,
  Package,
  PenTool,
  Play,
  Presentation,
  Puzzle,
  Table2,
  TextAlignStart,
  Terminal,
  Type,
} from 'lucide-react'
import type { Kind, Torrent } from '../backend/types'
import brands from './brandGlyphs.json'
import { fileTypeOf, TONES } from './fileTypes'

const GLYPHS: Record<string, LucideIcon> = {
  play: Play,
  captions: Captions,
  music: Music,
  headphones: Headphones,
  list: ListMusic,
  image: Image,
  camera: Camera,
  pen: PenTool,
  layers: Layers,
  text: TextAlignStart,
  table: Table2,
  slides: Presentation,
  book: BookOpen,
  mail: Mail,
  calendar: Calendar,
  archive: Archive,
  disc: Disc3,
  drive: HardDrive,
  window: AppWindow,
  package: Package,
  puzzle: Puzzle,
  magnet: Magnet,
  type: Type,
  box: Box,
  database: Database,
  braces: Braces,
  globe: Globe,
  code: CodeXml,
  terminal: Terminal,
  gear: Cog,
  lock: Lock,
  file: File,
}

/** The longer the extension, the smaller its letters, so that it fits on the page. */
const LETTERS = [0, 10, 10, 10, 8.6, 7.2, 6]

interface Props {
  name: string
  kind: Kind
  size?: number
  /** It can be a folder, or nobody knows yet what it is. */
  torrent?: Pick<Torrent, 'files' | 'many'>
}

/** A page in the colour of its type, with what is in it and its extension. */
export function FileIcon({ name, kind, size = 36, torrent }: Props) {
  if (torrent?.many) return <FolderIcon kind={kind} size={size} />
  const { glyph, tone, label = '' } = fileTypeOf(torrent?.files === 0 ? 'a.torrent' : name, kind)
  const Glyph = GLYPHS[glyph]
  const letters = LETTERS[label.length]
  const side = letters ? 13 : 16
  const place = { x: 16 - side / 2, y: letters ? 10 : 14, width: side, height: side }
  return (
    <svg className="file-icon" width={size * 0.8} height={size} viewBox="0 0 32 40" aria-hidden>
      <path fill={TONES[tone]} d="M6 0h15l11 11v23a6 6 0 0 1-6 6H6a6 6 0 0 1-6-6V6a6 6 0 0 1 6-6z" />
      <path fill="#fff" fillOpacity=".34" d="M21 0l11 11h-8a3 3 0 0 1-3-3z" />
      {Glyph ? (
        <Glyph {...place} color="#fff" strokeWidth={2.4} {...(glyph === 'play' && { fill: '#fff' })} />
      ) : (
        <svg {...place} viewBox="0 0 24 24" fill="#fff">
          <path d={(brands as Record<string, string>)[glyph]} />
        </svg>
      )}
      {letters && (
        <text x="16" y="35" fontSize={letters} textAnchor="middle" fill="#fff">
          {label}
        </text>
      )}
    </svg>
  )
}

/** A folder in the colour of what most of it is. */
function FolderIcon({ kind, size }: { kind: Kind; size: number }) {
  const { glyph, tone } = fileTypeOf('', kind)
  const Glyph = GLYPHS[glyph]!
  return (
    <svg className="file-icon" width={size * 0.8} height={size} viewBox="0 0 32 40" aria-hidden>
      <path
        fill={TONES[tone]}
        d="M4 6h8.5a4 4 0 0 1 2.8 1.2L18 10h10a4 4 0 0 1 4 4v16a4 4 0 0 1-4 4H4a4 4 0 0 1-4-4V10a4 4 0 0 1 4-4z"
      />
      <path
        fill="#fff"
        fillOpacity=".34"
        d="M0 15.5V10a4 4 0 0 1 4-4h8.5a4 4 0 0 1 2.8 1.2L18 10h10a4 4 0 0 1 4 4v1.5z"
      />
      <Glyph
        x={9.5}
        y={18}
        width={13}
        height={13}
        color="#fff"
        strokeWidth={2.4}
        {...(glyph === 'play' && { fill: '#fff' })}
      />
    </svg>
  )
}
