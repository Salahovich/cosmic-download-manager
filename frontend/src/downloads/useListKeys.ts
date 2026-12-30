import { useEffect, useRef } from 'react'

interface Keys {
  selected: ReadonlySet<string>
  /** While a dialog is open, the keys belong to it. */
  busy: boolean
  onSelectAll: () => void
  onRemove: (ids: string[]) => void
  onClear: () => void
}

/** Keys such as Delete belong to a text field, unless it is an empty one. */
const isEditing = (target: EventTarget | null): boolean =>
  (target instanceof HTMLInputElement && target.type !== 'checkbox') ||
  (target instanceof HTMLTextAreaElement && target.value !== '')

/** What the keyboard does in the list. */
export function useListKeys(keys: Keys): void {
  // The listener stays on the window, so it reads the latest selection here.
  const latest = useRef(keys)
  latest.current = keys
  useEffect(() => {
    const keyDown = (event: KeyboardEvent): void => {
      const { selected, busy, onSelectAll, onRemove, onClear } = latest.current
      if (busy || isEditing(event.target)) return
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'a') {
        event.preventDefault()
        onSelectAll()
      } else if (selected.size > 0) {
        if (event.key === 'Delete') onRemove([...selected])
        // Escape closes an open panel first.
        if (event.key === 'Escape' && !document.querySelector('.panel:popover-open')) onClear()
      }
    }
    window.addEventListener('keydown', keyDown)
    return () => window.removeEventListener('keydown', keyDown)
  }, [])
}
