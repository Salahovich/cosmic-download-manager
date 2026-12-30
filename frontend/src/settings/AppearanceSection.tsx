import type { Density, Layout, Theme } from '../backend/types'
import { PaletteChoice } from './PaletteChoice'
import { type SectionProps, Segments, Setting, Switch } from './parts'

const THEMES: Record<Theme, string> = { system: 'System', light: 'Light', dark: 'Dark' }
const LAYOUTS: Record<Layout, string> = { list: 'List', cards: 'Icons' }
const DENSITIES: Record<Density, string> = { comfortable: 'Comfortable', compact: 'Compact' }

export function AppearanceSection({ settings, save }: SectionProps) {
  return (
    <>
      <PaletteChoice value={settings.palette} onChange={(palette) => save({ palette })} />
      <Setting title="Light or dark" note="System does the same as Windows.">
        <Segments
          label="Light or dark"
          options={THEMES}
          value={settings.theme}
          onChange={(theme) => save({ theme })}
        />
      </Setting>
      <Setting title="View" note="Icons show the progress as a circle around each file.">
        <Segments
          label="View"
          options={LAYOUTS}
          value={settings.layout}
          onChange={(layout) => save({ layout })}
        />
      </Setting>
      <Setting title="Rows" note="Compact fits more downloads on the screen.">
        <Segments
          label="Rows"
          options={DENSITIES}
          value={settings.density}
          onChange={(density) => save({ density })}
        />
      </Setting>
      <Setting title="Total speed" note="A graph of the last minute above your downloads.">
        <Switch
          label="Total speed"
          checked={settings.showSpeed}
          onChange={(showSpeed) => save({ showSpeed })}
        />
      </Setting>
    </>
  )
}
