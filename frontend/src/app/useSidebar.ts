import { useCallback, useMemo, useRef, useState } from 'react'
import { backend } from '../backend'
import { run } from '../ui/run'

/** Whether the sidebar is narrow, and the button for it. Updates right away while Go saves. */
export function useSidebar(saved = false): { narrow: boolean; toggle: () => void } {
  const [pending, setPending] = useState<boolean>()
  const turn = useRef(0)
  const narrow = pending ?? saved
  const current = useRef(narrow)
  current.current = narrow

  const toggle = useCallback(() => {
    const next = !current.current
    const id = ++turn.current
    setPending(next)
    void run(() => backend.updateSettings({ narrowSidebar: next })).finally(() => {
      if (turn.current === id) setPending(undefined)
    })
  }, [])

  return useMemo(() => ({ narrow, toggle }), [narrow, toggle])
}
