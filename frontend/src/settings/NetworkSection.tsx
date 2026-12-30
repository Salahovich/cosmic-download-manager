import { Select } from '../ui/Select'
import { type SectionProps, Setting } from './parts'
import { ProxyFields } from './ProxyFields'

export function NetworkSection({ settings, save }: SectionProps) {
  return (
    <>
      <Setting
        title="Proxy"
        note="A server between you and the internet. Most people do not have one, except at work."
      >
        <Select
          label="Proxy"
          value={settings.proxy}
          choices={[
            { value: 'system', name: 'Same as Windows' },
            { value: 'none', name: 'No proxy' },
            { value: 'own', name: 'Another one' },
          ]}
          onChange={(proxy) => save({ proxy })}
        />
      </Setting>
      {settings.proxy === 'own' && <ProxyFields settings={settings} />}
      <p className="settings-none">
        When the internet is gone, your downloads wait and go on by themselves once it is back.
      </p>
    </>
  )
}
