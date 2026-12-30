import { useMemo, useState } from 'react'
import { type Arrangement, PLAIN } from '../downloads/arrange'
import type { Page } from '../lib/views'
import type { Section } from '../settings/SettingsPage'

/** Where in Cosmic the person is, and how the list is arranged there. */
export function usePlace() {
  const [page, setPage] = useState<Page>('all')
  const [section, setSection] = useState<Section>('general')
  const [arrangement, setArrangement] = useState<Arrangement>(PLAIN)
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
