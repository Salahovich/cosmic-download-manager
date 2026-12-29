import { ChevronRight, Pause, Pencil, Play, Trash2, Ungroup } from 'lucide-react'
import type { Run } from './App'
import { backend } from './backend'
import type { Download, Group } from './backend/types'
import { Checkbox } from './Checkbox'
import { FileIcon } from './FileIcon'
import { formatBytes, formatSpeed, formatTimeLeft } from './format'
import { totalOf } from './lines'
import { Menu } from './Menu'
import { Bar } from './Progress'
import { paceOf, shiftColor } from './shift'

interface Props {
  group: Group
  /** The downloads that are listed under it. */
  members: Download[]
  /** Everything in it, also what is finished or filtered out. */
  all: Download[]
  open: boolean
  selected: ReadonlySet<string>
  onSelect: (ids: string[], on: boolean) => void
  onRename: (group: Group) => void
  onRemove: (ids: string[]) => void
  run: Run
}

/** The line above the downloads of a group, with their progress together. */
export function GroupHead({ group, members, all, open, selected, onSelect, onRename, onRemove, run }: Props) {
  const total = totalOf(all)
  const ids = members.map(({ id }) => id)
  const chosen = ids.filter((id) => selected.has(id)).length
  const running = all.filter(({ status }) => status === 'active' || status === 'queued').map(({ id }) => id)
  const stopped = all.filter(({ status }) => status === 'paused' || status === 'failed').map(({ id }) => id)
  const unfinished = [...running, ...stopped]
  const state = total.speed
    ? formatSpeed(total.speed)
    : total.active
      ? 'Connecting'
      : total.waiting
        ? 'Waiting'
        : total.paused
          ? 'Paused'
          : 'Failed'
  const timeLeft =
    total.size && total.speed ? formatTimeLeft((total.size - total.received) / total.speed) : ''
  const pause = running.length > 0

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
            {all.slice(0, 3).map(({ id, name, kind }) => (
              <FileIcon key={id} name={name} kind={kind} size={28} />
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
              {total.failed > 0 && <span className="group-failed">{total.failed} failed</span>}
            </span>
          </span>
          <span className="row-site" />
          <span className="row-size">{total.size ? formatBytes(total.size) : ''}</span>
          <span className="row-side">
            <span className="row-state">{state}</span>
            {timeLeft && <span className="row-left">{timeLeft}</span>}
          </span>
        </button>
        <div className="row-actions">
          <button
            className="icon-button"
            aria-label={`${pause ? 'Pause' : 'Resume'} everything in ${group.name}`}
            title={pause ? 'Pause all' : 'Resume all'}
            onClick={() => run(() => (pause ? backend.pause(running) : backend.resume(stopped)))}
          >
            {pause ? (
              <Pause key="pause" size={16} className="pop" />
            ) : (
              <Play key="play" size={16} className="pop" />
            )}
          </button>
          <Menu
            label={`More for ${group.name}`}
            items={() => [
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
        <Bar
          label={`Progress of ${group.name}`}
          progress={total.progress}
          active={total.active > 0}
          color={total.speed ? shiftColor(paceOf(total.speed, total.peak, null)) : undefined}
        />
        <span className="percent">{Math.floor(total.progress * 100)}%</span>
      </div>
    </li>
  )
}
