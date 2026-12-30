import { expect, test } from 'vitest'
import brands from './brandGlyphs.json'
import { FILE_TYPES, fileTypeOf, TONES } from './fileTypes'
import { EXTENSIONS } from '../lib/links'

test('knows a file by its extension', () => {
  expect(fileTypeOf('Report.PDF', 'other')).toEqual({ glyph: 'text', tone: 'red', label: 'PDF' })
  expect(fileTypeOf('backup.tar.gz', 'archive').label).toBe('GZ')
})

test('falls back to the kind of file', () => {
  expect(fileTypeOf('Night walk', 'video')).toEqual({ glyph: 'play', tone: 'violet' })
  expect(fileTypeOf('zip', 'other').label).toBeUndefined()
  expect(fileTypeOf('Episode 1.5', 'video').label).toBeUndefined()
})

test('has an icon for every file that belongs to a category', () => {
  const missing = Object.values(EXTENSIONS).flatMap((list) => list.split(' ')).filter((extension) => !FILE_TYPES.has(extension))
  expect(missing).toEqual([])
})

test('every colour exists, and every logo is used', () => {
  const types = [...FILE_TYPES.values()]
  expect(types.filter(({ tone }) => !TONES[tone])).toEqual([])
  expect(Object.keys(brands).filter((name) => !types.some(({ glyph }) => glyph === name))).toEqual([])
})
