import type { Kind } from './download'
import type { TorrentFile } from './torrent'

/** "best", "audio", or the most lines the picture may have, such as "1080". */
export type QualityId = string

/** One choice for a video. The size is only about right. */
export interface Quality {
  id: QualityId
  size?: number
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

/** A link that the browser extension sent. The name is empty unless the browser knew it. */
export interface BrowserLink {
  url: string
  name: string
  /** What Cosmic has asked the server already. */
  info?: LinkInfo
  /** Only for a link that an AI agent wants. */
  asked?: Asked
}

/** What an AI agent has chosen for a link. The person can change all of it. */
export interface Asked {
  agent: string
  /** The id that tells the agent later what became of it. */
  question: string
  folder?: string
  quality?: QualityId
  group?: string
  checksum?: string
  skip?: number[]
  startAt?: number
  oneByOne?: boolean
}
