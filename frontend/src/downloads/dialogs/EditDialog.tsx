import { useState } from 'react'
import { run } from '../../ui/run'
import { backend } from '../../backend'
import type { Download, DownloadChanges } from '../../backend/types'
import { findChecksum } from '../../lib/checksum'
import { ConnectionsField } from '../../fields/ConnectionsField'
import { Dialog } from '../../ui/Dialog'
import { folderName } from '../../lib/format'
import { LimitField } from '../../fields/LimitField'
import { findLinks } from '../../lib/links'
import { QualitySelect } from '../../fields/QualitySelect'
import { t } from '../../lib/lang'

interface Props {
  download: Download
  globalLimit: number
  onClose: () => void
}

export function EditDialog({ download, globalLimit, onClose }: Props) {
  const [changes, setChanges] = useState<DownloadChanges>({})
  const change = (more: DownloadChanges): void => setChanges((all) => ({ ...all, ...more }))

  const unfinished = download.status !== 'finished'
  // Its link says which files it is, so another one would be another download.
  const torrent = Boolean(download.torrent)
  const { name, url, folder, connections, speedLimit, quality } = { ...download, ...changes }
  const { checksum = '' } = { ...download, ...changes }
  const badChecksum = checksum.trim() !== '' && !findChecksum(checksum)
  const badName = !name.trim()
  const badLink = changes.url !== undefined && findLinks(changes.url).length !== 1

  const save = async (close: () => void): Promise<void> => {
    if (badName || badLink || badChecksum) return
    // It may have finished while the dialog was open. Then only these two can still change.
    const { name, folder, url, ...rest } = changes
    const next = {
      ...(name && { name: name.trim() }),
      ...(folder && { folder }),
      ...(unfinished && { ...rest, ...(url && { url: findLinks(url)[0]! }) }),
    }
    if (await run(() => backend.edit([download.id], next))) close()
  }

  return (
    <Dialog title={t('Edit download')} onClose={onClose}>
      {(close) => (
        <form
          className="fields"
          onSubmit={(event) => {
            event.preventDefault()
            void save(close)
          }}
        >
          <label className="field">
            {t('Name')}
            <input
              value={name}
              data-focus
              spellCheck={false}
              onChange={(event) => change({ name: event.target.value })}
            />
            {badName && <span className="field-error">{t('Give the file a name.')}</span>}
          </label>
          {unfinished && !torrent && (
            <label className="field">
              {t('Link')}
              <input
                value={url}
                spellCheck={false}
                onChange={(event) => change({ url: event.target.value })}
              />
              {badLink ? (
                <span className="field-error">
                  {t('Enter one link that starts with http:// or https://.')}
                </span>
              ) : (
                <span className="note">{t('If the link expired, paste a new one for the same file.')}</span>
              )}
            </label>
          )}
          <div className="field">
            {t('Save to')}
            <div className="field-row">
              <span className="path" title={folder}>
                {folderName(folder)}
              </span>
              <button
                type="button"
                className="button"
                onClick={() =>
                  run(async () => {
                    const picked = await backend.pickFolder(folder)
                    if (picked) change({ folder: picked })
                  })
                }
              >
                {t('Change')}
              </button>
            </div>
          </div>
          {unfinished && quality && (
            <div className="field">
              {t('Quality')}
              <QualitySelect value={quality} onChange={(quality) => change({ quality })} />
              <span className="note">{t('Another quality starts the download again.')}</span>
            </div>
          )}
          {unfinished && (
            <>
              <div className="field">
                {t('Speed limit')}
                <LimitField
                  value={speedLimit}
                  globalLimit={globalLimit}
                  onChange={(speedLimit) => change({ speedLimit })}
                />
                <span className="note">
                  {t('Its own limit replaces the global one, even when it is higher.')}
                </span>
              </div>
              {!torrent && (
                <div className="field">
                  {t('Connections')}
                  <ConnectionsField value={connections} onChange={(connections) => change({ connections })} />
                </div>
              )}
            </>
          )}
          {unfinished && !quality && !torrent && !download.inside && (
            <label className="field">
              {t('Checksum')}
              <input
                value={checksum}
                spellCheck={false}
                placeholder={t('None')}
                onChange={(event) => change({ checksum: event.target.value })}
              />
              {badChecksum ? (
                <span className="field-error">{t('This is not an MD5 or SHA checksum.')}</span>
              ) : (
                <span className="note">{t('Cosmic compares it when the file is there.')}</span>
              )}
            </label>
          )}
          <div className="dialog-actions">
            <button type="button" className="button" onClick={close}>
              {t('Cancel')}
            </button>
            <button
              className="button button-primary"
              disabled={badName || badLink || badChecksum || Object.keys(changes).length === 0}
            >
              {t('Save changes')}
            </button>
          </div>
        </form>
      )}
    </Dialog>
  )
}
