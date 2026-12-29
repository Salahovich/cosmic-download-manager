import { X } from 'lucide-react'
import {
  createContext,
  type ReactNode,
  type Ref,
  useContext,
  useEffect,
  useImperativeHandle,
  useRef,
} from 'react'

/** What went wrong last. Dialogs show it too, because they cover the page. */
export const Problem = createContext<ReactNode>(null)

export interface DialogControl {
  close: () => void
  /** Shrinks the dialog into a point of the window, such as the row it has made. */
  closeInto: (target: DOMRect | undefined) => void
}

interface Props {
  title: string
  onClose: () => void
  className?: string
  /** False keeps a click next to the dialog from closing it. */
  dismissable?: boolean
  control?: Ref<DialogControl>
  /** Gets the function that closes the dialog with its animation. */
  children: (close: () => void) => ReactNode
}

const EASE = 'cubic-bezier(0.55, 0, 0.2, 1)'

/** Waits for the animations of the dialog and its backdrop, but not for those inside it. */
async function settle(dialog: HTMLDialogElement): Promise<void> {
  const own = dialog
    .getAnimations({ subtree: true })
    .filter(({ effect }) => effect instanceof KeyframeEffect && effect.target === dialog)
  // A hidden window does not run animations to their end.
  const enough = new Promise((resolve) => setTimeout(resolve, 600))
  await Promise.race([Promise.allSettled(own.map(({ finished }) => finished)), enough])
}

export function Dialog({ title, onClose, className, dismissable = true, control, children }: Props) {
  const ref = useRef<HTMLDialogElement>(null)
  const problem = useContext(Problem)
  useEffect(() => {
    ref.current?.showModal()
    // Left alone, the browser takes the first button, which closes the dialog.
    const first = ref.current?.querySelector<HTMLElement>('[data-focus]:not(:disabled)')
    ;(first ?? ref.current)?.focus()
  }, [])

  const leave = async (how: 'fade' | 'fly', animate?: (dialog: HTMLDialogElement) => void): Promise<void> => {
    const dialog = ref.current
    if (!dialog || dialog.dataset.closing) return
    dialog.dataset.closing = how
    animate?.(dialog)
    await settle(dialog)
    dialog.close()
  }
  const close = (): void => void leave('fade')

  const closeInto = (target: DOMRect | undefined): void => {
    if (!target || matchMedia('(prefers-reduced-motion: reduce)').matches) return close()
    void leave('fly', (dialog) => {
      const from = dialog.getBoundingClientRect()
      const x = target.x + target.width / 2 - (from.x + from.width / 2)
      const y = target.y + target.height / 2 - (from.y + from.height / 2)
      const end = `translate(${x}px, ${y}px) scale(${target.width / from.width}, ${target.height / from.height})`
      dialog.animate(
        [
          { transform: 'none', opacity: 1 },
          { opacity: 1, offset: 0.75 },
          { transform: end, opacity: 0 },
        ],
        { duration: 460, easing: EASE, fill: 'forwards' },
      )
      dialog.animate({ opacity: [1, 0] }, { duration: 420, fill: 'forwards', pseudoElement: '::backdrop' })
    })
  }

  useImperativeHandle(control, () => ({ close, closeInto }))

  return (
    <dialog
      ref={ref}
      tabIndex={-1}
      className={className}
      aria-label={title}
      onClose={onClose}
      onCancel={(event) => {
        if (event.target !== ref.current) return
        event.preventDefault()
        close()
      }}
      onMouseDown={(event) => dismissable && event.target === ref.current && close()}
    >
      <div className="dialog-body">
        <header>
          <h2>{title}</h2>
          <button type="button" className="icon-button" aria-label="Close" onClick={close}>
            <X size={16} />
          </button>
        </header>
        {problem}
        {children(close)}
      </div>
    </dialog>
  )
}
