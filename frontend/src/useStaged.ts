import { useCallback, useRef, useState } from 'react'
import { backend } from './backend'
import type { BrowserLink } from './backend/types'
import { nameFromLink } from './links'
import { answer, type StagedLink, stagedLink } from './staged'

/** The links in the dialog. "has" tells whether a link is in the list of downloads already. */
export function useStaged(has: (url: string) => boolean) {
  const [staged, setStaged] = useState<StagedLink[]>([])
  /** Something to know about a list that was too long. */
  const [notice, setNotice] = useState<string>()
  const latest = useRef({ staged, has })
  latest.current = { staged, has }

  const change = useCallback(
    (urls: string[], changes: Partial<StagedLink>) =>
      setStaged((all) => all.map((link) => (urls.includes(link.url) ? { ...link, ...changes } : link))),
    [],
  )

  const ask = useCallback(
    (url: string) => {
      backend.inspect(url).then(
        (info) => {
          setStaged((all) => answer(all, url, info, latest.current.has))
          const count = info.entries?.length ?? 0
          if (info.total && info.total > count && count > 0) {
            setNotice(`This list has ${info.total} videos. These are the first ${count}.`)
          }
        },
        (reason: Error) => change([url], { problem: reason.message, asking: false }),
      )
    },
    [change],
  )

  const stage = useCallback(
    (links: (string | BrowserLink)[]) => {
      const given = new Map(
        links.map((link) => (typeof link === 'string' ? [link, ''] : [link.url, link.name])),
      )
      const urls = [...given.keys()]
      const known = new Set(latest.current.staged.map((link) => link.url))
      const fresh = urls.filter((url) => !known.has(url))
      setStaged((all) => [
        ...all,
        ...fresh
          .filter((url) => !all.some((link) => link.url === url))
          .map((url) => stagedLink(url, nameFromLink(url), given.get(url))),
      ])
      fresh.forEach(ask)
    },
    [ask],
  )

  /** For links that could not be read without the video tools. */
  const askAgain = useCallback(() => {
    const waiting = latest.current.staged.filter((link) => link.info?.needsTools).map((link) => link.url)
    change(waiting, { info: undefined })
    waiting.forEach(ask)
  }, [ask, change])

  /** The videos of a list come without their qualities, because asking for each takes seconds. */
  const askQualities = useCallback(
    ({ url, info, asking }: StagedLink) => {
      if (!info?.video || info.qualities || info.needsTools || asking) return
      change([url], { asking: true })
      ask(url)
    },
    [ask, change],
  )

  const unstage = useCallback((url: string) => setStaged((all) => all.filter((link) => link.url !== url)), [])
  const clear = useCallback(() => {
    setStaged([])
    setNotice(undefined)
  }, [])

  return { staged, notice, stage, askAgain, askQualities, change, unstage, clear }
}
