import { type SectionProps, Setting, Switch } from './parts'
import { t } from '../lib/lang'

export function GeneralSection({ settings, save }: SectionProps) {
  return (
    <>
      <Setting
        title={t('Start with Windows')}
        note={t('Cosmic opens quietly in the tray and continues your downloads.')}
      >
        <Switch
          label={t('Start with Windows')}
          checked={settings.startWithSystem}
          onChange={(startWithSystem) => save({ startWithSystem })}
        />
      </Setting>
      <Setting
        title={t('Keep the computer awake')}
        note={t('It does not go to sleep while something is downloading. The screen can still turn off.')}
      >
        <Switch
          label={t('Keep the computer awake')}
          checked={settings.keepAwake}
          onChange={(keepAwake) => save({ keepAwake })}
        />
      </Setting>
      <Setting
        title={t('Offer copied links')}
        note={t('Copy a link, come back here, and add it with one click.')}
      >
        <Switch
          label={t('Offer copied links')}
          checked={settings.offerCopiedLinks}
          onChange={(offerCopiedLinks) => save({ offerCopiedLinks })}
        />
      </Setting>
    </>
  )
}
