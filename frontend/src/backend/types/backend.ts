import type { Checksum, Download, DownloadChanges, Group, NewDownload } from './download'
import type { BrowserLink, Depth, Finding, LinkInfo, SiteFiles } from './link'
import type { Settings } from './settings'
import type { AgentsState, AppState, Browser, DoneAction, SmallState, UpdateStatus } from './state'
import type { Stats } from './stats'
import type { Swarm, TorrentApp, TorrentFile } from './torrent'

/** The list, and everything that can be done with it. */
interface Downloads {
  getState(): Promise<AppState>
  /** Calls back with every new state. Returns a function that stops it. */
  onState(listener: (state: AppState) => void): () => void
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
  /** Reads a finished file. An expected checksum is compared, and the download remembers the result. */
  checksum(id: string, expected: string): Promise<Checksum>
  /**
   * The files of a torrent, and the people it is exchanged with at this moment.
   * An unfinished one is also cut into so many blocks, or fewer when it is tiny.
   */
  swarm(id: string, blocks: number): Promise<Swarm>
  /** Begins or ends giving finished torrents to others. */
  share(ids: string[], on: boolean): Promise<void>
  /** Chooses what happens once, when nothing is left to download. */
  setWhenDone(action: DoneAction): Promise<void>
  /** Does it without waiting for the end of the last minute. */
  doNow(): Promise<void>
}

/** What is behind a link, before it is downloaded. */
interface Links {
  /** Asks the server about a link. Rejects with a readable message. */
  inspect(url: string): Promise<LinkInfo>
  /** Takes the content of a .torrent file. */
  readTorrent(content: Uint8Array<ArrayBuffer>): Promise<LinkInfo>
  /** The files in an archive that is still on its server. */
  lookInside(url: string): Promise<TorrentFile[]>
  /** Looks for files on a page. Only one search runs at a time. */
  findFiles(url: string, depth: Depth): Promise<SiteFiles>
  /** Calls back with how far the search is. Returns a function that stops that. */
  onFinding(listener: (found: Finding) => void): () => void
  /** Ends the search, which then resolves to what it has. */
  stopFinding(): Promise<void>
  /**
   * Resolves to the icon of the website a link belongs to, as a data address,
   * or to nothing. Without `ask` the website itself is never asked.
   */
  siteIcon(url: string, ask: boolean): Promise<string>
  /** Calls back with links from the browser extension. Returns a function that stops it. */
  onLinks(listener: (links: BrowserLink[]) => void): () => void
  /** Calls back with a download that the person wants to see. Returns a function that stops it. */
  onReveal(listener: (id: string) => void): () => void
}

/** The window of one download that came from a browser. */
interface SmallWindow {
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
  /** Moves the small window to this height, or lets it jump there when still is true. */
  sizeSmall(id: string, height: number, still: boolean): Promise<void>
  addFromSmall(key: string, download: NewDownload): Promise<void>
  /** Closes it and goes on in the window of Cosmic, with these links or with its own. */
  openInCosmic(key: string, links: BrowserLink[]): Promise<void>
}

/** The settings, and what Cosmic asks of the computer. */
interface System {
  updateSettings(changes: Partial<Settings>): Promise<void>
  /** Resolves to undefined when the person cancels. */
  pickFolder(current: string): Promise<string | undefined>
  /** Resolves to undefined when the person cancels. */
  pickCookies(): Promise<string | undefined>
  /** Starts to download the video tools, or the newest yt-dlp. */
  installTools(): Promise<void>
  torrentApp(): Promise<TorrentApp>
  setTorrentApp(on: boolean): Promise<TorrentApp>
  /** Opens the settings of Windows, where the person chooses the program for torrents. */
  chooseTorrentApp(): Promise<void>
}

/** The browsers that can send downloads. */
interface Browsers {
  browsers(): Promise<Browser[]>
  /** Calls back when a browser has spoken. Returns a function that stops it. */
  onBrowsers(listener: () => void): () => void
  /** Writes the extension to disk and lets the browser talk to Cosmic. */
  setUpBrowser(id: string): Promise<void>
  disconnectBrowser(id: string): Promise<void>
  /** Shows the extension in the file manager. */
  showExtension(id: string): Promise<void>
}

/** The AI agents that can ask for downloads. */
interface Agents {
  agents(): Promise<AgentsState>
  /** Calls back when an agent did something. Returns a function that stops it. */
  onAgents(listener: () => void): () => void
  /** Adds Cosmic to the settings of an app. */
  setUpAgent(id: string): Promise<void>
  disconnectAgent(id: string): Promise<void>
  /** The person is done with links that agents wanted. Those that were not downloaded count as a no. */
  declined(questions: string[]): Promise<void>
}

/** What was downloaded so far. */
interface Statistics {
  /** Statistics for the last days, today included. */
  getStats(days: number): Promise<Stats>
  clearStats(): Promise<void>
}

/** Newer versions of Cosmic. */
interface Updates {
  updates(): Promise<UpdateStatus>
  /** Calls back when something changes about updates. Returns a function that stops it. */
  onUpdates(listener: (status: UpdateStatus) => void): () => void
  /** Looks now, and downloads what it finds. The status says how that goes. */
  lookForUpdate(): Promise<void>
  /** Closes Cosmic and opens the new one. */
  installUpdate(): Promise<void>
}

/** Everything the interface can ask of the engine. */
export interface Backend
  extends Downloads, Links, SmallWindow, System, Browsers, Agents, Statistics, Updates {
  /** True while downloads are made up and nothing reaches the disk. */
  simulated: boolean
}
