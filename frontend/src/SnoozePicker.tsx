import { useState } from 'react'
import { Select } from './Select'
import { atClock, clockOf, dayAfter, daysAhead, nextHalfHour, suggestTimes, toClock } from './waiting'

interface Props {
  /** The time it is set to already. */
  value?: number
  onPick: (at: number) => void
}

/** Times to start at: a few that are one click away, or any other one. */
export function SnoozePicker({ value, onPick }: Props) {
  const [now] = useState(Date.now)
  const first = value && value > now ? value : nextHalfHour(now)
  const [day, setDay] = useState(dayAfter(first, 0))
  const [clock, setClock] = useState(toClock(first))
  const [problem, setProblem] = useState('')

  const pick = (at: number | undefined): void => {
    if (at === undefined) setProblem('Fill in the time.')
    else if (at <= Date.now()) setProblem('That time has already passed.')
    else onPick(at)
  }
  const pickOwn = (): void => pick(atClock(day, clock))

  return (
    <div className="snooze-picker">
      <div className="snooze-times">
        {suggestTimes(now).map(({ name, at }) => (
          <button key={name} type="button" onClick={() => pick(at)}>
            {name} <span>{clockOf(at)}</span>
          </button>
        ))}
      </div>
      <h3>Another time</h3>
      <div className="snooze-own">
        <Select
          label="Day"
          value={day}
          choices={daysAhead(now)}
          onChange={(next) => {
            setDay(next)
            setProblem('')
          }}
        />
        <input
          type="time"
          aria-label="Time"
          aria-invalid={Boolean(problem) || undefined}
          value={clock}
          onChange={(event) => {
            setClock(event.target.value)
            setProblem('')
          }}
          onKeyDown={(event) => {
            if (event.key !== 'Enter') return
            // It may be in the form of a dialog.
            event.preventDefault()
            pickOwn()
          }}
        />
        <button type="button" className="button" onClick={pickOwn}>
          Snooze
        </button>
      </div>
      {problem ? (
        <p className="field-error" role="alert">
          {problem}
        </p>
      ) : (
        <p className="note">
          Cosmic has to be running, the tray is enough. If it is closed then, it starts the next time you open
          it.
        </p>
      )}
    </div>
  )
}
