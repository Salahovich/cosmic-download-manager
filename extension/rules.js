// What to catch and what to leave alone. Nothing in here needs a browser, so
// `node --test "extension/*.test.js"` can check it.

export const DEFAULTS = {
  /** Takes over what the browser is about to download. */
  catching: true,
  /** Shows a button on a video that is playing. */
  button: true,
  /** Smaller files are done before Cosmic could be asked. In bytes. */
  smallest: 1024 * 1024,
  /** Websites whose downloads stay in the browser. */
  ignored: [],
}

const FILES = new Set(
  `mp4 mkv webm mov avi m4v mpg mpeg ts flv wmv 3gp ogv vob mp3 flac wav m4a ogg opus aac wma aiff ape m4b
  psd ai eps raw cr2 nef arw dng tif tiff pdf doc docx odt rtf xls xlsx ods csv ppt pptx odp epub mobi azw3 cbz
  cbr djvu srt zip rar 7z tar gz xz bz2 zst tgz txz cab iso img vhd vhdx vmdk qcow2 exe msi msix appx apk xapk
  ipa dmg pkg deb rpm appimage jar`.split(/\s+/),
)

export const isWeb = (url) => /^https?:\/\//i.test(url ?? '')

export const hostOf = (url) => (URL.canParse(url) ? new URL(url).hostname.replace(/^www\./, '') : '')

/** Also true for the subdomains of an ignored website. */
export const isIgnored = (host, ignored) => ignored.some((site) => host === site || host.endsWith(`.${site}`))

/** Whether Cosmic is asked about a download that the browser has just started. */
export function shouldCatch(item, page, { catching, smallest, ignored }) {
  const url = item.finalUrl || item.url
  // A page can make a file itself. Then there is no link that Cosmic could use.
  if (!catching || !isWeb(url) || item.byExtensionId) return false
  if (item.state && item.state !== 'in_progress') return false
  const size = item.fileSize > 0 ? item.fileSize : item.totalBytes
  if (size > 0 && size < smallest) return false
  return ![url, item.url, item.referrer, page].some((link) => link && isIgnored(hostOf(link), ignored))
}

/** What a browser says about the page a link is on: all of it to the same website, else only which website it is. */
export function referrerFor(link, page) {
  if (!isWeb(link) || !isWeb(page)) return ''
  const [to, from] = [new URL(link), new URL(page)]
  if (from.protocol === 'https:' && to.protocol === 'http:') return ''
  from.hash = from.username = from.password = ''
  return to.origin === from.origin ? from.href : `${from.origin}/`
}

/** The name without its folder. Firefox gives the whole path. */
export const baseName = (path) => (path ?? '').split(/[\\/]/).at(-1)

/** Drops what is no web link, what comes twice, and the place in a page a link jumps to. */
export function cleanLinks(links) {
  const found = new Map()
  for (const { url, download } of links) {
    if (!isWeb(url) || !URL.canParse(url)) continue
    const clean = new URL(url)
    clean.hash = ''
    if (!found.has(clean.href)) found.set(clean.href, { url: clean.href, download: Boolean(download) })
  }
  return [...found.values()]
}

/** Only the links that look like a file, by their ending or because the page says so. */
export function fileLinks(links) {
  return cleanLinks(links).filter(({ url, download }) => {
    const name = new URL(url).pathname.split('/').at(-1)
    return download || (name.includes('.') && FILES.has(name.split('.').at(-1).toLowerCase()))
  })
}

/** Brave and Edge also say that they are Chromium, so the more special names come first. */
export function browserOf(agent, brands = []) {
  if (/Firefox\//.test(agent)) return 'firefox'
  const names = brands.map(({ brand }) => brand).join()
  if (names.includes('Brave')) return 'brave'
  if (names.includes('Microsoft Edge') || /Edg\//.test(agent)) return 'edge'
  if (names.includes('Google Chrome')) return 'chrome'
  return 'chromium'
}
