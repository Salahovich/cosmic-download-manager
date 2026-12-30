import { useEffect, useState } from 'react'
import { backend } from '../backend'
import type { OwnLimit, TorrentApp } from '../backend/types'
import { MB, SpeedInput } from '../fields/LimitField'
import { Select } from '../ui/Select'
import { type SectionProps, Setting, Switch } from './parts'
import { run } from '../ui/run'

export function TorrentsSection({ settings, save }: SectionProps) {
  /** Empty for a moment while the person types another one. */
  const [limit, setLimit] = useState<OwnLimit>(settings.uploadLimit || MB)
  const limited = settings.uploadLimit > 0
  const [app, setApp] = useState<TorrentApp>()
  useEffect(() => {
    const look = (): void => void backend.torrentApp().then(setApp, () => {})
    look()
    // The person may come back from the settings of Windows.
    window.addEventListener('focus', look)
    return () => window.removeEventListener('focus', look)
  }, [])
  const chosen = app && app.files && app.links

  return (
    <>
      <Setting
        title="Share finished torrents"
        note="A torrent lives from people who give it on. Cosmic does that while it is open."
      >
        <Select
          label="Share finished torrents"
          value={settings.share}
          choices={[
            { value: 'even', name: 'As much as I got' },
            { value: 'always', name: 'Until I stop it' },
            { value: 'never', name: 'Not at all' },
          ]}
          onChange={(share) => save({ share })}
        />
      </Setting>
      <Setting title="Upload limit" note="For all torrents together, also while they are downloading.">
        <div className="limit" onBlur={() => limit || setLimit(settings.uploadLimit || MB)}>
          {limited && (
            <SpeedInput
              label="Upload limit"
              value={limit}
              onChange={(next) => {
                setLimit(next)
                if (next) save({ uploadLimit: next })
              }}
            />
          )}
          <Switch
            label="Upload limit"
            checked={limited}
            onChange={(checked) => save({ uploadLimit: checked ? limit || MB : 0 })}
          />
        </div>
      </Setting>
      <Setting
        title="Open torrents with Cosmic"
        note="For magnet links on websites and .torrent files on your disk."
      >
        <Switch
          label="Open torrents with Cosmic"
          checked={app?.on ?? false}
          onChange={(on) => void run(async () => setApp(await backend.setTorrentApp(on)))}
        />
      </Setting>
      {app?.on && !chosen && (
        <Setting
          title="Choose Cosmic in Windows"
          note={`Windows still opens ${app.files ? 'magnet links' : app.links ? '.torrent files' : 'them'} with another program. Only you can change that.`}
        >
          <button className="button" onClick={() => void run(() => backend.chooseTorrentApp())}>
            Open the settings
          </button>
        </Setting>
      )}
      <p className="settings-none">
        The people you exchange a torrent with can see your internet address
        {settings.proxy === 'own' && ', because their connections do not go through your proxy'}. Download and
        share only what you are allowed to.
      </p>
    </>
  )
}
