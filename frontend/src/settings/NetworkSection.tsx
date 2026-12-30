import { Select } from '../ui/Select'
import { type SectionProps, Setting } from './parts'
import { ProxyFields } from './ProxyFields'
import { t } from '../lib/lang'

export function NetworkSection({ settings, save }: SectionProps) {
  return (
    <>
      <Setting
        title={t('Proxy')}
        note={t('A server between you and the internet. Most people do not have one, except at work.')}
      >
        <Select
          label={t('Proxy')}
          value={settings.proxy}
          choices={[
            { value: 'system', name: t('Same as Windows') },
            { value: 'none', name: t('No proxy') },
            { value: 'own', name: t('Another one') },
          ]}
          onChange={(proxy) => save({ proxy })}
        />
      </Setting>
      {settings.proxy === 'own' && <ProxyFields settings={settings} />}
      <p className="settings-none">
        {t('When the internet is gone, your downloads wait and go on by themselves once it is back.')}
      </p>
    </>
  )
}
