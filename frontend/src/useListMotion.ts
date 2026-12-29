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
  const before = useRef({ order: '', scene, places: new Map<string, Place>(), scroll: 0 })
  const watched = useRef<{ root: HTMLElement; stop: () => void }>(undefined)

  useLayoutEffect(() => {
    const root = list.current
    const last = before.current
    // Places also change without the list, for example with the size of the window.
    if (watched.current?.root !== root) {
      watched.current?.stop()
      watched.current = root
        ? {
            root,
            stop: watch(
              root,
              () => (before.current.places = placesIn(root)),
              (scroll) => (before.current.scroll = scroll),
            ),
          }
        : undefined
    }
    const { layout, page, view, arrangement } = scene
    const same = last.scene.layout === layout && last.scene.page === page && last.scene.view === view
    if (last.order === order && same) {
      last.scene = scene
      return
    }
    const places = root ? placesIn(root) : new Map<string, Place>()
    const frame = root?.closest('.list')
    if (frame && last.scene.layout !== layout && last.scene.view === view) keepPlace(frame, last, places)
    before.current = { order, scene, places, scroll: frame?.scrollTop ?? 0 }
    if (!root || last.places.size === 0 || still.matches) return

    if (last.scene.view !== view) {
      root.animate({ opacity: [0, 1], transform: ['translateY(8px)', 'none'] }, ENTER)
      return
    }

    const { scrollTop, clientHeight, scrollHeight } = frame ?? {
      scrollTop: 0,
      clientHeight: innerHeight,
      scrollHeight: 0,
    }
    const visible = ({ top, height }: Place): boolean =>
      top + height > scrollTop - 80 && top < scrollTop + clientHeight + 80

    if (last.scene.layout !== layout) {
      const scrolled = scrollTop - last.scroll
      const wasVisible = ({ top, height }: Place): boolean =>
        top + height > last.scroll && top < last.scroll + clientHeight
      for (const [id, place] of places) {
        if (!visible(place)) continue
        const old = last.places.get(id)
        const { icon, element } = place
        // A heading looks the same in both, so it only goes to its new place.
        if (old?.element === element && wasVisible(old)) {
          const y = old.top + scrolled - place.top
          if (y) element.animate({ transform: [`translateY(${y}px)`, 'none'] }, MOVE)
          continue
        }
        const from = old?.icon && { ...old.icon, y: old.icon.y + scrolled }
        const fresh = from && icon ? element.querySelectorAll(AROUND_ICON) : [element]
        // Only the start is given, because some of these stay invisible, such as the ring of a finished file.
        for (const part of fresh)
          part.animate([{ opacity: 0, offset: 0 }], { ...ENTER, delay: 110, fill: 'backwards' })
        // The line below a group is there in both, so it stays.
        const lined = !element.dataset.grouped && element.previousElementSibling?.matches(AROUND_GROUP)
        for (const pseudoElement of lined ? ['::before'] : ['::before', '::after'])
          element.animate([{ opacity: 0, offset: 0 }], {
            ...ENTER,
            delay: 110,
            fill: 'backwards',
            pseudoElement,
          })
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

    // A list that became short cannot stay scrolled as far as it was.
    const pulled = scrollTop < last.scroll && scrollTop >= scrollHeight - clientHeight - 1
    const shift = pulled ? scrollTop - last.scroll : 0
    const reachOf = ({ places: [first], height }: Block, by = 0): number =>
      Math.max(1, Math.min(height, scrollTop + clientHeight - first!.top - by))
    const opening = blocksOf(places, last.places)
    const closing = blocksOf(last.places, places)
    // What moves in or out of sight goes as far as the edge that it follows, however long the block is.
    const reach = Math.min(
      ...opening.filter(({ shuts }) => shuts).map((block) => reachOf(block)),
      ...closing.filter(({ shuts }) => shuts).map((block) => reachOf(block, shift)),
    )

    for (const [id, place] of places) {
      const old = last.places.get(id)
      if (!old || !(visible(place) || visible(old))) continue
      const x = old.left - place.left
      let y = old.top + shift - place.top
      if (!x && !y) continue
      let end = 0
      if (Math.abs(y) > reach + Math.abs(shift)) {
        const far = Math.sign(y) * reach
        if (visible(place)) y = far
        else end = y - far
      }
      // Added to a move that is still going on, so that a second change does not make it jump.
      place.element.animate(
        { transform: [`translate(${x}px, ${y}px)`, `translate(0, ${end}px)`] },
        { ...MOVE, composite: 'add' },
      )
    }

    for (const block of opening) {
      for (const place of block.places) {
        // New downloads have an entrance of their own.
        if (!visible(place) || place.element.dataset.arrival) continue
        if (block.shuts) uncover(place, place.top - block.places[0]!.top, reachOf(block))
        else enter(place, 0, -10)
      }
    }

    for (const block of closing) {
      const seen = block.places.filter(
        (old) => visible({ ...old, top: old.top + shift }) && !old.element.isConnected,
      )
      if (seen.length) leave(root, seen, block, reachOf(block, shift), shift)
    }
  })
}

/** What was at the top of the list stays there, although everything has another height now. */
function keepPlace(
  frame: Element,
  last: { places: Map<string, Place>; scroll: number },
  places: Map<string, Place>,
): void {
  if (!last.scroll) return
  for (const [id, old] of last.places) {
    const place = places.get(id)
    if (!place || old.top + old.height <= last.scroll) continue
    frame.scrollTop = last.scroll + place.top - old.top
    return
  }
}

function placesIn(root: HTMLElement): Map<string, Place> {
  const places = new Map<string, Place>()
  for (const child of root.children as Iterable<HTMLElement>) {
    if (child.dataset.id && !child.dataset.leaving) places.set(child.dataset.id, placeOf(child))
  }
  return places
}

/** The curve of MOVE. */
const ease = (time: number): number => 1 - (1 - time) ** 5
const STEPS = 20

/** Shows a line from its top on, as an edge comes down that uncovers all of its block. The opposite of `leave`. */
function uncover({ element, height }: Place, top: number, reach: number): void {
  const frames = Array.from({ length: STEPS + 1 }, (_, step) => {
    const hidden = Math.max(0, Math.min(height + 4, top + height - reach * ease(step / STEPS)))
    return { clipPath: `inset(-2px 0 ${step === STEPS ? -2 : hidden}px)`, opacity: step / STEPS }
  })
  element.animate(frames, { duration: MOVE.duration })
}

/** Runs `resized` when the element has another size and has settled, and tells how far its list is scrolled. */
function watch(element: HTMLElement, resized: () => void, scrolled: (top: number) => void): () => void {
  const list = element.closest('.list')
  const scroll = (): void => scrolled(list!.scrollTop)
  list?.addEventListener('scroll', scroll, { passive: true })
  let timer: ReturnType<typeof setTimeout>
  const observer = new ResizeObserver(() => {
    clearTimeout(timer)
    timer = setTimeout(resized, 80)
  })
  observer.observe(element)
  return () => {
    clearTimeout(timer)
    observer.disconnect()
    list?.removeEventListener('scroll', scroll)
  }
}

const AROUND_GROUP = '.group, [data-grouped]'

/** What fades in around an icon that is there already. */
const AROUND_ICON =
  '.ring > :not([data-icon]), .card-name, .card-note, .row-title, .row-side, .row-actions, .progress, .row-failure, .row-details'

interface Block {
  places: Place[]
  height: number
  /** Whether it is at the end, or what is below moves by just this height, and so covers or uncovers all of it. */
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
    const shuts = height > 0 && (!moved || Math.abs(moved.top - top) < 24)
    blocks.push({ places, height, shuts })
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
function leave(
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
