import type { Palette } from '../backend/types'

/** The themes in the order of the settings page. Their colours are in styles/themes.css. */
export const PALETTES: Record<Palette, string> = {
  cosmic: 'Cosmic',
  nebula: 'Nebula',
  aurora: 'Aurora',
  neptune: 'Neptune',
  pulsar: 'Pulsar',
  solar: 'Solar',
}
