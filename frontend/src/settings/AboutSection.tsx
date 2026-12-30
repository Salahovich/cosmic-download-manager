import { useState } from 'react'
import { noteOf, titleOf, useUpdates } from '../updates/updates'
import { backend } from '../backend'
import { Dialog } from '../ui/Dialog'
import { Logo } from '../ui/Logo'
import { type SectionProps, Setting, Switch } from './parts'
import { run } from '../ui/run'

const SHORTCUTS: [keys: string, does: string][] = [
  ['Ctrl V', 'Add the links you copied'],
  ['Ctrl N', 'Add a new download'],
  ['Ctrl F', 'Search downloads'],
  ['Ctrl A', 'Select all downloads in the list'],
  ['Ctrl click', 'Select one more download'],
  ['Shift click', 'Select everything up to here'],
  ['Delete', 'Remove the selected downloads'],
  ['Esc', 'Clear the selection'],
]

export function AboutSection({ settings, save }: SectionProps) {
  const update = useUpdates()
  const [licences, setLicences] = useState<string>()
  return (
    <>
      <div className="about">
        <Logo size={40} />
        <div>
          <h3>Cosmic {__APP_VERSION__}</h3>
          <p className="note">
            Website logos are trademarks of their owners. They show where a file came from, nothing more.
          </p>
        </div>
      </div>
      {update?.possible && (
        <>
          <Setting title={titleOf(update)} note={noteOf(update, settings.autoUpdate)}>
            {update.ready ? (
              <button
                className="button button-primary"
                onClick={() => void run(() => backend.installUpdate())}
              >
                Restart now
              </button>
            ) : (
              <button
                className="button"
                disabled={update.looking}
                onClick={() => void run(() => backend.lookForUpdate())}
              >
                Check now
              </button>
            )}
          </Setting>
          <Setting
            title="Update by itself"
            note="Looks twice a day, and installs a new version when you quit Cosmic."
          >
            <Switch
              label="Update by itself"
              checked={settings.autoUpdate}
              onChange={(autoUpdate) => save({ autoUpdate })}
            />
          </Setting>
        </>
      )}
      <div className="settings-group">
        <h3>Keyboard</h3>
        <dl className="shortcuts">
          {SHORTCUTS.map(([keys, does]) => (
            <div key={keys}>
              <dt>
                {keys.split(' ').map((key) => (
                  <kbd key={key}>{key}</kbd>
                ))}
              </dt>
              <dd>{does}</dd>
            </div>
          ))}
        </dl>
      </div>
      <Setting title="Licences" note="Cosmic contains free software by many people.">
        <button
          className="button"
          onClick={() => void run(async () => setLicences(await (await fetch('/licenses.txt')).text()))}
        >
          Show
        </button>
      </Setting>
      {licences && (
        <Dialog title="Licences" className="licences" onClose={() => setLicences(undefined)}>
          {() => (
            // The keyboard can scroll it.
            <pre tabIndex={0} data-focus>
              {licences}
            </pre>
          )}
        </Dialog>
      )}
    </>
  )
}
