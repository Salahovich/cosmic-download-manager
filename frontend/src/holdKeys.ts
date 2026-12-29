/** Somebody who is typing pauses longer than this before they mean something else. In milliseconds. */
const PAUSE = 600

/**
 * Ignores the keyboard until there is a pause. When a browser brings the window to
 * the front, the next keys were still meant for the browser, and must not press Download.
 */
export function holdKeys(): void {
  const wait = (): number => window.setTimeout(() => window.removeEventListener('keydown', hold, true), PAUSE)
  const hold = (event: KeyboardEvent): void => {
    event.preventDefault()
    event.stopPropagation()
    clearTimeout(timer)
    timer = wait()
  }
  window.addEventListener('keydown', hold, true)
  let timer = wait()
}
