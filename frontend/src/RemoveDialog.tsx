import { useState } from 'react'
import type { Run } from './App'
import { backend } from './backend'
import type { Download } from './backend/types'
import { Dialog } from './Dialog'
import { formatBytes } from './format'

interface Props {
  downloads: Download[]
  /** Whether deleting the finished files starts out checked. */
  deleteFiles: boolean
  run: Run
  onClose: () => void
}

const files = (count: number): string => (count === 1 ? '1 file' : `${count} files`)

export function RemoveDialog({ downloads, deleteFiles, run, onClose }: Props) {
  const [alsoFiles, setAlsoFiles] = useState(deleteFiles)
  const finished = downloads.filter((download) => download.status === 'finished')
  const unfinished = downloads.filter((download) => download.status !== 'finished')
  const only = downloads.length === 1 ? downloads[0]! : undefined
  const size = finished.reduce((total, download) => total + (download.size ?? download.received), 0)

  const remove = async (close: () => void): Promise<void> => {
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
  }

  return (
    <Dialog title={only ? `Remove ${only.name}?` : `Remove ${downloads.length} downloads?`} onClose={onClose}>
      {(close) => (
        <>
          {unfinished.length > 0 && (
            <p className="dialog-text">
              {only
                ? 'The download is cancelled, and the part you already have is deleted.'
                : `${unfinished.length} of them ${unfinished.length === 1 ? 'is' : 'are'} not finished. Those are cancelled, and the parts you already have are deleted.`}
            </p>
          )}
          {finished.length > 0 && (
            <label className="check">
              <input
                type="checkbox"
                checked={alsoFiles}
                onChange={(event) => setAlsoFiles(event.target.checked)}
              />
              Also delete {files(finished.length)} from your disk ({formatBytes(size)})
            </label>
          )}
          <div className="dialog-actions">
            <button className="button" data-focus onClick={close}>
              Keep
            </button>
            <button className="button button-danger" onClick={() => remove(close)}>
              {finished.length && alsoFiles ? `Remove and delete ${files(finished.length)}` : 'Remove'}
            </button>
          </div>
        </>
      )}
    </Dialog>
  )
}
