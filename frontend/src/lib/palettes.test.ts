import { expect, test } from 'vitest'
import base from '../styles/base.css?raw'
import themes from '../styles/themes.css?raw'
import { PALETTES } from './palettes'

const block = (css: string, name: string): string => {
  const at = css.indexOf(`[data-palette='${name}']`)
  return at < 0 ? '' : css.slice(at, css.indexOf('}', at))
}

/** The colours of a theme for light and for dark. */
function colorsOf(name: string): Record<string, string[]> {
  const text = block(name === 'cosmic' ? base : themes, name)
  return Object.fromEntries(
    [...text.matchAll(/--([\w-]+): light-dark\((.+)\);/g)].map(([, key, both]) => [
      key,
      both.split(/,\s*(?=#|rgb)/),
    ]),
  )
}

function brightness(hex: string): number {
  const [r, g, b] = [1, 3, 5].map((at) => {
    const part = parseInt(hex.slice(at, at + 2), 16) / 255
    return part <= 0.04045 ? part / 12.92 : ((part + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

function contrast(one: string, two: string): number {
  const [dark, light] = [brightness(one), brightness(two)].sort((a, b) => a - b)
  return (light + 0.05) / (dark + 0.05)
}

/** What is written on what. */
const PAIRS = [
  ['text', 'raised'],
  ['muted', 'background'],
  ['muted', 'sidebar'],
  ['muted', 'raised'],
  ['accent-text', 'background'],
  ['accent-text', 'surface'],
]

test.each(Object.keys(PALETTES))('%s is complete and readable', (name) => {
  const colors = colorsOf(name)
  expect(Object.keys(colors).sort()).toEqual(Object.keys(colorsOf('cosmic')).sort())
  const danger = base.match(/--danger: light-dark\((#\w+), (#\w+)\)/)!
  for (const mode of [0, 1]) {
    for (const [on, under] of PAIRS)
      expect(contrast(colors[on][mode], colors[under][mode]), `${on} on ${under}, ${mode}`).toBeGreaterThan(
        4.5,
      )
    // The text of the big buttons is white.
    expect(contrast('#ffffff', colors.accent[mode]), `white on accent, ${mode}`).toBeGreaterThan(4.5)
    expect(contrast(danger[mode + 1], colors.background[mode]), `danger, ${mode}`).toBeGreaterThan(4.5)
    for (const line of ['series-1', 'series-2', 'accent'])
      expect(contrast(colors[line][mode], colors.surface[mode]), `${line}, ${mode}`).toBeGreaterThan(3)
  }
})
