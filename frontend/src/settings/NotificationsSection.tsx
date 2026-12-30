import { type SectionProps, Setting, Switch } from './parts'
import { t } from '../lib/lang'

export function NotificationsSection({ settings, save }: SectionProps) {
  return (
    <>
      <Setting title={t('When a download finishes')}>
        <Switch
          label={t('Notify when a download finishes')}
          checked={settings.notifyWhenFinished}
          onChange={(notifyWhenFinished) => save({ notifyWhenFinished })}
        />
      </Setting>
      <Setting title={t('When a download fails')}>
        <Switch
          label={t('Notify when a download fails')}
          checked={settings.notifyWhenFailed}
          onChange={(notifyWhenFailed) => save({ notifyWhenFailed })}
        />
      </Setting>
    </>
  )
}
