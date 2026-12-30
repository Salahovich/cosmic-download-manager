import { Clipboard } from '@wailsio/runtime'
import { useEffect, useRef, useState } from 'react'
import type { AppState } from '../backend/types'
import { inDesktop } from '../lib/desktop'
import { findLinks, isSameLink } from '../lib/links'

/** Looks at the clipboard when the window comes to the front, and offers a new link once. */
export function useCopiedLink(state: AppState | undefined) {
  const [link, setLink] = useState<string>()
  const seen = useRef(new Set<string>())
  const latest = useRef(state)
  latest.current = state

  useEffect(() => {
    if (!inDesktop) return
    const look = async (): Promise<void> => {
      if (!latest.current?.settings.offerCopiedLinks) return
      const copied = findLinks(await Clipboard.Text())
      const known = latest.current.downloads.some(({ url }) => copied[0] && isSameLink(url, copied[0]))
      if (copied.length !== 1 || seen.current.has(copied[0]!) || known) return
      seen.current.add(copied[0]!)
      setLink(copied[0])
    }
    const onFocus = (): void => void look().catch(() => undefined)
    window.addEventListener('focus', onFocus)
    return () => window.removeEventListener('focus', onFocus)
  }, [])

  return { link, dismiss: () => setLink(undefined) }
}
