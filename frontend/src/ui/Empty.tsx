import { ArrowDownToLine, ChartLine, CircleCheck, type LucideIcon, SearchX, ShieldCheck } from 'lucide-react'
import type { ReactNode } from 'react'
import type { Kind } from '../backend/types'
import { FileIcon } from '../icons/FileIcon'
import type { View } from '../lib/views'

/** Three files that say what belongs on the page. */
const EXAMPLES: Record<Kind, string[]> = {
  video: ['a.mkv', 'a.mp4', 'a.mov'],
  image: ['a.png', 'a.jpg', 'a.svg'],
  audio: ['a.flac', 'a.mp3', 'a.wav'],
  document: ['a.docx', 'a.pdf', 'a.xlsx'],
  program: ['a.msi', 'a.exe', 'a.apk'],
  archive: ['a.7z', 'a.zip', 'a.rar'],
  other: ['a.torrent', 'a', 'a.ttf'],
}

const NOTES: Record<View, string> = {
  all: 'No downloads yet',
  unfinished: 'Nothing is running',
  finished: 'Nothing finished yet',
  failed: 'Nothing has failed',
  video: 'No videos yet',
  image: 'No images yet',
  audio: 'No sounds yet',
  document: 'No documents yet',
  program: 'No programs yet',
  archive: 'No archives yet',
  other: 'No other files yet',
}

const BADGES: Partial<Record<View, LucideIcon>> = {
  all: ArrowDownToLine,
  unfinished: ArrowDownToLine,
  finished: CircleCheck,
  failed: ShieldCheck,
}

/** A picture and a few words, for a page with nothing on it. */
function EmptyPage({ art, note, children }: { art: ReactNode; note: string; children?: ReactNode }) {
  return (
    <div className="empty">
      <div className="empty-art" aria-hidden>
        {art}
      </div>
      <p>{note}</p>
      {children}
    </div>
  )
}

const Badge = ({ icon: Icon, tone }: { icon: LucideIcon; tone?: string }) => (
  <span className="empty-badge" data-tone={tone}>
    <Icon size={44} strokeWidth={1.6} />
  </span>
)

export function EmptyView({ view }: { view: View }) {
  const icon = BADGES[view]
  return (
    <EmptyPage
      note={NOTES[view]}
      art={
        icon ? (
          <Badge icon={icon} tone={view} />
        ) : (
          EXAMPLES[view as Kind].map((name) => (
            <FileIcon key={name} name={name} kind={view as Kind} size={84} />
          ))
        )
      }
    />
  )
}

export function NoMatches({ onReset }: { onReset: () => void }) {
  return (
    <EmptyPage art={<Badge icon={SearchX} />} note="Nothing matches">
      <button className="button" onClick={onReset}>
        Show all
      </button>
    </EmptyPage>
  )
}

export const NoStatistics = () => (
  <EmptyPage art={<Badge icon={ChartLine} />} note="No downloads in this period" />
)
