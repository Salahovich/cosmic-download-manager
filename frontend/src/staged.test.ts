import { expect, test } from 'vitest'
import type { LinkInfo } from './backend/types'
import { answer, fileOf, isWaiting, type Options, optionsOf, stagedLink, type StagedLink, toDownload } from './staged'

const info = (url: string, more: Partial<LinkInfo> = {}): LinkInfo => ({
  url,
  name: `Title of ${url}`,
  kind: 'video',
  resumable: true,
  ...more,
})
const staged = (...urls: string[]): StagedLink[] => urls.map((url) => stagedLink(url, url))

test('takes the name of the server, but not over one the person typed', () => {
  const all = staged('a', 'b')
  all[1]!.renamed = true
  const next = answer(answer(all, 'a', info('a')), 'b', info('b'))
  expect(next.map(({ name }) => name)).toEqual(['Title of a', 'b'])
  expect(next.every((link) => link.info)).toBe(true)
})

test('puts the videos of a list in its place, each only once', () => {
  const entries = ['b', 'c', 'c', 'd'].map((url) => info(url))
  const next = answer(staged('a', 'list', 'b'), 'list', info('list', { entries }))
  expect(next.map(({ url }) => url)).toEqual(['a', 'c', 'd', 'b'])
})

test('does not choose the videos of a list that are there already', () => {
  const entries = ['b', 'c'].map((url) => info(url))
  const next = answer(staged('list'), 'list', info('list', { entries }), (url) => url === 'b')
  expect(next.map(({ chosen, list }) => [chosen, list])).toEqual([
    [false, 'Title of list'],
    [true, 'Title of list'],
  ])
})

test('options of one link win over those for all', () => {
  const common: Options = { folder: 'C:\\All', connections: 0, speedLimit: 5, quality: '1080' }
  const [link] = staged('a')
  link!.own = { speedLimit: null, quality: '720' }
  expect(optionsOf(link!, common)).toEqual({ ...common, speedLimit: null, quality: '720' })
  expect(toDownload(link!, common)).not.toHaveProperty('quality')
  link!.info = info('a', { video: true, qualities: [{ id: '2160' }, { id: '480' }] })
  expect(toDownload(link!, common)).toMatchObject({ url: 'a', folder: 'C:\\All', speedLimit: null, quality: '480' })
})

test('reads a page before it can be downloaded, but not a file', () => {
  const [page, file] = staged('https://youtube.com/playlist?list=x.mp4', 'https://a.com/film.mp4?x=1')
  expect([isWaiting(page!), isWaiting(file!)]).toEqual([true, false])
  expect(isWaiting({ ...page!, problem: 'No' })).toBe(false)
})

test('shows a video as the file it will become', () => {
  const [link] = staged('Episode 1.5')
  link!.info = info('a', { video: true })
  expect(fileOf(link!, '1080')).toEqual({ name: 'Episode 1.5.mp4', kind: 'video' })
  expect(fileOf(link!, 'audio')).toEqual({ name: 'Episode 1.5.m4a', kind: 'audio' })
})

test('keeps the name a browser gave', () => {
  const link = stagedLink('a', 'download.php', 'Report.pdf')
  expect(answer([link], 'a', info('a', { name: 'x.bin' }))[0]!.name).toBe('Report.pdf')
})
