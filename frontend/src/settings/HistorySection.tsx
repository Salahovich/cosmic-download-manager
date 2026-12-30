import { useEffect, useState } from 'react'
import { backend } from '../backend'
import { RemoveDialog } from '../downloads/dialogs/RemoveDialog'
import { Dialog } from '../ui/Dialog'
import { type SectionProps, Setting } from './parts'
import { run } from '../ui/run'

/** Five years, for everything that was ever counted. */
const ALL_DAYS = 5 * 365

export function HistorySection({ downloads }: SectionProps) {
  const [asking, setAsking] = useState(false)
  const [cleared, setCleared] = useState(false)
  const [counted, setCounted] = useState(true)
  const [removing, setRemoving] = useState(false)
  useEffect(() => {
    let current = true
    void backend.getStats(ALL_DAYS).then(({ bytes }) => current && setCounted(bytes > 0))
    return () => void (current = false)
  }, [])
  const finished = downloads.filter((download) => download.status === 'finished')
  return (
    <>
      <Setting
        title="Finished downloads"
        note={
          finished.length
            ? 'Clears them from the list. Your files and the statistics stay.'
            : 'There are none in the list.'
        }
      >
        <button className="button" disabled={finished.length === 0} onClick={() => setRemoving(true)}>
          Clear list
        </button>
      </Setting>
      {removing && (
        <RemoveDialog downloads={finished} deleteFiles={false} onClose={() => setRemoving(false)} />
      )}
      <Setting
        title="Statistics"
        note={
          cleared
            ? 'Cleared. Counting starts again with your next download.'
            : counted
              ? 'Kept only on this computer.'
              : 'Nothing is counted yet.'
        }
      >
        <button className="button" disabled={cleared || !counted} onClick={() => setAsking(true)}>
          Clear statistics
        </button>
      </Setting>
      {asking && (
        <Dialog title="Clear statistics?" onClose={() => setAsking(false)}>
          {(close) => (
            <>
              <p className="dialog-text">
                All speeds, records and totals are deleted. This cannot be undone. Your files and downloads
                stay.
              </p>
              <div className="dialog-actions">
                <button className="button" data-focus onClick={close}>
                  Keep
                </button>
                <button
                  className="button button-danger"
                  onClick={async () => {
                    close()
                    setCleared(await run(() => backend.clearStats()))
                  }}
                >
                  Clear statistics
                </button>
              </div>
            </>
          )}
        </Dialog>
      )}
    </>
  )
}
