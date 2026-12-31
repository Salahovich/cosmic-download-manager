import { findChecksum } from '../../lib/checksum'
import type {
  AgentsState,
  Asked,
  Backend,
  Browser,
  BrowserLink,
  Checksum,
  Depth,
  Download,
  Finding,
  LinkInfo,
  NewDownload,
  Settings,
  SiteFiles,
  SmallState,
  Stats,
  Swarm,
  TorrentApp,
  TorrentFile,
  UpdateStatus,
} from '../types'
import { Agents } from './agents'
import { Browsers } from './browsers'
import { pause } from './chance'
import { applySpeedSettings, TOOLS } from './defaults'
import { DownloadList } from './list'
import { samples } from './samples'
import { magnet, swarmOf } from './torrents'
import { Updates } from './updates'

/**
 * Stands in for the Go engine when the interface runs in a browser. It follows
 * the same rules as the engine: a queue with a limit, files split into parts,
 * and a free connection taking over half of the part that would finish last.
 */
export class Simulator extends DownloadList implements Backend {
  simulated = true
  private readonly found = new Browsers()
  private readonly robots = new Agents()
  private readonly newer = new Updates()
  private torrentStatus: TorrentApp = { on: false, files: false, links: false }

  /** With tools, the programs for videos are there already. */
  constructor(downloads = samples(), settings: Partial<Settings> = {}, tools = false) {
    super(downloads, settings)
    if (tools) this.state = { ...this.state, tools: { ...TOOLS, ready: true } }
  }

  inspect(url: string): Promise<LinkInfo> {
    return this.web.inspect(url, this.state.tools.ready)
  }

  lookInside(url: string): Promise<TorrentFile[]> {
    return this.web.lookInside(url)
  }

  /** Every file is the same torrent here. */
  async readTorrent(content: Uint8Array): Promise<LinkInfo> {
    if (!content.length) throw new Error('Cosmic cannot read this file: this is no .torrent file.')
    return this.web.torrentInfo(magnet('f', 'Night Sky, season 2'))
  }

  findFiles(url: string, depth: Depth): Promise<SiteFiles> {
    return this.web.findFiles(url, depth)
  }

  onFinding(listener: (found: Finding) => void): () => void {
    return this.web.onFinding(listener)
  }

  async stopFinding(): Promise<void> {
    this.web.stopFinding()
  }

  siteIcon(url: string, ask: boolean): Promise<string> {
    return this.web.siteIcon(url, ask)
  }

  async swarm(id: string, blocks: number): Promise<Swarm> {
    return swarmOf(
      this.state.downloads.find((download) => download.id === id)!,
      blocks,
    )
  }

  /** Made from the name, so the same file always has the same one. */
  async checksum(id: string, expected: string): Promise<Checksum> {
    await pause(700)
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

  async open(): Promise<void> {
    throw new Error('This is sample data, so there is no file to open yet.')
  }

  async showInFolder(): Promise<void> {
    throw new Error('This is sample data, so there is no file to show yet.')
  }

  async pickFolder(current: string): Promise<string | undefined> {
    return current
  }

  async pickCookies(): Promise<string | undefined> {
    return 'C:\\Users\\You\\cookies.txt'
  }

  async updateSettings(changes: Partial<Settings>): Promise<void> {
    this.publish({ settings: applySpeedSettings(this.state.settings, changes) })
  }

  async installTools(): Promise<void> {
    const { size } = this.state.tools
    for (let step = 0; step < 8; step++) {
      this.publish({ tools: { ...TOOLS, installing: true, size, received: (size * step) / 8 } })
      await pause(200)
    }
    this.publish({ tools: { ...TOOLS, ready: true, size: 0, checked: Date.now() } })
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

  /** Open the preview with ?small= and a link to see the small window, and with &agent= for one that an agent wants. */
  async small(key: string): Promise<SmallState> {
    const { downloads, settings } = this.state
    const url = URL.canParse(key) ? key : 'https://archive.org/download/sky/sky-survey-1998.zip'
    const agent = new URLSearchParams(location.search).get('agent')
    const asked: Asked | undefined = agent ? { agent, question: 'ask-1' } : undefined
    return { link: { url, name: '', asked }, download: downloads.find((one) => one.url === url), settings }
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

  /** On the website the small window is a frame, and the page around it changes its height. */
  async sizeSmall(_: string, height: number): Promise<void> {
    if (window.parent !== window) window.parent.postMessage({ height }, location.origin)
  }

  addFromSmall(_: string, download: NewDownload): Promise<void> {
    return this.add([download])
  }

  async openInCosmic(): Promise<void> {
    location.search = ''
  }

  async browsers(): Promise<Browser[]> {
    return this.found.list
  }

  onBrowsers(listener: () => void): () => void {
    return this.found.onChange(listener)
  }

  async setUpBrowser(id: string): Promise<void> {
    this.found.setUp(id)
  }

  async disconnectBrowser(id: string): Promise<void> {
    this.found.disconnect(id)
  }

  async showExtension(): Promise<void> {
    throw new Error('This is a preview, so there is no folder to show yet.')
  }

  async agents(): Promise<AgentsState> {
    return this.robots.state
  }

  onAgents(listener: () => void): () => void {
    return this.robots.onChange(listener)
  }

  async setUpAgent(id: string): Promise<void> {
    this.robots.setUp(id)
  }

  async disconnectAgent(id: string): Promise<void> {
    this.robots.disconnect(id)
  }

  async declined(): Promise<void> {}

  async getStats(days: number): Promise<Stats> {
    return this.past.stats(days)
  }

  async clearStats(): Promise<void> {
    this.past.clear()
  }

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

  async updates(): Promise<UpdateStatus> {
    return this.newer.status
  }

  onUpdates(listener: (status: UpdateStatus) => void): () => void {
    return this.newer.onChange(listener)
  }

  lookForUpdate(): Promise<void> {
    return this.newer.look()
  }

  async installUpdate(): Promise<void> {
    location.reload()
  }
}
