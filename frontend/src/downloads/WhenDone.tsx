import { Check, CircleX, Moon, Power } from 'lucide-react'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { run } from '../ui/run'
import { backend } from '../backend'
import type { DoneAction, WhenDone } from '../backend/types'
import { Dialog } from '../ui/Dialog'
import { Popover } from '../ui/Popover'
import { t } from '../lib/lang'
import { richMany } from '../ui/rich'

const ACTIONS = {
  '': { name: t('Do nothing'), icon: CircleX },
  sleep: { name: t('Sleep'), icon: Moon },
  shutdown: { name: t('Shut down'), icon: Power },
  quit: { name: t('Close Cosmic'), icon: CircleX },
}

const TITLES: Record<Exclude<DoneAction, ''>, string> = {
  sleep: t('Going to sleep'),
  shutdown: t('Shutting down'),
  quit: t('Closing Cosmic'),
}

const LAST_WORDS: Record<keyof typeof TITLES, (left: number, shown: ReactNode) => ReactNode> = {
  sleep: (left, shown) =>
    richMany(
      left,
      'All downloads are done. Your computer goes to sleep in {0} second.',
      'All downloads are done. Your computer goes to sleep in {0} seconds.',
      shown,
    ),
  shutdown: (left, shown) =>
    richMany(
      left,
      'All downloads are done. Your computer shuts down in {0} second.',
      'All downloads are done. Your computer shuts down in {0} seconds.',
      shown,
    ),
  quit: (left, shown) =>
    richMany(
      left,
      'All downloads are done. Cosmic closes in {0} second.',
      'All downloads are done. Cosmic closes in {0} seconds.',
      shown,
    ),
}

const NOW: Record<keyof typeof TITLES, string> = {
  sleep: t('Sleep now'),
  shutdown: t('Shut down now'),
  quit: t('Close Cosmic now'),
}

/** Chooses what happens once, when nothing is left to download. */
export function WhenDoneButton({ action, busy }: { action: DoneAction; busy: boolean }) {
  const { name, icon } = ACTIONS[action]
  const Icon = action ? icon : Power
  return (
    <Popover
      className="icon-button when-done"
      panelClassName="menu choices"
      label={t('When everything is done')}
      title={action ? t('When everything is done: {0}', name.toLowerCase()) : t('When everything is done')}
      pressed={action !== ''}
      role="listbox"
      trigger={<Icon key={action} size={16} className={action && 'pop'} />}
    >
      {(close) => (
        <>
          <p className="menu-title">{busy ? t('When everything is done') : t('Nothing is downloading')}</p>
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
export function LastMinute({ whenDone }: { whenDone: WhenDone }) {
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
            {LAST_WORDS[action](left, <strong className="countdown">{left}</strong>)}
          </p>
          <div className="dialog-actions">
            <button
              className="button"
              onClick={() => {
                agreed.current = true
                void run(() => backend.doNow())
              }}
            >
              {NOW[action]}
            </button>
            <button className="button button-primary" data-focus onClick={close}>
              {t('Stay on')}
            </button>
          </div>
        </>
      )}
    </Dialog>
  )
}
