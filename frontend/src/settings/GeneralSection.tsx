import { type SectionProps, Setting, Switch } from './parts'

export function GeneralSection({ settings, save }: SectionProps) {
  return (
    <>
      <Setting
        title="Start with Windows"
        note="Cosmic opens quietly in the tray and continues your downloads."
      >
        <Switch
          label="Start with Windows"
          checked={settings.startWithSystem}
          onChange={(startWithSystem) => save({ startWithSystem })}
        />
      </Setting>
      <Setting
        title="Keep the computer awake"
        note="It does not go to sleep while something is downloading. The screen can still turn off."
      >
        <Switch
          label="Keep the computer awake"
          checked={settings.keepAwake}
          onChange={(keepAwake) => save({ keepAwake })}
        />
      </Setting>
      <Setting title="Offer copied links" note="Copy a link, come back here, and add it with one click.">
        <Switch
          label="Offer copied links"
          checked={settings.offerCopiedLinks}
          onChange={(offerCopiedLinks) => save({ offerCopiedLinks })}
        />
      </Setting>
    </>
  )
}
