import { useState } from 'react'
import type { Run } from './App'
import { backend } from './backend'
import type { Download } from './backend/types'
import { Dialog } from './Dialog'
import { SnoozePicker } from './SnoozePicker'

/** Lets downloads that are in the list wait until a time. */
export function SnoozeDialog(props: {
  downloads: Download[]
  run: Run
  onDone: () => void
  onClose: () => void
}) {
  const { downloads, run, onDone, onClose } = props
  const [picking, setPicking] = useState(false)
  return (
    <Dialog
      title={downloads.length === 1 ? 'Snooze download' : `Snooze ${downloads.length} downloads`}
      className="dialog-snooze"
      onClose={onClose}
    >
      {(close) => (
        <SnoozePicker
          value={downloads[0]?.startAt}
          picking={picking}
          onPicking={setPicking}
          onPick={(at) => {
            close()
            void run(() =>
              backend.snooze(
                downloads.map(({ id }) => id),
                at,
              ),
            ).then((worked) => worked && onDone())
          }}
        />
      )}
    </Dialog>
  )
}
