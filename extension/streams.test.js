import assert from 'node:assert/strict'
import { test } from 'node:test'
import { linkFor, pickStream, postOf, readStream } from './streams.js'

const list = (...lengths) =>
  ['#EXTM3U', ...lengths.flatMap((length, at) => [`#EXTINF:${length},`, `${at}.ts`])].join('\n')
const master = (...links) =>
  ['#EXTM3U', ...links.flatMap((link) => ['#EXT-X-STREAM-INF:BANDWIDTH=1', link])].join('\r\n')

test('reads how long a stream is and where it leads', () => {
  assert.equal(readStream({ url: 'https://a.com/x', text: list(6, 6, 3.5) }).seconds, 15.5)
  const text = `${master('hd/list.m3u8?a=1')}\n#EXT-X-MEDIA:TYPE=AUDIO,URI="/sound.m3u8"`
  assert.deepEqual(readStream({ url: 'https://a.com/v/master.m3u8', text }).leadsTo, [
    'https://a.com/v/hd/list.m3u8?a=1',
    'https://a.com/sound.m3u8',
  ])
  const mpd = (length) => ({
    url: 'https://a.com/x',
    text: `<?xml version="1.0"?>\n<MPD type="static"${length}>`,
  })
  assert.equal(readStream(mpd(' mediaPresentationDuration="PT1H2M3.5S"')).seconds, 3723.5)
  assert.equal(readStream(mpd('')).seconds, undefined)
  assert.equal(readStream({ url: 'https://a.com/list', text: '{"videos":[]}' }), undefined)
  assert.equal(readStream({ url: 'https://a.com/list', text: '' }), undefined)
  assert.ok(readStream({ url: 'https://a.com/list.m3u8', text: '' }))
})

test('takes the stream of the video, and not of an advertisement or one quality', () => {
  const all = [
    { url: 'https://ads.com/ad.m3u8', text: master('ad-hd.m3u8') },
    { url: 'https://ads.com/ad-hd.m3u8', text: list(10, 5) },
    { url: 'https://a.com/film.m3u8', text: master('hd.m3u8', 'sd.m3u8') },
    { url: 'https://a.com/sd.m3u8', text: list(600, 600) },
  ]
  assert.equal(pickStream(all, 1200.4), 'https://a.com/film.m3u8')
  assert.equal(pickStream(all, 15), 'https://ads.com/ad.m3u8')
  assert.equal(pickStream(all.slice(0, 3), 1200), 'https://a.com/film.m3u8')
  assert.equal(pickStream(all.slice(0, 2), 1200), 'https://ads.com/ad.m3u8')
  assert.equal(pickStream([], 1200), undefined)
})

test('finds the post around a video in a feed', () => {
  const near = [
    'https://x.com/someone',
    'https://other.com/p/1',
    'https://x.com/someone/status/12',
    'https://x.com/a/status/9',
  ]
  assert.equal(postOf('https://x.com/home', near), 'https://x.com/someone/status/12')
  assert.equal(postOf('https://www.instagram.com/reel/abc/', near), 'https://www.instagram.com/reel/abc/')
  assert.equal(postOf('https://www.youtube.com/watch?v=abc', []), 'https://www.youtube.com/watch?v=abc')
  assert.equal(postOf('https://a.com/', near), '')
  const tab = 'https://www.films.com/video/x7t'
  assert.equal(postOf('https://player.films.com/?id=x7t', [], tab), tab)
  assert.equal(postOf('https://player.other.com/?id=x7t', [], tab), '')
})

test('names what Cosmic gets', () => {
  const video = {
    source: 'blob:https://a.com/1',
    seconds: 60,
    page: 'https://a.com/films/one',
    near: [],
    streams: [],
    files: [],
  }
  const film = { url: 'https://c.net/list?id=1', text: list(60) }
  assert.deepEqual(linkFor({ ...video, streams: [film] }, { title: '(3) One' }), {
    url: film.url,
    name: 'One',
    page: '',
  })
  assert.deepEqual(linkFor({ ...video, source: 'https://c.net/one.webm?x=1' }, { title: 'One' }), {
    url: 'https://c.net/one.webm?x=1',
    name: 'One.webm',
    page: '',
  })
  assert.equal(linkFor({ ...video, source: 'https://c.net/get?id=1' }, { title: 'One' }).name, 'One.mp4')
  assert.equal(linkFor({ ...video, source: 'https://c.net/one.m3u8' }, { title: 'One' }).name, 'One')
  assert.equal(linkFor({ ...video, files: ['https://c.net/one.mp4'] }, {}).url, 'https://c.net/one.mp4')
  // Picture and sound on their own would be only half of the video.
  assert.equal(
    linkFor({ ...video, files: ['https://c.net/a.mp4', 'https://c.net/b.mp4'] }, { title: 'One' }).url,
    video.page,
  )
  assert.deepEqual(linkFor(video, { title: 'One' }), { url: video.page, name: '', page: '' })
})
