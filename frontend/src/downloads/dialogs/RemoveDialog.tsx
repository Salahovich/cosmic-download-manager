import { useEffect, useState } from 'react'
import { run } from '../../ui/run'
import { backend } from '../../backend'
import type { Download } from '../../backend/types'
import { isComplete } from '../../lib/checking'
import { Dialog } from '../../ui/Dialog'
import { formatBytes } from '../../lib/format'
import { many, t } from '../../lib/lang'

interface Props {
  downloads: Download[]
  /** Whether deleting the finished files starts out checked. */
  deleteFiles: boolean
  onClose: () => void
}

export function RemoveDialog({ downloads: current, deleteFiles, onClose }: Props) {
  /** What is being removed. It leaves the list while the dialog still closes. */
  const [removed, setRemoved] = useState<Download[]>()
  const downloads = removed ?? current
  const gone = downloads.length === 0
  useEffect(() => {
    if (gone) onClose()
  }, [gone, onClose])
  const [alsoFiles, setAlsoFiles] = useState(deleteFiles)
  const finished = downloads.filter(isComplete)
  const unfinished = downloads.filter((download) => !isComplete(download))
  const only = downloads.length === 1 ? downloads[0]! : undefined
  const count = finished.reduce(
    (total, { torrent, inside }) =>
      total + (torrent ? torrent.files - torrent.skip.length : (inside?.files ?? 1)),
    0,
  )
  const size = finished.reduce((total, download) => total + (download.size ?? download.received), 0)

  const remove = async (close: () => void): Promise<void> => {
    setRemoved(downloads)
    close()
    await run(async () => {
      // Unfinished downloads always lose their partial file; nothing else could use it.
      if (unfinished.length)
        await backend.remove(
          unfinished.map(({ id }) => id),
          { deleteFiles: true },
        )
      if (finished.length)
        await backend.remove(
          finished.map(({ id }) => id),
          { deleteFiles: alsoFiles },
        )
    })
    // What had the focus is gone with the row.
    if (document.activeElement === document.body) {
      document.querySelector<HTMLElement>('.list .row-name, .list .card-name')?.focus({ preventScroll: true })
    }
  }

  return (
    <Dialog
      title={only ? t('Remove {0}?', only.name) : t('Remove {0} downloads?', downloads.length)}
      onClose={onClose}
    >
      {(close) => (
        <>
          {unfinished.length > 0 && (
            <p className="dialog-text">
              {only
                ? only.received
                  ? t('The download is cancelled, and the part you already have is deleted.')
                  : t('The download is cancelled.')
                : many(
                    unfinished.length,
                    '{0} of them is not finished. Those are cancelled, and the parts you already have are deleted.',
                    '{0} of them are not finished. Those are cancelled, and the parts you already have are deleted.',
                  )}
            </p>
          )}
          {finished.length > 0 && (
            <p className="dialog-text">
              {alsoFiles
                ? many(count, 'The file is deleted for good.', 'The files are deleted for good.')
                : many(
                    count,
                    'The file stays on your disk. Only the list forgets it.',
                    'The files stay on your disk. Only the list forgets them.',
                  )}
            </p>
          )}
          {finished.length > 0 && (
            <label className="check">
              <input
                type="checkbox"
                checked={alsoFiles}
                onChange={(event) => setAlsoFiles(event.target.checked)}
              />
              {many(
                count,
                'Also delete {0} file from your disk ({1})',
                'Also delete {0} files from your disk ({1})',
                formatBytes(size),
              )}
            </label>
          )}
          <div className="dialog-actions">
            <button className="button" data-focus onClick={close}>
              {t('Keep')}
            </button>
            <button className="button button-danger" onClick={() => remove(close)}>
              {finished.length && alsoFiles
                ? many(count, 'Remove and delete {0} file', 'Remove and delete {0} files')
                : t('Remove')}
            </button>
          </div>
        </>
      )}
    </Dialog>
  )
}
