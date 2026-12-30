import type { QualityId } from './link'
import type { Torrent } from './torrent'

export type Kind = 'video' | 'audio' | 'image' | 'document' | 'archive' | 'program' | 'other'

export type Status = 'queued' | 'active' | 'paused' | 'finished' | 'failed'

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

interface Failure {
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
  /** The name of the AI agent that asked for it. */
  agent?: string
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

export interface NewDownload {
  url: string
  /** The one of an AI agent that this answers. */
  question?: string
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

export interface Checksum {
  /** The kind, such as SHA-256. */
  name: string
  value: string
  /** Undefined when there was nothing to compare with. */
  verdict?: 'matches' | 'differs'
}
