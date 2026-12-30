import { Folder, Gauge, type LucideIcon, MonitorPlay, Network } from 'lucide-react'
import type { ReactNode } from 'react'
import { ConnectionsField } from '../fields/ConnectionsField'
import { LimitField } from '../fields/LimitField'
import type { Quality } from '../backend/types'
import { folderName } from '../lib/format'
import { fitQuality } from '../lib/quality'
import { QualitySelect } from '../fields/QualitySelect'
import type { Options } from './staged'
import { t } from '../lib/lang'

interface Props {
  options: Options
  globalLimit: number
  /** Left out when there is no video. */
  qualities?: Quality[]
  /** People connect to a torrent as they like, so there is nothing to choose. */
  torrent?: boolean
  onChange: (changes: Partial<Options>) => void
  onPickFolder: (current: string) => Promise<string | undefined>
}

const Field = ({ name, icon: Icon, children }: { name: string; icon: LucideIcon; children: ReactNode }) => (
  <div className="option">
    <span>
      <Icon size={14} aria-hidden /> {name}
    </span>
    {children}
  </div>
)

/** The options of one download, or of all downloads that have none of their own. */
export function OptionFields({
  options,
  globalLimit,
  qualities,
  torrent = false,
  onChange,
  onPickFolder,
}: Props) {
  return (
    <div className="options">
      {qualities && (
        <Field name={t('Quality')} icon={MonitorPlay}>
          <QualitySelect
            choices={qualities}
            value={fitQuality(qualities, options.quality)}
            onChange={(quality) => onChange({ quality })}
          />
        </Field>
      )}
      <Field name={t('Save to')} icon={Folder}>
        <button
          type="button"
          className="button option-folder"
          title={options.folder}
          onClick={async () => {
            const folder = await onPickFolder(options.folder)
            if (folder) onChange({ folder })
          }}
        >
          <span className="path">{folderName(options.folder)}</span>
        </button>
      </Field>
      {!torrent && (
        <Field name={t('Connections')} icon={Network}>
          <ConnectionsField
            value={options.connections}
            onChange={(connections) => onChange({ connections })}
          />
        </Field>
      )}
      <Field name={t('Speed limit')} icon={Gauge}>
        <LimitField
          value={options.speedLimit}
          globalLimit={globalLimit}
          onChange={(speedLimit) => onChange({ speedLimit })}
        />
      </Field>
    </div>
  )
}
