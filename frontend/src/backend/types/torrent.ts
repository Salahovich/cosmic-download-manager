import type { Kind } from './download'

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
  /** Equal slices of an unfinished torrent, in order. */
  blocks: TorrentBlock[]
}

/** One slice of a torrent. */
export interface TorrentBlock {
  /** The number of the file in the middle of it, or -1 for none. */
  file: number
  /** False when it only has bytes of files that are skipped. */
  wanted: boolean
  /** How much of what is wanted is there, from 0 to 1. */
  filled: number
  /** Whether a piece in it is there in part. */
  arriving: boolean
  /** How many have the rarest missing piece in it. Undefined when nothing is missing or nobody is connected. */
  people?: number
}

/** Whether Windows opens torrents with Cosmic. */
export interface TorrentApp {
  /** Cosmic has offered itself to Windows. */
  on: boolean
  /** Windows really does it. The person may have chosen another program. */
  files: boolean
  links: boolean
}
