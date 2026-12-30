import { type SectionProps, Setting, Switch } from './parts'

export function NotificationsSection({ settings, save }: SectionProps) {
  return (
    <>
      <Setting title="When a download finishes">
        <Switch
          label="Notify when a download finishes"
          checked={settings.notifyWhenFinished}
          onChange={(notifyWhenFinished) => save({ notifyWhenFinished })}
        />
      </Setting>
      <Setting title="When a download fails">
        <Switch
          label="Notify when a download fails"
          checked={settings.notifyWhenFailed}
          onChange={(notifyWhenFailed) => save({ notifyWhenFailed })}
        />
      </Setting>
    </>
  )
}
