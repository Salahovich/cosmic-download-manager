import { useState } from 'react'
import { run } from '../../ui/run'
import { backend } from '../../backend'
import type { Download } from '../../backend/types'
import { Dialog } from '../../ui/Dialog'
import { SnoozePicker } from '../../fields/SnoozePicker'

/** Lets downloads that are in the list wait until a time. */
export function SnoozeDialog(props: { downloads: Download[]; onDone: () => void; onClose: () => void }) {
  const { downloads, onDone, onClose } = props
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
