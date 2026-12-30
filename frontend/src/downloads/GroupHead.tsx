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
import { t } from '../lib/lang'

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
  /** Nothing moves, and at least one of them waits for its time. */
  const asleep = !total.speed && !total.active && !running.length && snoozed.length > 0
  const state = total.speed
    ? formatSpeed(total.speed)
    : total.active
      ? t('Connecting')
      : running.length
        ? t('Waiting')
        : asleep
          ? t('Snoozed')
          : total.paused
            ? t('Paused')
            : t('Failed')
  const beneath =
    total.size && total.speed
      ? formatTimeLeft((total.size - total.received) / total.speed)
      : asleep
        ? formatSoon(Math.min(...snoozed.map(({ startAt }) => startAt!)))
        : ''
  const pause = running.length > 0
  const pop = useChanged(pause) ? 'pop' : undefined
  const [short, long, act] = pause
    ? [t('Pause all'), t('Pause everything in {0}', group.name), () => backend.pause(running)]
    : stopped.length
      ? [t('Resume all'), t('Resume everything in {0}', group.name), () => backend.resume(stopped)]
      : [
          t('Start all now'),
          t('Start everything in {0}', group.name),
          () => backend.startNow(snoozed.map(({ id }) => id)),
        ]

  return (
    <li className="group" data-id={`group-${group.id}`} data-open={open || undefined}>
      <div className="row-head">
        <Checkbox
          label={t('Select everything in {0}', group.name)}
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
              <span>{t('{0} of {1} finished', total.finished, total.files)}</span>
              <span className="row-size">{total.size ? formatBytes(total.size) : ''}</span>
              {total.failed > 0 && <span className="group-failed">{t('{0} failed', total.failed)}</span>}
            </span>
          </span>
          <span className="row-side">
            <span className="row-state">
              {asleep && <AlarmClock size={14} aria-hidden />}
              {state}
            </span>
            {beneath && <span className="row-left">{beneath}</span>}
          </span>
        </button>
        <div className="row-actions">
          <button className="icon-button" aria-label={long} title={short} onClick={() => run(act)}>
            {pause ? (
              <Pause key="pause" size={16} className={pop} />
            ) : (
              <Play key="play" size={16} className={pop} />
            )}
          </button>
          <Menu
            label={t('More for {0}', group.name)}
            items={() => [
              { label: t('Snooze'), icon: AlarmClock, onSelect: () => props.onSnooze(unfinished) },
              { label: t('Rename'), icon: Pencil, onSelect: () => onRename(group) },
              {
                label: t('Ungroup'),
                icon: Ungroup,
                onSelect: () => run(() => backend.ungroup(all.map(({ id }) => id))),
              },
              {
                label: t('Cancel downloads'),
                icon: Trash2,
                danger: true,
                onSelect: () => onRemove(unfinished),
              },
            ]}
          />
        </div>
      </div>
      <div className="progress">
        <Bar label={t('Progress of {0}', group.name)} progress={total.progress} active={total.active > 0} />
        <span className="percent">{Math.floor(total.progress * 100)}%</span>
      </div>
    </li>
  )
}
