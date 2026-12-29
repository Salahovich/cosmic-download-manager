import {
  AppWindow,
  FileArchive,
  File,
  FileText,
  Film,
  Image,
  type LucideIcon,
  Music,
} from 'lucide-react'
import type { Kind } from './backend/types'

const ICONS: Record<Kind, LucideIcon> = {
  video: Film,
  audio: Music,
  image: Image,
  document: FileText,
  archive: FileArchive,
  program: AppWindow,
  other: File,
}

export function KindIcon({ kind, size = 16 }: { kind: Kind; size?: number }) {
  const Icon = ICONS[kind]
  return <Icon size={size} aria-hidden />
}
