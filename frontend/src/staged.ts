import type { LinkInfo } from './backend/types'

/** A link waiting in the box, before the person presses Download. */
export interface StagedLink {
  url: string
  name: string
  /** True once the person typed a name, so the server's answer must not replace it. */
  renamed: boolean
  info?: LinkInfo
  problem?: string
}

/** Puts what the server said on its link. A list makes room for its videos. */
export function answer(all: StagedLink[], url: string, info: LinkInfo): StagedLink[] {
  if (!info.entries) {
    return all.map((link) => (link.url === url ? { ...link, info, ...(!link.renamed && { name: info.name }) } : link))
  }
  const known = new Set(all.map((link) => link.url))
  const fresh = info.entries.filter((entry) => !known.has(entry.url) && known.add(entry.url))
  return all.flatMap((link) =>
    link.url === url ? fresh.map((entry) => ({ url: entry.url, name: entry.name, renamed: false, info: entry })) : [link],
  )
}
