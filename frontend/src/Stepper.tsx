import { Minus, Plus } from 'lucide-react'
import { type InputHTMLAttributes, type ReactNode, useEffect, useRef } from 'react'

interface Props extends InputHTMLAttributes<HTMLInputElement> {
  /** What the two buttons do. */
  less: string
  more: string
  /** Undefined when there is nothing further. */
  onLess?: () => void
  onMore?: () => void
}

/** Before a button that is held down repeats, and between two repeats. In milliseconds. */
const [HOLD, REPEAT] = [400, 90]

/** A field with a button on each side that goes one step down or up. */
export function Stepper({ less, more, onLess, onMore, ...input }: Props) {
  return (
    <div className="box stepper" data-problem={input['aria-invalid'] ? true : undefined}>
      <Step label={less} onStep={onLess}>
        <Minus size={14} />
      </Step>
      <input {...input} />
      <Step label={more} onStep={onMore}>
        <Plus size={14} />
      </Step>
    </div>
  )
}

function Step({ label, onStep, children }: { label: string; onStep?: () => void; children: ReactNode }) {
  const step = useRef(onStep)
  step.current = onStep
  const timer = useRef<number>(undefined)
  /** The click at the end of a long press is not another step. */
  const held = useRef(false)
  const stop = (): void => clearTimeout(timer.current)
  useEffect(() => stop, [])
  const repeat = (): void => {
    held.current = true
    if (!step.current) return
    step.current()
    timer.current = window.setTimeout(repeat, REPEAT)
  }
  return (
    <button
      type="button"
      className="icon-button"
      aria-label={label}
      title={label}
      disabled={!onStep}
      onPointerDown={(event) => {
        held.current = false
        stop()
        if (event.button === 0) timer.current = window.setTimeout(repeat, HOLD)
      }}
      onPointerUp={stop}
      onPointerLeave={stop}
      onPointerCancel={stop}
      onClick={() => {
        if (!held.current) onStep?.()
        held.current = false
      }}
    >
      {children}
    </button>
  )
}
