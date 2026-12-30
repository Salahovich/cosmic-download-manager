import { ConnectionsField } from '../fields/ConnectionsField'
import { Select } from '../ui/Select'
import { type SectionProps, Setting, Switch } from './parts'

export function DownloadsSection({ settings, save }: SectionProps) {
  return (
    <>
      <Setting title="Downloads at the same time" note="The rest wait their turn.">
        <Select
          label="Downloads at the same time"
          value={settings.simultaneous}
          choices={[1, 2, 3, 4, 5, 6, 8, 10].map((value) => ({ value, name: String(value) }))}
          onChange={(simultaneous) => save({ simultaneous })}
        />
      </Setting>
      <Setting
        title="Connections for each file"
        note="Automatic picks a number that suits the size and the server."
      >
        <ConnectionsField value={settings.connections} onChange={(connections) => save({ connections })} />
      </Setting>
      <Setting
        title="Before a download fails"
        note="Tries in a row that bring nothing. Each one waits a little longer."
      >
        <Select
          label="Tries before a download fails"
          value={settings.tries}
          choices={[1, 3, 5, 10, 20].map((value) => ({
            value,
            name: value === 1 ? '1 try' : `${value} tries`,
          }))}
          onChange={(tries) => save({ tries })}
        />
      </Setting>
      <Setting
        title="Security check"
        note="Your antivirus looks at every file when it is complete. Cosmic also checks that it is what its name says, and who made a program. A dangerous file is not opened."
      >
        <Switch
          label="Security check"
          checked={settings.securityCheck}
          onChange={(securityCheck) => save({ securityCheck })}
        />
      </Setting>
    </>
  )
}
