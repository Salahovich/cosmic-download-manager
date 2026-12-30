import { neededFor } from '../../lib/chosen'
import { archiveName, archiveOf, isMagnet, kindOf, nameFromLink } from '../../lib/links'
import { siteOf } from '../../lib/sites'
import type { Depth, Finding, LinkInfo, SiteFiles, TorrentFile } from '../types'
import { GB, KB, MB, pause, random } from './chance'
import { magnet, NIGHT_SKY } from './torrents'
import { isFile, VIDEO_SITES, videoInfo } from './videos'

/** The film on the invented page of Cosmic's website. */
const FILM = 'https://observatory.example/film/'

/** Made-up websites: what is behind their links, and which files they have. */
export class Web {
  /** What was said about each link. */
  readonly inspected = new Map<string, LinkInfo>()
  /** The files in the archives that somebody looked into. */
  readonly inside = new Map<string, TorrentFile[]>()
  private findingListeners = new Set<(found: Finding) => void>()
  private search = 0

  async inspect(url: string, tools: boolean): Promise<LinkInfo> {
    await pause(random(250, 900))
    if (url.includes('404')) throw new Error('There is no file at this link (404).')
    const name = nameFromLink(url)
    if (isMagnet(url) || name.endsWith('.torrent')) {
      await pause(900)
      if (name.includes('alone')) return { url, name, kind: 'other', resumable: true, torrent: true }
      if (isMagnet(url)) return this.torrentInfo(url)
      const source: LinkInfo = { url, name, kind: 'other', size: 48 * KB, resumable: false }
      this.inspected.set(url, source)
      return { ...this.torrentInfo(magnet('e', name.replace('.torrent', ''))), source }
    }
    if ((VIDEO_SITES.has(siteOf(url).id ?? '') || url.startsWith(FILM)) && !isFile(name))
      return this.inspectVideo(url, name, tools)
    if (name.endsWith('.html') || !name.includes('.')) {
      return { url, name, kind: 'other', size: 90 * KB, resumable: false, page: true }
    }
    const size = Math.round(random(40 * MB, 3 * GB))
    const info = { url, name, kind: kindOf(name), size, resumable: true }
    this.inspected.set(url, info)
    return info
  }

  torrentInfo(url: string): LinkInfo {
    const files = NIGHT_SKY
    const info: LinkInfo = {
      url,
      name: nameFromLink(url),
      kind: 'video',
      size: neededFor(files),
      resumable: true,
      torrent: true,
      files,
    }
    this.inspected.set(url, info)
    return info
  }

  private inspectVideo(url: string, name: string, tools: boolean): LinkInfo {
    if (!tools) {
      return { url, name, kind: 'video', resumable: true, video: true, needsTools: true }
    }
    const video =
      this.inspected.get(url) ??
      videoInfo(url, url.startsWith(FILM) ? 'Night over the observatory' : 'Northern lights over the fjord')
    if (!url.includes('/playlist')) return video
    const entries = Array.from({ length: 4 }, (_, index): LinkInfo => {
      const own = `https://www.youtube.com/watch?v=light-${index + 1}`
      const entry = videoInfo(own, `Night walk, part ${index + 1}`)
      this.inspected.set(own, entry)
      return { ...entry, qualities: undefined }
    })
    return { ...video, name: 'Night walks', entries, total: 64 }
  }

  async lookInside(url: string): Promise<TorrentFile[]> {
    await pause(700)
    if (url.includes('secret')) {
      const kind = archiveName(archiveOf(this.inspected.get(url)?.name ?? ''))
      throw new Error(`Cosmic cannot choose from this ${kind} file: it has a password.`)
    }
    const { size: all = 400 * MB, name = '' } = this.inspected.get(url) ?? {}
    const format = archiveOf(name)
    const share = all / neededFor(NIGHT_SKY)
    // The first four of a 7z file are in one block, and so are the rest. In a RAR file each needs those before it.
    const sizes = NIGHT_SKY.map((file) => file.size * share)
    const sum = (from: number, to?: number) => sizes.slice(from, to).reduce((total, size) => total + size, 0)
    const files = NIGHT_SKY.map((file, at) => ({
      ...file,
      size: sizes[at]!,
      ...(format === '7z' && { block: at < 4 ? 1 : 2, packed: at < 4 ? sum(0, 4) : sum(4) }),
      ...(format === 'rar' && { block: 1, packed: sum(0, at + 1) }),
      ...(format === 'zip' && { packed: sizes[at]! * 0.9 }),
    }))
    this.inside.set(url, files)
    return files
  }

  async findFiles(url: string, depth: Depth): Promise<SiteFiles> {
    const mine = ++this.search
    const most = { page: 1, linked: 12, site: 60 }[depth]
    const files: SiteFiles['files'] = []
    let pages = 0
    while (pages < most && this.search === mine) {
      await pause(depth === 'page' ? 600 : 90)
      pages++
      for (const name of [`Picture ${pages}.jpg`, `Picture ${pages} at night.png`, `Notes ${pages}.pdf`]) {
        files.push({ url: new URL(`/files/${encodeURIComponent(name)}`, url).href, name, kind: kindOf(name) })
      }
      if (pages === 1) {
        files.push({ url: new URL('/files/Walk.mp4', url).href, name: 'Walk.mp4', kind: 'video' })
      }
      if (this.search !== mine) break
      for (const listener of this.findingListeners) listener({ pages, files: files.length })
    }
    if (url.includes('empty')) files.length = 0
    return { title: 'A walk by the sea', files, pages, more: depth === 'site', private: 0 }
  }

  onFinding(listener: (found: Finding) => void): () => void {
    this.findingListeners.add(listener)
    return () => this.findingListeners.delete(listener)
  }

  stopFinding(): void {
    this.search++
  }

  /** Every site but one has an icon here: a circle in a colour made from its name. */
  async siteIcon(url: string, ask: boolean): Promise<string> {
    const { host } = new URL(url)
    if (!ask || host.startsWith('reports.')) return ''
    await pause(400)
    const turn = [...host].reduce((sum, letter) => (sum * 31 + letter.charCodeAt(0)) % 360, 7)
    const icon = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><circle cx="8" cy="8" r="8" fill="hsl(${turn} 65% 48%)"/><path d="M4 9.5h8M8 4v8" stroke="#fff" stroke-width="2"/></svg>`
    return `data:image/svg+xml,${encodeURIComponent(icon)}`
  }
}
