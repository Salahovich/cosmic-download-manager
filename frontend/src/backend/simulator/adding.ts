import { neededFor } from '../../lib/chosen'
import { findChecksum } from '../../lib/checksum'
import { archiveOf, hashOf, isMagnet, kindOf, nameFromLink } from '../../lib/links'
import type { Download, Inside, NewDownload } from '../types'
import { nextId } from './chance'
import { torrentOf } from './torrents'
import type { Web } from './web'

/** What a new download looks like in the list. */
export function downloadOf(entry: NewDownload, web: Web, addedAt: number, group?: string): Download {
  let more: Partial<Download> = {}
  const given = entry.name || nameFromLink(entry.url)
  const name = entry.quality ? `${given}${entry.quality === 'audio' ? '.m4a' : '.mp4'}` : given
  const info = web.inspected.get(entry.url)
  const files = (entry.inside ? web.inside.get(entry.url) : info?.files) ?? []
  const picked = files.filter(({ index }) => !entry.skip?.includes(index))
  if (entry.inside) {
    const inside: Inside = {
      files: picked.length,
      all: files.length,
      many: picked.length > 1,
      kind: kindOf(picked.toSorted((a, b) => b.size - a.size)[0]!.path),
      format: archiveOf(name),
    }
    const base = archiveOf(name) ? name.slice(0, name.lastIndexOf('.')) : name
    const own = picked[0]!.path.split('/').at(-1)!
    more = { inside, name: inside.many || base === name ? base : own, kind: inside.kind }
  }
  return {
    id: nextId(),
    url: entry.url,
    name,
    kind: info?.torrent ? info.kind : kindOf(name),
    folder: entry.folder,
    status: 'queued',
    size: files.length ? neededFor(files, entry.skip) : info?.size,
    received: 0,
    speed: 0,
    parts: [],
    connections: entry.connections,
    speedLimit: entry.speedLimit,
    quality: entry.quality,
    group: group,
    seconds: 0,
    peakSpeed: 0,
    resumable: true,
    addedAt,
    startAt: entry.startAt,
    oneByOne: entry.oneByOne,
    agent: entry.question && 'Claude Code',
    checksum: findChecksum(entry.checksum ?? '')?.value,
    ...(isMagnet(entry.url) && {
      torrent: torrentOf(hashOf(entry.url)!, files, { skip: entry.skip ?? [] }),
    }),
    ...more,
  }
}
