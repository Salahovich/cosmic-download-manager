import type { QualityId } from '../backend/types'
import { formatBytes, formatClock } from '../lib/format'
import { hashOf, isMagnet } from '../lib/links'
import { siteOf } from '../lib/sites'
import { hasFiles, isWaiting, sizeOf, type StagedLink } from './staged'
import { say, t } from '../lib/lang'

/** What there is to say about a link, other than its size. */
export function noteFor(link: StagedLink, have: Set<string>): string {
  if (link.problem) return say(link.problem)
  if (!link.name.trim()) return t('Give the file a name')
  const hash = isMagnet(link.url) ? hashOf(link.url) : undefined
  if (have.has(link.url) || (hash && have.has(hash))) return t('Already in your list')
  if (!link.info) return hash ? t('Looking for its files') : t('Checking')
  if (!hasFiles(link)) return t('Choose a file')
  if (link.info.torrent && !link.info.files) return t('Nobody has told its files yet')
  if (link.info.needsTools) return t('Waiting for the setup')
  if (link.info.video) return link.info.seconds ? formatClock(link.info.seconds) : ''
  if (link.asking) return t('Checking')
  if (link.info.page) return t('A web page')
  return link.info.size ? '' : t('Size unknown')
}

export function sizeNote(link: StagedLink, quality: QualityId): string {
  const size = sizeOf(link, quality)
  if (!size) return ''
  return link.info?.video ? t('about {0}', formatBytes(size)) : formatBytes(size)
}

/** Until a page is read, its site is the best name for it. */
export const titleFor = (link: StagedLink): string | undefined =>
  isWaiting(link) || link.info?.needsTools ? siteOf(link.url).name : undefined
