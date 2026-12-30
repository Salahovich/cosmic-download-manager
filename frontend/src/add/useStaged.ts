import { useCallback, useEffect, useRef, useState } from 'react'
import { backend } from '../backend'
import type { BrowserLink, SiteFiles } from '../backend/types'
import { isSameLink, nameFromLink } from '../lib/links'
import { answer, MOST_ASKED, type StagedLink, stagedLink, swapTorrent, takeFiles } from './staged'
import { complain } from '../ui/Toast'
import { t } from '../lib/lang'

const stagedFrom = ({ url, name, info, asked }: BrowserLink): StagedLink[] => {
  const link = stagedLink(url, nameFromLink(url), name)
  if (asked) {
    const { folder, quality, group, skip } = asked
    link.own = { ...(folder && { folder }), ...(quality && { quality }) }
    Object.assign(link, { asked, skip, list: group || undefined })
  }
  const links = [link]
  return info ? answer(links, url, info) : links
}

/**
 * The links in the dialog. "has" tells whether a link is in the list of
 * downloads already. The first link is there from the beginning.
 */
export function useStaged(has: (url: string) => boolean, first?: BrowserLink) {
  const [staged, setStaged] = useState<StagedLink[]>(() => (first ? stagedFrom(first) : []))
  /** Something to know about a list that was too long. */
  const [notice, setNotice] = useState<string>()
  const latest = useRef({ staged, has })
  latest.current = { staged, has }

  const change = useCallback((urls: string[], changes: Partial<StagedLink>) => {
    const these = new Set(urls)
    setStaged((all) => all.map((link) => (these.has(link.url) ? { ...link, ...changes } : link)))
  }, [])

  const ask = useCallback(
    (url: string) => {
      backend.inspect(url).then(
        (info) => {
          setStaged((all) => answer(all, url, info, latest.current.has))
          const count = info.entries?.length ?? 0
          if (info.total && info.total > count && count > 0) {
            setNotice(t('This list has {0} videos. These are the first {1}.', info.total, count))
          }
        },
        (reason: Error) => change([url], { problem: reason.message, asking: false }),
      )
    },
    [change],
  )

  const begin = useRef(first)
  useEffect(() => {
    if (begin.current && !begin.current.info) ask(begin.current.url)
  }, [ask])

  const stage = useCallback(
    (links: (string | BrowserLink)[]) => {
      const given = new Map<string, BrowserLink>(
        links.map((link) => (typeof link === 'string' ? [link, { url: link, name: '' }] : [link.url, link])),
      )
      const urls = [...given.keys()]
      const known = latest.current.staged.map((link) => link.url)
      const fresh = urls.filter(
        (url, at) => ![...known, ...urls.slice(0, at)].some((other) => isSameLink(other, url)),
      )
      setStaged((all) => [
        ...all,
        ...fresh
          .filter((url) => !all.some((link) => isSameLink(link.url, url)))
          .flatMap((url) => stagedFrom(given.get(url)!)),
      ])
      fresh.filter((url) => !given.get(url)!.info).forEach(ask)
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

  const lookInside = useCallback(
    (url: string) => {
      change([url], { looking: true })
      backend.lookInside(url).then(
        (files) =>
          setStaged((all) =>
            all.map((link) =>
              link.url === url ? { ...link, looking: false, info: { ...link.info!, files } } : link,
            ),
          ),
        (reason: Error) => {
          change([url], { looking: false })
          complain(reason.message)
        },
      )
    },
    [change],
  )

  /** Lets the person choose from the files of a page. */
  const take = useCallback((url: string, found: Pick<SiteFiles, 'title' | 'files'>) => {
    setStaged((all) => takeFiles(all, url, found, latest.current.has))
    // Many answers come at nearly the same time, and are shown together.
    let news: ((all: StagedLink[]) => StagedLink[])[] = []
    const tell = (step: (all: StagedLink[]) => StagedLink[]): void => {
      if (news.push(step) > 1) return
      setTimeout(() => {
        const steps = news
        news = []
        setStaged((all) => steps.reduce((now, step) => step(now), all))
      }, 200)
    }
    for (const { url } of found.files.slice(0, MOST_ASKED)) {
      backend.inspect(url).then(
        (info) => tell((all) => answer(all, url, info, latest.current.has)),
        (reason: Error) =>
          tell((all) =>
            all.map((link) =>
              link.url === url ? { ...link, problem: reason.message, asking: false } : link,
            ),
          ),
      )
    }
  }, [])

  const swap = useCallback((url: string) => setStaged((all) => swapTorrent(all, url)), [])
  const unstage = useCallback((url: string) => setStaged((all) => all.filter((link) => link.url !== url)), [])
  const clear = useCallback(() => {
    setStaged([])
    setNotice(undefined)
  }, [])

  return { staged, notice, stage, askAgain, askQualities, lookInside, take, swap, change, unstage, clear }
}
