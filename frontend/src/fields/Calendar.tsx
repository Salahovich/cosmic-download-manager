import { ChevronLeft, ChevronRight } from 'lucide-react'
import { type KeyboardEvent, type ReactNode, useEffect, useRef, useState } from 'react'
import { dayAfter, firstWeekday, monthAfter, monthDays } from '../lib/waiting'
import { backKey, locale, onKey, rtl, t } from '../lib/lang'

interface Props {
  /** Midnight of the chosen day. */
  value: number
  /** Midnight of the first day that can be chosen. */
  from: number
  onChange: (day: number) => void
  /** What comes before the name of the month. */
  children?: ReactNode
}

const STEPS: Record<string, number> = { [backKey]: -1, [onKey]: 1, ArrowUp: -7, ArrowDown: 7 }
const named = (time: number, options: Intl.DateTimeFormatOptions): string =>
  new Date(time).toLocaleDateString(locale, options)

/** One month to pick a day from. The arrow keys go from day to day. */
export function Calendar({ value, from, onChange, children }: Props) {
  const [month, setMonth] = useState(monthAfter(value, 0))
  const grid = useRef<HTMLDivElement>(null)
  const days = monthDays(month, firstWeekday())
  const inMonth = (day: number): boolean => monthAfter(day, 0) === month

  const choose = (day: number): void => {
    const next = Math.max(day, from)
    setMonth(monthAfter(next, 0))
    onChange(next)
  }
  // The chosen day has the focus from the start, and keeps it when it changes.
  useEffect(() => grid.current?.querySelector<HTMLElement>('[aria-pressed="true"]')?.focus(), [value])

  const keyDown = (event: KeyboardEvent): void => {
    const step = STEPS[event.key]
    const months = event.key === 'PageUp' ? -1 : event.key === 'PageDown' ? 1 : 0
    if (!step && !months) return
    event.preventDefault()
    const at = new Date(value)
    const last = new Date(at.getFullYear(), at.getMonth() + months + 1, 0).getDate()
    choose(
      step
        ? dayAfter(value, step)
        : new Date(at.getFullYear(), at.getMonth() + months, Math.min(at.getDate(), last)).getTime(),
    )
  }

  return (
    <div className="calendar">
      <header>
        {children}
        <h3 aria-live="polite">{named(month, { month: 'long', year: 'numeric' })}</h3>
        <button
          type="button"
          className="icon-button"
          aria-label={t('Month before')}
          disabled={month <= monthAfter(from, 0)}
          onClick={() => setMonth(monthAfter(month, -1))}
        >
          <ChevronLeft size={16} />
        </button>
        <button
          type="button"
          className="icon-button"
          aria-label={t('Next month')}
          onClick={() => setMonth(monthAfter(month, 1))}
        >
          <ChevronRight size={16} />
        </button>
      </header>
      <div className="calendar-week" aria-hidden>
        {days.slice(0, 7).map((day) => (
          <span key={day}>{named(day, { weekday: rtl ? 'narrow' : 'short' })}</span>
        ))}
      </div>
      <div
        key={month}
        ref={grid}
        className="calendar-days"
        role="group"
        aria-label={t('Day')}
        onKeyDown={keyDown}
      >
        {days.map((day) => (
          <button
            key={day}
            type="button"
            aria-label={named(day, { weekday: 'long', day: 'numeric', month: 'long' })}
            aria-pressed={day === value}
            aria-current={day === from ? 'date' : undefined}
            tabIndex={day === value ? 0 : -1}
            data-outside={!inMonth(day) || undefined}
            disabled={day < from}
            onClick={() => choose(day)}
          >
            {new Date(day).getDate()}
          </button>
        ))}
      </div>
    </div>
  )
}
