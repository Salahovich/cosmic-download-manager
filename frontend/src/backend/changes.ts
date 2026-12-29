import type { AppState, Download, Group, Settings, ToolsStatus, WhenDone } from './types'

/** The state after a number of changes. */
export interface Numbered extends AppState {
  number: number
}

/** Only what is new since the change with the number before. */
export interface Change {
  number: number
  downloads: Download[]
  removed: string[]
  /** All groups, when anything about them changed. */
  groups?: Group[]
  settings?: Settings
  tools?: ToolsStatus
  whenDone?: WhenDone
}

/** Adds a change to the state, or says that one before it never arrived. */
export function merge(state: Numbered, change: Change): Numbered | 'missed' {
  if (change.number <= state.number) return state
  if (change.number > state.number + 1) return 'missed'
  const fresh = new Map(change.downloads.map((download) => [download.id, download]))
  const removed = new Set(change.removed)
  const downloads = state.downloads
    .filter(({ id }) => !removed.has(id))
    .map((download) => {
      const next = fresh.get(download.id)
      fresh.delete(download.id)
      return next ?? download
    })
  return {
    number: change.number,
    downloads: [...downloads, ...fresh.values()],
    groups: change.groups ?? state.groups,
    settings: change.settings ?? state.settings,
    tools: change.tools ?? state.tools,
    whenDone: change.whenDone ?? state.whenDone,
  }
}
