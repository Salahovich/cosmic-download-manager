import type { AppState, Group } from '../types'
import { nextId } from './chance'

export const newGroup = (name: string): Group => ({ id: nextId('g'), name: name.trim(), collapsed: false })

/** Dissolves the groups that have nothing left to download. */
export function tidy(state: AppState): AppState {
  if (!state.groups.length) return state
  const busy = new Set(state.downloads.flatMap(({ status, group }) => (status === 'finished' ? [] : [group])))
  if (state.groups.every(({ id }) => busy.has(id))) return state
  return {
    ...state,
    groups: state.groups.filter(({ id }) => busy.has(id)),
    downloads: state.downloads.map((download) =>
      download.group && !busy.has(download.group) ? { ...download, group: undefined } : download,
    ),
  }
}
