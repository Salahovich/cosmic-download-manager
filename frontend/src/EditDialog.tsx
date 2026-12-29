import { useState } from 'react'
import type { Run } from './App'
import { backend } from './backend'
import type { Download, DownloadChanges } from './backend/types'
import { ConnectionsSelect } from './ConnectionsSelect'
import { Dialog } from './Dialog'
import { LimitField } from './LimitField'
import { findLinks } from './links'
import { QualitySelect } from './QualitySelect'

interface Props {
  downloads: Download[]
  globalLimit: number
  run: Run
  onClose: () => void
}

/** The value all downloads have in common, or undefined. */
function shared<Key extends keyof Download>(downloads: Download[], key: Key): Download[Key] | undefined {
  const [first, ...rest] = downloads
  return rest.every((download) => download[key] === first?.[key]) ? first?.[key] : undefined
}

export function EditDialog({ downloads, globalLimit, run, onClose }: Props) {
  const [changes, setChanges] = useState<DownloadChanges>({})
  const change = (more: DownloadChanges): void => setChanges((all) => ({ ...all, ...more }))

  const only = downloads.length === 1 ? downloads[0] : undefined
  const unfinished = downloads.filter((download) => download.status !== 'finished')
  const folder = changes.folder ?? shared(downloads, 'folder')
  const videos = unfinished.length > 0 && unfinished.every((download) => download.quality)
  const badName = changes.name !== undefined && !changes.name.trim()
  const badLink = changes.url !== undefined && findLinks(changes.url).length !== 1

  const save = async (close: () => void): Promise<void> => {
    if (badName || badLink) return
    const { name, folder, url, connections, speedLimit, quality } = changes
    const everywhere = { ...(name && { name: name.trim() }), ...(folder && { folder }) }
    const unfinishedOnly = {
      ...(url && { url: findLinks(url)[0]! }),
      ...(connections !== undefined && { connections }),
      ...(speedLimit !== undefined && { speedLimit }),
      ...(quality && { quality }),
    }
    const saved = await run(async () => {
      if (Object.keys(everywhere).length)
        await backend.edit(
          downloads.map(({ id }) => id),
          everywhere,
        )
      if (Object.keys(unfinishedOnly).length) {
        await backend.edit(
          unfinished.map(({ id }) => id),
          unfinishedOnly,
        )
      }
    })
    if (saved) close()
  }

  return (
    <Dialog title={only ? 'Edit download' : `Edit ${downloads.length} downloads`} onClose={onClose}>
      {(close) => (
        <form
          className="fields"
          onSubmit={(event) => {
            event.preventDefault()
            void save(close)
          }}
        >
          {only && (
            <label className="field">
              Name
              <input
                value={changes.name ?? only.name}
                data-focus
                spellCheck={false}
                onChange={(event) => change({ name: event.target.value })}
              />
              {badName && <span className="field-error">Give the file a name.</span>}
            </label>
          )}
          {only && only.status !== 'finished' && (
            <label className="field">
              Link
              <input
                value={changes.url ?? only.url}
                spellCheck={false}
                onChange={(event) => change({ url: event.target.value })}
              />
              {badLink ? (
                <span className="field-error">Enter one link that starts with http:// or https://.</span>
              ) : (
                <span className="note">If the link expired, paste a new one for the same file.</span>
              )}
            </label>
          )}
          <div className="field">
            Save to
            <div className="field-row">
              <span className="path">{folder ?? 'Different folders'}</span>
              <button
                type="button"
                className="button"
                onClick={() =>
                  run(async () => {
                    const picked = await backend.pickFolder(folder ?? downloads[0]!.folder)
                    if (picked) change({ folder: picked })
                  })
                }
              >
                Change
              </button>
            </div>
          </div>
          {videos && (
            <div className="field">
              Quality
              <QualitySelect
                value={changes.quality ?? shared(unfinished, 'quality')}
                onChange={(quality) => change({ quality })}
              />
              <span className="note">Another quality starts the download again.</span>
            </div>
          )}
          {unfinished.length > 0 && (
            <>
              <div className="field">
                Speed limit
                <LimitField
                  value={
                    changes.speedLimit !== undefined ? changes.speedLimit : shared(unfinished, 'speedLimit')
                  }
                  globalLimit={globalLimit}
                  onChange={(speedLimit) => change({ speedLimit })}
                />
                <span className="note">Its own limit replaces the global one, even when it is higher.</span>
              </div>
              <div className="field">
                Connections
                <ConnectionsSelect
                  value={changes.connections ?? shared(unfinished, 'connections')}
                  onChange={(connections) => change({ connections })}
                />
              </div>
            </>
          )}
          <div className="dialog-actions">
            <button type="button" className="button" onClick={close}>
              Cancel
            </button>
            <button
              className="button button-primary"
              disabled={badName || badLink || Object.keys(changes).length === 0}
            >
              Save changes
            </button>
          </div>
        </form>
      )}
    </Dialog>
  )
}
