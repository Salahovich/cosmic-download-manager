import { expect, test } from 'vitest'
import type { LinkInfo } from '../backend/types'
import { archiveOf } from '../lib/links'
import {
  agentTitle,
  answer,
  fileOf,
  hasFiles,
  isArchive,
  isTorrent,
  isWaiting,
  noteOf,
  type Options,
  optionsOf,
  sizeOf,
  stagedLink,
  swapTorrent,
  takeFiles,
  takesSome,
  type StagedLink,
  toDownload,
} from './staged'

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
  expect(toDownload(link!, common)).toMatchObject({
    url: 'a',
    folder: 'C:\\All',
    speedLimit: null,
    quality: '480',
  })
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

const magnet = (letter: string): string => `magnet:?xt=urn:btih:${letter.repeat(40)}`
const torrent = (letter: string): LinkInfo =>
  info(magnet(letter), {
    torrent: true,
    files: [30, 20, 10].map((size, index) => ({ index, path: `Sky/${index}.mkv`, size, received: 0 })),
  })

test('a torrent file on a website becomes its magnet link, only once', () => {
  const all = [stagedLink('https://a.com/x.torrent', 'x.torrent', 'x.torrent'), stagedLink(magnet('b'), 'b')]
  const [first, ...rest] = answer(all, all[0]!.url, torrent('a'))
  expect(first).toMatchObject({ url: magnet('a'), name: `Title of ${magnet('a')}`, renamed: false })
  expect(rest).toHaveLength(1)
  expect(answer(all, all[0]!.url, torrent('b')).map(({ url }) => url)).toEqual([magnet('b')])
})

test('a .torrent file can be downloaded instead of what is in it, and back', () => {
  const url = 'https://a.com/x.torrent'
  const common: Options = { folder: 'C:\\All', connections: 0, speedLimit: null, quality: '1080' }
  const found = { ...torrent('a'), source: info(url, { name: 'x.torrent', size: 7 }) }
  const [inside] = answer([stagedLink(url, 'x.torrent')], url, found)
  const some = { ...inside!, skip: [0], name: 'Mine', own: { folder: 'C:\\Own' } }
  const [file] = swapTorrent([some], some.url)
  expect(toDownload(file!, common)).toEqual({
    url,
    name: 'x.torrent',
    folder: 'C:\\Own',
    connections: 0,
    speedLimit: null,
  })
  expect([isTorrent(file!), isWaiting(file!), sizeOf(file!, '1080')]).toEqual([false, false, 7])
  expect(swapTorrent([file!], url)).toEqual([some])
  // What is there already does not come twice.
  expect(swapTorrent([file!, stagedLink(some.url, 'a')], url)).toHaveLength(1)
  expect(swapTorrent([stagedLink('https://b.com/c.zip', 'c.zip')], 'https://b.com/c.zip')).toHaveLength(1)
})

test('leaves out the files of a torrent that are not wanted', () => {
  const common: Options = { folder: 'C:\\All', connections: 0, speedLimit: null, quality: '1080' }
  const [link] = answer([stagedLink(magnet('a'), 'a')], magnet('a'), torrent('a'))
  expect(isWaiting({ ...link!, info: undefined })).toBe(false)
  expect(toDownload(link!, common)).not.toHaveProperty('skip')
  expect(sizeOf(link!, '1080')).toBe(60)
  const some = { ...link!, skip: [0] }
  expect(sizeOf(some, '1080')).toBe(30)
  expect(toDownload(some, common).skip).toEqual([0])
  expect([hasFiles(some), hasFiles({ ...link!, skip: [0, 1, 2] })]).toEqual([true, false])
  expect(fileOf(link!, '1080').torrent).toEqual({ files: 3, many: true })
})

test('takes only some files out of a ZIP file', () => {
  const common: Options = { folder: 'C:\\All', connections: 0, speedLimit: null, quality: '1080' }
  const url = 'https://a.com/get?id=1'
  const files = [30, 20, 10].map((size, index) => ({
    index,
    path: `Sky/${index}.mkv`,
    size,
    received: 0,
    packed: size - 1,
  }))
  const [link] = answer([stagedLink(url, 'get')], url, info(url, { name: 'sky.ZIP', size: 100, files }))
  expect(isArchive(link!)).toBe(true)
  // All of it is the ZIP file itself.
  expect([takesSome(link!), sizeOf(link!, '1080')]).toEqual([false, 100])
  expect(toDownload(link!, common)).not.toHaveProperty('inside')
  const some = { ...link!, skip: [0] }
  expect(sizeOf(some, '1080')).toBe(28)
  expect(toDownload(some, common)).toMatchObject({ skip: [0], inside: true })
  expect(fileOf(some, '1080')).toMatchObject({ kind: 'video', torrent: { files: 2, many: true } })
  expect(fileOf({ ...link!, skip: [0, 1] }, '1080')).toEqual({ name: 'Sky/2.mkv', kind: 'video' })
  expect(isArchive({ ...link!, info: { ...link!.info!, resumable: false } })).toBe(false)
})

test('says how much has to come when files are packed together', () => {
  const url = 'https://a.com/sky.7z'
  const file = (index: number, block: number, packed: number, size = 10) => ({
    index,
    path: `${index}.mkv`,
    size,
    received: 0,
    block,
    packed,
  })
  const MB = 2 ** 20
  const look = (name: string, files: ReturnType<typeof file>[], skip: number[]) => {
    const [link] = answer([stagedLink(url, name)], url, info(url, { name, size: 100 * MB, files }))
    return [sizeOf({ ...link!, skip }, '1080'), noteOf({ ...link!, skip })]
  }
  const blocks = [file(0, 1, 60 * MB), file(1, 1, 60 * MB), file(2, 0, 40 * MB), file(3, 2, 0, 0)]
  expect(look('sky.7z', blocks, [])).toEqual([100 * MB, 'The 7z file stays as it is'])
  expect(look('sky.7z', blocks, [0])).toEqual([100 * MB, 'Packed together, needs all 100 MB'])
  expect(look('sky.7z', blocks, [0, 2])).toEqual([60 * MB, 'Packed together, needs 60.0 MB of 100 MB'])
  expect(look('sky.7z', blocks, [2, 3])).toEqual([60 * MB, 'They come unpacked'])
  // In a RAR file only those before it have to come too.
  const chain = [file(0, 1, 20 * MB), file(1, 1, 50 * MB), file(2, 1, 100 * MB)]
  expect(look('sky.rar', chain, [1, 2])).toEqual([20 * MB, 'They come unpacked'])
  expect(look('sky.rar', chain, [0, 2])).toEqual([50 * MB, 'Packed together, needs 50.0 MB of 100 MB'])
  expect(['a.ISO', 'b.tar.gz', 'zip', 'c.constructor'].map(archiveOf)).toEqual([
    'iso',
    undefined,
    undefined,
    undefined,
  ])
})

test('the files of a page take its place', () => {
  const url = 'https://a.com/trip'
  const files = Array.from({ length: 300 }, (_, at) => ({
    url: `https://a.com/${at}.jpg`,
    name: `${at}.jpg`,
    kind: 'image' as const,
  }))
  const all = takeFiles(
    [stagedLink(url, 'trip'), stagedLink('b', 'b')],
    url,
    { title: 'My trip', files },
    (one) => one.endsWith('/1.jpg'),
  )
  expect(all).toHaveLength(301)
  expect(all[0]).toMatchObject({ name: '0.jpg', list: 'My trip', chosen: true, asking: true })
  expect(all[1]!.chosen).toBe(false)
  expect(all[299]!.asking).toBe(false)
  expect(all[300]).not.toHaveProperty('grabbed')
  const page = answer(all, all[0]!.url, info(all[0]!.url, { page: true }))[0]!
  expect(page).toMatchObject({ problem: 'This is a page, not a file', name: '0.jpg', asking: false })
  expect(takeFiles([stagedLink(url, 'trip')], url, { title: '', files })[0]!.list).toBe('a.com')
})

test('what an AI agent wants stays with the link', () => {
  const asked = { agent: 'Claude Code', question: 'ask-1' }
  const page = { ...stagedLink('https://a.com/list', 'list'), asked, own: { folder: 'D:\\data' } }
  const entry = (url: string): LinkInfo => ({ url, name: url, kind: 'video', resumable: true, video: true })
  const videos = answer([page], page.url, {
    ...entry(page.url),
    entries: [entry('https://a.com/1'), entry('https://a.com/2')],
  })
  const common = { folder: 'C:\\', connections: 0, speedLimit: null, quality: 'best' }
  expect(videos.map((link) => toDownload(link, common))).toMatchObject([
    { question: 'ask-1', folder: 'D:\\data' },
    { question: 'ask-1', folder: 'D:\\data' },
  ])
  expect(agentTitle(videos)).toBe('Claude Code asks for 2 downloads')
  expect(agentTitle([page])).toBe('Claude Code asks for a download')
  expect(agentTitle([page, stagedLink('https://a.com/own', 'own')])).toBeUndefined()
  expect(toDownload(stagedLink('https://a.com/own', 'own'), common)).not.toHaveProperty('question')
})
