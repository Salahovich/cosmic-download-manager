import { Search, X } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { flushSync } from 'react-dom'
import { SwipeField } from '../ui/SwipeField'
import { t } from '../lib/lang'

/** The search of the list, which also opens with Ctrl+F. */
export function SearchField({ value, onChange }: { value: string; onChange: (value: string) => void }) {
  /** It also stays open while there is something in it. */
  const [searching, setSearching] = useState(false)
  const box = useRef<HTMLInputElement>(null)
  useEffect(() => {
    const keyDown = (event: KeyboardEvent): void => {
      if (!(event.ctrlKey || event.metaKey) || event.key.toLowerCase() !== 'f') return
      event.preventDefault()
      flushSync(() => setSearching(true))
      box.current?.focus()
    }
    window.addEventListener('keydown', keyDown)
    return () => window.removeEventListener('keydown', keyDown)
  }, [])
  return (
    <SwipeField
      ref={box}
      className="search"
      label={t('Search downloads')}
      action={t('Search')}
      hint={t('Search (Ctrl+F)')}
      icon={<Search size={16} />}
      open={searching || value !== ''}
      onOpen={(open) => {
        setSearching(open)
        if (!open) onChange('')
      }}
      type="search"
      placeholder={t('Search')}
      value={value}
      onChange={(event) => onChange(event.target.value)}
      onKeyDown={(event) => {
        if (event.key !== 'Escape') return
        onChange('')
        event.currentTarget.blur()
      }}
      // Not when the whole window loses the focus.
      onBlur={() => document.hasFocus() && setSearching(false)}
    >
      {value && (
        <button
          type="button"
          className="icon-button"
          aria-label={t('Clear search')}
          onMouseDown={(event) => event.preventDefault()}
          onClick={() => {
            setSearching(true)
            onChange('')
            box.current?.focus()
          }}
        >
          <X size={14} />
        </button>
      )}
    </SwipeField>
  )
}
