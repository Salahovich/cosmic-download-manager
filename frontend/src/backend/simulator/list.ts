import { neededFor } from '../../lib/chosen'
import { isChecking } from '../../lib/checking'
import { kindOf } from '../../lib/links'
import { isSnoozed } from '../../lib/waiting'
import type { AppState, DoneAction, Download, DownloadChanges, Group, NewDownload, Settings } from '../types'
import { downloadOf } from './adding'
import { applySpeedSettings, DEFAULTS, TOOLS } from './defaults'
import { newGroup, tidy } from './groups'
import { Past } from './past'
import { CHECK, judge } from './security'
import { NIGHT_SKY } from './torrents'
import { advance, begin, give, stopped } from './transfer'
import { Web } from './web'

const TICK = 250

/** Those with a time that has come go first, and those that go one after another go last. */
const turnOf = ({ startAt, oneByOne }: Download): number => (startAt ? 0 : oneByOne ? 2 : 1)

/** The list of downloads, the queue, and the clock that moves them forward. */
export class DownloadList {
  protected state: AppState
  protected readonly web = new Web()
  protected readonly past: Past
  private listeners = new Set<(state: AppState) => void>()
  /** How many seconds the check of a file still takes. */
  private checks = new Map<string, number>()

  constructor(downloads: Download[], settings: Partial<Settings>) {
    this.state = {
      downloads,
      groups: [],
      settings: applySpeedSettings(DEFAULTS, settings),
      tools: TOOLS,
      whenDone: { action: '' },
    }
    this.past = new Past(downloads)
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

  async add(downloads: NewDownload[], group = ''): Promise<void> {
    const now = Date.now()
    const together = group.trim() && downloads.length > 1 ? newGroup(group) : undefined
    const added = downloads.map((entry, at) => downloadOf(entry, this.web, now + at, together?.id))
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

  async share(ids: string[], on: boolean): Promise<void> {
    this.change(ids, (download) =>
      download.torrent && download.status === 'finished'
        ? { ...download, torrent: { ...download.torrent, sharing: on, uploadSpeed: 0, peers: 0 } }
        : download,
    )
  }

  async setWhenDone(action: DoneAction): Promise<void> {
    if (action && !this.busy()) throw new Error('There is nothing left to wait for.')
    this.publish({ whenDone: { action } })
  }

  /** Nothing happens to the computer here. */
  async doNow(): Promise<void> {
    this.publish({ whenDone: { action: '' } })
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
    if (running > 0 || downloads.some(isChecking)) this.past.remember(downloads, after, seconds)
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

  protected change(ids: string[], update: (download: Download) => Download): void {
    const wanted = new Set(ids)
    this.publish({
      downloads: this.state.downloads.map((download) =>
        wanted.has(download.id) ? update(download) : download,
      ),
    })
  }

  protected publish(changes: Partial<AppState>): void {
    this.state = changes.downloads ? tidy({ ...this.state, ...changes }) : { ...this.state, ...changes }
    for (const listener of this.listeners) listener(this.state)
  }
}
