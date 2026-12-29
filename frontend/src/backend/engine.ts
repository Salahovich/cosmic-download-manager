import { Call, Dialogs, Events } from '@wailsio/runtime'
import { merge, type Change, type Numbered } from './changes'
import { summarise } from './stats'
import type {
  AppState,
  Backend,
  DownloadChanges,
  FileRecord,
  HourRecord,
  LinkInfo,
  NewDownload,
  Settings,
  Stats,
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

  add(downloads: NewDownload[]): Promise<void> {
    return this.act('Add', downloads)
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

  remove(ids: string[], { deleteFiles }: { deleteFiles: boolean }): Promise<void> {
    return this.act('Remove', ids, deleteFiles)
  }

  open(id: string): Promise<void> {
    return call('Open', id)
  }

  showInFolder(id: string): Promise<void> {
    return call('ShowInFolder', id)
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

  /** Twice the days, to compare with the time before. */
  async getStats(days: number): Promise<Stats> {
    const { files, hours } = await call<{ files: FileRecord[]; hours: HourRecord[] }>('History', days * 2)
    return summarise(files, hours, days, Date.now())
  }

  clearStats(): Promise<void> {
    return call('ClearHistory')
  }

  /** The new state is there when the action resolves, without waiting for the next change. */
  private async act(method: string, ...values: unknown[]): Promise<void> {
    try {
      await call(method, ...values)
    } finally {
      await this.load()
    }
  }

  private async load(): Promise<void> {
    const state = await call<Numbered>('State')
    if (!this.state || state.number >= this.state.number) this.publish(state)
  }

  private receive(change: Change): void {
    if (!this.state) return
    const next = merge(this.state, change)
    if (next === 'missed') void this.load()
    else if (next !== this.state) this.publish(next)
  }

  private publish(state: Numbered): void {
    this.state = state
    for (const listener of this.listeners) listener(state)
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
