import { useCallback, useState } from 'react'
import { backend } from './backend'
import type { LinkInfo } from './backend/types'
import { nameFromLink } from './links'

/** A link waiting in the box, before the person presses Download. */
export interface StagedLink {
  url: string
  name: string
  /** True once the person typed a name, so the server's answer must not replace it. */
  renamed: boolean
  info?: LinkInfo
  problem?: string
}

export function useStaged() {
  const [staged, setStaged] = useState<StagedLink[]>([])

  const stage = useCallback((urls: string[]) => {
    const update = (url: string, change: (link: StagedLink) => Partial<StagedLink>): void =>
      setStaged((all) => all.map((link) => (link.url === url ? { ...link, ...change(link) } : link)))

    setStaged((current) => {
      const known = new Set(current.map((link) => link.url))
      const fresh = urls.filter((url) => !known.has(url))
      return [...current, ...fresh.map((url) => ({ url, name: nameFromLink(url), renamed: false }))]
    })
    for (const url of urls) {
      backend.inspect(url).then(
        (info) => update(url, (link) => ({ info, ...(!link.renamed && { name: info.name }) })),
        (reason: Error) => update(url, () => ({ problem: reason.message })),
      )
    }
  }, [])

  const rename = useCallback(
    (url: string, name: string) =>
      setStaged((all) => all.map((link) => (link.url === url ? { ...link, name, renamed: true } : link))),
    [],
  )
  const unstage = useCallback(
    (url: string) => setStaged((all) => all.filter((link) => link.url !== url)),
    [],
  )
  const clear = useCallback(() => setStaged([]), [])

  return { staged, stage, rename, unstage, clear }
}
