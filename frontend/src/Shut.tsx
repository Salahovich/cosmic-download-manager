import { type ReactNode, useEffect, useState } from 'react'
import { MOVE } from './motion'

/** Opens and closes downwards. What is in it is only made while it can be seen. */
export function Shut({ open, children }: { open: boolean; children: () => ReactNode }) {
  const [there, setThere] = useState(open)
  if (open && !there) setThere(true)
  useEffect(() => {
    if (open) return
    const timer = setTimeout(() => setThere(false), MOVE.duration)
    return () => clearTimeout(timer)
  }, [open])
  return (
    <div className="shut" data-open={open || undefined} inert={!open}>
      {there && children()}
    </div>
  )
}

/** Opens to the left, for a field next to the button that shows it. */
export const Swipe = ({ open, children }: { open: boolean; children: ReactNode }) => (
  <div className="swipe" data-open={open || undefined} inert={!open}>
    {children}
  </div>
)
