import { useState } from 'react'
import { backend } from '../backend'
import type { Download, OwnLimit, SpeedMode } from '../backend/types'
import { LimitField, MB, SpeedInput } from '../fields/LimitField'
import { FileIcon } from '../icons/FileIcon'
import { formatLimit } from '../lib/format'
import { t } from '../lib/lang'
import { run } from '../ui/run'
import { type SectionProps, Segments, Setting } from './parts'

const MODES: Record<SpeedMode, string> = {
  slow: t('Slow'),
  moderate: t('Moderate'),
  unlimited: t('Unlimited'),
}

export function SpeedSection({ settings, downloads, save }: SectionProps) {
  const [slow, setSlow] = useState<OwnLimit>(settings.slowSpeed || MB)
  const [moderate, setModerate] = useState<OwnLimit>(settings.moderateSpeed || 5 * MB)
  const limited = settings.speedLimit > 0
  const own = downloads.filter((download) => download.speedLimit !== null && download.status !== 'finished')

  return (
    <>
      <Setting title={t('Speed mode')} note={t('Shared by all downloads that have no limit of their own.')}>
        <Segments
          label={t('Speed mode')}
          options={MODES}
          value={settings.speedMode}
          onChange={(speedMode) => save({ speedMode })}
        />
      </Setting>
      <Setting title={t('Slow mode')} note={t('Used when Cosmic is set to Slow.')}>
        <div className="limit" onBlur={() => slow || setSlow(settings.slowSpeed || MB)}>
          <SpeedInput
            label={t('Slow mode')}
            value={slow}
            onChange={(next) => {
              setSlow(next)
              if (next) save({ slowSpeed: next })
            }}
          />
        </div>
      </Setting>
      <Setting title={t('Moderate mode')} note={t('Used when Cosmic is set to Moderate.')}>
        <div className="limit" onBlur={() => moderate || setModerate(settings.moderateSpeed || 5 * MB)}>
          <SpeedInput
            label={t('Moderate mode')}
            value={moderate}
            onChange={(next) => {
              setModerate(next)
              if (next) save({ moderateSpeed: next })
            }}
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
