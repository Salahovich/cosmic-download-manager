import {
  ArrowLeft,
  CalendarDays,
  ChevronRight,
  Clock,
  Clock3,
  type LucideIcon,
  Minus,
  Moon,
  Plus,
  Sunrise,
} from 'lucide-react'
import { useRef, useState } from 'react'
import { Calendar } from './Calendar'
import { useSmoothSize } from './Dialog'
import {
  atClock,
  clockOf,
  dayAfter,
  formatSoon,
  halfHourAfter,
  halfHourBefore,
  nextHalfHour,
  type Suggestion,
  suggestTimes,
  toClock,
} from './waiting'

interface Props {
  /** The time it is set to already. */
  value?: number
  onPick: (at: number) => void
  /** Shows the calendar instead of the suggestions. */
  picking: boolean
  onPicking: (picking: boolean) => void
}

const ICONS: Record<Suggestion['name'], LucideIcon> = {
  'In 1 hour': Clock,
  'In 3 hours': Clock3,
  Tonight: Moon,
  'Tomorrow morning': Sunrise,
}

/** Times to start at: a few that are one click away, or any other one from a calendar. */
export function SnoozePicker({ value, onPick, picking, onPicking }: Props) {
  const [now] = useState(Date.now)
  if (picking) return <OwnTime now={now} value={value} onPick={onPick} onBack={() => onPicking(false)} />
  return (
    <div className="snooze-picker">
      <div className="snooze-times">
        {suggestTimes(now).map(({ name, at }) => {
          const Icon = ICONS[name]
          return (
            <button key={name} type="button" onClick={() => onPick(Math.max(at, Date.now() + 1000))}>
              <Icon size={16} aria-hidden />
              {name} <span>{clockOf(at)}</span>
            </button>
          )
        })}
        <hr />
        <button type="button" onClick={() => onPicking(true)}>
          <CalendarDays size={16} aria-hidden />
          Pick a date and time <ChevronRight size={15} aria-hidden />
        </button>
      </div>
      <p className="note">
        Cosmic has to be running, the tray is enough. If it is closed then, it starts the next time you open
        it.
      </p>
    </div>
  )
}

function OwnTime(props: { now: number; value?: number; onPick: (at: number) => void; onBack: () => void }) {
  const { now, value, onPick, onBack } = props
  const first = value && value > now ? value : nextHalfHour(now)
  const [day, setDay] = useState(dayAfter(first, 0))
  const [clock, setClock] = useState(toClock(first))
  const at = atClock(day, clock)
  const problem =
    at === undefined ? 'Fill in the time.' : at <= Date.now() ? 'That time has already passed.' : undefined

  const pick = (): void => {
    if (at !== undefined && at > Date.now()) onPick(at)
  }
  const move = (next: number): void => {
    setDay(dayAfter(next, 0))
    setClock(toClock(next))
  }

  return (
    <div className="snooze-picker">
      <Calendar value={day} from={dayAfter(now, 0)} onChange={setDay}>
        <button type="button" className="icon-button" aria-label="Back" title="Back" onClick={onBack}>
          <ArrowLeft size={16} />
        </button>
      </Calendar>
      <div className="snooze-own">
        <div className="snooze-clock" data-problem={problem ? true : undefined}>
          <button
            type="button"
            className="icon-button"
            aria-label="Half an hour earlier"
            disabled={at === undefined || halfHourBefore(at) <= now}
            onClick={() => move(halfHourBefore(at!))}
          >
            <Minus size={14} />
          </button>
          <input
            type="time"
            aria-label="Time"
            aria-invalid={Boolean(problem) || undefined}
            value={clock}
            onChange={(event) => setClock(event.target.value)}
            onKeyDown={(event) => {
              if (event.key !== 'Enter') return
              // It may be in the form of a dialog.
              event.preventDefault()
              pick()
            }}
          />
          <button
            type="button"
            className="icon-button"
            aria-label="Half an hour later"
            disabled={at === undefined}
            onClick={() => move(halfHourAfter(at!))}
          >
            <Plus size={14} />
          </button>
        </div>
        <button type="button" className="button button-primary" disabled={Boolean(problem)} onClick={pick}>
          Snooze
        </button>
      </div>
      <p className={problem ? 'field-error' : 'note'} role="status">
        {problem ?? `Starts ${formatSoon(at!)}`}
      </p>
    </div>
  )
}

/** The picker for a panel, which grows and shrinks with it. */
export function SnoozePanel(props: Pick<Props, 'value' | 'onPick'>) {
  const [picking, setPicking] = useState(false)
  const root = useRef<HTMLDivElement>(null)
  useSmoothSize(root)
  return (
    <div ref={root} className="snooze-panel">
      <SnoozePicker {...props} picking={picking} onPicking={setPicking} />
    </div>
  )
}
