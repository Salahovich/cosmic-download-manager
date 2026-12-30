import type { Density, Language, Layout, Theme } from '../backend/types'
import { PaletteChoice } from './PaletteChoice'
import { type SectionProps, Segments, Setting, Switch } from './parts'
import { t } from '../lib/lang'

const THEMES: Record<Theme, string> = { system: t('System'), light: t('Light'), dark: t('Dark') }
/** Each language has its own name, so that everybody finds the way back. */
const LANGUAGES: Record<Language, string> = { system: t('System'), en: 'English', ar: 'العربية' }
const LAYOUTS: Record<Layout, string> = { list: t('List'), cards: t('Icons') }
const DENSITIES: Record<Density, string> = { comfortable: t('Comfortable'), compact: t('Compact') }

export function AppearanceSection({ settings, save }: SectionProps) {
  return (
    <>
      <PaletteChoice value={settings.palette} onChange={(palette) => save({ palette })} />
      <Setting title={t('Light or dark')} note={t('System does the same as Windows.')}>
        <Segments
          label={t('Light or dark')}
          options={THEMES}
          value={settings.theme}
          onChange={(theme) => save({ theme })}
        />
      </Setting>
      <Setting title={t('Language')} note={t('System is the language of Windows.')}>
        <Segments
          label={t('Language')}
          options={LANGUAGES}
          value={settings.language}
          onChange={(language) => save({ language })}
        />
      </Setting>
      <Setting title={t('View')} note={t('Icons show the progress as a circle around each file.')}>
        <Segments
          label={t('View')}
          options={LAYOUTS}
          value={settings.layout}
          onChange={(layout) => save({ layout })}
        />
      </Setting>
      <Setting title={t('Rows')} note={t('Compact fits more downloads on the screen.')}>
        <Segments
          label={t('Rows')}
          options={DENSITIES}
          value={settings.density}
          onChange={(density) => save({ density })}
        />
      </Setting>
      <Setting title={t('Total speed')} note={t('A graph of the last minute above your downloads.')}>
        <Switch
          label={t('Total speed')}
          checked={settings.showSpeed}
          onChange={(showSpeed) => save({ showSpeed })}
        />
      </Setting>
    </>
  )
}
