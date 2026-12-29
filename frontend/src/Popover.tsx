import { type ReactNode, useId, useRef } from 'react'

interface Props {
  /** What the button shows. */
  trigger: ReactNode
  className: string
  panelClassName: string
  label?: string
  title?: string
  children: (close: () => void) => ReactNode
}

/** A button with a panel that opens next to it and closes on Escape or a click elsewhere. */
export function Popover({ trigger, className, panelClassName, label, title, children }: Props) {
  const id = useId()
  const anchor = `--anchor-${id.replace(/\W/g, '')}`
  const panel = useRef<HTMLDivElement>(null)

  const move = (step: number): void => {
    const controls = [...(panel.current?.querySelectorAll('button') ?? [])]
    const at = controls.indexOf(document.activeElement as HTMLButtonElement)
    controls.at((at + step) % controls.length)?.focus()
  }

  return (
    <>
      <button
        type="button"
        className={className}
        aria-label={label}
        title={title}
        popoverTarget={id}
        style={{ anchorName: anchor }}
      >
        {trigger}
      </button>
      <div
        ref={panel}
        id={id}
        popover="auto"
        className={`panel ${panelClassName}`}
        style={{ positionAnchor: anchor }}
        onToggle={(event) => event.newState === 'open' && panel.current?.querySelector('button')?.focus()}
        onKeyDown={(event) => {
          if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return
          if (event.target instanceof HTMLSelectElement) return
          event.preventDefault()
          move(event.key === 'ArrowDown' ? 1 : -1)
        }}
      >
        {children(() => panel.current?.hidePopover())}
      </div>
    </>
  )
}
