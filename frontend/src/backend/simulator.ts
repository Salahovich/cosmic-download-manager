import { archiveName, archiveOf, hashOf, isMagnet, kindOf, nameFromLink } from '../links'
import { findChecksum } from '../checksum'
import { averageSpeed } from '../shift'
import { siteOf } from '../sites'
import { neededFor } from '../staged'
import { isSnoozed } from '../waiting'
import { isChecking } from '../checking'
import { sampleHistory } from './history'
import { startOfHour, summarise } from './stats'
import type {
  AppState,
  Backend,
  Browser,
  BrowserLink,
  Checksum,
  DoneAction,
  Download,
  DownloadChanges,
  FileRecord,
  Group,
  HourRecord,
  LinkInfo,
  NewDownload,
  Part,
  Quality,
  Security,
  Settings,
  SmallState,
  Stats,
  Swarm,
  ToolsStatus,
  Torrent,
  TorrentApp,
  TorrentFile,
  UpdateStatus,
  Inside,
  Depth,
  Finding,
  SiteFiles,
} from './types'

// Stands in for the Go engine when the interface runs in a browser.
// It follows the same rules as the engine: a queue with a limit, files split
// into parts, and a free connection taking over half of the part that would finish last.

const KB = 1024
const MB = 1024 * KB
const GB = 1024 * MB
const TICK = 250
const FOLDER = 'C:\\Users\\You\\Downloads'
const SMALLEST_SPLIT = 4 * MB

const DEFAULTS: Settings = {
  folder: FOLDER,
  sortByKind: false,
  simultaneous: 3,
  connections: 0,
  tries: 5,
  speedLimit: 0,
  theme: 'system',
  density: 'comfortable',
  layout: 'list',
  showSpeed: true,
  narrowSidebar: false,
  closedSections: '',
  startWithSystem: false,
  offerCopiedLinks: true,
  askBrowserLinks: true,
  smallWindow: true,
  notifyWhenFinished: true,
  notifyWhenFailed: true,
  videoQuality: '1080',
  signIn: '',
  keepAwake: true,
  proxy: 'system',
  proxyAddress: '',
  proxyUser: '',
  proxyPassword: '',
  uploadLimit: 0,
  share: 'even',
  knowsTorrents: false,
  autoUpdate: true,
  securityCheck: true,
}

const EXTENSION = 'C:\\Users\\You\\AppData\\Local\\Cosmic\\browser\\'
const browser = (id: string, name: string, page: string, folder: string): Browser => ({
  id,
  name,
  icon: '',
  installed: true,
  setUp: false,
  seen: 0,
  page,
  firefox: folder.startsWith('firefox'),
  extension: EXTENSION + folder,
})

const TOOLS: ToolsStatus = { ready: false, installing: false, received: 0, size: 163 * MB }
const VIDEO_SITES = new Set(
  'youtube x instagram facebook tiktok vimeo dailymotion twitch reddit pinterest'.split(' '),
)
const ROWS = [4320, 2160, 1440, 1080, 720, 480, 360, 240, 144]
const isFile = (name: string): boolean => kindOf(name) !== 'other'

function videoInfo(url: string, name: string): LinkInfo {
  const seconds = Math.round(random(40, 1500))
  const qualities: Quality[] = ROWS.map((rows) => ({
    id: String(rows),
    size: Math.round(seconds * rows * 420),
  }))
  qualities.push({ id: 'audio', size: seconds * 16 * KB })
  return { url, name, kind: 'video', resumable: true, video: true, seconds, qualities }
}

const magnet = (letter: string, name: string): string =>
  `magnet:?xt=urn:btih:${letter.repeat(40)}&dn=${encodeURIComponent(name)}`

const filesOf = (...files: [path: string, size: number][]): TorrentFile[] =>
  files.map(([path, size], index) => ({ index, path, size, received: 0 }))

/** What every magnet link leads to here. */
const NIGHT_SKY = filesOf(
  ...Array.from({ length: 9 }, (_, at): [string, number] => [
    `Episodes/Night Sky ${at + 1}.mkv`,
    (420 + at * 37) * MB,
  ]),
  ['Soundtrack/Night Sky.flac', 310 * MB],
  ['Subtitles/English.srt', 96 * KB],
  ['Cover.jpg', 3.1 * MB],
  ['Read me.txt', 2 * KB],
)

const PEOPLE = ['qBittorrent 5.1', 'Transmission 4.0', 'libtorrent 2.0', 'Deluge 2.2', 'μTorrent 3.6', '']

const torrentOf = (hash: string, files: TorrentFile[], more: Partial<Torrent> = {}): Torrent => ({
  hash,
  files: files.length,
  skip: [],
  many: files.length > 1,
  kind: 'video',
  uploaded: 0,
  sharing: false,
  goal: 0,
  peers: 0,
  seeds: 0,
  uploadSpeed: 0,
  ...more,
})

/** How long the security check of a file takes, in seconds. */
const CHECK = 1.4

/** The name of a file decides what is found in it. */
function judge(name: string): Security {
  if (name.includes('virus')) {
    return {
      rating: 'bad',
      title: 'Threat found',
      detail: `Your antivirus found something dangerous in ${name}. Cosmic does not open it, and it may be gone already.`,
    }
  }
  if (name.endsWith('.exe')) {
    return {
      rating: 'unsure',
      title: 'Unknown publisher',
      detail: `Your antivirus found nothing, but ${name} does not prove who made it. Open it only if you trust the website.`,
    }
  }
  return { rating: 'good', title: 'No threats found', detail: 'Your antivirus found nothing in it.' }
}

let lastId = 0
const nextId = (): string => `d${++lastId}`
const random = (from: number, to: number): number => from + Math.random() * (to - from)

function split(size: number, count: number, progress = 0): Part[] {
  const length = Math.ceil(size / count)
  return Array.from({ length: count }, (_, id) => {
    const start = id * length
    const own = Math.min(length, size - start)
    return {
      id,
      start,
      length: own,
      received: Math.floor(own * Math.min(1, progress * random(0.7, 1.3))),
      speed: 0,
    }
  })
}

const sum = (parts: Part[], key: 'received' | 'speed'): number =>
  parts.reduce((total, part) => total + part[key], 0)

function sample(
  url: string,
  minutesAgo: number,
  rest: Partial<Download> & { progress?: number; split?: number },
): Download {
  const { progress = 0, split: count = 0, ...own } = rest
  const name = own.name ?? nameFromLink(url)
  const parts = count && own.size ? split(own.size, count, progress) : []
  const received = own.received ?? sum(parts, 'received')
  // The speed it had before the preview was opened.
  const usual = Math.min(own.speedLimit || Infinity, parts.length ? 18 * MB : 3 * MB) * 0.9
  return {
    id: nextId(),
    url,
    name,
    kind: kindOf(name),
    folder: FOLDER,
    status: 'queued',
    received,
    speed: 0,
    parts,
    connections: 0,
    speedLimit: null,
    seconds: received / usual,
    peakSpeed: received ? usual * 1.1 : 0,
    resumable: true,
    addedAt: Date.now() - minutesAgo * 60_000,
    ...own,
  }
}

function samples(): Download[] {
  const done = (url: string, minutesAgo: number, size: number, speed: number, name?: string): Download =>
    sample(url, minutesAgo, {
      ...(name && { name }),
      size,
      received: size,
      status: 'finished',
      seconds: size / (speed * MB),
      peakSpeed: speed * 1.6 * MB,
      security: judge(name ?? nameFromLink(url)),
      finishedAt: Date.now() - minutesAgo * 60_000 + (size / (speed * MB)) * 1000,
    })
  return [
    sample('https://releases.ubuntu.com/26.04/ubuntu-26.04-desktop-amd64.iso', 30, {
      size: 6.1 * GB,
      status: 'active',
      split: 8,
      progress: 0.38,
    }),
    sample('https://www.youtube.com/watch?v=aurora-4k', 28, {
      name: 'Aurora over Tromsø 4K.mp4',
      quality: '2160',
      size: 1.3 * GB,
      status: 'active',
      split: 4,
      progress: 0.3,
      speedLimit: 6 * MB,
    }),
    sample('https://reports.example.com/export?format=csv', 27, {
      name: 'orders-2026.csv',
      status: 'active',
      received: 18 * MB,
      resumable: false,
    }),
    sample('https://drive.google.com/file/d/lecture-12', 9, {
      name: 'lecture-12-stellar-spectra.mp4',
      size: 1.8 * GB,
      status: 'paused',
      split: 6,
      progress: 0.62,
    }),
    sample('https://archive.org/download/sky-survey/plates-1998.tar.zst', 1, { size: 14.2 * GB }),
    sample('https://mirror.example.net/maps/europe-latest.zip', 26, {
      size: 3.4 * GB,
      status: 'failed',
      split: 6,
      progress: 0.71,
      failure: {
        message: 'The server closed the connection 5 times.',
        advice: 'Try again to continue from where it stopped.',
      },
    }),
    sample('https://www.dropbox.com/s/contract/site-photos.zip', 190, {
      size: 640 * MB,
      status: 'failed',
      failure: {
        message: 'Dropbox says this link has expired (403).',
        advice: 'Get a new link, then choose Edit and paste it in.',
      },
    }),
    done('https://www.instagram.com/reel/observatory', 34, 48 * MB, 9, 'Observatory reel.mp4'),
    done('https://x.com/nasa/status/rover-landing', 48, 26 * MB, 12, 'Rover landing.mp4'),
    done('https://music.example.com/albums/night-drive.flac', 95, 312 * MB, 21, 'Night Drive.flac'),
    done('https://www.facebook.com/events/meteor-shower', 160, 84 * MB, 14, 'Meteor shower live.mp4'),
    done('https://github.com/git-for-windows/git/releases/download/Git-64-bit.exe', 1500, 68 * MB, 30),
    done('https://ftp.example.org/papers/redshift-survey-2026.pdf', 1720, 8.4 * MB, 8),
    done('https://www.reddit.com/r/space/comments/nebula', 2900, 11 * MB, 10, 'Orion nebula.png'),
    done('https://wetransfer.com/downloads/iceland', 4400, 2.2 * GB, 17, 'Iceland 2026.zip'),
  ]
}

/** Torrents in each state: open the preview with ?torrents. */
export function torrentSamples(): Download[] {
  const skip = [10, 12]
  const size = neededFor(NIGHT_SKY, skip)
  const entry = (
    letter: string,
    name: string,
    torrent: Partial<Torrent>,
    rest: Partial<Download>,
  ): Download =>
    sample(magnet(letter, name), 12, {
      name,
      size,
      kind: 'video',
      torrent: torrentOf(letter.repeat(40), NIGHT_SKY, torrent),
      ...rest,
    })
  return [
    entry(
      'a',
      'Night Sky, season 1',
      { skip, uploaded: 210 * MB },
      { status: 'active', received: size * 0.31 },
    ),
    entry(
      'b',
      'Torrent bbbbbbbb',
      { files: 0, many: false, kind: 'other' },
      { status: 'active', size: undefined, step: 'looking' },
    ),
    entry(
      'c',
      'Deep field images',
      { kind: 'image' },
      { kind: 'image', status: 'paused', received: size * 0.7 },
    ),
    entry(
      'd',
      'Open music 2026',
      { kind: 'audio', sharing: true, uploaded: 800 * MB, goal: size },
      {
        kind: 'audio',
        status: 'finished',
        received: size,
        seconds: 400,
        peakSpeed: 20 * MB,
        finishedAt: Date.now() - 600_000,
      },
    ),
    ...samples(),
  ]
}

/** A file that is just complete, and one of each result of the security check: open the preview with ?security. */
export const securitySamples = (): Download[] => {
  const size = 48 * MB
  const entry = (name: string, rest: Partial<Download> = {}): Download =>
    sample(`https://files.example.org/${name}`, 6, {
      size,
      received: size,
      status: 'finished',
      seconds: 9,
      peakSpeed: 7 * MB,
      finishedAt: Date.now() - 300_000,
      security: judge(name),
      ...rest,
    })
  return [
    sample('https://files.example.org/virus-tool.zip', 1, {
      size,
      status: 'active',
      split: 4,
      progress: 0.7,
    }),
    entry('film-music.flac'),
    entry('editor-setup.exe'),
    entry('virus-invoice.pdf'),
    ...samples(),
  ]
}

/** A long list, to see how the interface copes: open the preview with ?downloads=5000. */
export const manySamples = (count: number): Download[] => [
  ...samples(),
  ...Array.from({ length: count }, (_, index) =>
    sample(
      `https://files${index % 40}.example.org/${index}.${['zip', 'mp4', 'pdf', 'png'][index % 4]}`,
      5000 + index,
      {
        name: `Old file ${index + 1}.${['zip', 'mp4', 'pdf', 'png'][index % 4]}`,
        size: (1 + (index % 900)) * MB,
        received: (1 + (index % 900)) * MB,
        status: 'finished',
        seconds: 10,
        peakSpeed: 20 * MB,
        finishedAt: Date.now() - (5000 + index) * 60_000,
      },
    ),
  ),
]

export class Simulator implements Backend {
  simulated = true
  private state: AppState
  private inspected = new Map<string, LinkInfo>()
  /** The files in the archives that somebody looked into. */
  private inside = new Map<string, TorrentFile[]>()
  private listeners = new Set<(state: AppState) => void>()
  private found = [
    browser('chrome', 'Google Chrome', 'chrome://extensions', 'chromium'),
    browser('edge', 'Microsoft Edge', 'edge://extensions', 'chromium'),
    browser('firefox', 'Firefox', 'about:debugging#/runtime/this-firefox', 'firefox\\manifest.json'),
    browser('opera', 'Opera', 'opera://extensions', 'chromium'),
    browser('brave', 'Brave', 'brave://extensions', 'chromium'),
  ]
  private browserListeners = new Set<() => void>()
  /** How many seconds the check of a file still takes. */
  private checks = new Map<string, number>()
  private files: FileRecord[]
  private hours: HourRecord[]

  constructor(downloads = samples(), settings: Partial<Settings> = {}) {
    this.state = {
      downloads,
      groups: [],
      settings: { ...DEFAULTS, ...settings },
      tools: TOOLS,
      whenDone: { action: '' },
    }
    const finished = downloads.filter((download) => download.status === 'finished')
    const past = downloads.length ? sampleHistory(Date.now()) : { files: [], hours: [] }
    this.files = [...past.files, ...finished.map(recordOf)]
    this.hours = past.hours
  }

  /** Starts the clock. Tests call tick themselves. */
  start(): () => void {
    const timer = setInterval(() => this.tick(TICK / 1000), TICK)
    return () => clearInterval(timer)
  }

  async getState(): Promise<AppState> {
    return this.state
  }

  onState(listener: (state: AppState) => void): () => void {
    this.listeners.add(listener)
    return () => this.listeners.delete(listener)
  }

  async inspect(url: string): Promise<LinkInfo> {
    await new Promise((resolve) => setTimeout(resolve, random(250, 900)))
    if (url.includes('404')) throw new Error('There is no file at this link (404).')
    const name = nameFromLink(url)
    if (isMagnet(url) || name.endsWith('.torrent')) {
      await new Promise((resolve) => setTimeout(resolve, 900))
      if (name.includes('alone')) return { url, name, kind: 'other', resumable: true, torrent: true }
      if (isMagnet(url)) return this.torrentInfo(url)
      const source: LinkInfo = { url, name, kind: 'other', size: 48 * KB, resumable: false }
      this.inspected.set(url, source)
      return { ...this.torrentInfo(magnet('e', name.replace('.torrent', ''))), source }
    }
    if (VIDEO_SITES.has(siteOf(url).id ?? '') && !isFile(name)) return this.inspectVideo(url, name)
    if (name.endsWith('.html') || !name.includes('.')) {
      return { url, name, kind: 'other', size: 90 * KB, resumable: false, page: true }
    }
    const size = Math.round(random(40 * MB, 3 * GB))
    const info = { url, name, kind: kindOf(name), size, resumable: true }
    this.inspected.set(url, info)
    return info
  }

  private torrentInfo(url: string): LinkInfo {
    const files = NIGHT_SKY
    const info: LinkInfo = {
      url,
      name: nameFromLink(url),
      kind: 'video',
      size: neededFor(files),
      resumable: true,
      torrent: true,
      files,
    }
    this.inspected.set(url, info)
    return info
  }

  private inspectVideo(url: string, name: string): LinkInfo {
    if (!this.state.tools.ready) {
      return { url, name, kind: 'video', resumable: true, video: true, needsTools: true }
    }
    const video = this.inspected.get(url) ?? videoInfo(url, 'Northern lights over the fjord')
    if (!url.includes('/playlist')) return video
    const entries = Array.from({ length: 4 }, (_, index): LinkInfo => {
      const own = `https://www.youtube.com/watch?v=light-${index + 1}`
      const entry = videoInfo(own, `Night walk, part ${index + 1}`)
      this.inspected.set(own, entry)
      return { ...entry, qualities: undefined }
    })
    return { ...video, name: 'Night walks', entries, total: 64 }
  }

  async lookInside(url: string): Promise<TorrentFile[]> {
    await new Promise((resolve) => setTimeout(resolve, 700))
    if (url.includes('secret')) {
      const kind = archiveName(archiveOf(this.inspected.get(url)?.name ?? ''))
      throw new Error(`Cosmic cannot choose from this ${kind} file: it has a password.`)
    }
    const { size: all = 400 * MB, name = '' } = this.inspected.get(url) ?? {}
    const format = archiveOf(name)
    const share = all / neededFor(NIGHT_SKY)
    // The first four of a 7z file are in one block, and so are the rest. In a RAR file each needs those before it.
    const sizes = NIGHT_SKY.map((file) => file.size * share)
    const sum = (from: number, to?: number) => sizes.slice(from, to).reduce((total, size) => total + size, 0)
    const files = NIGHT_SKY.map((file, at) => ({
      ...file,
      size: sizes[at]!,
      ...(format === '7z' && { block: at < 4 ? 1 : 2, packed: at < 4 ? sum(0, 4) : sum(4) }),
      ...(format === 'rar' && { block: 1, packed: sum(0, at + 1) }),
      ...(format === 'zip' && { packed: sizes[at]! * 0.9 }),
    }))
    this.inside.set(url, files)
    return files
  }

  private findingListeners = new Set<(found: Finding) => void>()
  private search = 0

  async findFiles(url: string, depth: Depth): Promise<SiteFiles> {
    const mine = ++this.search
    const most = { page: 1, linked: 12, site: 60 }[depth]
    const files: SiteFiles['files'] = []
    let pages = 0
    while (pages < most && this.search === mine) {
      await new Promise((resolve) => setTimeout(resolve, depth === 'page' ? 600 : 90))
      pages++
      for (const name of [`Picture ${pages}.jpg`, `Picture ${pages} at night.png`, `Notes ${pages}.pdf`]) {
        files.push({ url: new URL(`/files/${encodeURIComponent(name)}`, url).href, name, kind: kindOf(name) })
      }
      if (pages === 1) {
        files.push({ url: new URL('/files/Walk.mp4', url).href, name: 'Walk.mp4', kind: 'video' })
      }
      if (this.search !== mine) break
      for (const listener of this.findingListeners) listener({ pages, files: files.length })
    }
    if (url.includes('empty')) files.length = 0
    return { title: 'A walk by the sea', files, pages, more: depth === 'site', private: 0 }
  }

  onFinding(listener: (found: Finding) => void): () => void {
    this.findingListeners.add(listener)
    return () => this.findingListeners.delete(listener)
  }

  async stopFinding(): Promise<void> {
    this.search++
  }

  async sizeSmall(): Promise<void> {}

  async installTools(): Promise<void> {
    const { size } = this.state.tools
    for (let step = 0; step < 8; step++) {
      this.publish({ tools: { ...TOOLS, installing: true, size, received: (size * step) / 8 } })
      await new Promise((resolve) => setTimeout(resolve, 200))
    }
    this.publish({ tools: { ...TOOLS, ready: true, size: 0, checked: Date.now() } })
  }

  async pickCookies(): Promise<string | undefined> {
    return 'C:\\Users\\You\\cookies.txt'
  }

  async add(downloads: NewDownload[], group = ''): Promise<void> {
    const now = Date.now()
    const together = group.trim() && downloads.length > 1 ? newGroup(group) : undefined
    const added = downloads.map((entry, index): Download => {
      let more: Partial<Download> = {}
      const given = entry.name || nameFromLink(entry.url)
      const name = entry.quality ? `${given}${entry.quality === 'audio' ? '.m4a' : '.mp4'}` : given
      const info = this.inspected.get(entry.url)
      const files = (entry.inside ? this.inside.get(entry.url) : info?.files) ?? []
      const picked = files.filter(({ index }) => !entry.skip?.includes(index))
      if (entry.inside) {
        const inside: Inside = {
          files: picked.length,
          all: files.length,
          many: picked.length > 1,
          kind: kindOf(picked.toSorted((a, b) => b.size - a.size)[0]!.path),
          format: archiveOf(name),
        }
        const base = archiveOf(name) ? name.slice(0, name.lastIndexOf('.')) : name
        const own = picked[0]!.path.split('/').at(-1)!
        more = { inside, name: inside.many || base === name ? base : own, kind: inside.kind }
      }
      return {
        id: nextId(),
        url: entry.url,
        name,
        kind: info?.torrent ? info.kind : kindOf(name),
        folder: entry.folder,
        status: 'queued',
        size: files.length ? neededFor(files, entry.skip) : info?.size,
        received: 0,
        speed: 0,
        parts: [],
        connections: entry.connections,
        speedLimit: entry.speedLimit,
        quality: entry.quality,
        group: together?.id,
        seconds: 0,
        peakSpeed: 0,
        resumable: true,
        addedAt: now + index,
        startAt: entry.startAt,
        oneByOne: entry.oneByOne,
        checksum: findChecksum(entry.checksum ?? '')?.value,
        ...(isMagnet(entry.url) && {
          torrent: torrentOf(hashOf(entry.url)!, files, { skip: entry.skip ?? [] }),
        }),
        ...more,
      }
    })
    this.publish({
      downloads: [...this.state.downloads, ...added],
      groups: together ? [...this.state.groups, together] : this.state.groups,
    })
  }

  async group(ids: string[], name: string): Promise<void> {
    const group = newGroup(name)
    this.publish({ groups: [...this.state.groups, group] })
    this.change(ids, (download) =>
      download.status === 'finished' ? download : { ...download, group: group.id },
    )
  }

  async ungroup(ids: string[]): Promise<void> {
    this.change(ids, (download) => ({ ...download, group: undefined }))
  }

  async editGroup(id: string, changes: Partial<Omit<Group, 'id'>>): Promise<void> {
    this.publish({
      groups: this.state.groups.map((group) => (group.id === id ? { ...group, ...changes } : group)),
    })
  }

  async edit(ids: string[], { skip, ...changes }: DownloadChanges): Promise<void> {
    this.change(ids, (download) => ({
      ...download,
      ...changes,
      ...(skip &&
        download.torrent && { torrent: { ...download.torrent, skip }, size: neededFor(NIGHT_SKY, skip) }),
      ...(changes.name && { kind: kindOf(changes.name) }),
    }))
  }

  async pause(ids: string[]): Promise<void> {
    this.change(ids, (download) => {
      if ((download.status !== 'active' && download.status !== 'queued') || isChecking(download))
        return download
      const kept = download.resumable ? {} : { received: 0 }
      return { ...stopped(download), ...kept, status: 'paused', startAt: undefined }
    })
  }

  async snooze(ids: string[], at: number): Promise<void> {
    if (at <= Date.now()) throw new Error('That time has already passed.')
    this.change(ids, (download) =>
      download.status === 'finished'
        ? download
        : { ...stopped(download), status: 'queued', failure: undefined, startAt: at },
    )
  }

  async startNow(ids: string[]): Promise<void> {
    this.change(ids, (download) =>
      download.status === 'finished' || download.status === 'active'
        ? download
        : {
            ...download,
            status: 'queued',
            failure: undefined,
            startAt: Date.now(),
            oneByOne: download.oneByOne && ids.length > 1,
          },
    )
  }

  async resume(ids: string[]): Promise<void> {
    this.change(ids, (download) =>
      download.status === 'paused' || download.status === 'failed'
        ? { ...download, status: 'queued', failure: undefined }
        : download,
    )
  }

  async remove(ids: string[]): Promise<void> {
    const gone = new Set(ids)
    this.publish({ downloads: this.state.downloads.filter((download) => !gone.has(download.id)) })
  }

  async open(): Promise<void> {
    throw new Error('This is sample data, so there is no file to open yet.')
  }

  async showInFolder(): Promise<void> {
    throw new Error('This is sample data, so there is no file to show yet.')
  }

  /** Every site but one has an icon here: a circle in a colour made from its name. */
  async siteIcon(url: string, ask: boolean): Promise<string> {
    const { host } = new URL(url)
    if (!ask || host.startsWith('reports.')) return ''
    await new Promise((resolve) => setTimeout(resolve, 400))
    const turn = [...host].reduce((sum, letter) => (sum * 31 + letter.charCodeAt(0)) % 360, 7)
    const icon = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><circle cx="8" cy="8" r="8" fill="hsl(${turn} 65% 48%)"/><path d="M4 9.5h8M8 4v8" stroke="#fff" stroke-width="2"/></svg>`
    return `data:image/svg+xml,${encodeURIComponent(icon)}`
  }

  async pickFolder(current: string): Promise<string | undefined> {
    return current
  }

  async updateSettings(changes: Partial<Settings>): Promise<void> {
    this.publish({ settings: { ...this.state.settings, ...changes } })
  }

  /** The page itself can play the extension: dispatchEvent(new CustomEvent('links', { detail: [{ url, name }] })). */
  onLinks(listener: (links: BrowserLink[]) => void): () => void {
    const receive = (event: Event): void => listener((event as CustomEvent<BrowserLink[]>).detail)
    window.addEventListener('links', receive)
    return () => window.removeEventListener('links', receive)
  }

  onReveal(listener: (id: string) => void): () => void {
    const receive = (event: Event): void => listener((event as CustomEvent<string>).detail)
    window.addEventListener('reveal', receive)
    return () => window.removeEventListener('reveal', receive)
  }

  /** Open the preview with ?small= and a link to see the small window. */
  async small(key: string): Promise<SmallState> {
    const { downloads, settings } = this.state
    const url = URL.canParse(key) ? key : 'https://archive.org/download/sky/sky-survey-1998.zip'
    return { link: { url, name: '' }, download: downloads.find((one) => one.url === url), settings }
  }

  onSmall(key: string, listener: (download: Download) => void): () => void {
    return this.onState(() => {
      void this.small(key).then(({ download }) => download && listener(download))
    })
  }

  async smallReady(): Promise<void> {}

  onSmallVisible(): () => void {
    return () => {}
  }

  addFromSmall(_: string, download: NewDownload): Promise<void> {
    return this.add([download])
  }

  async openInCosmic(): Promise<void> {
    location.search = ''
  }

  async browsers(): Promise<Browser[]> {
    return this.found
  }

  onBrowsers(listener: () => void): () => void {
    this.browserListeners.add(listener)
    return () => this.browserListeners.delete(listener)
  }

  async setUpBrowser(id: string): Promise<void> {
    this.changeBrowser(id, { setUp: true })
    setTimeout(() => this.changeBrowser(id, { seen: Date.now() }), 6000)
  }

  async disconnectBrowser(id: string): Promise<void> {
    this.changeBrowser(id, { setUp: false, seen: 0 })
  }

  async showExtension(): Promise<void> {
    throw new Error('This is a preview, so there is no folder to show yet.')
  }

  private changeBrowser(id: string, changes: Partial<Browser>): void {
    this.found = this.found.map((one) => (one.id === id ? { ...one, ...changes } : one))
    for (const listener of this.browserListeners) listener()
  }

  async getStats(days: number): Promise<Stats> {
    return summarise(this.files, this.hours, days, Date.now())
  }

  async clearStats(): Promise<void> {
    this.files = []
    this.hours = []
  }

  async setWhenDone(action: DoneAction): Promise<void> {
    if (action && !this.busy()) throw new Error('There is nothing left to wait for.')
    this.publish({ whenDone: { action } })
  }

  /** Nothing happens to the computer here. */
  async doNow(): Promise<void> {
    this.publish({ whenDone: { action: '' } })
  }

  /** Made from the name, so the same file always has the same one. */
  async checksum(id: string, expected: string): Promise<Checksum> {
    await new Promise((resolve) => setTimeout(resolve, 700))
    const { name } = this.state.downloads.find((download) => download.id === id)!
    const wanted = findChecksum(expected)
    const length = wanted?.value.length ?? 64
    let turn = 7
    const value = Array.from({ length }, (_, at) => {
      turn = (turn * 31 + name.charCodeAt(at % name.length) + at) % 65521
      return (turn % 16).toString(16)
    }).join('')
    const verdict = wanted && (wanted.value === value ? 'matches' : 'differs')
    if (wanted) this.change([id], (download) => ({ ...download, checksum: wanted.value, verdict }))
    return { name: wanted?.kind ?? 'SHA-256', value, verdict }
  }

  async swarm(id: string): Promise<Swarm> {
    const { size = 1, received, status, torrent } = this.state.downloads.find((one) => one.id === id)!
    if (!torrent?.files) return { files: [], peers: [] }
    const files = NIGHT_SKY.map((file) => {
      // Some files are further than others.
      const part = status === 'finished' ? 1 : Math.min(1, (received / size) * (0.6 + (file.index % 5) * 0.2))
      return { ...file, received: torrent.skip.includes(file.index) ? 0 : Math.floor(file.size * part) }
    })
    const downloading = status === 'active'
    const peers = Array.from({ length: torrent.peers }, (_, at) => ({
      address: `203.0.113.${at + 10}:51413`,
      program: PEOPLE[at % PEOPLE.length]!,
      has: at < torrent.seeds ? 1 : ((at * 37) % 100) / 100,
      down: downloading && at % 3 !== 2 ? random(0.2, 1.6) * MB : 0,
      up: at >= torrent.seeds && at % 2 ? random(20, 300) * KB : 0,
    }))
    return { files, peers }
  }

  async share(ids: string[], on: boolean): Promise<void> {
    this.change(ids, (download) =>
      download.torrent && download.status === 'finished'
        ? { ...download, torrent: { ...download.torrent, sharing: on, uploadSpeed: 0, peers: 0 } }
        : download,
    )
  }

  /** Every file is the same torrent here. */
  async readTorrent(content: Uint8Array): Promise<LinkInfo> {
    if (!content.length) throw new Error('Cosmic cannot read this file: this is no .torrent file.')
    return this.torrentInfo(magnet('f', 'Night Sky, season 2'))
  }

  private torrentStatus: TorrentApp = { on: false, files: false, links: false }

  async torrentApp(): Promise<TorrentApp> {
    return this.torrentStatus
  }

  async setTorrentApp(on: boolean): Promise<TorrentApp> {
    return (this.torrentStatus = { on, files: on, links: false })
  }

  async chooseTorrentApp(): Promise<void> {
    this.torrentStatus = { on: true, files: true, links: true }
    window.dispatchEvent(new Event('focus'))
  }

  private update: UpdateStatus = {
    current: __APP_VERSION__,
    possible: true,
    looking: false,
    notes: [],
    size: 0,
    received: 0,
    ready: false,
  }
  private updateListeners = new Set<(status: UpdateStatus) => void>()

  async updates(): Promise<UpdateStatus> {
    return this.update
  }

  onUpdates(listener: (status: UpdateStatus) => void): () => void {
    this.updateListeners.add(listener)
    return () => this.updateListeners.delete(listener)
  }

  private changeUpdate(changes: Partial<UpdateStatus>): void {
    this.update = { ...this.update, ...changes }
    for (const listener of this.updateListeners) listener(this.update)
  }

  async lookForUpdate(): Promise<void> {
    const wait = (): Promise<unknown> => new Promise((resolve) => setTimeout(resolve, 400))
    this.changeUpdate({ looking: true })
    await wait()
    const size = 14 * MB
    const notes = [
      'Downloads torrents, with only the files you choose.',
      'Waits for the internet and goes on by itself.',
      'Compares a file with its checksum.',
    ]
    for (const part of [0, 0.4, 0.8]) {
      this.changeUpdate({ version: '9.9.0', notes, size, received: size * part, checked: Date.now() })
      await wait()
    }
    this.changeUpdate({ looking: false, received: size, ready: true })
  }

  async installUpdate(): Promise<void> {
    location.reload()
  }

  private busy(): boolean {
    return this.state.downloads.some(({ status }) => status === 'active' || status === 'queued')
  }

  /** Starts the last minute, or ends it when there is something to do again. */
  private checkDone(): void {
    const { action, at } = this.state.whenDone
    if (!action) return
    if (at && Date.now() >= at) void this.doNow()
    else if (at === undefined && !this.busy()) this.publish({ whenDone: { action, at: Date.now() + 60_000 } })
    else if (at !== undefined && this.busy()) this.publish({ whenDone: { action } })
  }

  /** Moves every running download forward, then fills free places from the queue. */
  tick(seconds: number): void {
    this.checkDone()
    const { downloads, settings } = this.state
    const active = downloads.filter((download) => download.status === 'active' && !isChecking(download))
    const running = active.length
    const waiting = downloads
      .filter((download) => download.status === 'queued' && !isSnoozed(download))
      .toSorted((a, b) => turnOf(a) - turnOf(b) || a.addedAt - b.addedAt)
    const next = new Set<Download>()
    for (const download of waiting) {
      const taken = running + next.size
      if (taken >= settings.simultaneous) break
      if (!download.oneByOne || taken === 0) next.add(download)
    }
    const giving = downloads.some(({ torrent }) => torrent?.sharing)
    if (running === 0 && waiting.length === 0 && !giving && !downloads.some(isChecking)) return

    // The global limit is shared by the downloads that have no limit of their own.
    const sharing = active.filter((download) => download.speedLimit === null).length
    const share = settings.speedLimit ? settings.speedLimit / Math.max(1, sharing) : Infinity
    const after = downloads.map((download) => {
      if (isChecking(download)) return this.check(download, seconds)
      if (download.torrent?.sharing) return give(download, seconds)
      if (download.status === 'active') {
        const next = advance(
          download,
          seconds,
          download.speedLimit === null ? share : download.speedLimit || Infinity,
        )
        const checks = next.status === 'finished' && settings.securityCheck
        return checks ? { ...next, status: 'active' as const, step: 'scanning' as const } : next
      }
      if (next.has(download)) return { ...begin(download, settings), startAt: undefined }
      // Shows that its time has come, even when there is no free place.
      return download.status === 'queued' && download.startAt ? { ...download } : download
    })
    if (running > 0 || downloads.some(isChecking)) this.remember(downloads, after, seconds)
    this.publish({ downloads: after })
  }

  private check(download: Download, seconds: number): Download {
    const left = (this.checks.get(download.id) ?? CHECK) - seconds
    if (left > 0) {
      this.checks.set(download.id, left)
      return download
    }
    this.checks.delete(download.id)
    return { ...download, status: 'finished', step: undefined, security: judge(download.name) }
  }

  /** Adds this step to the statistics. */
  private remember(before: Download[], after: Download[], seconds: number): void {
    const bytes = after.reduce((total, { received }, at) => total + received - before[at]!.received, 0)
    const at = startOfHour(Date.now())
    const last = this.hours.at(-1)
    const hour = last?.at === at ? last : { at, bytes: 0, seconds: 0, peakSpeed: 0 }
    this.hours = [
      ...(hour === last ? this.hours.slice(0, -1) : this.hours),
      {
        at,
        bytes: hour.bytes + bytes,
        seconds: hour.seconds + seconds,
        peakSpeed: Math.max(hour.peakSpeed, bytes / seconds),
      },
    ]
    const finished = after.filter(
      (download, index) => download.status === 'finished' && before[index]!.status !== 'finished',
    )
    if (finished.length) this.files = [...this.files, ...finished.map(recordOf)]
  }

  private change(ids: string[], update: (download: Download) => Download): void {
    const wanted = new Set(ids)
    this.publish({
      downloads: this.state.downloads.map((download) =>
        wanted.has(download.id) ? update(download) : download,
      ),
    })
  }

  private publish(changes: Partial<AppState>): void {
    this.state = changes.downloads ? tidy({ ...this.state, ...changes }) : { ...this.state, ...changes }
    for (const listener of this.listeners) listener(this.state)
  }
}

/** Those with a time that has come go first, and those that go one after another go last. */
const turnOf = ({ startAt, oneByOne }: Download): number => (startAt ? 0 : oneByOne ? 2 : 1)

const newGroup = (name: string): Group => ({ id: `g${++lastId}`, name: name.trim(), collapsed: false })

/** Dissolves the groups that have nothing left to download. */
function tidy(state: AppState): AppState {
  if (!state.groups.length) return state
  const busy = new Set(state.downloads.flatMap(({ status, group }) => (status === 'finished' ? [] : [group])))
  if (state.groups.every(({ id }) => busy.has(id))) return state
  return {
    ...state,
    groups: state.groups.filter(({ id }) => busy.has(id)),
    downloads: state.downloads.map((download) =>
      download.group && !busy.has(download.group) ? { ...download, group: undefined } : download,
    ),
  }
}

const recordOf = (download: Download): FileRecord => ({
  name: download.name,
  url: download.url,
  kind: download.kind,
  size: download.size ?? download.received,
  seconds: download.seconds,
  peakSpeed: download.peakSpeed,
  finishedAt: download.finishedAt!,
})

const stopped = (download: Download): Download => ({
  ...download,
  speed: 0,
  parts: download.parts.map((part) => ({ ...part, speed: 0 })),
  ...(download.torrent && { torrent: { ...download.torrent, uploadSpeed: 0, peers: 0, seeds: 0 } }),
})

/** A finished torrent gives to others until it has given enough. */
function give(download: Download, seconds: number): Download {
  const torrent = download.torrent!
  const uploadSpeed = wander(torrent.uploadSpeed, 700 * KB)
  const uploaded = torrent.uploaded + uploadSpeed * seconds
  const enough = torrent.goal > 0 && uploaded >= torrent.goal
  return {
    ...download,
    torrent: enough
      ? { ...torrent, uploaded, sharing: false, uploadSpeed: 0, peers: 0, seeds: 0 }
      : { ...torrent, uploaded, uploadSpeed, peers: 5, seeds: 0 },
  }
}

function begin(download: Download, settings: Settings): Download {
  if (download.torrent) return { ...download, status: 'active' }
  if (!download.resumable) return { ...download, status: 'active' }
  const size = download.size ?? Math.round(random(60 * MB, 2 * GB))
  const count = download.connections || settings.connections || (size > GB ? 8 : 4)
  const parts = download.parts.length ? download.parts : split(size, count)
  return { ...download, size, parts, status: 'active' }
}

function advance(download: Download, seconds: number, limit: number): Download {
  const next = move(download, seconds, limit)
  return {
    ...next,
    seconds: download.seconds + seconds,
    peakSpeed: Math.max(download.peakSpeed, next.speed),
  }
}

function moveTorrent(download: Download, torrent: Torrent, seconds: number, limit: number): Download {
  if (!download.size) return download
  const speed = Math.min(limit, wander(download.speed, 6 * MB))
  const received = Math.min(download.size, download.received + speed * seconds)
  const uploadSpeed = wander(torrent.uploadSpeed, 400 * KB)
  const now = {
    ...torrent,
    uploadSpeed,
    uploaded: torrent.uploaded + uploadSpeed * seconds,
    peers: 14,
    seeds: 6,
  }
  if (received < download.size) return { ...download, received, speed, torrent: now }
  return {
    ...download,
    status: 'finished',
    received,
    speed: 0,
    finishedAt: Date.now(),
    torrent: { ...now, sharing: true, goal: received },
  }
}

function move(download: Download, seconds: number, limit: number): Download {
  if (download.torrent) return moveTorrent(download, download.torrent, seconds, limit)
  if (!download.size) {
    const speed = Math.min(limit, wander(download.speed, 2.5 * MB))
    return { ...download, speed, received: download.received + speed * seconds }
  }

  const wanted = download.parts.map((part) =>
    part.received < part.length ? wander(part.speed, 3.2 * MB) : 0,
  )
  const scale = Math.min(
    1,
    limit /
      Math.max(
        1,
        wanted.reduce((total, speed) => total + speed, 0),
      ),
  )
  const parts = download.parts.map((part, index): Part => {
    if (part.received >= part.length) return part.speed ? { ...part, speed: 0 } : part
    const speed = wanted[index]! * scale
    return { ...part, speed, received: Math.min(part.length, part.received + speed * seconds) }
  })
  const freed = parts.filter(
    (part, index) => part.received >= part.length && download.parts[index]!.received < part.length,
  ).length
  for (let index = 0; index < freed; index++) takeOver(parts)

  const received = sum(parts, 'received')
  if (received >= download.size) {
    return {
      ...download,
      status: 'finished',
      received: download.size,
      speed: 0,
      parts: [],
      finishedAt: Date.now(),
    }
  }
  return { ...download, parts, received, speed: sum(parts, 'speed') }
}

/** Gives a free connection the second half of the stretch that would finish last. */
function takeOver(parts: Part[]): void {
  const left = (part: Part): number => part.length - part.received
  const average = averageSpeed(parts) || 1
  const wait = (part: Part): number => left(part) / (part.speed || average)
  const index = parts.reduce((best, part, at) => (wait(part) > wait(parts[best]!) ? at : best), 0)
  const slow = parts[index]!
  if (left(slow) < SMALLEST_SPLIT) return
  const taken = Math.floor(left(slow) / 2)
  parts[index] = { ...slow, length: slow.length - taken }
  parts.push({
    id: Math.max(...parts.map((part) => part.id)) + 1,
    start: slow.start + slow.length - taken,
    length: taken,
    received: 0,
    speed: 0,
  })
}

/** Drifts a speed the way a real connection does. */
function wander(speed: number, usual: number): number {
  if (speed === 0) return usual * random(0.3, 1.7)
  const pulled = speed + (usual - speed) * 0.02
  return Math.max(usual * 0.15, pulled * random(0.9, 1.11))
}
