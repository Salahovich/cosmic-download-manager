import {
  AlarmClock,
  Fingerprint,
  FolderOpen,
  Link,
  type LucideIcon,
  Pause,
  Pencil,
  Play,
  RotateCw,
  Share2,
  SquareArrowOutUpRight,
  Trash2,
  Ungroup,
  Unplug,
  X,
} from 'lucide-react'
import { memo, useRef } from 'react'
import { run } from '../ui/run'
import { backend } from '../backend'
import type { Download } from '../backend/types'
import { isBlocked, isComplete, type MainState } from '../lib/checking'
import { Menu, type MenuItem } from '../ui/Menu'
import { copy } from '../ui/Toast'
import { isSnoozed } from '../lib/waiting'
import { t } from '../lib/lang'

/** What rows and cards need to know about their download, and what they can do with it. */
export interface ItemProps {
  download: Download
  open: boolean
  selected: boolean
  grouped: boolean
  /** Its place among the downloads that were just added. */
  arrival?: number
  onToggle: (id: string) => void
  onSelect: (id: string, range: boolean) => void
  onEdit: (download: Download) => void
  onSnooze: (ids: string[]) => void
  /** Compares a finished file with its checksum. */
  onCheck: (id: string) => void
  onRemove: (download: Download, deleteFile: boolean) => void
}

const MAIN: Record<MainState, { name: string; title: (name: string) => string; icon: LucideIcon }> = {
  snoozed: { name: t('Start now'), title: (name: string) => t('Start {0} now', name), icon: Play },
  queued: { name: t('Pause'), title: (name: string) => t('Pause {0}', name), icon: Pause },
  active: { name: t('Pause'), title: (name: string) => t('Pause {0}', name), icon: Pause },
  paused: { name: t('Resume'), title: (name: string) => t('Resume {0}', name), icon: Play },
  failed: { name: t('Try again'), title: (name: string) => t('Try {0} again', name), icon: RotateCw },
  finished: { name: t('Open'), title: (name: string) => t('Open {0}', name), icon: SquareArrowOutUpRight },
  checking: {
    name: t('You can open it after the check'),
    title: (name: string) => t('Open {0}', name),
    icon: SquareArrowOutUpRight,
  },
  blocked: {
    name: t('Show in folder'),
    title: (name: string) => t('Show {0} in its folder', name),
    icon: FolderOpen,
  },
}

/** True from the first change on, so that nothing pops in just because a list was drawn. */
export function useChanged(value: unknown): boolean {
  const first = useRef({ value, changed: false }).current
  if (first.value !== value) first.changed = true
  return first.changed
}

/** The one button that makes the most sense in the state of a download. */
export const MainAction = memo(function MainAction({
  id,
  name,
  state,
}: Pick<Download, 'id' | 'name'> & { state: MainState }) {
  const { name: action, title, icon: Icon } = MAIN[state]
  const changed = useChanged(action)
  const act = (): Promise<void> => {
    if (state === 'snoozed') return backend.startNow([id])
    if (state === 'finished') return backend.open(id)
    if (state === 'blocked') return backend.showInFolder(id)
    return state === 'active' || state === 'queued' ? backend.pause([id]) : backend.resume([id])
  }
  return (
    <button
      className="icon-button"
      aria-label={title(name)}
      title={action}
      disabled={state === 'checking'}
      onClick={() => run(act)}
    >
      {/* The key makes a new icon, which pops in. */}
      <Icon key={action} size={16} className={changed ? 'pop' : undefined} />
    </button>
  )
})

export function MoreActions({
  download,
  grouped,
  onEdit,
  onSnooze,
  onCheck,
  onRemove,
}: Omit<ItemProps, 'open' | 'selected'>) {
  const { id, name, url, status, torrent, inside } = download
  const finished = isComplete(download)
  const opens = status === 'finished' && !isBlocked(download)
  const items = (): MenuItem[] => [
    ...(finished
      ? [
          ...(opens
            ? [{ label: t('Open'), icon: SquareArrowOutUpRight, onSelect: () => run(() => backend.open(id)) }]
            : []),
          {
            label: t('Show in folder'),
            icon: FolderOpen,
            onSelect: () => run(() => backend.showInFolder(id)),
          },
        ]
      : [
          ...(isSnoozed(download) || (status === 'queued' && download.oneByOne)
            ? [{ label: t('Start now'), icon: Play, onSelect: () => run(() => backend.startNow([id])) }]
            : []),
          { label: t('Snooze'), icon: AlarmClock, onSelect: () => onSnooze([id]) },
        ]),
    { label: t('Edit'), icon: Pencil, onSelect: () => onEdit(download) },
    { label: t('Copy link'), icon: Link, onSelect: () => run(() => copy(url, t('Link'))) },
    ...(finished && torrent
      ? [
          {
            label: torrent.sharing ? t('Stop sharing') : t('Share with others'),
            icon: torrent.sharing ? Unplug : Share2,
            onSelect: () => run(() => backend.share([id], !torrent.sharing)),
          },
        ]
      : []),
    // A folder has none, and a torrent was compared piece by piece already.
    ...(finished && !torrent && !inside?.many
      ? [{ label: t('Checksum'), icon: Fingerprint, onSelect: () => onCheck(id) }]
      : []),
    ...(grouped
      ? [
          {
            label: t('Take out of the group'),
            icon: Ungroup,
            onSelect: () => run(() => backend.ungroup([id])),
          },
        ]
      : []),
    finished
      ? { label: t('Remove from list'), icon: X, onSelect: () => onRemove(download, false) }
      : { label: t('Cancel download'), icon: X, danger: true, onSelect: () => onRemove(download, true) },
    ...(finished
      ? [
          {
            label: torrent?.many || inside?.many ? t('Delete files') : t('Delete file'),
            icon: Trash2,
            danger: true,
            onSelect: () => onRemove(download, true),
          },
        ]
      : []),
  ]
  return <Menu label={t('More for {0}', name)} items={items} />
}
