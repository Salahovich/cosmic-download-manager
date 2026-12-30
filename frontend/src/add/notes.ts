import type { QualityId } from '../backend/types'
import { formatBytes, formatClock } from '../lib/format'
import { hashOf, isMagnet } from '../lib/links'
import { siteOf } from '../lib/sites'
import { hasFiles, isWaiting, sizeOf, type StagedLink } from './staged'

/** What there is to say about a link, other than its size. */
export function noteFor(link: StagedLink, have: Set<string>): string {
  if (link.problem) return link.problem
  if (!link.name.trim()) return 'Give the file a name'
  const hash = isMagnet(link.url) ? hashOf(link.url) : undefined
  if (have.has(link.url) || (hash && have.has(hash))) return 'Already in your list'
  if (!link.info) return hash ? 'Looking for its files' : 'Checking'
  if (!hasFiles(link)) return 'Choose a file'
  if (link.info.torrent && !link.info.files) return 'Nobody has told its files yet'
  if (link.info.needsTools) return 'Waiting for the setup'
  if (link.info.video) return link.info.seconds ? formatClock(link.info.seconds) : ''
  if (link.asking) return 'Checking'
  if (link.info.page) return 'A web page'
  return link.info.size ? '' : 'Size unknown'
}

export function sizeNote(link: StagedLink, quality: QualityId): string {
  const size = sizeOf(link, quality)
  return size ? `${link.info?.video ? 'about ' : ''}${formatBytes(size)}` : ''
}

/** Until a page is read, its site is the best name for it. */
export const titleFor = (link: StagedLink): string | undefined =>
  isWaiting(link) || link.info?.needsTools ? siteOf(link.url).name : undefined
