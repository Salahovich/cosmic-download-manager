import { backend } from '../backend'
import { folderName } from '../lib/format'
import { type SectionProps, Setting, Switch } from './parts'
import { run } from '../ui/run'

export function FilesSection({ settings, save }: SectionProps) {
  return (
    <>
      <Setting
        title="Save to"
        note={
          <span className="path" title={settings.folder}>
            {folderName(settings.folder)}
          </span>
        }
      >
        <button
          className="button"
          onClick={() =>
            run(async () => {
              const folder = await backend.pickFolder(settings.folder)
              if (folder) await backend.updateSettings({ folder })
            })
          }
        >
          Change
        </button>
      </Setting>
      <Setting
        title="Sort into folders by type"
        note="Videos go to a Video folder, music to a Music folder, and so on."
      >
        <Switch
          label="Sort into folders by type"
          checked={settings.sortByKind}
          onChange={(sortByKind) => save({ sortByKind })}
        />
      </Setting>
    </>
  )
}
