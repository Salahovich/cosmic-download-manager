import { createContext, useMemo } from 'react'
import { backend } from '../backend'
import type { PartsView } from '../backend/types'
import { run } from '../ui/run'

interface Control {
  view: PartsView
  choose: (view: PartsView) => void
}

/** How every opened download shows its parts. A context, because the rows between do not care. */
export const PartsViewControl = createContext<Control>({ view: 'blocks', choose: () => {} })

export const usePartsView = (view: PartsView): Control =>
  useMemo(
    () => ({ view, choose: (partsView) => void run(() => backend.updateSettings({ partsView })) }),
    [view],
  )
