import type { QualityId } from './link'

/** Whether the colours are the light or the dark ones of the palette. */
export type Theme = 'system' | 'light' | 'dark'
export type Palette = 'cosmic' | 'nebula' | 'aurora' | 'neptune' | 'pulsar' | 'solar'
/** 'system' is the language of Windows. */
export type Language = 'system' | 'en' | 'ar'
export type Density = 'comfortable' | 'compact'
export type Layout = 'list' | 'cards'
/** How an opened download shows its parts. */
export type PartsView = 'blocks' | 'line'
/** The bandwidth mode shared by downloads without their own limit. */
export type SpeedMode = 'slow' | 'moderate' | 'unlimited'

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
  speedMode: SpeedMode
  /** Bytes per second used when speedMode is 'slow'. */
  slowSpeed: number
  /** Bytes per second used when speedMode is 'moderate'. */
  moderateSpeed: number
  theme: Theme
  palette: Palette
  language: Language
  density: Density
  layout: Layout
  partsView: PartsView
  /** Shows the total speed above the list. */
  showSpeed: boolean
  /** Leaves only the icons of the sidebar. */
  narrowSidebar: boolean
  /** The closed parts of the list with a space between them, such as 'failed finished'. */
  closedSections: string
  startWithSystem: boolean
  offerCopiedLinks: boolean
  /** Opens the window for each link from a browser. Otherwise files start at once. */
  askBrowserLinks: boolean
  /** Shows a download from a browser in a window of its own instead of the whole app. */
  smallWindow: boolean
  /** What happens when an AI agent wants a download. */
  agents: 'ask' | 'start' | 'off'
  /** Shows agents all downloads, and not only those that agents asked for. */
  agentsSeeAll: boolean
  notifyWhenFinished: boolean
  notifyWhenFailed: boolean
  /** Chosen for videos until the person picks another one. */
  videoQuality: QualityId
  /** Where the person is signed in to video sites: '', 'firefox', or the path of a cookies.txt file. */
  signIn: string
  /** Stops the computer from going to sleep while something is downloading. */
  keepAwake: boolean
  /** 'own' uses the address, name and password below it. */
  proxy: 'system' | 'none' | 'own'
  proxyAddress: string
  proxyUser: string
  proxyPassword: string
  /** For all torrents together, in bytes per second. 0 means no limit. */
  uploadLimit: number
  /** How long a finished torrent is given to others: until they got as much as the person did, or until it is stopped. */
  share: 'even' | 'always' | 'never'
  /** True once the person has read how torrents work. */
  knowsTorrents: boolean
  /** Looks for a newer Cosmic from time to time, and installs it when the person quits. */
  autoUpdate: boolean
  /** Checks each finished file for threats before it counts as finished. */
  securityCheck: boolean
}
