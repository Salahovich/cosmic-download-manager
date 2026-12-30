import { ArrowLeft, CalendarDays } from 'lucide-react'
import { type KeyboardEvent, useRef, useState } from 'react'
import { Calendar } from './Calendar'
import { useSmoothSize } from '../ui/Dialog'
import { Stepper } from '../ui/Stepper'
import {
  atClock,
  dayAfter,
  formatSoon,
  halfHourAfter,
  halfHourBefore,
  nextHalfHour,
  suggestTimes,
  toClock,
} from '../lib/waiting'

interface Props {
  /** The time it is set to already. */
  value?: number
  onPick: (at: number) => void
  /** Shows the calendar instead of the suggestions. */
  picking: boolean
  onPicking: (picking: boolean) => void
}

/** The arrow keys go from one time to the next. */
function goAlong(event: KeyboardEvent): void {
  const { activeElement } = document
  const next =
    event.key === 'ArrowRight'
      ? activeElement?.nextElementSibling
      : event.key === 'ArrowLeft'
        ? activeElement?.previousElementSibling
        : undefined
  if (!(next instanceof HTMLElement)) return
  // The panel around it knows these keys, too.
  event.preventDefault()
  next.focus()
}

/** Times to start at: a few that are one click away, or any other one from a calendar. */
export function SnoozePicker({ value, onPick, picking, onPicking }: Props) {
  const [now] = useState(Date.now)
  if (picking) return <OwnTime now={now} value={value} onPick={onPick} onBack={() => onPicking(false)} />
  return (
    <div className="snooze-times" role="group" aria-label="Start in" onKeyDown={goAlong}>
      {suggestTimes(now).map(({ name, at }) => (
        <button
          key={name}
          type="button"
          title={formatSoon(at)}
          onClick={() => onPick(Math.max(at, Date.now() + 1000))}
        >
          {name}
        </button>
      ))}
      <button
        type="button"
        aria-label="Pick a date and time"
        title="Pick a date and time"
        onClick={() => onPicking(true)}
      >
        <CalendarDays size={16} aria-hidden />
      </button>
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
    <div className="snooze-own">
      <Calendar value={day} from={dayAfter(now, 0)} onChange={setDay}>
        <button type="button" className="icon-button" aria-label="Back" title="Back" onClick={onBack}>
          <ArrowLeft size={16} />
        </button>
      </Calendar>
      <div className="snooze-clock">
        <Stepper
          less="Half an hour earlier"
          more="Half an hour later"
          onLess={at === undefined || halfHourBefore(at) <= now ? undefined : () => move(halfHourBefore(at))}
          onMore={at === undefined ? undefined : () => move(halfHourAfter(at))}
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
        <p className={problem ? 'field-error' : 'note'} role="status">
          {problem ?? formatSoon(at!)}
        </p>
        <button type="button" className="button button-primary" disabled={Boolean(problem)} onClick={pick}>
          Snooze
        </button>
      </div>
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
