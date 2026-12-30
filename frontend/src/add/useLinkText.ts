import { type ChangeEvent, type ClipboardEvent, type KeyboardEvent, useRef, useState } from 'react'
import { findLinks } from '../lib/links'
import { complain, forgive } from '../ui/Toast'
import { t } from '../lib/lang'

export const NOT_A_LINK = t('That is not a link. Links start with http://, https:// or magnet:.')

/**
 * The field for links, which takes them as soon as they are pasted.
 *
 * @param first whether there is no link in the form yet, so that the field is all there is.
 */
export function useLinkText(first: boolean, onStage: (links: string[]) => void) {
  const [text, setText] = useState('')
  const [badText, setBadText] = useState(false)
  /** The person asked for the box for one more link. */
  const [adding, setAdding] = useState(false)
  const linkBox = useRef<HTMLInputElement>(null)

  const write = (value: string): void => {
    setText(value)
    setBadText(false)
  }
  const setLinking = (open: boolean): void => {
    write('')
    if (!open) linkBox.current?.blur()
    setAdding(open)
  }

  const stageText = (value = text): boolean => {
    const links = findLinks(value)
    if (links.length === 0) {
      setBadText(true)
      if (!first) complain(NOT_A_LINK)
      return false
    }
    if (badText) forgive()
    onStage(links)
    setLinking(false)
    return true
  }

  const paste = (event: ClipboardEvent): void => {
    const pasted = event.clipboardData.getData('text')
    if (findLinks(pasted).length === 0) return
    event.preventDefault()
    stageText(pasted)
  }

  const keyDown = (event: KeyboardEvent<HTMLInputElement>): void => {
    if (event.key === 'Escape' && !first) {
      // Closes only the box, not the dialog.
      event.preventDefault()
      setLinking(false)
      return
    }
    if (event.key !== 'Enter' || event.nativeEvent.isComposing) return
    event.preventDefault()
    if (text.trim()) stageText()
  }

  /** For the field of the first links, and for the one of more links. */
  const field = {
    ref: linkBox,
    value: text,
    'aria-invalid': badText || undefined,
    onChange: (event: ChangeEvent<HTMLInputElement>) => write(event.target.value),
    onPaste: paste,
    onKeyDown: keyDown,
  }

  return { text, badText, adding, setAdding, setLinking, stageText, field }
}
