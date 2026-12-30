import { backend } from '../backend'
import type { UpdateStatus } from '../backend/types'
import { Dialog } from '../ui/Dialog'
import { run } from '../ui/run'
import { titleOf } from './updates'
import { t } from '../lib/lang'

/** What is new, before it is installed. */
export function UpdateDialog(props: { status: UpdateStatus; onClose: () => void }) {
  const { status, onClose } = props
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
            {t('Cosmic closes and opens again in a few seconds. Your downloads go on after that.')}
          </p>
          <div className="dialog-actions">
            <button className="button" onClick={close}>
              {t('Later')}
            </button>
            <button
              className="button button-primary"
              data-focus
              onClick={() => void run(() => backend.installUpdate())}
            >
              {t('Restart now')}
            </button>
          </div>
        </>
      )}
    </Dialog>
  )
}
