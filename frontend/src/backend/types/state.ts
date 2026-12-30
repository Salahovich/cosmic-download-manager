import type { Download, Group } from './download'
import type { BrowserLink } from './link'
import type { Settings } from './settings'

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

/** What the computer can do when nothing is left to download. */
export type DoneAction = '' | 'sleep' | 'shutdown' | 'quit'

export interface WhenDone {
  action: DoneAction
  /** When it happens. Only set in the last minute. */
  at?: number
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

/** An app with AI agents in it. */
export interface AgentApp {
  id: string
  name: string
  /** True once it starts Cosmic for its agents. */
  setUp: boolean
  /** When it last did. 0 means never. */
  seen: number
}

export interface AgentsState {
  /** Those on this computer. */
  apps: AgentApp[]
  /** What agents did since Cosmic was opened, latest first. */
  activity: { at: number; agent: string; text: string }[]
  /** What any other app has to start. */
  program: string
  arguments: string[]
}
