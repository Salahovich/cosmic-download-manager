// The contract between the interface and the download engine.
// internal/model/model.go has the same shapes in Go.

export type Kind = 'video' | 'audio' | 'image' | 'document' | 'archive' | 'program' | 'other'
export type Status = 'queued' | 'active' | 'paused' | 'finished' | 'failed'
export type Theme = 'system' | 'light' | 'dark'
export type Density = 'comfortable' | 'compact'
export type Layout = 'list' | 'cards'

/**
 * Bytes per second for one download. Null follows the global limit. A number
 * replaces it, and 0 means this download has no limit at all.
 */
export type OwnLimit = number | null

/** "best", "audio", or the most lines the picture may have, such as "1080". */
export type QualityId = string

/** One choice for a video. The size is only about right. */
export interface Quality {
  id: QualityId
  size?: number
}

/** One stretch of a file, fetched by one connection. */
export interface Part {
  id: number
  /** First byte of the stretch. */
  start: number
  /** Bytes in the stretch. */
  length: number
  /** Bytes already on disk, counted from start. */
  received: number
  /** Bytes per second. */
  speed: number
}

export interface Failure {
  message: string
  /** What the person can do about it. */
  advice: string
}

/** What a download has on top when it comes from other people. */
export interface Torrent {
  /** The same for everybody who has this torrent. */
  hash: string
  /** How many there are, or 0 while nobody has told. */
  files: number
  /** The numbers of the files that are not wanted. */
  skip: number[]
  /** True for a folder with files. */
  many: boolean
  /** What most of the bytes are. */
  kind: Kind
  uploaded: number
  /** True while a finished torrent is given to others. */
  sharing: boolean
  /** How much to give before that ends. 0 goes on until the person stops it. */
  goal: number
  /** How many are connected now, and how many of them have everything. */
  peers: number
  seeds: number
  /** Bytes per second. */
  uploadSpeed: number
}

export interface TorrentFile {
  index: number
  /** Inside the folder of the torrent, with / between the parts. */
  path: string
  size: number
  /** Only known for a download in the list. */
  received: number
  /** How much of an archive has to be there for it. */
  packed?: number
  /** The same for files that are packed together. The largest packed of the chosen ones is enough for them. */
  block?: number
}

/** Somebody else with the same torrent. */
export interface Peer {
  address: string
  /** What the other one says it uses. */
  program: string
  /** The part of the torrent that the other one has, from 0 to 1. */
  has: number
  /** What comes from there, and what goes there, in bytes per second. */
  down: number
  up: number
}

/** What the details of a torrent show. */
export interface Swarm {
  /** Empty while nobody has told. */
  files: TorrentFile[]
  peers: Peer[]
}

export interface Download {
  id: string
  url: string
  name: string
  kind: Kind
  folder: string
  status: Status
  /** Undefined until the server says, or when it never does. */
  size?: number
  received: number
  speed: number
  /** Empty when the server sends the file as one stream. */
  parts: Part[]
  /** Connections allowed for this download. 0 lets the engine decide. */
  connections: number
  speedLimit: OwnLimit
  /** Seconds spent downloading, without the time spent waiting or paused. */
  seconds: number
  /** The highest speed so far, in bytes per second. */
  peakSpeed: number
  /** False when the server can only send the file from the beginning. */
  resumable: boolean
  addedAt: number
  finishedAt?: number
  failure?: Failure
  /** Only for a video from a page. */
  quality?: QualityId
  /** The id of the group it belongs to. */
  group?: string
  /**
   * What it is busy with when it is not downloading: a torrent can look for its
   * files, a queued one can wait for the internet, and a complete one can be
   * compared with its checksum ('checking') or checked for threats ('scanning').
   */
  step?: 'preparing' | 'joining' | 'looking' | 'offline' | 'checking' | 'scanning' | 'unpacking'
  /** When a snoozed download starts. It is queued until then. */
  startAt?: number
  /** Waits until nothing else runs, so that such downloads go one after another. */
  oneByOne?: boolean
  /** What the finished file should have. */
  checksum?: string
  /** Whether it has it. Undefined until it was compared. */
  verdict?: 'matches' | 'differs'
  /** What the security check found. Undefined when it was off. */
  security?: Security
  /** Only for a download that comes from other people. */
  torrent?: Torrent
  /** Only when some files of an archive are downloaded. */
  inside?: Inside
}

export type Rating = 'good' | 'unsure' | 'bad'

/** What the security check says about a finished file. */
export interface Security {
  /** Empty until the check is over. */
  rating: Rating | ''
  title: string
  detail: string
}

/** The choice of the files in an archive. They come unpacked. */
export interface Inside {
  /** How many were chosen, and how many there are. */
  files: number
  all: number
  /** True when the result is a folder. */
  many: boolean
  /** What most of the bytes are. */
  kind: Kind
  /** The ending of the archive. Left out for a ZIP file. */
  format?: string
}

/** Keeps unfinished downloads together in the list. It ends when all of them are finished. */
export interface Group {
  id: string
  name: string
  collapsed: boolean
}

/** What the server said about a link before it was downloaded. */
export interface LinkInfo {
  url: string
  name: string
  kind: Kind
  size?: number
  resumable: boolean
  /** True for a web page, which can have files on it. */
  page?: boolean
  /** True for a page with a video. Its name has no extension. */
  video?: boolean
  /** True when nothing more is known before the video tools are there. */
  needsTools?: boolean
  /** Length of the video. */
  seconds?: number
  /** Undefined when the site was not asked yet, as for the videos of a list. */
  qualities?: Quality[]
  /** The videos of a list. */
  entries?: LinkInfo[]
  /** How many videos the list has, which can be more than its entries. */
  total?: number
  /** True for files that come from other people. */
  torrent?: boolean
  /** The files in the torrent, or in an archive. Left out while nobody has told, or looked. */
  files?: TorrentFile[]
  /** The .torrent file on a website that this torrent was read from. It can be downloaded instead. */
  source?: LinkInfo
}

/** Only this page, also the pages it links to, or all pages of the website. */
export type Depth = 'page' | 'linked' | 'site'

/** The files that a website has on its pages. */
export interface SiteFiles {
  title: string
  files: { url: string; name: string; kind: Kind }[]
  /** How many pages were read. */
  pages: number
  /** True when there was too much to look at all of it. */
  more: boolean
  /** How many pages the website does not want programs to read. */
  private: number
}

export type Finding = Pick<SiteFiles, 'pages'> & { files: number }

export interface NewDownload {
  url: string
  name?: string
  folder: string
  connections: number
  speedLimit: OwnLimit
  /** Only for a video from a page. */
  quality?: QualityId
  startAt?: number
  oneByOne?: boolean
  /** Any text with a checksum in it. */
  checksum?: string
  /** The numbers of the files in a torrent that are not wanted. */
  skip?: number[]
  /** True when they are those of an archive. */
  inside?: boolean
}

/** What can still be changed after a download was added. */
export interface DownloadChanges {
  /** Renames the file on disk too, also when it is finished. */
  name?: string
  /** Moves the file on disk too, also when it is finished. */
  folder?: string
  /** A fresh link to the same file, for when the old one expired. */
  url?: string
  connections?: number
  speedLimit?: OwnLimit
  /** Starts the video again. */
  quality?: QualityId
  /** Any text with a checksum in it. An empty one takes it away. */
  checksum?: string
  /** The numbers of the files in a torrent that are not wanted. */
  skip?: number[]
}

export interface Settings {
  folder: string
  /** Puts videos in a Video folder, music in a Music folder, and so on. */
  sortByKind: boolean
  /** Downloads running at the same time. */
  simultaneous: number
  /** Connections for each download. 0 lets the engine decide. */
  connections: number
  /** Tries in a row without a single byte before a download fails. */
  tries: number
  /** Bytes per second, shared by all downloads without their own limit. 0 means no limit. */
  speedLimit: number
  theme: Theme
  density: Density
  layout: Layout
  /** Shows the total speed above the list. */
  showSpeed: boolean
  /** Leaves only the icons of the sidebar. */
  narrowSidebar: boolean
  /** The closed parts of the list with a space between them, such as 'failed finished'. */
  closedSections: string
  startWithSystem: boolean
  offerCopiedLinks: boolean
  /** Opens the window for each link from a browser. Otherwise files start at once. */
  askBrowserLinks: boolean
  /** Shows a download from a browser in a window of its own instead of the whole app. */
  smallWindow: boolean
  notifyWhenFinished: boolean
  notifyWhenFailed: boolean
  /** Chosen for videos until the person picks another one. */
  videoQuality: QualityId
  /** Where the person is signed in to video sites: '', 'firefox', or the path of a cookies.txt file. */
  signIn: string
  /** Stops the computer from going to sleep while something is downloading. */
  keepAwake: boolean
  /** 'own' uses the address, name and password below it. */
  proxy: 'system' | 'none' | 'own'
  proxyAddress: string
  proxyUser: string
  proxyPassword: string
  /** For all torrents together, in bytes per second. 0 means no limit. */
  uploadLimit: number
  /** How long a finished torrent is given to others: until they got as much as the person did, or until it is stopped. */
  share: 'even' | 'always' | 'never'
  /** True once the person has read how torrents work. */
  knowsTorrents: boolean
  /** Looks for a newer Cosmic from time to time, and installs it when the person quits. */
  autoUpdate: boolean
  /** Checks each finished file for threats before it counts as finished. */
  securityCheck: boolean
}

/** What is known about a newer version of Cosmic. */
export interface UpdateStatus {
  current: string
  /** False for a copy that was not installed. */
  possible: boolean
  looking: boolean
  /** When it last got an answer. */
  checked?: number
  /** The newer version. Left out when there is none. */
  version?: string
  /** What is new, one sentence each. */
  notes: string[]
  size: number
  received: number
  /** Its installer is on the disk. */
  ready: boolean
  problem?: string
}

/** Whether Windows opens torrents with Cosmic. */
export interface TorrentApp {
  /** Cosmic has offered itself to Windows. */
  on: boolean
  /** Windows really does it. The person may have chosen another program. */
  files: boolean
  links: boolean
}

/** What the computer can do when nothing is left to download. */
export type DoneAction = '' | 'sleep' | 'shutdown' | 'quit'

export interface WhenDone {
  action: DoneAction
  /** When it happens. Only set in the last minute. */
  at?: number
}

export interface Checksum {
  /** The kind, such as SHA-256. */
  name: string
  value: string
  /** Undefined when there was nothing to compare with. */
  verdict?: 'matches' | 'differs'
}

/** The programs that video sites need. They are downloaded once. */
export interface ToolsStatus {
  ready: boolean
  installing: boolean
  received: number
  size: number
  /** When yt-dlp was last known to be the newest one. */
  checked?: number
  problem?: string
}

export interface AppState {
  downloads: Download[]
  groups: Group[]
  settings: Settings
  tools: ToolsStatus
  whenDone: WhenDone
}

/** A finished download as the statistics remember it, even after it left the list. */
export interface FileRecord {
  name: string
  url: string
  kind: Kind
  size: number
  seconds: number
  peakSpeed: number
  finishedAt: number
}

/** Everything downloaded during one clock hour, by all downloads together. */
export interface HourRecord {
  /** The start of the hour. */
  at: number
  bytes: number
  /** Seconds in which at least one download was running. */
  seconds: number
  peakSpeed: number
}

export interface DayStats {
  at: number
  bytes: number
  /** Undefined on days without downloads. */
  averageSpeed?: number
  peakSpeed?: number
}

export interface GroupStats {
  files: number
  bytes: number
}

export interface Stats {
  files: number
  bytes: number
  averageSpeed: number
  /** The average of the same number of days before, to compare with. */
  earlierAverageSpeed?: number
  /** Average time one file took. */
  averageSeconds: number
  averageSize: number
  peak?: { speed: number; at: number }
  largest?: FileRecord
  longest?: FileRecord
  fastest?: FileRecord
  days: DayStats[]
  /** Average speed for each hour of the day, from midnight. Undefined without downloads. */
  hours: (number | undefined)[]
  kinds: (GroupStats & { kind: Kind })[]
  /** One entry for each website, with one of its links to find its name and icon. */
  sites: (GroupStats & { url: string })[]
}

/** A link that the browser extension sent. The name is empty unless the browser knew it. */
export interface BrowserLink {
  url: string
  name: string
  /** What Cosmic has asked the server already. */
  info?: LinkInfo
}

/** What the small window of one download begins with. */
export interface SmallState {
  link: BrowserLink
  /** Undefined until it was added. */
  download?: Download
  settings: Settings
}

/** A browser on this computer. */
export interface Browser {
  id: string
  name: string
  /** A data address, or empty. */
  icon: string
  installed: boolean
  /** True once the browser may talk to Cosmic. */
  setUp: boolean
  /** When the extension last spoke. 0 means never. */
  seen: number
  /** The address where the browser lists its extensions. */
  page: string
  /** Whether it has the engine of Firefox, as others do too. Those load an extension in another way. */
  firefox: boolean
  /** The folder or file to load there. */
  extension: string
}

export interface Backend {
  /** True while downloads are made up and nothing reaches the disk. */
  simulated: boolean
  getState(): Promise<AppState>
  /** Calls back with every new state. Returns a function that stops it. */
  onState(listener: (state: AppState) => void): () => void
  /** Asks the server about a link. Rejects with a readable message. */
  inspect(url: string): Promise<LinkInfo>
  /** Two or more downloads can be kept together in a new group. */
  add(downloads: NewDownload[], group?: string): Promise<void>
  /** Moves unfinished downloads into a new group. */
  group(ids: string[], name: string): Promise<void>
  /** Takes downloads out of their groups. */
  ungroup(ids: string[]): Promise<void>
  editGroup(id: string, changes: Partial<Omit<Group, 'id'>>): Promise<void>
  edit(ids: string[], changes: DownloadChanges): Promise<void>
  pause(ids: string[]): Promise<void>
  /** Continues paused downloads and retries failed ones. */
  resume(ids: string[]): Promise<void>
  /** Lets unfinished downloads wait until a time. */
  snooze(ids: string[], at: number): Promise<void>
  /** Ends the waiting of snoozed downloads, and of one that goes after the others. */
  startNow(ids: string[]): Promise<void>
  remove(ids: string[], options: { deleteFiles: boolean }): Promise<void>
  open(id: string): Promise<void>
  showInFolder(id: string): Promise<void>
  /**
   * Resolves to the icon of the website a link belongs to, as a data address,
   * or to nothing. Without `ask` the website itself is never asked.
   */
  siteIcon(url: string, ask: boolean): Promise<string>
  /** Resolves to undefined when the person cancels. */
  pickFolder(current: string): Promise<string | undefined>
  /** Resolves to undefined when the person cancels. */
  pickCookies(): Promise<string | undefined>
  /** Starts to download the video tools, or the newest yt-dlp. */
  installTools(): Promise<void>
  updateSettings(changes: Partial<Settings>): Promise<void>
  /** Calls back with links from the browser extension. Returns a function that stops it. */
  onLinks(listener: (links: BrowserLink[]) => void): () => void
  /** Calls back with a download that the person wants to see. Returns a function that stops it. */
  onReveal(listener: (id: string) => void): () => void
  /** For the small window with this key. */
  small(key: string): Promise<SmallState>
  /** Calls back with every change of its download. Returns a function that stops it. */
  onSmall(key: string, listener: (download: Download) => void): () => void
  /** Its page is there, so it can be shown. */
  smallReady(key: string): Promise<void>
  /**
   * Calls back when the window was hidden, and before it can be seen again. That
   * waits for the promise, so that the person never sees a page that is half done.
   */
  onSmallVisible(key: string, listener: (visible: boolean) => Promise<void>): () => void
  addFromSmall(key: string, download: NewDownload): Promise<void>
  /** Closes it and goes on in the window of Cosmic, with these links or with its own. */
  openInCosmic(key: string, links: BrowserLink[]): Promise<void>
  browsers(): Promise<Browser[]>
  /** Calls back when a browser has spoken. Returns a function that stops it. */
  onBrowsers(listener: () => void): () => void
  /** Writes the extension to disk and lets the browser talk to Cosmic. */
  setUpBrowser(id: string): Promise<void>
  disconnectBrowser(id: string): Promise<void>
  /** Shows the extension in the file manager. */
  showExtension(id: string): Promise<void>
  /** Statistics for the last days, today included. */
  getStats(days: number): Promise<Stats>
  clearStats(): Promise<void>
  /** Chooses what happens once, when nothing is left to download. */
  setWhenDone(action: DoneAction): Promise<void>
  /** Does it without waiting for the end of the last minute. */
  doNow(): Promise<void>
  /** Reads a finished file. An expected checksum is compared, and the download remembers the result. */
  checksum(id: string, expected: string): Promise<Checksum>
  /** The files of a torrent, and the people it is exchanged with at this moment. */
  swarm(id: string): Promise<Swarm>
  /** Begins or ends giving finished torrents to others. */
  share(ids: string[], on: boolean): Promise<void>
  /** Takes the content of a .torrent file. */
  readTorrent(content: Uint8Array<ArrayBuffer>): Promise<LinkInfo>
  torrentApp(): Promise<TorrentApp>
  setTorrentApp(on: boolean): Promise<TorrentApp>
  /** Opens the settings of Windows, where the person chooses the program for torrents. */
  chooseTorrentApp(): Promise<void>
  updates(): Promise<UpdateStatus>
  /** Calls back when something changes about updates. Returns a function that stops it. */
  onUpdates(listener: (status: UpdateStatus) => void): () => void
  /** Looks now, and downloads what it finds. The status says how that goes. */
  lookForUpdate(): Promise<void>
  /** Closes Cosmic and opens the new one. */
  installUpdate(): Promise<void>
  /** The files in an archive that is still on its server. */
  lookInside(url: string): Promise<TorrentFile[]>
  /** Moves the small window to this height, or lets it jump there when still is true. */
  sizeSmall(id: string, height: number, still: boolean): Promise<void>
  /** Looks for files on a page. Only one search runs at a time. */
  findFiles(url: string, depth: Depth): Promise<SiteFiles>
  /** Calls back with how far the search is. Returns a function that stops that. */
  onFinding(listener: (found: Finding) => void): () => void
  /** Ends the search, which then resolves to what it has. */
  stopFinding(): Promise<void>
}
