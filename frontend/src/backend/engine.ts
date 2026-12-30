import { Call, Dialogs, Events } from '@wailsio/runtime'
import { untilChecked } from '../checking'
import { merge, type Change, type Numbered } from './changes'
import { summarise } from './stats'
import type {
  AppState,
  Backend,
  Browser,
  BrowserLink,
  Checksum,
  Depth,
  DoneAction,
  Download,
  DownloadChanges,
  FileRecord,
  Finding,
  Group,
  HourRecord,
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
} from './types'

const SERVICE = 'github.com/Salahovich/cosmic-download-manager/internal/app.Service'

const call = <Result = void>(method: string, ...values: unknown[]): Promise<Result> =>
  Call.ByName(`${SERVICE}.${method}`, ...values)

/** Talks to the Go engine in internal/app/service.go. */
export class GoEngine implements Backend {
  simulated = false
  private state: Numbered | undefined
  private listeners = new Set<(state: AppState) => void>()

  /** Listens for changes. The engine only sends what is new. */
  start(): () => void {
    const stops = [
      Events.On('changes', ({ data }: { data: Change }) => this.receive(data)),
      Events.On('refresh', () => void this.load()),
    ]
    return () => stops.forEach((stop) => stop())
  }

  async getState(): Promise<AppState> {
    if (!this.state) await this.load()
    return this.state!
  }

  onState(listener: (state: AppState) => void): () => void {
    this.listeners.add(listener)
    return () => this.listeners.delete(listener)
  }

  inspect(url: string): Promise<LinkInfo> {
    return call('Inspect', url)
  }

  add(downloads: NewDownload[], group = ''): Promise<void> {
    return this.act('Add', downloads, group)
  }

  group(ids: string[], name: string): Promise<void> {
    return this.act('Group', ids, name)
  }

  ungroup(ids: string[]): Promise<void> {
    return this.act('Ungroup', ids)
  }

  editGroup(id: string, changes: Partial<Omit<Group, 'id'>>): Promise<void> {
    return this.act('EditGroup', id, changes)
  }

  edit(ids: string[], changes: DownloadChanges): Promise<void> {
    return this.act('Edit', ids, changes)
  }

  pause(ids: string[]): Promise<void> {
    return this.act('Pause', ids)
  }

  resume(ids: string[]): Promise<void> {
    return this.act('Resume', ids)
  }

  snooze(ids: string[], at: number): Promise<void> {
    return this.act('Snooze', ids, at)
  }

  startNow(ids: string[]): Promise<void> {
    return this.act('StartNow', ids)
  }

  remove(ids: string[], { deleteFiles }: { deleteFiles: boolean }): Promise<void> {
    return this.act('Remove', ids, deleteFiles)
  }

  open(id: string): Promise<void> {
    return call('Open', id)
  }

  showInFolder(id: string): Promise<void> {
    return call('ShowInFolder', id)
  }

  siteIcon(url: string, ask: boolean): Promise<string> {
    return call('SiteIcon', url, ask)
  }

  pickFolder = pickFolder

  async pickCookies(): Promise<string | undefined> {
    const picked = await Dialogs.OpenFile({
      Title: 'Choose your cookies.txt file',
      CanChooseFiles: true,
      Filters: [{ DisplayName: 'Text files', Pattern: '*.txt' }],
    })
    return picked || undefined
  }

  installTools(): Promise<void> {
    return this.act('InstallTools')
  }

  updateSettings(changes: Partial<Settings>): Promise<void> {
    return this.act('UpdateSettings', changes)
  }

  onLinks(listener: (links: BrowserLink[]) => void): () => void {
    const take = async (): Promise<void> => {
      const links = await call<BrowserLink[]>('TakeLinks')
      if (links.length) listener(links)
    }
    // Some can be older than this page, when a browser has started Cosmic.
    void take()
    return Events.On('links', () => void take())
  }

  onReveal(listener: (id: string) => void): () => void {
    return Events.On('reveal', ({ data }: { data: string }) => {
      // A hidden window is not told about changes, so it may not know this download yet.
      void this.load().then(() => listener(data))
    })
  }

  async small(key: string): Promise<SmallState> {
    const state = await call<SmallState>('Small', key)
    return { ...state, download: state.download && untilChecked(state.download) }
  }

  onSmall(key: string, listener: (download: Download) => void): () => void {
    return Events.On('small', ({ data }: { data: { key: string; download: Download } }) => {
      if (data.key === key) listener(untilChecked(data.download))
    })
  }

  smallReady(key: string): Promise<void> {
    return call('SmallReady', key)
  }

  onSmallVisible(key: string, listener: (visible: boolean) => Promise<void>): () => void {
    return Events.On('smallVisible', ({ data }: { data: { key: string; visible: boolean } }) => {
      if (data.key !== key) return
      void listener(data.visible).then(() => {
        if (data.visible) void call('SmallPainted', key)
      })
    })
  }

  addFromSmall(key: string, download: NewDownload): Promise<void> {
    return call('AddFromSmall', key, download)
  }

  openInCosmic(key: string, links: BrowserLink[]): Promise<void> {
    return call('OpenInCosmic', key, links)
  }

  browsers(): Promise<Browser[]> {
    return call('Browsers')
  }

  onBrowsers(listener: () => void): () => void {
    return Events.On('browsers', listener)
  }

  setUpBrowser(id: string): Promise<void> {
    return call('SetUpBrowser', id)
  }

  disconnectBrowser(id: string): Promise<void> {
    return call('DisconnectBrowser', id)
  }

  showExtension(id: string): Promise<void> {
    return call('ShowExtension', id)
  }

  /** Twice the days, to compare with the time before. */
  async getStats(days: number): Promise<Stats> {
    const { files, hours } = await call<{ files: FileRecord[]; hours: HourRecord[] }>('History', days * 2)
    return summarise(files, hours, days, Date.now())
  }

  clearStats(): Promise<void> {
    return call('ClearHistory')
  }

  setWhenDone(action: DoneAction): Promise<void> {
    return this.act('SetWhenDone', action)
  }

  doNow(): Promise<void> {
    return call('DoNow')
  }

  checksum(id: string, expected: string): Promise<Checksum> {
    return call('Checksum', id, expected)
  }

  swarm(id: string): Promise<Swarm> {
    return call('Swarm', id)
  }

  share(ids: string[], on: boolean): Promise<void> {
    return this.act('Share', ids, on)
  }

  /** Go reads bytes in JSON as base64. */
  async readTorrent(content: Uint8Array<ArrayBuffer>): Promise<LinkInfo> {
    const address = await new Promise<string>((resolve, reject) => {
      const reader = new FileReader()
      reader.onload = () => resolve(reader.result as string)
      reader.onerror = () => reject(reader.error)
      reader.readAsDataURL(new Blob([content]))
    })
    return call('ReadTorrent', address.slice(address.indexOf(',') + 1))
  }

  torrentApp(): Promise<TorrentApp> {
    return call('TorrentApp')
  }

  setTorrentApp(on: boolean): Promise<TorrentApp> {
    return call('SetTorrentApp', on)
  }

  chooseTorrentApp(): Promise<void> {
    return call('ChooseTorrentApp')
  }

  updates(): Promise<UpdateStatus> {
    return call('Updates')
  }

  onUpdates(listener: (status: UpdateStatus) => void): () => void {
    return Events.On('update', ({ data }: { data: UpdateStatus }) => listener(data))
  }

  lookForUpdate(): Promise<void> {
    return call('LookForUpdate')
  }

  installUpdate(): Promise<void> {
    return call('InstallUpdate')
  }

  lookInside(url: string): Promise<TorrentFile[]> {
    return call('LookInside', url)
  }

  findFiles(url: string, depth: Depth): Promise<SiteFiles> {
    return call('FindFiles', url, depth)
  }

  onFinding(listener: (found: Finding) => void): () => void {
    return Events.On('finding', ({ data }: { data: Finding }) => listener(data))
  }

  stopFinding(): Promise<void> {
    return call('StopFinding')
  }

  sizeSmall(id: string, height: number, still: boolean): Promise<void> {
    return call('SizeSmall', id, height, still)
  }

  /** The new state is there when the action resolves. */
  protected async act(method: string, ...values: unknown[]): Promise<void> {
    try {
      await call(method, ...values)
    } finally {
      await this.catchUp()
    }
  }

  /** Waits for the changes that are on their way. The whole list can be long, so it is only read when they get lost. */
  private async catchUp(): Promise<void> {
    const number = await call<number>('Sync')
    const there = (): boolean => (this.state?.number ?? -1) >= number
    if (there()) return
    await new Promise<void>((resolve) => {
      const done = (): void => {
        clearTimeout(timer)
        this.listeners.delete(check)
        resolve()
      }
      const check = (): void => void (there() && done())
      const timer = setTimeout(done, 400)
      this.listeners.add(check)
    })
    if (!there()) await this.load()
  }

  private async load(): Promise<void> {
    const state = await call<Numbered>('State')
    if (this.state && state.number < this.state.number) return
    this.publish({ ...state, downloads: state.downloads.map(untilChecked) })
  }

  private receive(change: Change): void {
    if (!this.state) return
    const next = merge(this.state, { ...change, downloads: change.downloads.map(untilChecked) })
    if (next === 'missed') void this.load()
    else if (next !== this.state) this.publish(next)
  }

  private publish(state: Numbered): void {
    this.state = state
    for (const listener of this.listeners) listener(state)
  }
}

/** For a small window. It only follows its own download, never the whole list. */
export class SmallEngine extends GoEngine {
  override start(): () => void {
    return () => {}
  }

  protected override act(method: string, ...values: unknown[]): Promise<void> {
    return call(method, ...values)
  }
}

export async function pickFolder(current: string): Promise<string | undefined> {
  const picked = await Dialogs.OpenFile({
    Title: 'Choose where to save',
    Directory: current,
    CanChooseDirectories: true,
    CanChooseFiles: false,
    CanCreateDirectories: true,
  })
  return picked || undefined
}
