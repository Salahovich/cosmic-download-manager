import { useEffect, useState } from 'react'
import type { Run } from './App'
import { backend } from './backend'
import type { UpdateStatus } from './backend/types'
import { Dialog } from './Dialog'
import { formatBytes, formatWhen } from './format'

/** What is known about a newer Cosmic. Undefined for a moment at first. */
export function useUpdates(): UpdateStatus | undefined {
  const [status, setStatus] = useState<UpdateStatus>()
  useEffect(() => {
    const stop = backend.onUpdates(setStatus)
    void backend.updates().then((now) => setStatus((newer) => newer ?? now))
    return stop
  }, [])
  return status
}

export function titleOf({ version, ready, looking }: UpdateStatus): string {
  if (ready) return `Cosmic ${version} is ready`
  if (version && looking) return `Getting Cosmic ${version}`
  if (looking) return 'Looking for a newer version'
  return version ? `There is a Cosmic ${version}` : 'Updates'
}

export function noteOf(status: UpdateStatus, automatic: boolean): string {
  const { ready, looking, version, size, received, problem, checked } = status
  if (ready)
    return automatic ? 'It is installed when you quit Cosmic, or now.' : 'It is installed when you restart.'
  if (problem) return problem
  if (version && looking) return `${formatBytes(received)} of ${formatBytes(size)}`
  if (looking) return 'One moment.'
  return checked ? `You have the newest version. Last checked: ${formatWhen(checked)}.` : 'Not checked yet.'
}

/** What is new, before it is installed. */
export function UpdateDialog(props: { status: UpdateStatus; run: Run; onClose: () => void }) {
  const { status, run, onClose } = props
  return (
    <Dialog title={titleOf(status)} onClose={onClose}>
      {(close) => (
        <>
          {status.notes.length > 0 && (
            <ul className="update-notes">
              {status.notes.map((note) => (
                <li key={note}>{note}</li>
              ))}
            </ul>
          )}
          <p className="note">
            Cosmic closes and opens again in a few seconds. Your downloads go on after that.
          </p>
          <div className="dialog-actions">
            <button className="button" onClick={close}>
              Later
            </button>
            <button
              className="button button-primary"
              data-focus
              onClick={() => void run(() => backend.installUpdate())}
            >
              Restart now
            </button>
          </div>
        </>
      )}
    </Dialog>
  )
}
