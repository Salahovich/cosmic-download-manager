// Finds the address behind a video that is playing. A player reads a list of
// pieces, called a stream, and the page around it often has several of them.
// Nothing in here needs a browser, so `node --test "extension/*.test.js"` can check it.

import { hostOf, isWeb } from './rules.js'

/** Pages that are about one video or post, on most websites. */
const POST =
  /\/(status|p|reels?|tv|shorts|clips?|videos?|embed|comments|posts|pin|share\/[vrp])\/[\w-]+|\/watch\/?\?|[?&](v|story_fbid|fbid)=\w|\/\d{6,}(?=$|[/?#])/i

/** How far the length of a stream may be from that of the video. Players round it. */
const NEARLY = 2.5

const LIST = /\.(m3u8|mpd)(?=$|[?#&/])/i
const ENDING = /\.(mp4|m4v|webm|mov|mkv|ogv|avi|flv|ts|mpg|mpeg|3gp)$/i

const siteOf = (link) => hostOf(link).split('.').slice(-2).join('.')

/**
 * The page of the post that a video is in, or ''. A website can have its player
 * in a frame, and in a feed the closest link to a post is the right one.
 */
export function postOf(page, near, tab = page) {
  if (isWeb(page) && POST.test(page)) return page
  if (siteOf(tab) === siteOf(page) && POST.test(tab)) return tab
  return near.find((link) => isWeb(link) && hostOf(link) === hostOf(page) && POST.test(link)) ?? ''
}

/** What a stream says about itself, or undefined when the text is something else. */
export function readStream({ url, text }) {
  // The website did not let the extension read it, but its name says enough.
  if (!text) return LIST.test(url) ? { url, leadsTo: [] } : undefined
  if (/^\uFEFF?#EXTM3U/.test(text)) {
    const lines = text.split(/\r?\n/)
    const lengths = lines
      .filter((line) => line.startsWith('#EXTINF:'))
      .map((line) => parseFloat(line.slice(8)))
    if (lengths.length)
      return { url, seconds: lengths.reduce((sum, length) => sum + (length || 0), 0), leadsTo: [] }
    const named = [...text.matchAll(/URI="([^"]+)"/g)].map(([, link]) => link)
    const leadsTo = [...lines.filter((line) => line && !line.startsWith('#')), ...named]
      .filter((link) => URL.canParse(link, url))
      .map((link) => new URL(link, url).href)
    return leadsTo.length ? { url, leadsTo } : undefined
  }
  const head = /<MPD\b[^>]*>/.exec(text)?.[0]
  if (!head) return undefined
  const length = /mediaPresentationDuration="P(?:(\d+)D)?T(?:(\d+)H)?(?:(\d+)M)?(?:([\d.]+)S)?"/.exec(head)
  const [days, hours, minutes, seconds] = (length ?? []).slice(1).map((part) => Number(part ?? 0))
  return { url, leadsTo: [], ...(length && { seconds: ((days * 24 + hours) * 60 + minutes) * 60 + seconds }) }
}

/**
 * The stream of a video that is this long. The texts come in the order in which
 * the page asked for them, and an advertisement often comes first.
 */
export function pickStream(texts, seconds) {
  const streams = texts.map(readStream).filter(Boolean)
  const parts = new Set(streams.flatMap(({ leadsTo }) => leadsTo))
  // Only the first list has all qualities, and the sound when it is on its own.
  const whole = streams.filter(({ url }) => !parts.has(url))
  const lengthOf = (stream) =>
    stream.seconds ??
    streams.find(({ url, seconds: known }) => known && stream.leadsTo.includes(url))?.seconds
  const fits = (stream) => Math.abs(lengthOf(stream) - seconds) < NEARLY
  return (whole.find(fits) ?? whole.find((stream) => lengthOf(stream) === undefined) ?? whole[0])?.url
}

/** A name for a file that is a video as it is. */
export function videoName(title, url) {
  const ending = ENDING.exec(URL.canParse(url) ? new URL(url).pathname : '')?.[0] ?? '.mp4'
  return title + ending.toLowerCase()
}

/** What Cosmic gets for a video: the address, a name, and the page when that is about the video. */
export function linkFor({ source, seconds, page, near, streams, files }, { title = '', url = page }) {
  const post = postOf(page, near, url)
  const name = title.replace(/^\(\d+\+?\)\s*/, '').trim() || 'Video'
  if (isWeb(source) && !LIST.test(source)) {
    return { url: source, name: videoName(name, source), page: post }
  }
  const stream = isWeb(source) ? source : pickStream(streams, seconds)
  if (stream) return { url: stream, name, page: post }
  // A player that reads one file in pieces asks for the same address again and again.
  if (files.length === 1) return { url: files[0], name: videoName(name, files[0]), page: post }
  return { url: post || page, name: '', page: post }
}
