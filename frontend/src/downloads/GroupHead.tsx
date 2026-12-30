import { AlarmClock, ChevronRight, Pause, Pencil, Play, Trash2, Ungroup } from 'lucide-react'
import { run } from '../ui/run'
import { backend } from '../backend'
import type { Download, Group } from '../backend/types'
import { useChanged } from './actions'
import { Checkbox } from '../ui/Checkbox'
import { FileIcon } from '../icons/FileIcon'
import { formatBytes, formatSpeed, formatTimeLeft } from '../lib/format'
import { totalOf } from '../lib/lines'
import { Menu } from '../ui/Menu'
import { Bar } from './Progress'
import { formatSoon, isInLine, isSnoozed } from '../lib/waiting'

interface Props {
  group: Group
  /** The downloads that are listed under it. */
  members: Download[]
  /** Everything in it, also what is finished or filtered out. */
  all: Download[]
  open: boolean
  selected: ReadonlySet<string>
  onSelect: (ids: string[], on: boolean) => void
  onSnooze: (ids: string[]) => void
  onRename: (group: Group) => void
  onRemove: (ids: string[]) => void
}

/** The line above the downloads of a group, with their progress together. */
export function GroupHead(props: Props) {
  const { group, members, all, open, selected, onSelect, onRename, onRemove } = props
  const total = totalOf(all)
  const ids = members.map(({ id }) => id)
  const chosen = ids.filter((id) => selected.has(id)).length
  const running = all.filter(isInLine).map(({ id }) => id)
  const snoozed = all.filter((download) => isSnoozed(download))
  const stopped = all.filter(({ status }) => status === 'paused' || status === 'failed').map(({ id }) => id)
  const unfinished = all.filter(({ status }) => status !== 'finished').map(({ id }) => id)
  const state = total.speed
    ? formatSpeed(total.speed)
    : total.active
      ? 'Connecting'
      : running.length
        ? 'Waiting'
        : snoozed.length
          ? 'Snoozed'
          : total.paused
            ? 'Paused'
            : 'Failed'
  const beneath =
    total.size && total.speed
      ? formatTimeLeft((total.size - total.received) / total.speed)
      : state === 'Snoozed'
        ? formatSoon(Math.min(...snoozed.map(({ startAt }) => startAt!)))
        : ''
  const pause = running.length > 0
  const pop = useChanged(pause) ? 'pop' : undefined
  const [action, act] = pause
    ? ['Pause', () => backend.pause(running)]
    : stopped.length
      ? ['Resume', () => backend.resume(stopped)]
      : ['Start', () => backend.startNow(snoozed.map(({ id }) => id))]

  return (
    <li className="group" data-id={`group-${group.id}`} data-open={open || undefined}>
      <div className="row-head">
        <Checkbox
          label={`Select everything in ${group.name}`}
          checked={chosen > 0 && chosen === ids.length}
          mixed={chosen > 0 && chosen < ids.length}
          onChange={() => onSelect(ids, chosen < ids.length)}
        />
        <button
          className="row-main"
          aria-expanded={open}
          onClick={() => run(() => backend.editGroup(group.id, { collapsed: open }))}
        >
          <span className="row-icon group-icon">
            {all.slice(0, 3).map(({ id, name, kind, torrent }) => (
              <FileIcon key={id} name={name} kind={kind} torrent={torrent} size={28} />
            ))}
          </span>
          <span className="row-title">
            <span className="group-name">
              <span className="row-name" title={group.name}>
                {group.name}
              </span>
              <ChevronRight size={15} className="chevron" aria-hidden />
            </span>
            <span className="row-meta">
              <span>
                {total.finished} of {total.files} finished
              </span>
              <span className="row-size">{total.size ? formatBytes(total.size) : ''}</span>
              {total.failed > 0 && <span className="group-failed">{total.failed} failed</span>}
            </span>
          </span>
          <span className="row-side">
            <span className="row-state">
              {state === 'Snoozed' && <AlarmClock size={14} aria-hidden />}
              {state}
            </span>
            {beneath && <span className="row-left">{beneath}</span>}
          </span>
        </button>
        <div className="row-actions">
          <button
            className="icon-button"
            aria-label={`${action} everything in ${group.name}`}
            title={action === 'Start' ? 'Start all now' : `${action} all`}
            onClick={() => run(act)}
          >
            {pause ? (
              <Pause key="pause" size={16} className={pop} />
            ) : (
              <Play key="play" size={16} className={pop} />
            )}
          </button>
          <Menu
            label={`More for ${group.name}`}
            items={() => [
              { label: 'Snooze', icon: AlarmClock, onSelect: () => props.onSnooze(unfinished) },
              { label: 'Rename', icon: Pencil, onSelect: () => onRename(group) },
              {
                label: 'Ungroup',
                icon: Ungroup,
                onSelect: () => run(() => backend.ungroup(all.map(({ id }) => id))),
              },
              { label: 'Cancel downloads', icon: Trash2, danger: true, onSelect: () => onRemove(unfinished) },
            ]}
          />
        </div>
      </div>
      <div className="progress">
        <Bar label={`Progress of ${group.name}`} progress={total.progress} active={total.active > 0} />
        <span className="percent">{Math.floor(total.progress * 100)}%</span>
      </div>
    </li>
  )
}
