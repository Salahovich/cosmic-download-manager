import { Folder, Gauge, type LucideIcon, MonitorPlay, Network } from 'lucide-react'
import type { ReactNode } from 'react'
import { ConnectionsSelect } from './ConnectionsSelect'
import { LimitField } from './LimitField'
import type { Quality } from './backend/types'
import { fitQuality } from './quality'
import { QualitySelect } from './QualitySelect'
import type { Options } from './staged'

interface Props {
  options: Options
  globalLimit: number
  /** Left out when there is no video. */
  qualities?: Quality[]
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
export function OptionFields({ options, globalLimit, qualities, onChange, onPickFolder }: Props) {
  return (
    <div className="options">
      {qualities && (
        <Field name="Quality" icon={MonitorPlay}>
          <QualitySelect
            choices={qualities}
            value={fitQuality(qualities, options.quality)}
            onChange={(quality) => onChange({ quality })}
          />
        </Field>
      )}
      <Field name="Save to" icon={Folder}>
        <button
          type="button"
          className="button option-folder"
          title={options.folder}
          onClick={async () => {
            const folder = await onPickFolder(options.folder)
            if (folder) onChange({ folder })
          }}
        >
          {/* The end of a path says more than its start. */}
          <bdi>{options.folder}</bdi>
        </button>
      </Field>
      <Field name="Connections" icon={Network}>
        <ConnectionsSelect
          value={options.connections}
          onChange={(connections) => onChange({ connections })}
        />
      </Field>
      <Field name="Speed limit" icon={Gauge}>
        <LimitField
          value={options.speedLimit}
          globalLimit={globalLimit}
          onChange={(speedLimit) => onChange({ speedLimit })}
        />
      </Field>
    </div>
  )
}
