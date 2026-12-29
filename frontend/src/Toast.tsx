import { Check } from 'lucide-react'
import { useEffect, useState } from 'react'

let show: ((text: string) => void) | undefined

/** Says for a moment that something worked which cannot be seen otherwise. */
export const say = (text: string): void => show?.(text)

export const copy = async (text: string, what: string): Promise<void> => {
  await navigator.clipboard.writeText(text)
  say(`${what} copied`)
}

/** Where `say` puts its messages. The app has one of these. */
export function Toast() {
  const [message, setMessage] = useState<{ text: string; key: number }>()
  const [gone, setGone] = useState(false)

  useEffect(() => {
    show = (text) => {
      setGone(false)
      setMessage((last) => ({ text, key: (last?.key ?? 0) + 1 }))
    }
    return () => void (show = undefined)
  }, [])

  useEffect(() => {
    if (!message) return
    const timer = setTimeout(() => setGone(true), 2000)
    return () => clearTimeout(timer)
  }, [message])

  return (
    <div className="toast-place" role="status">
      {message && (
        <span key={message.key} className="toast" data-gone={gone || undefined}>
          <Check size={15} aria-hidden /> {message.text}
        </span>
      )}
    </div>
  )
}
