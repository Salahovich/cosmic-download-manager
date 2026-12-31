import { ENTER, LEAVE, MOVE } from '../lib/motion'
import type { Block, Place } from './places'

/** Lets lines come in one after the other. */
export function entrance(): (place: Place, x: number, y: number) => void {
  let arrivals = 0
  return ({ element }, x, y) => {
    element.animate(
      { opacity: [0, 1], translate: [`${x}px ${y}px`, '0 0'] },
      { ...ENTER, delay: Math.min(arrivals++, 10) * 18, fill: 'backwards' },
    )
  }
}

/** The curve of MOVE. */
const ease = (time: number): number => 1 - (1 - time) ** 5

const STEPS = 20

/** Shows a line from its top on, as an edge comes down that uncovers all of its block. The opposite of `leave`. */
export function uncover({ element, height }: Place, top: number, reach: number): void {
  const frames = Array.from({ length: STEPS + 1 }, (_, step) => {
    const hidden = Math.max(0, Math.min(height + 4, top + height - reach * ease(step / STEPS)))
    // -4px keeps the row's -3px top divider line visible as soon as the row uncovers.
    return { clipPath: `inset(-4px 0 ${step === STEPS ? -4 : hidden}px)`, opacity: step / STEPS }
  })
  element.animate(frames, { duration: MOVE.duration })
}

/** React is done with these elements, so they can leave on their own. */
export function leave(
  root: HTMLElement,
  places: Place[],
  { shuts, places: all }: Block,
  reach: number,
  shift: number,
): void {
  const top = all[0]!.top
  const [frame, inner] = [document.createElement('div'), document.createElement('div')]
  frame.dataset.leaving = 'true'
  frame.inert = true
  Object.assign(frame.style, {
    position: 'absolute',
    left: '0',
    right: '0',
    top: `${top}px`,
    height: `${reach}px`,
    overflow: 'hidden',
  })
  frame.append(inner)
  for (const { element, left, top: at, width } of places) {
    Object.assign(element.style, {
      position: 'absolute',
      left: `${left}px`,
      top: `${at - top}px`,
      width: `${width}px`,
      margin: '0',
    })
    element.dataset.leaving = 'true'
    inner.append(element)
  }
  root.append(frame)
  let last: Animation
  if (shuts) {
    // The frame closes from below, together with what moves up, while its content stays in place.
    frame.animate(
      { transform: [`translateY(${shift}px)`, `translateY(${-reach}px)`] },
      { ...MOVE, fill: 'forwards' },
    )
    last = inner.animate({ transform: ['none', `translateY(${reach}px)`] }, { ...MOVE, fill: 'forwards' })
    frame.animate({ opacity: [1, 0] }, { ...MOVE, easing: 'linear', fill: 'forwards' })
  } else {
    frame.style.transform = `translateY(${shift}px)`
    last = inner.animate({ opacity: [1, 0] }, { ...LEAVE, fill: 'forwards' })
    for (const { element } of places) element.animate({ scale: [1, 0.95] }, { ...LEAVE, fill: 'forwards' })
  }
  // A hidden window does not run animations to their end.
  const end = (): void => frame.remove()
  last.finished.then(end, end)
  setTimeout(end, 600)
}
