import { backend } from '../backend'
import type { AgentsState, Browser, TorrentApp } from '../backend/types'

/**
 * Last values read from Go for settings tabs that fetch system state asynchronously.
 * Keeping them across tab switches prevents rows and icons from popping in after render.
 */
export const settingsCache: {
  browsers?: Browser[]
  agents?: AgentsState
  torrentApp?: TorrentApp
} = {}

/** Warms async settings tabs as soon as Settings opens. */
export function prefetchSettings(): void {
  void backend.browsers().then(
    (browsers) => (settingsCache.browsers = browsers),
    () => {},
  )
  void backend.agents().then(
    (agents) => (settingsCache.agents = agents),
    () => {},
  )
  void backend.torrentApp().then(
    (app) => (settingsCache.torrentApp = app),
    () => {},
  )
}
