import { Check, CircleX, Moon, Power } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import type { Run } from './App'
import { backend } from './backend'
import type { DoneAction, WhenDone } from './backend/types'
import { Dialog } from './Dialog'
import { Popover } from './Popover'

const ACTIONS = {
  '': { name: 'Do nothing', icon: CircleX },
  sleep: { name: 'Sleep', icon: Moon },
  shutdown: { name: 'Shut down', icon: Power },
  quit: { name: 'Close Cosmic', icon: CircleX },
}

const TITLES: Record<Exclude<DoneAction, ''>, string> = {
  sleep: 'Going to sleep',
  shutdown: 'Shutting down',
  quit: 'Closing Cosmic',
}

/** Chooses what happens once, when nothing is left to download. */
export function WhenDoneButton({ action, busy, run }: { action: DoneAction; busy: boolean; run: Run }) {
  const { name, icon } = ACTIONS[action]
  const Icon = action ? icon : Power
  return (
    <Popover
      className="icon-button when-done"
      panelClassName="menu choices"
      label="When everything is done"
      title={action ? `When everything is done: ${name.toLowerCase()}` : 'When everything is done'}
      pressed={action !== ''}
      role="listbox"
      trigger={<Icon key={action} size={16} className={action && 'pop'} />}
    >
      {(close) => (
        <>
          <p className="menu-title">{busy ? 'When everything is done' : 'Nothing is downloading'}</p>
          {(Object.keys(ACTIONS) as DoneAction[]).map((key) => (
            <button
              key={key}
              type="button"
              role="option"
              aria-selected={key === action}
              disabled={!busy && key !== ''}
              onClick={() => {
                close()
                if (key !== action) void run(() => backend.setWhenDone(key))
              }}
            >
              <Check size={15} aria-hidden /> {ACTIONS[key].name}
            </button>
          ))}
        </>
      )}
    </Popover>
  )
}

/** The last minute, in which the person can still stop it. */
export function LastMinute({ whenDone, run }: { whenDone: WhenDone; run: Run }) {
  const action = whenDone.action || 'quit'
  const at = whenDone.at ?? 0
  const [now, setNow] = useState(Date.now)
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 250)
    return () => clearInterval(timer)
  }, [])
  const left = Math.max(0, Math.ceil((at - now) / 1000))
  /** Any way to close it means no, except for the button that says yes. */
  const agreed = useRef(false)
  return (
    <Dialog
      title={TITLES[action]}
      dismissable={false}
      onClose={() => void (agreed.current || run(() => backend.setWhenDone('')))}
    >
      {(close) => (
        <>
          <p className="dialog-text" role="timer">
            All downloads are done.{' '}
            {action === 'quit'
              ? 'Cosmic closes'
              : `Your computer ${action === 'sleep' ? 'goes to sleep' : 'shuts down'}`}{' '}
            in <strong className="countdown">{left}</strong> {left === 1 ? 'second' : 'seconds'}.
          </p>
          <div className="dialog-actions">
            <button
              className="button"
              onClick={() => {
                agreed.current = true
                void run(() => backend.doNow())
              }}
            >
              {ACTIONS[action].name} now
            </button>
            <button className="button button-primary" data-focus onClick={close}>
              Stay on
            </button>
          </div>
        </>
      )}
    </Dialog>
  )
}
