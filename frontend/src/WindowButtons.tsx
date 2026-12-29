import { Events, Window } from '@wailsio/runtime'
import { useEffect, useState } from 'react'

/** Minimise, maximise and close, drawn like the ones Windows draws. A window with a fixed size has no maximise. */
export function WindowButtons({ fixed }: { fixed?: boolean }) {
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
      <button aria-label="Minimise" tabIndex={-1} onClick={() => Window.Minimise()}>
        <svg width="10" height="10" aria-hidden>
          <path d="M0 5.5h10" />
        </svg>
      </button>
      {!fixed && (
        <button
          aria-label={maximised ? 'Restore' : 'Maximise'}
          tabIndex={-1}
          onClick={() => Window.ToggleMaximise()}
        >
          <svg width="10" height="10" aria-hidden>
            <path d={maximised ? 'M.5 2.5h7v7h-7zM2.5 2.5v-2h7v7h-2' : 'M.5.5h9v9h-9z'} />
          </svg>
        </button>
      )}
      <button className="window-close" aria-label="Close" tabIndex={-1} onClick={() => Window.Close()}>
        <svg width="10" height="10" aria-hidden>
          <path d="M0 0l10 10M10 0L0 10" />
        </svg>
      </button>
    </div>
  )
}
