import { useEffect, useMemo, useState } from 'react'
import { type Arrangement, PLAIN } from '../downloads/arrange'
import type { Page } from '../lib/views'
import type { Section } from '../settings/SettingsPage'

/** Remembered until the window closes, because another language begins the page again. */
const KEPT = 'place'

function lastPlace(): { page: Page; section: Section } {
  const first = { page: 'all', section: 'general' } as const
  try {
    return { ...first, ...(JSON.parse(sessionStorage.getItem(KEPT) ?? '{}') as object) }
  } catch {
    return first
  }
}

/** Where in Cosmic the person is, and how the list is arranged there. */
export function usePlace() {
  const [page, setPage] = useState(() => lastPlace().page)
  const [section, setSection] = useState(() => lastPlace().section)
  const [arrangement, setArrangement] = useState<Arrangement>(PLAIN)
  useEffect(() => sessionStorage.setItem(KEPT, JSON.stringify({ page, section })), [page, section])
  const actions = useMemo(
    () => ({
      setPage,
      setSection,
      arrange: (changes: Partial<Arrangement>) => setArrangement((current) => ({ ...current, ...changes })),
      /** Goes to a list in which a certain download is not hidden. */
      showAll: (stayIn?: Page) => {
        setArrangement((current) => ({ ...PLAIN, sort: current.sort }))
        setPage((current) => (current === stayIn ? current : 'all'))
      },
    }),
    [],
  )
  return { page, section, arrangement, ...actions }
}

export type Place = ReturnType<typeof usePlace>
