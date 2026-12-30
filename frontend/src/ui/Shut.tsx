import { type ReactNode, useEffect, useState } from 'react'
import { MOVE } from '../lib/motion'

interface Props {
  open: boolean
  className?: string
  children: () => ReactNode
}

/** Opens and closes downwards. What is in it is only made while it can be seen. */
export function Shut({ open, className = '', children }: Props) {
  const [there, setThere] = useState(open)
  if (open && !there) setThere(true)
  useEffect(() => {
    if (open) return
    const timer = setTimeout(() => setThere(false), MOVE.duration)
    return () => clearTimeout(timer)
  }, [open])
  return (
    <div className={`shut ${className}`} data-open={open || undefined} inert={!open}>
      {there && children()}
    </div>
  )
}
