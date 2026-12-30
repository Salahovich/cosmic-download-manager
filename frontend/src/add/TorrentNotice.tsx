import { t } from '../lib/lang'
/** What a person should know before the first torrent. */
export function TorrentNotice({ onKnow }: { onKnow: () => void }) {
  return (
    <div className="setup" role="status">
      <div>
        <p>
          <strong>{t('Torrents come from other people')}</strong>
        </p>
        <p className="note">
          {t(
            'They can see your internet address, and Cosmic sends them parts of the files too, also for a while after yours are complete. You can change that in the settings.',
          )}
        </p>
      </div>
      <button type="button" className="button" onClick={onKnow}>
        {t('Got it')}
      </button>
    </div>
  )
}
