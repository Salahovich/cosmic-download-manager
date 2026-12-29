import { type RefObject, useLayoutEffect, useRef } from 'react'
import { ENTER, LEAVE, MOVE, still } from './motion'

interface Point {
  x: number
  y: number
}

interface Place {
  element: HTMLElement
  left: number
  top: number
  width: number
  height: number
  /** The middle of its file icon, and how wide that is. */
  icon?: Point & { size: number }
}

/** What the list looks like as a whole. */
export interface Scene {
  layout: string
  page: number
  view: string
  /** Another one for every search, filter or order. */
  arrangement: object
}

/** Measured without the animations that may be running. */
function placeOf(element: HTMLElement): Place {
  const { offsetLeft: left, offsetTop: top, offsetWidth: width, offsetHeight: height } = element
  const icon = element.querySelector<HTMLElement>('[data-icon]')
  if (!icon) return { element, left, top, width, height }
  let [x, y] = [icon.offsetWidth / 2, icon.offsetHeight / 2]
  for (
    let at: Element | null = icon;
    at instanceof HTMLElement && at !== element.offsetParent;
    at = at.offsetParent
  ) {
    x += at.offsetLeft
    y += at.offsetTop
  }
  return { element, left, top, width, height, icon: { x, y, size: icon.offsetWidth } }
}

/**
 * Moves what stays in a list to its new place, and fades in and out what comes
 * and goes. The children need a data-id.
 *
 * @param order changes whenever children move, come or go.
 */
export function useListMotion(list: RefObject<HTMLElement | null>, order: string, scene: Scene): void {
  const before = useRef({ order: '', scene, places: new Map<string, Place>() })
  const watched = useRef<{ root: HTMLElement; stop: () => void }>(undefined)

  useLayoutEffect(() => {
    const root = list.current
    const last = before.current
    // Places also change without the list, for example with the size of the window.
    if (watched.current?.root !== root) {
      watched.current?.stop()
      watched.current = root
        ? { root, stop: watch(root, () => (before.current.places = placesIn(root))) }
        : undefined
    }
    const { layout, page, view, arrangement } = scene
    const same = last.scene.layout === layout && last.scene.page === page && last.scene.view === view
    if (last.order === order && same) {
      last.scene = scene
      return
    }
    const places = root ? placesIn(root) : new Map<string, Place>()
    before.current = { order, scene, places }
    if (!root || last.places.size === 0 || still.matches) return

    if (last.scene.view !== view) {
      root.animate({ opacity: [0, 1], transform: ['translateY(8px)', 'none'] }, ENTER)
      return
    }

    const { scrollTop, clientHeight } = root.closest('.list') ?? { scrollTop: 0, clientHeight: innerHeight }
    const visible = ({ top, height }: Place): boolean =>
      top + height > scrollTop - 80 && top < scrollTop + clientHeight + 80

    if (last.scene.layout !== layout) {
      for (const [id, place] of places) {
        if (!visible(place)) continue
        const from = last.places.get(id)?.icon
        const { icon, element } = place
        const fresh = from && icon ? element.querySelectorAll(AROUND_ICON) : [element]
        for (const part of fresh)
          part.animate({ opacity: [0, 1] }, { ...ENTER, delay: 60, fill: 'backwards' })
        // The icons fly from their rows to their cards, and back.
        if (!from || !icon) continue
        element.querySelector('[data-icon]')!.animate(
          {
            transform: [
              `translate(${from.x - icon.x}px, ${from.y - icon.y}px) scale(${from.size / icon.size})`,
              'none',
            ],
          },
          { ...MOVE, duration: 400 },
        )
      }
      return
    }

    let arrivals = 0
    const enter = ({ element }: Place, x: number, y: number, delay = Math.min(arrivals++, 10) * 18): void => {
      element.animate(
        { opacity: [0, 1], translate: [`${x}px ${y}px`, '0 0'] },
        { ...ENTER, delay, fill: 'backwards' },
      )
    }

    if (last.scene.page !== page) {
      // The next page comes from the right, the one before from the left.
      const from = page > last.scene.page ? 28 : -28
      for (const place of places.values()) if (visible(place)) enter(place, from, 0)
      return
    }

    if (last.scene.arrangement !== arrangement) {
      // Everything can cross everything here, so each one only hints at where it came from.
      for (const [id, place] of places) {
        if (!visible(place)) continue
        const old = last.places.get(id)
        const [x, y] = old ? [old.left - place.left, old.top - place.top] : [0, 0]
        if (old && !x && !y) continue
        const way = Math.min(1, 24 / (Math.hypot(x, y) || 24))
        place.element.animate(
          {
            opacity: [old ? 0.25 : 0, 1],
            transform: [old ? `translate(${x * way}px, ${y * way}px)` : 'translateY(8px)', 'none'],
          },
          ENTER,
        )
      }
      return
    }

    for (const [id, place] of places) {
      const old = last.places.get(id)
      if (!old || !(visible(place) || visible(old))) continue
      const [x, y] = [old.left - place.left, old.top - place.top]
      if (!x && !y) continue
      // Added to a move that is still going on, so that a second change does not make it jump.
      place.element.animate(
        { transform: [`translate(${x}px, ${y}px)`, 'translate(0, 0)'] },
        { ...MOVE, composite: 'add' },
      )
    }

    for (const block of blocksOf(places, last.places)) {
      const top = block.places[0]!.top
      for (const place of block.places) {
        // New downloads have an entrance of their own.
        if (!visible(place) || place.element.dataset.arrival) continue
        // Each one waits until what makes room for it has passed.
        const part = Math.min(1, (place.top + place.height - top) / block.height)
        enter(place, 0, -10, block.shuts ? MOVE.duration * Math.min(0.5, 1 - (1 - part) ** 0.25) : undefined)
      }
    }

    for (const block of blocksOf(last.places, places)) {
      const seen = block.places.filter((old) => visible(old) && !old.element.isConnected)
      if (seen.length) leave(root, seen, block)
    }
  })
}

function placesIn(root: HTMLElement): Map<string, Place> {
  const places = new Map<string, Place>()
  for (const child of root.children as Iterable<HTMLElement>) {
    if (child.dataset.id && !child.dataset.leaving) places.set(child.dataset.id, placeOf(child))
  }
  return places
}

/** Runs when an element has another size and has settled. */
function watch(element: HTMLElement, run: () => void): () => void {
  let timer: ReturnType<typeof setTimeout>
  const observer = new ResizeObserver(() => {
    clearTimeout(timer)
    timer = setTimeout(run, 80)
  })
  observer.observe(element)
  return () => {
    clearTimeout(timer)
    observer.disconnect()
  }
}

/** What fades in around an icon that is there already. */
const AROUND_ICON =
  '.ring > :not([data-icon]), .card-name, .card-note, .row-title, .row-side, .row-actions, .progress, .row-failure, .row-details'

interface Block {
  places: Place[]
  height: number
  /** Whether what is below moves by just this height, and so covers or uncovers all of it. */
  shuts: boolean
}

/** Neighbours in one list that are missing in the other one. */
function blocksOf(list: Map<string, Place>, other: Map<string, Place>): Block[] {
  const blocks: Block[] = []
  let places: Place[] = []
  const end = (next?: Place, moved?: Place): void => {
    if (!places.length) return
    const { top } = places[0]!
    const height = next ? next.top - top : places.at(-1)!.top + places.at(-1)!.height - top
    blocks.push({ places, height, shuts: Boolean(moved && height > 0 && Math.abs(moved.top - top) < 24) })
    places = []
  }
  for (const [id, place] of list) {
    if (other.has(id)) end(place, other.get(id))
    else places.push(place)
  }
  end()
  return blocks
}

/** React is done with these elements, so they can leave on their own. */
function leave(root: HTMLElement, places: Place[], { shuts, places: all, height }: Block): void {
  const top = all[0]!.top
  const [frame, inner] = [document.createElement('div'), document.createElement('div')]
  frame.dataset.leaving = 'true'
  frame.inert = true
  Object.assign(frame.style, {
    position: 'absolute',
    left: '0',
    right: '0',
    top: `${top}px`,
    height: `${height}px`,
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
    frame.style.overflow = 'hidden'
    frame.animate({ transform: ['none', `translateY(${-height}px)`] }, { ...MOVE, fill: 'forwards' })
    last = inner.animate({ transform: ['none', `translateY(${height}px)`] }, { ...MOVE, fill: 'forwards' })
    frame.animate({ opacity: [1, 0] }, { ...MOVE, easing: 'linear', fill: 'forwards' })
  } else {
    last = inner.animate({ opacity: [1, 0] }, { ...LEAVE, fill: 'forwards' })
    for (const { element } of places) element.animate({ scale: [1, 0.95] }, { ...LEAVE, fill: 'forwards' })
  }
  // A hidden window does not run animations to their end.
  const end = (): void => frame.remove()
  last.finished.then(end, end)
  setTimeout(end, 600)
}
