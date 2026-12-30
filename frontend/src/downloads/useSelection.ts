import { useCallback, useMemo, useRef, useState } from 'react'

/** Which rows are selected. Only rows that can be seen count, so hidden ones are never acted on. */
export function useSelection(shown: string[]) {
  const [ids, setIds] = useState<ReadonlySet<string>>(new Set())
  const last = useRef<string>(undefined)
  const latest = useRef(shown)
  latest.current = shown

  const selected = useMemo(() => new Set(shown.filter((id) => ids.has(id))), [shown, ids])

  /** With range, takes everything between the last row that was clicked and this one. */
  const toggle = useCallback((id: string, range = false) => {
    const from = range && last.current ? latest.current.indexOf(last.current) : -1
    const to = latest.current.indexOf(id)
    last.current = id
    setIds((current) => {
      const next = new Set(current)
      if (from >= 0) {
        for (const each of latest.current.slice(Math.min(from, to), Math.max(from, to) + 1)) next.add(each)
      } else if (!next.delete(id)) {
        next.add(id)
      }
      return next
    })
  }, [])

  /** For a group: all of its downloads, or none. */
  const selectMany = useCallback((many: string[], on: boolean) => {
    setIds((current) => {
      const next = new Set(current)
      for (const id of many) {
        if (on) next.add(id)
        else next.delete(id)
      }
      return next
    })
  }, [])

  const selectAll = useCallback(() => setIds(new Set(latest.current)), [])
  const clear = useCallback(() => {
    last.current = undefined
    setIds(new Set())
  }, [])

  return { selected, toggle, selectMany, selectAll, clear }
}
