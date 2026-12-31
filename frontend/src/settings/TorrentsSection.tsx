import { useEffect, useState } from 'react'
import { backend } from '../backend'
import type { OwnLimit, TorrentApp } from '../backend/types'
import { MB, SpeedInput } from '../fields/LimitField'
import { Select } from '../ui/Select'
import { settingsCache } from './cache'
import { type SectionProps, Setting, Switch } from './parts'
import { run } from '../ui/run'
import { t } from '../lib/lang'

export function TorrentsSection({ settings, save }: SectionProps) {
  /** Empty for a moment while the person types another one. */
  const [limit, setLimit] = useState<OwnLimit>(settings.uploadLimit || MB)
  const limited = settings.uploadLimit > 0
  const [app, setApp] = useState<TorrentApp | undefined>(settingsCache.torrentApp)
  useEffect(() => {
    const look = (): void =>
      void backend.torrentApp().then(
        (found) => {
          settingsCache.torrentApp = found
          setApp(found)
        },
        () => {},
      )
    look()
    // The person may come back from the settings of Windows.
    window.addEventListener('focus', look)
    return () => window.removeEventListener('focus', look)
  }, [])
  const chosen = app && app.files && app.links

  return (
    <>
      <Setting
        title={t('Share finished torrents')}
        note={t('A torrent lives from people who give it on. Cosmic does that while it is open.')}
      >
        <Select
          label={t('Share finished torrents')}
          value={settings.share}
          choices={[
            { value: 'even', name: t('As much as I got') },
            { value: 'always', name: t('Until I stop it') },
            { value: 'never', name: t('Not at all') },
          ]}
          onChange={(share) => save({ share })}
        />
      </Setting>
      <Setting
        title={t('Upload limit')}
        note={t('For all torrents together, also while they are downloading.')}
      >
        <div className="limit" onBlur={() => limit || setLimit(settings.uploadLimit || MB)}>
          {limited && (
            <SpeedInput
              label={t('Upload limit')}
              value={limit}
              onChange={(next) => {
                setLimit(next)
                if (next) save({ uploadLimit: next })
              }}
            />
          )}
          <Switch
            label={t('Upload limit')}
            checked={limited}
            onChange={(checked) => save({ uploadLimit: checked ? limit || MB : 0 })}
          />
        </div>
      </Setting>
      <Setting
        title={t('Open torrents with Cosmic')}
        note={t('For magnet links on websites and .torrent files on your disk.')}
      >
        <Switch
          label={t('Open torrents with Cosmic')}
          checked={app?.on ?? false}
          onChange={(on) =>
            void run(async () => {
              const next = await backend.setTorrentApp(on)
              settingsCache.torrentApp = next
              setApp(next)
            })
          }
        />
      </Setting>
      {app?.on && !chosen && (
        <Setting
          title={t('Choose Cosmic in Windows')}
          note={
            app.files
              ? t('Windows still opens magnet links with another program. Only you can change that.')
              : app.links
                ? t('Windows still opens .torrent files with another program. Only you can change that.')
                : t('Windows still opens them with another program. Only you can change that.')
          }
        >
          <button className="button" onClick={() => void run(() => backend.chooseTorrentApp())}>
            {t('Open the settings')}
          </button>
        </Setting>
      )}
      <p className="settings-none">
        {settings.proxy === 'own'
          ? t(
              'The people you exchange a torrent with can see your internet address, because their connections do not go through your proxy.',
            )
          : t('The people you exchange a torrent with can see your internet address.')}{' '}
        {t('Download and share only what you are allowed to.')}
      </p>
    </>
  )
}
