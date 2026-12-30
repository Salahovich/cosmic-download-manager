import { useEffect, useState } from 'react'
import { readTorrents } from '../add/torrentFile'
import type { BrowserLink } from '../backend/types'
import { findLinks } from '../lib/links'
import { complain } from '../ui/Toast'
import { t } from '../lib/lang'

const isTyping = (target: EventTarget | null): boolean =>
  target instanceof HTMLElement && target.matches('input:not([type=checkbox]), textarea')

const carriesLink = (event: DragEvent): boolean =>
  event.dataTransfer?.types.some((type) => ['text/uri-list', 'text/plain', 'Files'].includes(type)) ?? false

/** Takes links and .torrent files that are dropped on the window or pasted. Returns whether something is above it. */
export function useDroppedLinks(receive: (links: (string | BrowserLink)[]) => void): boolean {
  const [dropping, setDropping] = useState(false)
  useEffect(() => {
    let depth = 0
    const enter = (event: DragEvent): void => {
      if (carriesLink(event) && depth++ === 0) setDropping(true)
    }
    const leave = (event: DragEvent): void => {
      if (carriesLink(event) && --depth <= 0) {
        depth = 0
        setDropping(false)
      }
    }
    const over = (event: DragEvent): void => {
      event.preventDefault()
      // The runtime of the window would refuse files.
      if (event.dataTransfer) event.dataTransfer.dropEffect = 'copy'
    }
    const drop = (event: DragEvent): void => {
      event.preventDefault()
      depth = 0
      setDropping(false)
      const data = event.dataTransfer
      const links = findLinks(data?.getData('text/uri-list') || data?.getData('text/plain') || '')
      const files = [...(data?.files ?? [])]
      if (links.length) receive(links)
      else if (files.length) readTorrents(files).then(receive, (reason: Error) => complain(reason.message))
      else complain(t('There was no link in what you dropped.'))
    }
    const paste = (event: ClipboardEvent): void => {
      if (isTyping(event.target)) return
      const links = findLinks(event.clipboardData?.getData('text') ?? '')
      if (links.length) receive(links)
    }
    const listeners = { dragenter: enter, dragleave: leave, dragover: over, drop, paste }
    for (const [type, listener] of Object.entries(listeners)) {
      window.addEventListener(type, listener as EventListener)
    }
    return () => {
      for (const [type, listener] of Object.entries(listeners)) {
        window.removeEventListener(type, listener as EventListener)
      }
    }
  }, [receive])
  return dropping
}
