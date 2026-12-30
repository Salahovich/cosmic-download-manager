import { useState } from 'react'
import { backend } from '../backend'
import type { Download, OwnLimit } from '../backend/types'
import { LimitField, MB, SpeedInput } from '../fields/LimitField'
import { FileIcon } from '../icons/FileIcon'
import { formatLimit } from '../lib/format'
import { type SectionProps, Setting, Switch } from './parts'
import { run } from '../ui/run'
import { t } from '../lib/lang'

export function SpeedSection({ settings, downloads, save }: SectionProps) {
  /** Empty for a moment while the person types another one. */
  const [limit, setLimit] = useState<OwnLimit>(settings.speedLimit || 5 * MB)
  const limited = settings.speedLimit > 0
  const own = downloads.filter((download) => download.speedLimit !== null && download.status !== 'finished')

  return (
    <>
      <Setting title={t('Global limit')} note={t('Shared by all downloads that have no limit of their own.')}>
        <div className="limit" onBlur={() => limit || setLimit(settings.speedLimit || 5 * MB)}>
          {limited && (
            <SpeedInput
              label={t('Global speed limit')}
              value={limit}
              onChange={(next) => {
                setLimit(next)
                if (next) save({ speedLimit: next })
              }}
            />
          )}
          <Switch
            label={t('Global limit')}
            checked={limited}
            onChange={(checked) => save({ speedLimit: checked ? limit || 5 * MB : 0 })}
          />
        </div>
      </Setting>
      <div className="settings-group">
        <h3>{t('Limits for single downloads')}</h3>
        <p className="note">
          {t(
            "A download's own limit replaces the global one, even when it is higher. Set it when you add the download, or later with Edit.",
          )}
        </p>
        {own.length > 0 ? (
          <ul className="own-limits">
            {own.map((download) => (
              <OwnLimitLine
                key={download.id}
                download={download}
                globalLimit={settings.speedLimit}
                onSave={(speedLimit) => run(() => backend.edit([download.id], { speedLimit }))}
              />
            ))}
          </ul>
        ) : (
          <p className="settings-none">
            {limited
              ? t('Every download follows the global limit of {0}.', formatLimit(settings.speedLimit))
              : t('Every download follows the global limit.')}
          </p>
        )}
      </div>
    </>
  )
}

/** Saves when the person is done, because a download without a limit of its own leaves the list. */
function OwnLimitLine(props: { download: Download; globalLimit: number; onSave: (limit: OwnLimit) => void }) {
  const { download, globalLimit, onSave } = props
  const [limit, setLimit] = useState(download.speedLimit)
  return (
    <li
      onBlur={() => limit !== download.speedLimit && onSave(limit)}
      onKeyDown={(event) => event.key === 'Enter' && (event.target as HTMLElement).blur()}
    >
      <FileIcon name={download.name} kind={download.kind} torrent={download.torrent} size={26} />
      <span className="own-limit-name" title={download.name}>
        {download.name}
      </span>
      <LimitField value={limit} globalLimit={globalLimit} onChange={setLimit} />
    </li>
  )
}
