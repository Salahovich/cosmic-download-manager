import { useEffect, useState } from 'react'
import { backend } from '../backend'
import { sectionOf } from '../lib/lines'
import { run } from '../ui/run'
import type { Place } from './usePlace'

/** How long a download stays lit up after Open in Cosmic. In milliseconds. */
const REVEAL = 3000

/** Opens everything that hides a download. */
async function uncover(id: string): Promise<boolean> {
  const { downloads, groups, settings } = await backend.getState()
  const download = downloads.find((each) => each.id === id)
  if (!download) return false
  const group = groups.find((each) => each.id === download.group)
  const section = sectionOf(download, group)
  const closed = settings.closedSections.split(' ')
  await run(async () => {
    if (closed.includes(section)) {
      const closedSections = closed.filter((name) => name !== section).join(' ')
      await backend.updateSettings({ closedSections })
    }
    if (section !== 'finished' && group?.collapsed) await backend.editGroup(group.id, { collapsed: false })
  })
  return true
}

/** The download that somebody wants to see, after Open in Cosmic in a small window. */
export function useReveal({ showAll }: Place): { id: string } | undefined {
  const [revealed, setRevealed] = useState<{ id: string }>()
  useEffect(
    () =>
      backend.onReveal(async (id) => {
        if (!(await uncover(id))) return
        const shown = { id }
        showAll()
        setRevealed(shown)
        setTimeout(() => setRevealed((current) => (current === shown ? undefined : current)), REVEAL)
      }),
    [showAll],
  )
  return revealed
}
