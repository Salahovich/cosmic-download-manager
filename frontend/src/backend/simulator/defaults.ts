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
  speedMode: 'unlimited',
  slowSpeed: MB,
  moderateSpeed: 5 * MB,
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

const MIN_MODE_SPEED = 10 * 1024

/** Keeps speedMode, slowSpeed, moderateSpeed and speedLimit aligned like the Go engine. */
export function applySpeedSettings(current: Settings, changes: Partial<Settings>): Settings {
  const next: Settings = { ...current, ...changes }
  const modeGiven = changes.speedMode !== undefined
  const slowGiven = changes.slowSpeed !== undefined
  const moderateGiven = changes.moderateSpeed !== undefined
  const limitGiven = changes.speedLimit !== undefined
  if (limitGiven && !modeGiven && !slowGiven && !moderateGiven) {
    if (!next.speedLimit) next.speedMode = 'unlimited'
    else if (next.speedMode === 'slow') next.slowSpeed = next.speedLimit
    else {
      next.speedMode = 'moderate'
      next.moderateSpeed = next.speedLimit
    }
  }
  next.slowSpeed = next.slowSpeed > 0 ? Math.max(MIN_MODE_SPEED, next.slowSpeed) : MB
  next.moderateSpeed = next.moderateSpeed > 0 ? Math.max(MIN_MODE_SPEED, next.moderateSpeed) : 5 * MB
  if (next.speedMode !== 'slow' && next.speedMode !== 'moderate') next.speedMode = 'unlimited'
  next.speedLimit =
    next.speedMode === 'slow' ? next.slowSpeed : next.speedMode === 'moderate' ? next.moderateSpeed : 0
  return next
}
