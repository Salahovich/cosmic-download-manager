// The contract between the interface and the download engine.
// The Go engine will implement the same shapes; see docs/architecture.md.

export type Kind = 'video' | 'audio' | 'image' | 'document' | 'archive' | 'program' | 'other'
export type Status = 'queued' | 'active' | 'paused' | 'finished' | 'failed'
export type Theme = 'system' | 'light' | 'dark'
export type Density = 'comfortable' | 'compact'

/**
 * Bytes per second for one download. Null follows the global limit. A number
 * replaces it, and 0 means this download has no limit at all.
 */
export type OwnLimit = number | null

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
}

/** What the server said about a link before it was downloaded. */
export interface LinkInfo {
  url: string
  name: string
  kind: Kind
  size?: number
  resumable: boolean
}

export interface NewDownload {
  url: string
  name?: string
  folder: string
  connections: number
  speedLimit: OwnLimit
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
  startWithSystem: boolean
  offerCopiedLinks: boolean
  notifyWhenFinished: boolean
  notifyWhenFailed: boolean
}

export interface AppState {
  downloads: Download[]
  settings: Settings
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

export interface Backend {
  /** True while downloads are made up and nothing reaches the disk. */
  simulated: boolean
  getState(): Promise<AppState>
  /** Calls back with every new state. Returns a function that stops it. */
  onState(listener: (state: AppState) => void): () => void
  /** Asks the server about a link. Rejects with a readable message. */
  inspect(url: string): Promise<LinkInfo>
  add(downloads: NewDownload[]): Promise<void>
  edit(ids: string[], changes: DownloadChanges): Promise<void>
  pause(ids: string[]): Promise<void>
  /** Continues paused downloads and retries failed ones. */
  resume(ids: string[]): Promise<void>
  remove(ids: string[], options: { deleteFiles: boolean }): Promise<void>
  open(id: string): Promise<void>
  showInFolder(id: string): Promise<void>
  /** Resolves to undefined when the person cancels. */
  pickFolder(current: string): Promise<string | undefined>
  updateSettings(changes: Partial<Settings>): Promise<void>
  /** Statistics for the last days, today included. */
  getStats(days: number): Promise<Stats>
  clearStats(): Promise<void>
}
