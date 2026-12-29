import { useCallback, useRef, useState } from 'react'
import { backend } from './backend'
import { nameFromLink } from './links'
import { answer, type StagedLink } from './staged'

export function useStaged(onMessage: (message: string) => void) {
  const [staged, setStaged] = useState<StagedLink[]>([])
  const latest = useRef(staged)
  latest.current = staged

  const ask = useCallback(
    (url: string) => {
      backend.inspect(url).then(
        (info) => {
          setStaged((all) => answer(all, url, info))
          const count = info.entries?.length ?? 0
          if (count && info.total && info.total > count) {
            onMessage(`This list has ${info.total} videos. Cosmic added the first ${count}.`)
          }
        },
        (reason: Error) =>
          setStaged((all) => all.map((link) => (link.url === url ? { ...link, problem: reason.message } : link))),
      )
    },
    [onMessage],
  )

  const stage = useCallback(
    (urls: string[]) => {
      setStaged((current) => {
        const known = new Set(current.map((link) => link.url))
        const fresh = urls.filter((url) => !known.has(url))
        return [...current, ...fresh.map((url) => ({ url, name: nameFromLink(url), renamed: false }))]
      })
      urls.forEach(ask)
    },
    [ask],
  )

  /** For links that could not be read without the video tools. */
  const askAgain = useCallback(() => {
    const waiting = latest.current.filter((link) => link.info?.needsTools).map((link) => link.url)
    if (waiting.length === 0) return
    setStaged((all) => all.map((link) => (waiting.includes(link.url) ? { ...link, info: undefined } : link)))
    waiting.forEach(ask)
  }, [ask])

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

  return { staged, stage, askAgain, rename, unstage, clear }
}
