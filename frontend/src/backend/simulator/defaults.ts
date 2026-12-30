import { keptLanguage } from '../../lib/lang'
import type { Browser, Settings, ToolsStatus } from '../types'
import { MB } from './chance'

export const FOLDER = 'C:\\Users\\You\\Downloads'

export const DEFAULTS: Settings = {
  folder: FOLDER,
  sortByKind: false,
  simultaneous: 3,
  connections: 0,
  tries: 5,
  speedLimit: 0,
  theme: 'system',
  palette: 'cosmic',
  // The page begins again in another language, and the simulator begins with it.
  language: keptLanguage(),
  density: 'comfortable',
  layout: 'list',
  partsView: 'blocks',
  showSpeed: true,
  narrowSidebar: false,
  closedSections: '',
  startWithSystem: false,
  offerCopiedLinks: true,
  askBrowserLinks: true,
  smallWindow: true,
  agents: 'ask',
  agentsSeeAll: false,
  notifyWhenFinished: true,
  notifyWhenFailed: true,
  videoQuality: '1080',
  signIn: '',
  keepAwake: true,
  proxy: 'system',
  proxyAddress: '',
  proxyUser: '',
  proxyPassword: '',
  uploadLimit: 0,
  share: 'even',
  knowsTorrents: false,
  autoUpdate: true,
  securityCheck: true,
}

const EXTENSION = 'C:\\Users\\You\\AppData\\Local\\Cosmic\\browser\\'

export const browser = (id: string, name: string, page: string, folder: string): Browser => ({
  id,
  name,
  icon: '',
  installed: true,
  setUp: false,
  seen: 0,
  page,
  firefox: folder.startsWith('firefox'),
  extension: EXTENSION + folder,
})

export const TOOLS: ToolsStatus = { ready: false, installing: false, received: 0, size: 163 * MB }
