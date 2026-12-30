import {
  AlarmClock,
  Group as GroupIcon,
  Link,
  type LucideIcon,
  Pause,
  Pencil,
  Play,
  RotateCw,
  Trash2,
  X,
} from 'lucide-react'
import { backend } from '../backend'
import type { Download } from '../backend/types'
import { isChecking, isComplete } from '../lib/checking'
import { isSnoozed } from '../lib/waiting'
import { run } from '../ui/run'
import { copy } from '../ui/Toast'
import { t } from '../lib/lang'

/** What can be done with everything in the list. */
export interface EverythingProps {
  /** What the buttons work on. */
  running: string[]
  paused: string[]
  failed: string[]
  /** How many downloads are left after the search and the filters. */
  shown: number
  onRemoveAll: () => void
}

/** What can be done with the selected downloads. */
export interface SelectionProps {
  selected: Download[]
  onClear: () => void
  onEdit: (download: Download) => void
  onSnooze: (ids: string[]) => void
  onGroup: (downloads: Download[]) => void
  onRemove: (downloads: Download[]) => void
}

interface ActionProps {
  label: string
  icon: LucideIcon
  danger?: boolean
  /** Why the button has nothing to do. It stays where it is, but dimmed. */
  idle?: string | false
  onClick: () => void
}

const Action = (props: ActionProps) => (
  <button
    className={`button button-quiet${props.danger ? ' button-quiet-danger' : ''}`}
    title={props.idle || props.label}
    aria-label={props.label}
    disabled={Boolean(props.idle)}
    onClick={props.onClick}
  >
    <props.icon size={15} aria-hidden /> <span className="button-label">{props.label}</span>
  </button>
)

/** While nothing is selected, the buttons work on the whole list. */
export function EverythingActions({ running, paused, failed, shown, onRemoveAll }: EverythingProps) {
  return (
    <>
      <Action
        label={t('Pause all')}
        icon={Pause}
        idle={running.length === 0 && t('Nothing to pause')}
        onClick={() => run(() => backend.pause(running))}
      />
      <Action
        label={t('Resume all')}
        icon={Play}
        idle={paused.length === 0 && t('Nothing to resume')}
        onClick={() => run(() => backend.resume(paused))}
      />
      <Action
        label={t('Retry all')}
        icon={RotateCw}
        idle={failed.length === 0 && t('Nothing to retry')}
        onClick={() => run(() => backend.resume(failed))}
      />
      <Action
        label={t('Remove all')}
        icon={Trash2}
        danger
        idle={shown === 0 && t('Nothing to remove')}
        onClick={onRemoveAll}
      />
    </>
  )
}

export function SelectionActions({ selected, onClear, onEdit, onSnooze, onGroup, onRemove }: SelectionProps) {
  const ids = (statuses: Download['status'][]): string[] =>
    selected
      .filter((download) => statuses.includes(download.status) && !isChecking(download))
      .map((download) => download.id)
  const running = ids(['active', 'queued'])
  const stopped = ids(['paused', 'failed'])
  const snoozed = selected.filter((download) => isSnoozed(download)).map(({ id }) => id)
  const unfinished = selected.filter((download) => !isComplete(download))
  const oneGroup = unfinished.every(({ group }) => group && group === unfinished[0]!.group)

  return (
    <>
      <span className="toolbar-count toolbar-selected" aria-live="polite">
        {t('{0} selected', selected.length)}
      </span>
      <Action
        label={t('Pause')}
        icon={Pause}
        idle={running.length === 0 && t('Nothing to pause')}
        onClick={() => run(() => backend.pause(running))}
      />
      <Action
        label={t('Resume')}
        icon={Play}
        idle={stopped.length + snoozed.length === 0 && t('Nothing to resume')}
        onClick={() =>
          run(async () => {
            if (stopped.length) await backend.resume(stopped)
            if (snoozed.length) await backend.startNow(snoozed)
          })
        }
      />
      <Action
        label={t('Snooze')}
        icon={AlarmClock}
        idle={unfinished.length === 0 && t('Nothing to snooze')}
        onClick={() => onSnooze(unfinished.map(({ id }) => id))}
      />
      <Action
        label={t('Group')}
        icon={GroupIcon}
        idle={
          unfinished.length < 2
            ? t('Select two or more unfinished downloads')
            : oneGroup && t('Already together in a group')
        }
        onClick={() => onGroup(unfinished)}
      />
      <Action
        label={t('Edit')}
        icon={Pencil}
        idle={selected.length > 1 && t('Only one download can be edited at a time')}
        onClick={() => onEdit(selected[0]!)}
      />
      <Action
        label={t('Copy links')}
        icon={Link}
        onClick={() =>
          run(() =>
            copy(
              selected.map((download) => download.url).join('\n'),
              selected.length === 1 ? t('Link') : t('{0} links', selected.length),
            ),
          )
        }
      />
      <Action label={t('Remove')} icon={Trash2} danger onClick={() => onRemove(selected)} />
      <button
        className="icon-button toolbar-end"
        aria-label={t('Clear selection')}
        title={t('Clear selection')}
        onClick={onClear}
      >
        <X size={16} />
      </button>
    </>
  )
}
