import type { Download, Kind } from '../backend/types'
import { t } from './lang'

export type View = 'all' | 'unfinished' | 'finished' | 'failed' | Kind

/** Everything the sidebar can open. */
export type Page = View | 'stats' | 'settings'

export const VIEW_NAMES: Record<View, string> = {
  all: t('All downloads'),
  unfinished: t('In progress'),
  finished: t('Finished'),
  failed: t('Failed'),
  video: t('Videos'),
  audio: t('Sounds'),
  image: t('Images'),
  document: t('Documents'),
  archive: t('Archives'),
  program: t('Programs'),
  other: t('Other files'),
}

export const KINDS: Kind[] = ['video', 'image', 'audio', 'document', 'program', 'archive', 'other']

export function inView(download: Download, view: View): boolean {
  if (view === 'all') return true
  if (view === 'finished' || view === 'failed') return download.status === view
  if (view === 'unfinished') return download.status !== 'finished' && download.status !== 'failed'
  return download.kind === view
}

export function matches(download: Download, search: string): boolean {
  const text = `${download.name} ${download.url}`.toLowerCase()
  return search
    .toLowerCase()
    .split(/\s+/)
    .every((word) => text.includes(word))
}
