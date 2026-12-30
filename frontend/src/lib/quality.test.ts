import { expect, test } from 'vitest'
import type { LinkInfo } from '../backend/types'
import { COMMON, fitQuality, qualitiesOf, qualityName } from './quality'

const list = (ids: string) => ids.split(' ').map((id) => ({ id }))

test('takes the best quality that is not more than wanted, as the engine does', () => {
  const upTo720 = list('720 480 360 audio')
  expect(fitQuality(upTo720, '1080')).toBe('720')
  expect(fitQuality(upTo720, 'best')).toBe('720')
  expect(fitQuality(upTo720, '480')).toBe('480')
  expect(fitQuality(upTo720, '144')).toBe('360')
  expect(fitQuality(upTo720, 'audio')).toBe('audio')
  expect(fitQuality(list('audio'), '1080')).toBe('audio')
  expect(fitQuality(list('best audio'), '1080')).toBe('best')
  expect(fitQuality(undefined, '1080')).toBe('1080')
})

test('offers every quality that one of the videos has', () => {
  const video = (ids: string) => ({ qualities: list(ids) }) as LinkInfo
  expect(qualitiesOf([video('720 360 audio'), video('1080 audio')])).toEqual(list('1080 720 360 audio'))
  expect(qualitiesOf([video('720'), {} as LinkInfo])).toBe(COMMON)
})

test('names qualities the way people do', () => {
  expect(['2160', '1080', 'audio'].map(qualityName)).toEqual(['4K', '1080p', 'Sound only'])
})
