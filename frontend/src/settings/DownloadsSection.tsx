import { ConnectionsField } from '../fields/ConnectionsField'
import { Select } from '../ui/Select'
import { type SectionProps, Setting, Switch } from './parts'
import { many, t } from '../lib/lang'

export function DownloadsSection({ settings, save }: SectionProps) {
  return (
    <>
      <Setting title={t('Downloads at the same time')} note={t('The rest wait their turn.')}>
        <Select
          label={t('Downloads at the same time')}
          value={settings.simultaneous}
          choices={[1, 2, 3, 4, 5, 6, 8, 10].map((value) => ({ value, name: String(value) }))}
          onChange={(simultaneous) => save({ simultaneous })}
        />
      </Setting>
      <Setting
        title={t('Connections for each file')}
        note={t('Automatic picks a number that suits the size and the server.')}
      >
        <ConnectionsField value={settings.connections} onChange={(connections) => save({ connections })} />
      </Setting>
      <Setting
        title={t('Before a download fails')}
        note={t('Tries in a row that bring nothing. Each one waits a little longer.')}
      >
        <Select
          label={t('Tries before a download fails')}
          value={settings.tries}
          choices={[1, 3, 5, 10, 20].map((value) => ({
            value,
            name: many(value, '{0} try', '{0} tries'),
          }))}
          onChange={(tries) => save({ tries })}
        />
      </Setting>
      <Setting
        title={t('Security check')}
        note={t(
          'Your antivirus looks at every file when it is complete. Cosmic also checks that it is what its name says, and who made a program. A dangerous file is not opened.',
        )}
      >
        <Switch
          label={t('Security check')}
          checked={settings.securityCheck}
          onChange={(securityCheck) => save({ securityCheck })}
        />
      </Setting>
    </>
  )
}
