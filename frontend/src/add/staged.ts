import type {
  Asked,
  Kind,
  LinkInfo,
  NewDownload,
  OwnLimit,
  QualityId,
  SiteFiles,
  Torrent,
} from '../backend/types'
import { bringsOthers, chosenFiles, neededFor } from '../lib/chosen'
import { formatBytes } from '../lib/format'
import { archiveName, archiveOf, isMagnet, isSameLink, kindOf } from '../lib/links'
import { fitQuality } from '../lib/quality'
import { siteOf } from '../lib/sites'
import { t } from '../lib/lang'

/** What can be chosen for a download before it starts. */
export interface Options {
  folder: string
  connections: number
  speedLimit: OwnLimit
  /** Only for videos. */
  quality: QualityId
}

/** A link in the dialog, before the person presses Download. */
export interface StagedLink {
  url: string
  name: string
  /** True once the person or the browser gave a name, so the server's answer must not replace it. */
  renamed: boolean
  /** Whether it is downloaded with the others. */
  chosen: boolean
  /** The options that differ from those for all links. */
  own: Partial<Options>
  /** The numbers of the files in a torrent, or in an archive, that are not wanted. */
  skip?: number[]
  /** Only for a link that an AI agent wants. */
  asked?: Asked
  /** The name of the list it came from. */
  list?: string
  /** True for a file that was found on a page. */
  grabbed?: boolean
  /** True while a video of a list is asked which qualities it has, or a file of a page how large it is. */
  asking?: boolean
  /** True while an archive is asked what is in it. */
  looking?: boolean
  /** The torrent that is in this .torrent file, while the person wants the file itself. */
  contents?: StagedLink
  info?: LinkInfo
  problem?: string
}

/** A browser knows the name that it would have used, and the server may tell Cosmic another one. */
export const stagedLink = (url: string, name: string, given = ''): StagedLink => ({
  url,
  name: given || name,
  renamed: Boolean(given),
  chosen: true,
  own: {},
})

/**
 * Puts what the server said on its link. A list makes room for its videos, and
 * those the person already has start out unchosen.
 */
export function answer(
  all: StagedLink[],
  url: string,
  info: LinkInfo,
  has: (url: string) => boolean = () => false,
): StagedLink[] {
  if (info.torrent) {
    // A .torrent file on a website becomes a magnet link, which may be there already.
    const twice = all.some((link) => link.url !== url && isSameLink(link.url, info.url))
    return all.flatMap((link) => {
      if (link.url !== url) return [link]
      if (twice) return []
      const named = link.renamed && !link.name.toLowerCase().endsWith('.torrent')
      return [{ ...link, url: info.url, info, ...(!named && { name: info.name, renamed: false }) }]
    })
  }
  if (!info.entries) {
    return all.map((link) => {
      if (link.url !== url) return link
      if (link.grabbed && info.page && !info.video)
        return { ...link, asking: false, problem: t('This is a page, not a file') }
      return { ...link, info, asking: false, ...(!link.renamed && { name: info.name }) }
    })
  }
  const known = new Set(all.map((link) => link.url))
  const fresh = info.entries.filter((entry) => !known.has(entry.url) && known.add(entry.url))
  return all.flatMap((link) =>
    link.url === url
      ? fresh.map((entry) => ({
          ...stagedLink(entry.url, entry.name),
          own: link.own,
          asked: link.asked,
          chosen: !has(entry.url),
          list: info.name,
          info: entry,
        }))
      : [link],
  )
}

/** Takes the .torrent file from the website instead of what is in it, or the other way around. */
export function swapTorrent(all: StagedLink[], url: string): StagedLink[] {
  return all.flatMap((link) => {
    const source = link.info?.source
    if (link.url !== url || (!source && !link.contents)) return [link]
    const { own, chosen, asked } = link
    const other: StagedLink = source
      ? {
          ...stagedLink(source.url, source.name),
          own,
          chosen,
          asked,
          list: link.list,
          info: source,
          contents: link,
        }
      : { ...link.contents!, own, chosen, asked }
    return all.some((one) => one !== link && isSameLink(one.url, other.url)) ? [] : [other]
  })
}

/** Puts the files of a page in its place. The website is asked how large the first ones are. */
export function takeFiles(
  all: StagedLink[],
  url: string,
  { title, files }: Pick<SiteFiles, 'title' | 'files'>,
  has?: (url: string) => boolean,
): StagedLink[] {
  const entries = files.map((file) => ({ ...file, resumable: false }))
  const list = title || siteOf(url).name
  const found = new Set(files.map((file) => file.url))
  const asked = new Set(files.slice(0, MOST_ASKED).map((file) => file.url))
  return answer(all, url, { url, name: list, kind: 'other', resumable: false, entries }, has).map((link) =>
    found.has(link.url) && link.list === list
      ? { ...link, grabbed: true, asking: asked.has(link.url) }
      : link,
  )
}

/** To ask for more at once would be rude. */
export const MOST_ASKED = 200

export const optionsOf = (link: StagedLink, common: Options): Options => ({ ...common, ...link.own })

/** Says that an AI agent wants these links. Undefined when they are the person's own, or not all of one agent. */
export function agentTitle(links: Pick<StagedLink, 'asked'>[]): string | undefined {
  const agent = links[0]?.asked?.agent
  if (!agent || links.some((link) => link.asked?.agent !== agent)) return undefined
  return links.length === 1
    ? t('{0} asks for a download', agent)
    : t('{1} asks for {0} downloads', links.length, agent)
}

/** Whether the link can be downloaded as it is now. */
export const isUsable = ({ name, info, problem }: StagedLink): boolean =>
  !problem && !info?.needsTools && Boolean(name.trim())

/** Whether it comes from other people instead of a website. */
export const isTorrent = ({ url, info }: StagedLink): boolean => isMagnet(url) || Boolean(info?.torrent)

/** Whether somebody can choose from what is inside. The server has to send any part of the file. */
export const isArchive = (link: StagedLink): boolean =>
  !isTorrent(link) && Boolean(link.info?.resumable && link.info.size && archiveOf(link.info.name))

/** Whether only some files of an archive are wanted. All of them are the archive itself. */
export const takesSome = (link: StagedLink): boolean => isArchive(link) && Boolean(link.skip?.length)

/** What happens with the chosen files of an archive. */
export function noteOf(link: StagedLink): string | undefined {
  const { info, skip } = link
  if (!isArchive(link) || !info?.files) return undefined
  if (!takesSome(link)) return t('The {0} file stays as it is', archiveName(archiveOf(info.name)))
  if (!bringsOthers(info.files, skip)) return t('They come unpacked')
  const needed = formatBytes(neededFor(info.files, skip))
  const all = formatBytes(info.size!)
  return needed === all
    ? t('Packed together, needs all {0}', all)
    : t('Packed together, needs {0} of {1}', needed, all)
}

/** Whether there is more than one file to choose from. */
export const listsFiles = ({ info }: StagedLink): boolean => (info?.files?.length ?? 0) > 1

/** False when every file of a torrent was left out. */
export const hasFiles = ({ info, skip }: StagedLink): boolean =>
  !info?.files?.length || chosenFiles(info.files, skip).length > 0

/**
 * A page can turn out to be a list of videos, so it has to be read first. A file
 * can start at once, and so can a torrent, which then looks for its files itself.
 */
export const isWaiting = ({ url, info, problem }: StagedLink): boolean =>
  !info && !problem && !isMagnet(url) && kindOf(new URL(url).pathname) === 'other'

export function toDownload(link: StagedLink, common: Options): NewDownload {
  const { quality, ...options } = optionsOf(link, common)
  return {
    url: link.url,
    ...(link.asked && { question: link.asked.question }),
    name: link.name.trim(),
    ...options,
    ...(link.info?.video && { quality: fitQuality(link.info.qualities, quality) }),
    ...(link.skip?.length && { skip: link.skip }),
    ...(takesSome(link) && { inside: true }),
  }
}

/** About how large the download will be. Only a file has an exact size before it starts. */
export function sizeOf(link: StagedLink, quality: QualityId): number | undefined {
  const { info, skip } = link
  if (info?.files && (!isArchive(link) || takesSome(link))) return neededFor(info.files, skip)
  if (!info?.video) return info?.size
  const fitting = fitQuality(info.qualities, quality)
  return info.qualities?.find(({ id }) => id === fitting)?.size
}

/** The name with the extension the file will most likely get, and what kind of file that is. */
export function fileOf(
  link: StagedLink,
  quality: QualityId,
): { name: string; kind: Kind; torrent?: Pick<Torrent, 'files' | 'many'> } {
  const { name, info } = link
  if (isTorrent(link)) {
    const files = info?.files?.length ?? 0
    return { name, kind: info?.kind ?? 'other', torrent: { files, many: files > 1 } }
  }
  if (takesSome(link)) {
    const files = chosenFiles(info!.files!, link.skip)
    const [largest] = files.toSorted((a, b) => b.size - a.size)
    if (files.length === 1) return { name: largest!.path, kind: kindOf(largest!.path) }
    if (largest) return { name, kind: kindOf(largest.path), torrent: { files: files.length, many: true } }
  }
  if (!info?.video) return { name, kind: kindOf(name) }
  return quality === 'audio' ? { name: `${name}.m4a`, kind: 'audio' } : { name: `${name}.mp4`, kind: 'video' }
}
