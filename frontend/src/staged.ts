import type { Kind, LinkInfo, NewDownload, OwnLimit, QualityId } from './backend/types'
import { kindOf } from './links'
import { fitQuality } from './quality'
import { siteOf } from './sites'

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
  /** The name of the list it came from. */
  list?: string
  /** True while a video of a list is asked which qualities it has. */
  asking?: boolean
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
  if (!info.entries) {
    return all.map((link) =>
      link.url === url ? { ...link, info, asking: false, ...(!link.renamed && { name: info.name }) } : link,
    )
  }
  const known = new Set(all.map((link) => link.url))
  const fresh = info.entries.filter((entry) => !known.has(entry.url) && known.add(entry.url))
  return all.flatMap((link) =>
    link.url === url
      ? fresh.map((entry) => ({
          ...stagedLink(entry.url, entry.name),
          own: link.own,
          chosen: !has(entry.url),
          list: info.name,
          info: entry,
        }))
      : [link],
  )
}

export const optionsOf = (link: StagedLink, common: Options): Options => ({ ...common, ...link.own })

/** Whether the link can be downloaded as it is now. */
export const isUsable = ({ name, info, problem }: StagedLink): boolean =>
  !problem && !info?.needsTools && Boolean(name.trim())

/** A page can turn out to be a list of videos, so it has to be read first. A file can start at once. */
export const isWaiting = ({ url, info, problem }: StagedLink): boolean =>
  !info && !problem && kindOf(new URL(url).pathname) === 'other'

export function toDownload(link: StagedLink, common: Options): NewDownload {
  const { quality, ...options } = optionsOf(link, common)
  return {
    url: link.url,
    name: link.name.trim(),
    ...options,
    ...(link.info?.video && { quality: fitQuality(link.info.qualities, quality) }),
  }
}

/** A name for a group: the list the links come from, or else their website. */
export function suggestGroup(links: { url: string; list?: string }[]): string {
  const same = (values: (string | undefined)[]): string | undefined =>
    new Set(values).size === 1 ? values[0] : undefined
  return (
    same(links.map(({ list }) => list)) ??
    same(links.map(({ url }) => siteOf(url).name)) ??
    `${links.length} downloads`
  )
}

/** About how large the download will be. Only a file has an exact size before it starts. */
export function sizeOf({ info }: StagedLink, quality: QualityId): number | undefined {
  if (!info?.video) return info?.size
  const fitting = fitQuality(info.qualities, quality)
  return info.qualities?.find(({ id }) => id === fitting)?.size
}

/** The name with the extension the file will most likely get, and what kind of file that is. */
export function fileOf({ name, info }: StagedLink, quality: QualityId): { name: string; kind: Kind } {
  if (!info?.video) return { name, kind: kindOf(name) }
  return quality === 'audio' ? { name: `${name}.m4a`, kind: 'audio' } : { name: `${name}.mp4`, kind: 'video' }
}
