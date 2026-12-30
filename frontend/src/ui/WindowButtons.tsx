import { Events, Window } from '@wailsio/runtime'
import { useEffect, useState } from 'react'
import { t } from '../lib/lang'

interface Props {
  /** For a window with a fixed size: what the button does that is there instead of the one to maximise. */
  onOpen?: () => void
}

/** Minimise, maximise and close, drawn like the ones Windows draws. */
export function WindowButtons({ onOpen }: Props) {
  const [maximised, setMaximised] = useState(false)
  useEffect(() => {
    const check = (): void => void Window.IsMaximised().then(setMaximised)
    check()
    const stop = [
      Events.On(Events.Types.Common.WindowMaximise, check),
      Events.On(Events.Types.Common.WindowUnMaximise, check),
      Events.On(Events.Types.Common.WindowRestore, check),
    ]
    return () => stop.forEach((off) => off())
  }, [])
  return (
    <div className="window-buttons">
      <button aria-label={t('Minimise')} tabIndex={-1} onClick={() => Window.Minimise()}>
        <svg width="10" height="10" aria-hidden>
          <path d="M0 5.5h10" />
        </svg>
      </button>
      {onOpen ? (
        <OpenButton onClick={onOpen} />
      ) : (
        <button
          aria-label={maximised ? t('Restore') : t('Maximise')}
          tabIndex={-1}
          onClick={() => Window.ToggleMaximise()}
        >
          <svg width="10" height="10" aria-hidden>
            <path d={maximised ? 'M.5 2.5h7v7h-7zM2.5 2.5v-2h7v7h-2' : 'M.5.5h9v9h-9z'} />
          </svg>
        </button>
      )}
      <button className="window-close" aria-label={t('Close')} tabIndex={-1} onClick={() => Window.Close()}>
        <svg width="10" height="10" aria-hidden>
          <path d="M0 0l10 10M10 0L0 10" />
        </svg>
      </button>
    </div>
  )
}

/** Goes on in the window of Cosmic, which has room for everything. */
export const OpenButton = ({ onClick }: { onClick: () => void }) => (
  <button
    className="small-open"
    aria-label={t('Open in Cosmic')}
    title={t('Open in Cosmic')}
    onClick={onClick}
  >
    <svg width="12" height="12" aria-hidden>
      <path d="M.5 4V.5H4M8 .5h3.5V4M11.5 8v3.5H8M4 11.5H.5V8" />
    </svg>
  </button>
)
